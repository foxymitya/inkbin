package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/markdown"
	"github.com/foxymitya/inkbin/internal/store"
)

func TestPublicRoutesFeedsAndThemeOverride(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := config.Config{Addr: ":0", DataDir: tmp, WorkDir: tmp}
	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	// Complete setup & seed data
	if err := st.SetSettings(ctx, map[string]string{
		store.SettingSetupCompleted:  "1",
		store.SettingLocale:          "ru",
		store.SettingBlogTitle:       "Блог Inkbin",
		store.SettingBlogDescription: "Тестовый блог",
		store.SettingBlogURL:         "https://blog.example.com",
		store.SettingTheme:           "default",
	}); err != nil {
		t.Fatal(err)
	}

	uid, err := st.CreateUser(ctx, store.User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: "hash",
		DisplayName:  "Admin",
	})
	if err != nil {
		t.Fatal(err)
	}

	md := markdown.New()
	now := time.Now().UTC()

	// Seed 12 published posts to test pagination (10 per page)
	for i := 1; i <= 12; i++ {
		bodyMD := fmt.Sprintf("Текст поста #%d с \"кавычками\"^[Заметка %d] про SQLite и Go.", i, i)
		res, err := md.Render(bodyMD, markdown.Options{Locale: "ru"})
		if err != nil {
			t.Fatal(err)
		}
		pub := now.Add(-time.Duration(i) * time.Hour)
		_, err = st.CreatePost(ctx, store.Post{
			Slug:        fmt.Sprintf("post-%d", i),
			Kind:        store.KindPost,
			Status:      store.StatusPublished,
			Title:       fmt.Sprintf("Пост номер %d", i),
			Excerpt:     markdown.MakeExcerpt(res.PlainText, 120),
			BodyMD:      bodyMD,
			BodyHTML:    res.HTML,
			BodyPlain:   res.PlainText,
			ReadingTime: res.ReadingTime,
			IsPinned:    i == 12,
			AuthorID:    uid,
			PublishedAt: &pub,
		}, []string{"Go"})
		if err != nil {
			t.Fatal(err)
		}
	}

	// Seed static page /about and a draft post
	aboutRes, _ := md.Render("Страница \"О себе\" - автор Inkbin.", markdown.Options{Locale: "ru"})
	_, err = st.CreatePost(ctx, store.Post{
		Slug:        "about",
		Kind:        store.KindPage,
		Status:      store.StatusPublished,
		Title:       "О себе",
		BodyHTML:    aboutRes.HTML,
		BodyPlain:   aboutRes.PlainText,
		AuthorID:    uid,
		PublishedAt: &now,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreatePost(ctx, store.Post{
		Slug:     "secret-draft",
		Kind:     store.KindPost,
		Status:   store.StatusDraft,
		Title:    "Черновик",
		AuthorID: uid,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	am := assets.NewManager(tmp)
	bundle, err := i18n.Load(am.Lang)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(cfg, st, am, bundle, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	getBody := func(path string, wantStatus int) (string, http.Header) {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != wantStatus {
			t.Fatalf("GET %s: got status %d, want %d\nbody: %.200s", path, resp.StatusCode, wantStatus, string(b))
		}
		return string(b), resp.Header
	}

	// 1. Home page: pinned post #12 appears, nav contains /about, pagination link to page 2
	home, _ := getBody("/", http.StatusOK)
	for _, want := range []string{"Блог Inkbin", "Пост номер 12", "Закреплено", `href="/about"`, `/?page=2`} {
		if !strings.Contains(home, want) {
			t.Errorf("home missing %q", want)
		}
	}

	// 2. Page 2
	page2, _ := getBody("/?page=2", http.StatusOK)
	if !strings.Contains(page2, "Страница 2 из 2") {
		t.Errorf("expected page 2 indicator, got: %.300s", page2)
	}

	// 3. Single post renders typographed HTML + sidenote
	postBody, _ := getBody("/post-1", http.StatusOK)
	if !strings.Contains(postBody, "«кавычками»") || !strings.Contains(postBody, `class="sidenote"`) {
		t.Errorf("post missing typographed content/sidenote")
	}

	// 4. Static page /about
	aboutBody, _ := getBody("/about", http.StatusOK)
	if !strings.Contains(aboutBody, "«О") {
		t.Errorf("about page missing content")
	}

	// 5. Draft post and unknown path return custom 404
	notFound1, _ := getBody("/secret-draft", http.StatusNotFound)
	if !strings.Contains(notFound1, "Страница не найдена") {
		t.Errorf("expected localized 404 page for draft")
	}
	getBody("/does-not-exist", http.StatusNotFound)

	// 6. Tag page
	tagBody, _ := getBody("/tag/go", http.StatusOK)
	if !strings.Contains(tagBody, "Тег: #Go") {
		t.Errorf("tag page missing heading")
	}

	// 7. FTS5 search
	searchBody, _ := getBody("/search?q=SQLite", http.StatusOK)
	if !strings.Contains(searchBody, "<mark>SQLite</mark>") {
		t.Errorf("search page missing highlighted FTS5 snippet")
	}

	// 8. Theme static CSS
	cssBody, _ := getBody("/theme/static/style.css", http.StatusOK)
	if !strings.Contains(cssBody, ".sidenote") {
		t.Errorf("style.css missing sidenote styles")
	}

	// 9. Feeds & ETag 304 caching
	rssBody, rssHdr := getBody("/rss.xml", http.StatusOK)
	if !strings.Contains(rssBody, "<rss version=\"2.0\"") || rssHdr.Get("ETag") == "" {
		t.Errorf("unexpected RSS response")
	}
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/rss.xml", nil)
	req.Header.Set("If-None-Match", rssHdr.Get("ETag"))
	resp304, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified for matching ETag, got %d", resp304.StatusCode)
	}

	jsonBody, _ := getBody("/feed.json", http.StatusOK)
	if !strings.Contains(jsonBody, "https://jsonfeed.org/version/1.1") {
		t.Errorf("unexpected JSON Feed response")
	}
	smBody, _ := getBody("/sitemap.xml", http.StatusOK)
	if !strings.Contains(smBody, "https://blog.example.com/about") {
		t.Errorf("sitemap missing /about")
	}
	robotsBody, _ := getBody("/robots.txt", http.StatusOK)
	if !strings.Contains(robotsBody, "Sitemap: https://blog.example.com/sitemap.xml") {
		t.Errorf("unexpected robots.txt")
	}

	// 10. Local theme override via ./themes/default/static/style.css
	overrideDir := filepath.Join(tmp, "themes", "default", "static")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "style.css"), []byte("/* custom-local-theme */"), 0o644); err != nil {
		t.Fatal(err)
	}
	overriddenCSS, _ := getBody("/theme/static/style.css", http.StatusOK)
	if overriddenCSS != "/* custom-local-theme */" {
		t.Fatalf("expected local theme override, got: %q", overriddenCSS)
	}
}
