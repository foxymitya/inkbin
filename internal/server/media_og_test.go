package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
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

func TestMediaUploadAndOGImageEndpoints(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := config.Config{Addr: ":0", DataDir: tmp, WorkDir: tmp}
	st, err := store.Open(ctx, filepath.Join(tmp, "inkbin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	_ = st.SetSettings(ctx, map[string]string{
		store.SettingSetupCompleted:  "1",
		store.SettingLocale:          "ru",
		store.SettingBlogTitle:       "Блог Inkbin",
		store.SettingBlogDescription: "Личный блог",
		store.SettingBlogURL:         "https://blog.example.com",
		store.SettingTheme:           "default",
	})

	uid, _ := st.CreateUser(ctx, store.User{
		Username:     "admin",
		Email:        "admin@example.com",
		PasswordHash: "hash",
		DisplayName:  "Admin",
	})
	now := time.Now().UTC()
	_, _ = st.CreatePost(ctx, store.Post{
		Slug:        "og-post",
		Kind:        store.KindPost,
		Status:      store.StatusPublished,
		Title:       "Пост с OpenGraph карточкой",
		Excerpt:     "Анонс для Telegram",
		BodyHTML:    "<p>Текст</p>",
		ReadingTime: 3,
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

	// 1. Post page includes OG & Twitter meta tags.
	postResp, err := http.Get(ts.URL + "/og-post")
	if err != nil {
		t.Fatal(err)
	}
	postHTML, _ := io.ReadAll(postResp.Body)
	postResp.Body.Close()
	for _, want := range []string{
		`property="og:type" content="article"`,
		`property="og:image" content="https://blog.example.com/og/og-post.png"`,
		`name="twitter:card" content="summary_large_image"`,
	} {
		if !strings.Contains(string(postHTML), want) {
			t.Errorf("post HTML missing %s", want)
		}
	}

	// 2. GET /og/og-post.png returns 1200x630 PNG with ETag + 304 support.
	ogResp, err := http.Get(ts.URL + "/og/og-post.png")
	if err != nil {
		t.Fatal(err)
	}
	ogBytes, _ := io.ReadAll(ogResp.Body)
	ogResp.Body.Close()
	if ogResp.StatusCode != http.StatusOK || ogResp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected OG response: status=%d ct=%s", ogResp.StatusCode, ogResp.Header.Get("Content-Type"))
	}
	img, err := png.Decode(bytes.NewReader(ogBytes))
	if err != nil || img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 630 {
		t.Fatalf("invalid OG PNG: err=%v bounds=%v", err, img.Bounds())
	}

	ogReq304, _ := http.NewRequest(http.MethodGet, ts.URL+"/og/og-post.png", nil)
	ogReq304.Header.Set("If-None-Match", ogResp.Header.Get("ETag"))
	resp304, _ := http.DefaultClient.Do(ogReq304)
	resp304.Body.Close()
	if resp304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 for matching OG ETag, got %d", resp304.StatusCode)
	}

	// Unknown slug OG returns 404.
	og404, _ := http.Get(ts.URL + "/og/nonexistent.png")
	og404.Body.Close()
	if og404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown OG slug, got %d", og404.StatusCode)
	}

	// 3. Authenticated multipart PNG upload -> WebP JSON response + public /uploads/ serving.
	jar, _ := cookiejar.New(nil)
	u, _ := url.Parse(ts.URL)
	jar.SetCookies(u, []*http.Cookie{{Name: sessionCookieName, Value: rawTok, Path: "/"}})
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse },
	}

	var pngBuf bytes.Buffer
	sample := image.NewRGBA(image.Rect(0, 0, 64, 48))
	sample.SetRGBA(10, 10, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	_ = png.Encode(&pngBuf, sample)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "screenshot.png")
	_, _ = part.Write(pngBuf.Bytes())
	_ = mw.Close()

	// Without CSRF -> 403
	noCSRFReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/media/upload", bytes.NewReader(body.Bytes()))
	noCSRFReq.Header.Set("Content-Type", mw.FormDataContentType())
	noCSRFResp, _ := client.Do(noCSRFReq)
	noCSRFResp.Body.Close()
	if noCSRFResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF, got %d", noCSRFResp.StatusCode)
	}

	// With CSRF -> 201 Created JSON
	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/media/upload", bytes.NewReader(body.Bytes()))
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("X-CSRF-Token", csrfTok)
	upReq.Header.Set("Accept", "application/json")
	upResp, err := client.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	var upData uploadJSONResponse
	if err := json.NewDecoder(upResp.Body).Decode(&upData); err != nil {
		t.Fatalf("decode upload JSON: %v", err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated || !strings.HasPrefix(upData.URL, "/uploads/") {
		t.Fatalf("unexpected upload response (%d): %+v", upResp.StatusCode, upData)
	}

	// Verify uploaded WebP is publicly served
	imgResp, err := http.Get(ts.URL + upData.URL)
	if err != nil {
		t.Fatal(err)
	}
	imgResp.Body.Close()
	if imgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for uploaded WebP %s, got %d", upData.URL, imgResp.StatusCode)
	}

	// Delete media item
	delResp, err := client.PostForm(fmt.Sprintf("%s/admin/media/%d/delete", ts.URL, upData.ID), url.Values{
		"csrf_token": {csrfTok},
	})
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusSeeOther {
		t.Fatalf("expected 303 on media delete, got %d", delResp.StatusCode)
	}
}
