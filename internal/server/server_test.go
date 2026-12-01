package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/store"
)

var csrfInputRe = regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)

func extractCSRF(t *testing.T, body string) string {
	t.Helper()
	m := csrfInputRe.FindStringSubmatch(body)
	if len(m) != 2 {
		t.Fatalf("csrf_token not found in body: %.200s", body)
	}
	return m[1]
}

func TestSetupAndAuthFlow(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := config.Config{
		Addr:    ":0",
		DataDir: tmp,
		WorkDir: tmp,
	}

	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	am := assets.NewManager(tmp)
	bundle, err := i18n.Load(am.Lang)
	if err != nil {
		t.Fatalf("Load i18n: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := New(cfg, st, am, bundle, logger)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 1. Before setup, "/" must redirect to "/setup".
	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/setup" {
		t.Fatalf("expected redirect to /setup, got %d -> %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 2. GET /setup step 1 and POST language = ru.
	resp, err = client.Get(ts.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	csrf := extractCSRF(t, string(raw))

	// Invalid CSRF must be rejected.
	badResp, err := client.PostForm(ts.URL+"/setup?step=1", url.Values{
		"csrf_token": {"invalid"},
		"locale":     {"ru"},
	})
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for bad CSRF, got %d", badResp.StatusCode)
	}

	resp, err = client.PostForm(ts.URL+"/setup?step=1", url.Values{
		"csrf_token": {csrf},
		"locale":     {"ru"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/setup?step=2" {
		t.Fatalf("expected redirect to /setup?step=2, got %d -> %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 3. Step 2: create admin user (should render in Russian now).
	resp, err = client.Get(ts.URL + "/setup?step=2")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(raw), "Создайте аккаунт администратора") {
		t.Fatalf("expected Russian step 2 UI, got: %.200s", string(raw))
	}
	csrf = extractCSRF(t, string(raw))

	resp, err = client.PostForm(ts.URL+"/setup?step=2", url.Values{
		"csrf_token":       {csrf},
		"username":         {"foxymitya"},
		"email":            {"dmitry@example.com"},
		"display_name":     {"Dmitry"},
		"password":         {"supersecret123"},
		"password_confirm": {"supersecret123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/setup?step=3" {
		t.Fatalf("expected redirect to /setup?step=3, got %d -> %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 4. Step 3: configure blog and complete setup.
	resp, err = client.Get(ts.URL + "/setup?step=3")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	csrf = extractCSRF(t, string(raw))

	resp, err = client.PostForm(ts.URL+"/setup?step=3", url.Values{
		"csrf_token":       {csrf},
		"blog_title":       {"Заметки о Go"},
		"blog_description": {"Минималистичный блог"},
		"blog_url":         {"https://blog.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin" {
		t.Fatalf("expected redirect to /admin, got %d -> %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 5. GET /admin should work (already logged in from step 2).
	resp, err = client.Get(ts.URL + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Добро пожаловать, Dmitry") {
		t.Fatalf("expected admin dashboard, got %d: %.200s", resp.StatusCode, string(raw))
	}
	logoutCSRF := extractCSRF(t, string(raw))

	// 6. GET /setup after completion redirects to "/".
	resp, err = client.Get(ts.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("expected /setup to redirect to /, got %d -> %s", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 7. GET / renders public home page.
	resp, err = client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Заметки о Go") {
		t.Fatalf("expected public home page, got %d: %.200s", resp.StatusCode, string(raw))
	}

	// 8. Logout and verify /admin redirects to /admin/login.
	resp, err = client.PostForm(ts.URL+"/admin/logout", url.Values{
		"csrf_token": {logoutCSRF},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
		t.Fatalf("expected redirect to /admin/login, got %d", resp.StatusCode)
	}

	resp, err = client.Get(ts.URL + "/admin")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
		t.Fatalf("expected unauthenticated /admin redirect to /admin/login, got %d", resp.StatusCode)
	}

	// 9. Login back in via /admin/login.
	resp, err = client.Get(ts.URL + "/admin/login")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	loginCSRF := extractCSRF(t, string(raw))

	resp, err = client.PostForm(ts.URL+"/admin/login", url.Values{
		"csrf_token": {loginCSRF},
		"login":      {"foxymitya"},
		"password":   {"supersecret123"},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin" {
		t.Fatalf("expected login redirect to /admin, got %d", resp.StatusCode)
	}
}
