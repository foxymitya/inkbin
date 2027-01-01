package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/auth"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/markdown"
	"github.com/foxymitya/inkbin/internal/store"
)

func TestSecurityRegressions_B1_B3_M1_M2_M4_M5(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := config.Config{Addr: ":0", DataDir: tmp, WorkDir: tmp}
	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	am := assets.NewManager(tmp)
	bundle, _ := i18n.Load(am.Lang)
	srv := New(cfg, st, am, bundle, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// B3: POST /setup?step=3 with 0 users must NOT complete setup (redirects to step=2).
	resp, _ := client.Get(ts.URL + "/setup")
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	csrf := extractCSRF(t, string(raw))

	bypassResp, err := client.PostForm(ts.URL+"/setup?step=3", url.Values{
		"csrf_token": {csrf},
		"blog_title": {"Hijacked"},
		"blog_url":   {"https://evil.example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bypassResp.Body.Close()
	if bypassResp.StatusCode != http.StatusSeeOther || bypassResp.Header.Get("Location") != "/setup?step=2" {
		t.Fatalf("B3 failed: expected redirect to /setup?step=2, got %d -> %s", bypassResp.StatusCode, bypassResp.Header.Get("Location"))
	}
	if done, _ := st.IsSetupCompleted(ctx); done {
		t.Fatal("B3 failed: setup_completed became true with 0 users")
	}

	// Create first admin via step 2, then attempt a second POST /setup?step=2 (must be blocked).
	step2Resp, _ := client.PostForm(ts.URL+"/setup?step=2", url.Values{
		"csrf_token":       {csrf},
		"username":         {"admin"},
		"email":            {"admin@example.com"},
		"display_name":     {"Admin"},
		"password":         {"supersecret123"},
		"password_confirm": {"supersecret123"},
	})
	step2Resp.Body.Close()
	if step2Resp.StatusCode != http.StatusSeeOther || step2Resp.Header.Get("Location") != "/setup?step=3" {
		t.Fatalf("step 2 failed: %d", step2Resp.StatusCode)
	}

	secondAdminResp, _ := client.PostForm(ts.URL+"/setup?step=2", url.Values{
		"csrf_token":       {csrf},
		"username":         {"attacker"},
		"email":            {"attacker@example.com"},
		"password":         {"supersecret123"},
		"password_confirm": {"supersecret123"},
	})
	secondAdminResp.Body.Close()
	if count, _ := st.CountUsers(ctx); count != 1 {
		t.Fatalf("B3 failed: expected 1 user, got %d", count)
	}

	// Complete setup step 3 (reject javascript: URL first, then accept https://)
	badURLResp, _ := client.PostForm(ts.URL+"/setup?step=3", url.Values{
		"csrf_token": {csrf},
		"blog_title": {"Inkbin"},
		"blog_url":   {"javascript:alert(1)"},
	})
	badURLResp.Body.Close()
	if badURLResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("M5 failed: expected 400 for javascript: blog_url, got %d", badURLResp.StatusCode)
	}

	okStep3, _ := client.PostForm(ts.URL+"/setup?step=3", url.Values{
		"csrf_token": {csrf},
		"blog_title": {"Inkbin"},
		"blog_url":   {"https://blog.example.com"},
	})
	okStep3.Body.Close()
	if okStep3.StatusCode != http.StatusSeeOther {
		t.Fatalf("step 3 failed: %d", okStep3.StatusCode)
	}

	// B1: Stored XSS in /search snippets must be HTML-escaped while keeping <mark>.
	md := markdown.New()
	res, err := md.Render("```html\n<img src=x onerror=alert(1)> xssmarker\n```", markdown.Options{Locale: "en"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	user, _ := st.GetUserByLogin(ctx, "admin")
	_, err = st.CreatePost(ctx, store.Post{
		Slug:        "xss-test",
		Kind:        store.KindPost,
		Status:      store.StatusPublished,
		Title:       "XSS Test",
		BodyHTML:    res.HTML,
		BodyPlain:   res.PlainText,
		AuthorID:    user.ID,
		PublishedAt: &now,
	}, []string{"Go"})
	if err != nil {
		t.Fatal(err)
	}

	searchResp, _ := http.Get(ts.URL + "/search?q=xssmarker")
	searchBody, _ := io.ReadAll(searchResp.Body)
	searchResp.Body.Close()
	sHTML := string(searchBody)
	if strings.Contains(sHTML, "<img src=x onerror=alert(1)>") {
		t.Fatalf("B1 failed: raw unescaped <img> tag rendered in /search:\n%s", sHTML)
	}
	if !strings.Contains(sHTML, "&lt;img src=x onerror=alert(1)&gt;") || !strings.Contains(sHTML, "<mark>xssmarker</mark>") {
		t.Fatalf("B1 failed: expected escaped HTML + <mark> highlight in /search:\n%s", sHTML)
	}

	// M1: Out-of-range page on /tag/{slug}?page=99 must return 404 (not panic 500).
	tagResp, _ := http.Get(ts.URL + "/tag/go?page=99")
	tagResp.Body.Close()
	if tagResp.StatusCode != http.StatusNotFound {
		t.Fatalf("M1 failed: expected 404 for /tag/go?page=99, got %d", tagResp.StatusCode)
	}

	// M4: Directory listing must be disabled on /uploads/ and /theme/static/.
	_ = os.MkdirAll(cfg.UploadsDir(), 0o755)
	upDirResp, _ := http.Get(ts.URL + "/uploads/")
	upDirResp.Body.Close()
	if upDirResp.StatusCode != http.StatusNotFound {
		t.Fatalf("M4 failed: expected 404 on /uploads/, got %d", upDirResp.StatusCode)
	}
	themeDirResp, _ := http.Get(ts.URL + "/theme/static/")
	themeDirResp.Body.Close()
	if themeDirResp.StatusCode != http.StatusNotFound {
		t.Fatalf("M4 failed: expected 404 on /theme/static/, got %d", themeDirResp.StatusCode)
	}

	// M2 & M5: Duplicate slug must NOT leak raw SQL error; invalid theme must be rejected.
	sessTok, sessHash, _ := auth.NewToken()
	adminCSRF, _ := auth.NewCSRFToken()
	_ = st.CreateSession(ctx, store.Session{
		TokenHash: sessHash,
		UserID:    user.ID,
		CSRFToken: adminCSRF,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	u, _ := url.Parse(ts.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: sessionCookieName, Value: sessTok, Path: "/"}})

	dupResp, _ := client.PostForm(ts.URL+"/admin/posts/save", url.Values{
		"csrf_token": {adminCSRF},
		"id":         {"0"},
		"title":      {"Duplicate"},
		"slug":       {"xss-test"},
		"status":     {"draft"},
	})
	dupBody, _ := io.ReadAll(dupResp.Body)
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusBadRequest || strings.Contains(string(dupBody), "UNIQUE constraint") {
		t.Fatalf("M2 failed: expected 400 without raw SQL error, got %d: %.200s", dupResp.StatusCode, string(dupBody))
	}

	badThemeResp, _ := client.PostForm(ts.URL+"/admin/settings", url.Values{
		"csrf_token": {adminCSRF},
		"blog_title": {"Inkbin"},
		"blog_url":   {"https://blog.example.com"},
		"locale":     {"en"},
		"theme":      {"../../etc"},
	})
	badThemeResp.Body.Close()
	if badThemeResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("M5 failed: expected 400 for invalid theme, got %d", badThemeResp.StatusCode)
	}
}
