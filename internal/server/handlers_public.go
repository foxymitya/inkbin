package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/foxymitya/inkbin/internal/feeds"
	"github.com/foxymitya/inkbin/internal/plugins"
	"github.com/foxymitya/inkbin/internal/store"
)

const postsPerPage = 10

type publicBaseData struct {
	Locale          string
	BlogTitle       string
	BlogDescription string
	PageTitle       string
	MetaDescription string
	CanonicalURL    string
	OGType          string
	OGImageURL      string
	ActiveNav       string
	NavPages        []store.Post
	Plugins         plugins.Snippets
}

type homePageData struct {
	publicBaseData
	Posts      []store.Post
	Page       int
	TotalPages int
}

type postPageData struct {
	publicBaseData
	Post store.Post
}

type tagPageData struct {
	publicBaseData
	TagSlug    string
	TagName    string
	Posts      []store.Post
	Page       int
	TotalPages int
}

type searchPageData struct {
	publicBaseData
	Query   string
	Results []store.SearchResult
}

func (s *Server) activeThemeFS(ctx context.Context) fs.FS {
	themeName, err := s.store.GetSetting(ctx, store.SettingTheme)
	if err != nil || themeName == "" {
		themeName = "default"
	}
	if _, err := fs.Stat(s.assets.Themes, themeName); err == nil {
		if sub, err := fs.Sub(s.assets.Themes, themeName); err == nil {
			return sub
		}
	}
	sub, err := fs.Sub(s.assets.Themes, "default")
	if err != nil {
		return s.assets.Themes
	}
	return sub
}

func (s *Server) handleThemeStatic(w http.ResponseWriter, r *http.Request) {
	themeFS := s.activeThemeFS(r.Context())
	staticFS, err := fs.Sub(themeFS, "static")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.StripPrefix("/theme/static/", http.FileServerFS(noDirFS{base: staticFS})).ServeHTTP(w, r)
}

func (s *Server) loadPublicBase(ctx context.Context, r *http.Request, activeNav string) (publicBaseData, feeds.SiteMeta, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return publicBaseData{}, feeds.SiteMeta{}, err
	}
	locale := s.activeLocale(ctx)
	blogTitle := settings[store.SettingBlogTitle]
	if blogTitle == "" {
		blogTitle = "Inkbin"
	}
	blogDesc := settings[store.SettingBlogDescription]
	blogURL := strings.TrimRight(settings[store.SettingBlogURL], "/")
	if blogURL == "" && r != nil {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		blogURL = scheme + "://" + r.Host
	}

	navPages, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPage,
		Status: store.StatusPublished,
		Limit:  20,
	})
	if err != nil {
		return publicBaseData{}, feeds.SiteMeta{}, err
	}

	pluginSnippets, err := plugins.Load(s.assets.Plugins)
	if err != nil {
		s.logger.Error("load plugins failed", "err", err)
	}

	base := publicBaseData{
		Locale:          locale,
		BlogTitle:       blogTitle,
		BlogDescription: blogDesc,
		MetaDescription: blogDesc,
		CanonicalURL:    blogURL + "/",
		OGType:          "website",
		OGImageURL:      blogURL + "/og/default.png",
		ActiveNav:       activeNav,
		NavPages:        navPages,
		Plugins:         pluginSnippets,
	}
	meta := feeds.SiteMeta{
		Title:       blogTitle,
		Description: blogDesc,
		BaseURL:     blogURL,
		Locale:      locale,
	}
	return base, meta, nil
}

func (s *Server) renderTheme(w http.ResponseWriter, ctx context.Context, viewFile, locale string, status int, data any) {
	themeFS := s.activeThemeFS(ctx)
	layoutRaw, err := fs.ReadFile(themeFS, "templates/layout.html")
	if err != nil {
		s.logger.Error("read theme layout failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	viewRaw, err := fs.ReadFile(themeFS, "templates/"+viewFile)
	if err != nil {
		s.logger.Error("read theme view failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	funcs := template.FuncMap{
		"t": func(key string, args ...any) string {
			return s.i18n.T(locale, key, args...)
		},
		"safeHTML": func(v string) template.HTML {
			return template.HTML(v)
		},
		"formatDate": func(t *time.Time) string {
			return formatHumanDate(t, locale)
		},
		"formatDateISO": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.UTC().Format("2006-01-02")
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
	}

	tmpl, err := template.New("layout").Funcs(funcs).Parse(string(layoutRaw))
	if err != nil {
		s.logger.Error("parse theme layout failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if _, err := tmpl.Parse(string(viewRaw)); err != nil {
		s.logger.Error("parse theme view failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		s.logger.Error("execute theme template failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderNotFound(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	base, _, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	base.PageTitle = s.i18n.T(base.Locale, "theme.not_found_title")
	s.renderTheme(w, ctx, "404.html", base.Locale, http.StatusNotFound, base)
}

func parsePageParam(r *http.Request) int {
	p, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || p < 1 {
		return 1
	}
	return p
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	base, _, err := s.loadPublicBase(ctx, r, "home")
	if err != nil {
		s.logger.Error("load public base failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	page := parsePageParam(r)
	posts, total, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPost,
		Status: store.StatusPublished,
		Limit:  postsPerPage,
		Offset: (page - 1) * postsPerPage,
	})
	if err != nil {
		s.logger.Error("list home posts failed", "err", err)
		http.Error(w, s.i18n.T(base.Locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	totalPages := (total + postsPerPage - 1) / postsPerPage
	if totalPages < 1 {
		totalPages = 1
	}

	s.renderTheme(w, ctx, "index.html", base.Locale, http.StatusOK, homePageData{
		publicBaseData: base,
		Posts:          posts,
		Page:           page,
		TotalPages:     totalPages,
	})
}

func (s *Server) handlePostOrPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	slug := r.PathValue("slug")
	post, err := s.store.GetPostBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.renderNotFound(w, r)
			return
		}
		s.logger.Error("get post by slug failed", "slug", slug, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if post.Status != store.StatusPublished {
		s.renderNotFound(w, r)
		return
	}

	activeNav := ""
	view := "post.html"
	if post.Kind == store.KindPage {
		activeNav = post.Slug
		view = "page.html"
	}

	base, meta, err := s.loadPublicBase(ctx, r, activeNav)
	if err != nil {
		s.logger.Error("load public base failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	base.PageTitle = post.Title
	base.CanonicalURL = strings.TrimRight(meta.BaseURL, "/") + "/" + post.Slug
	base.OGImageURL = strings.TrimRight(meta.BaseURL, "/") + "/og/" + post.Slug + ".png"
	if post.Kind == store.KindPost {
		base.OGType = "article"
	}
	if post.Excerpt != "" {
		base.MetaDescription = post.Excerpt
	}

	s.renderTheme(w, ctx, view, base.Locale, http.StatusOK, postPageData{
		publicBaseData: base,
		Post:           post,
	})
}

func (s *Server) handleTag(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tagSlug := r.PathValue("slug")
	page := parsePageParam(r)

	posts, total, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:    store.KindPost,
		Status:  store.StatusPublished,
		TagSlug: tagSlug,
		Limit:   postsPerPage,
		Offset:  (page - 1) * postsPerPage,
	})
	if err != nil {
		s.logger.Error("list tag posts failed", "tag", tagSlug, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if total == 0 || len(posts) == 0 {
		s.renderNotFound(w, r)
		return
	}

	tagName := tagSlug
	for _, tg := range posts[0].Tags {
		if tg.Slug == tagSlug {
			tagName = tg.Name
			break
		}
	}

	base, _, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		s.logger.Error("load public base failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	base.PageTitle = "#" + tagName

	totalPages := (total + postsPerPage - 1) / postsPerPage
	if totalPages < 1 {
		totalPages = 1
	}

	s.renderTheme(w, ctx, "tag.html", base.Locale, http.StatusOK, tagPageData{
		publicBaseData: base,
		TagSlug:        tagSlug,
		TagName:        tagName,
		Posts:          posts,
		Page:           page,
		TotalPages:     totalPages,
	})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	base, _, err := s.loadPublicBase(ctx, r, "search")
	if err != nil {
		s.logger.Error("load public base failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	base.PageTitle = s.i18n.T(base.Locale, "theme.search")

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var results []store.SearchResult
	if q != "" {
		results, err = s.store.SearchPosts(ctx, q, 25, 0)
		if err != nil {
			s.logger.Error("search posts failed", "q", q, "err", err)
			http.Error(w, s.i18n.T(base.Locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}

	s.renderTheme(w, ctx, "search.html", base.Locale, http.StatusOK, searchPageData{
		publicBaseData: base,
		Query:          q,
		Results:        results,
	})
}

func (s *Server) handleRSS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, meta, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	posts, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPost,
		Status: store.StatusPublished,
		Limit:  30,
	})
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	payload, err := feeds.BuildRSS(meta, posts)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	writeCachedResponse(w, r, "application/rss+xml; charset=utf-8", payload)
}

func (s *Server) handleJSONFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, meta, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	posts, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPost,
		Status: store.StatusPublished,
		Limit:  30,
	})
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	payload, err := feeds.BuildJSONFeed(meta, posts)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	writeCachedResponse(w, r, "application/feed+json; charset=utf-8", payload)
}

func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, meta, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	posts, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPost,
		Status: store.StatusPublished,
		Limit:  5000,
	})
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	pages, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   store.KindPage,
		Status: store.StatusPublished,
		Limit:  100,
	})
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	tags, err := s.store.ListTags(ctx, true)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	payload, err := feeds.BuildSitemap(meta, posts, pages, tags)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	writeCachedResponse(w, r, "application/xml; charset=utf-8", payload)
}

func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_, meta, err := s.loadPublicBase(ctx, r, "")
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	payload := feeds.BuildRobots(meta)
	writeCachedResponse(w, r, "text/plain; charset=utf-8", payload)
}

func writeCachedResponse(w http.ResponseWriter, r *http.Request, contentType string, payload []byte) {
	etag := feeds.ComputeETag(payload)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=300")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

var ruMonths = [...]string{
	"", "янв", "фев", "мар", "апр", "мая", "июн",
	"июл", "авг", "сен", "окт", "ноя", "дек",
}

func formatHumanDate(t *time.Time, locale string) string {
	if t == nil {
		return ""
	}
	u := t.UTC()
	if strings.HasPrefix(strings.ToLower(locale), "ru") {
		return fmt.Sprintf("%d %s %d", u.Day(), ruMonths[u.Month()], u.Year())
	}
	return u.Format("2 Jan 2006")
}
