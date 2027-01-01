package server

import (
	"context"
	"fmt"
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
	"time"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/auth"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/store"
)

func TestAdminEditorAutosavePreviewSettingsAndCSRF(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := config.Config{Addr: ":0", DataDir: tmp, WorkDir: tmp}
	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	if err := st.SetSettings(ctx, map[string]string{
		store.SettingSetupCompleted: "1",
		store.SettingLocale:         "ru",
		store.SettingBlogTitle:      "Inkbin Admin Test",
		store.SettingBlogURL:        "https://blog.example.com",
		store.SettingTheme:          "default",
	}); err != nil {
		t.Fatal(err)
	}

	pwHash, _ := auth.HashPassword("supersecret123")
	uid, err := st.CreateUser(ctx, store.User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: pwHash,
		DisplayName:  "Dmitry",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create authenticated session directly
	rawTok, tokHash, _ := auth.NewToken()
	csrfTok, _ := auth.NewCSRFToken()
	if err := st.CreateSession(ctx, store.Session{
		TokenHash: tokHash,
		UserID:    uid,
		CSRFToken: csrfTok,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	am := assets.NewManager(tmp)
	bundle, _ := i18n.Load(am.Lang)
	srv := New(cfg, st, am, bundle, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Vendored HTMX and Alpine.js are served cleanly.
	for _, asset := range []string{"/admin/static/htmx.min.js", "/admin/static/alpine.min.js"} {
		resp, err := http.Get(ts.URL + asset)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 for %s, got err=%v", asset, err)
		}
		resp.Body.Close()
	}

	// 2. Unauthenticated access redirects to /admin/login.
	noAuthClient := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, path := range []string{"/admin/posts", "/admin/posts/new", "/admin/settings"} {
		resp, err := noAuthClient.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
			t.Fatalf("expected redirect to /admin/login for %s, got %d", path, resp.StatusCode)
		}
	}

	// Authenticated client
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(ts.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: sessionCookieName, Value: rawTok, Path: "/"}})
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}

	// 3. CSRF enforcement on all state-changing admin endpoints.
	for _, ep := range []string{"/admin/posts/save", "/admin/posts/autosave", "/admin/preview", "/admin/settings", "/admin/posts/1/delete"} {
		resp, err := client.PostForm(ts.URL+ep, url.Values{"title": {"x"}})
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 without CSRF on %s, got %d", ep, resp.StatusCode)
		}
	}

	// 4. Live preview via X-CSRF-Token header (as HTMX sends).
	prevReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/preview", strings.NewReader(url.Values{
		"body_md": {`Привет, "мир"^[Заметка]!`},
	}.Encode()))
	prevReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	prevReq.Header.Set("X-CSRF-Token", csrfTok)
	prevResp, err := client.Do(prevReq)
	if err != nil {
		t.Fatal(err)
	}
	prevBody, _ := io.ReadAll(prevResp.Body)
	prevResp.Body.Close()
	if prevResp.StatusCode != http.StatusOK || !strings.Contains(string(prevBody), "«мир»") || !strings.Contains(string(prevBody), `class="sidenote"`) {
		t.Fatalf("unexpected preview response (%d): %s", prevResp.StatusCode, string(prevBody))
	}

	// 5. Autosave creates a draft on first call and updates it on second call.
	asResp1, err := client.PostForm(ts.URL+"/admin/posts/autosave", url.Values{
		"csrf_token": {csrfTok},
		"id":         {"0"},
		"title":      {"Черновик из Дзен-редактора"},
		"body_md":    {"Первый абзац."},
	})
	if err != nil {
		t.Fatal(err)
	}
	asBody1, _ := io.ReadAll(asResp1.Body)
	asResp1.Body.Close()
	if asResp1.StatusCode != http.StatusOK || !strings.Contains(string(asBody1), `hx-swap-oob="true"`) {
		t.Fatalf("unexpected autosave 1 (%d): %s", asResp1.StatusCode, string(asBody1))
	}
	idRe := regexp.MustCompile(`id="post-id"\s+value="(\d+)"`)
	m := idRe.FindStringSubmatch(string(asBody1))
	if len(m) != 2 {
		t.Fatalf("could not extract autosaved post id from: %s", string(asBody1))
	}
	postID := m[1]

	// Second autosave updates the same post (no duplicate created)
	asResp2, err := client.PostForm(ts.URL+"/admin/posts/autosave", url.Values{
		"csrf_token": {csrfTok},
		"id":         {postID},
		"title":      {"Черновик из Дзен-редактора"},
		"body_md":    {"Обновлённый абзац."},
	})
	if err != nil {
		t.Fatal(err)
	}
	asResp2.Body.Close()
	if asResp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on autosave 2, got %d", asResp2.StatusCode)
	}
	allPosts, total, _ := st.ListPosts(ctx, store.PostFilter{Limit: 10})
	if total != 1 || len(allPosts) != 1 || !strings.Contains(allPosts[0].BodyMD, "Обновлённый") {
		t.Fatalf("expected 1 updated draft, got total=%d posts=%+v", total, allPosts)
	}

	// 6. Full save publishes the post and makes it visible publicly.
	saveResp, err := client.PostForm(ts.URL+"/admin/posts/save", url.Values{
		"csrf_token": {csrfTok},
		"id":         {postID},
		"title":      {"Опубликованный пост"},
		"slug":       {"published-zen"},
		"kind":       {"post"},
		"status":     {"published"},
		"body_md":    {"Контент с \"кавычками\"."},
		"tags":       {"Go, Inkbin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	saveResp.Body.Close()
	if saveResp.StatusCode != http.StatusSeeOther || saveResp.Header.Get("Location") != fmt.Sprintf("/admin/posts/%s/edit", postID) {
		t.Fatalf("unexpected save redirect: %d -> %s", saveResp.StatusCode, saveResp.Header.Get("Location"))
	}

	pubResp, err := http.Get(ts.URL + "/published-zen")
	if err != nil {
		t.Fatal(err)
	}
	pubBody, _ := io.ReadAll(pubResp.Body)
	pubResp.Body.Close()
	if pubResp.StatusCode != http.StatusOK || !strings.Contains(string(pubBody), "«кавычками»") {
		t.Fatalf("expected published post at /published-zen, got %d", pubResp.StatusCode)
	}

	// 7. Settings update persists new blog title and locale.
	setResp, err := client.PostForm(ts.URL+"/admin/settings", url.Values{
		"csrf_token":       {csrfTok},
		"blog_title":       {"Updated Blog Name"},
		"blog_description": {"New tagline"},
		"blog_url":         {"https://inkbin.dev"},
		"locale":           {"en"},
		"theme":            {"default"},
	})
	if err != nil {
		t.Fatal(err)
	}
	setResp.Body.Close()
	if setResp.StatusCode != http.StatusSeeOther || setResp.Header.Get("Location") != "/admin/settings?saved=1" {
		t.Fatalf("unexpected settings redirect: %d -> %s", setResp.StatusCode, setResp.Header.Get("Location"))
	}
	newTitle, _ := st.GetSetting(ctx, store.SettingBlogTitle)
	if newTitle != "Updated Blog Name" {
		t.Fatalf("expected updated blog title, got %q", newTitle)
	}

	// 8. Delete post removes it cleanly.
	delResp, err := client.PostForm(ts.URL+"/admin/posts/"+postID+"/delete", url.Values{
		"csrf_token": {csrfTok},
	})
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusSeeOther || delResp.Header.Get("Location") != "/admin/posts" {
		t.Fatalf("unexpected delete redirect: %d", delResp.StatusCode)
	}
	_, totalAfter, _ := st.ListPosts(ctx, store.PostFilter{Limit: 10})
	if totalAfter != 0 {
		t.Fatalf("expected 0 posts after delete, got %d", totalAfter)
	}
}
