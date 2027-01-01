package server

import (
	"bytes"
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
	"github.com/foxymitya/inkbin/internal/store"
)

func TestPluginsInjectionAndOneClickBackup(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// Create local ./plugins/ directory with head, footer, and post snippets.
	plugDir := filepath.Join(tmp, "plugins")
	if err := os.MkdirAll(plugDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(plugDir, "01-meta.head.html"), []byte(`<meta name="inkbin-plugin" content="head-ok">`), 0o644)
	_ = os.WriteFile(filepath.Join(plugDir, "01-foot.footer.html"), []byte(`<!-- inkbin-footer-ok -->`), 0o644)
	_ = os.WriteFile(filepath.Join(plugDir, "01-comments.post.html"), []byte(`<div class="plugin-comments">comments-ok</div>`), 0o644)

	cfg := config.Config{Addr: ":0", DataDir: tmp, WorkDir: tmp}
	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSettings(ctx, map[string]string{
		store.SettingSetupCompleted: "1",
		store.SettingLocale:         "en",
		store.SettingBlogTitle:      "Plugin Test Blog",
		store.SettingBlogURL:        "https://blog.example.com",
		store.SettingTheme:          "default",
	})
	uid, _ := st.CreateUser(ctx, store.User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: "hash",
		DisplayName:  "Admin",
	})
	now := time.Now().UTC()
	_, _ = st.CreatePost(ctx, store.Post{
		Slug:        "plugin-post",
		Kind:        store.KindPost,
		Status:      store.StatusPublished,
		Title:       "Plugin Post",
		BodyHTML:    "<p>Hello</p>",
		AuthorID:    uid,
		PublishedAt: &now,
	}, nil)

	rawTok, tokHash, _ := auth.NewToken()
	csrfTok, _ := auth.NewCSRFToken()
	_ = st.CreateSession(ctx, store.Session{
		TokenHash: tokHash,
		UserID:    uid,
		CSRFToken: csrfTok,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	})

	am := assets.NewManager(tmp)
	bundle, _ := i18n.Load(am.Lang)
	srv := New(cfg, st, am, bundle, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Verify plugin snippets injected on post page.
	resp, err := http.Get(ts.URL + "/plugin-post")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, want := range []string{`content="head-ok"`, `<!-- inkbin-footer-ok -->`, `comments-ok`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("post page missing plugin snippet %q", want)
		}
	}

	// 2. One-click backup requires CSRF and returns a valid readable SQLite database.
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(ts.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: sessionCookieName, Value: rawTok, Path: "/"}})
	client := &http.Client{Jar: jar}

	noCSRF, _ := client.PostForm(ts.URL+"/admin/backup", url.Values{})
	noCSRF.Body.Close()
	if noCSRF.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF on /admin/backup, got %d", noCSRF.StatusCode)
	}

	bkResp, err := client.PostForm(ts.URL+"/admin/backup", url.Values{"csrf_token": {csrfTok}})
	if err != nil {
		t.Fatal(err)
	}
	bkBytes, _ := io.ReadAll(bkResp.Body)
	bkResp.Body.Close()
	if bkResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on backup, got %d", bkResp.StatusCode)
	}
	if !bytes.HasPrefix(bkBytes, []byte("SQLite format 3\x00")) {
		t.Fatalf("backup payload is not a valid SQLite database (len=%d)", len(bkBytes))
	}

	// Open the downloaded backup with store.Open to confirm integrity & data presence!
	bkPath := filepath.Join(t.TempDir(), "restored.db")
	if err := os.WriteFile(bkPath, bkBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Open(ctx, bkPath)
	if err != nil {
		t.Fatalf("open restored backup: %v", err)
	}
	defer restored.Close()
	p, err := restored.GetPostBySlug(ctx, "plugin-post")
	if err != nil || p.Title != "Plugin Post" {
		t.Fatalf("restored backup missing expected post: p=%+v err=%v", p, err)
	}
}
