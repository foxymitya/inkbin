package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/foxymitya/inkbin/internal/auth"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/markdown"
	"github.com/foxymitya/inkbin/internal/store"
)

type loginViewData struct {
	Locale    string
	CSRFToken string
	Login     string
	Error     string
}

type adminBaseData struct {
	Locale    string
	BlogTitle string
	PageTitle string
	ActiveNav string
	UserName  string
	CSRFToken string
}

type adminPostsData struct {
	adminBaseData
	Posts        []store.Post
	StatusFilter string
	KindFilter   string
	Query        string
}

type adminEditorData struct {
	adminBaseData
	Post             store.Post
	TagsInput        string
	PublishedAtInput string
	Error            string
}

type adminSettingsData struct {
	adminBaseData
	BlogDescription string
	BlogURL         string
	Theme           string
	Locales         []i18n.LocaleInfo
	Themes          []string
	Saved           bool
	Error           string
}

func (s *Server) buildAdminBase(ctx context.Context, activeNav, pageTitle string) adminBaseData {
	locale := s.activeLocale(ctx)
	user := ctx.Value(ctxKeyUser).(store.User)
	sess := ctx.Value(ctxKeySession).(store.Session)

	blogTitle, err := s.store.GetSetting(ctx, store.SettingBlogTitle)
	if err != nil || blogTitle == "" {
		blogTitle = "Inkbin"
	}
	name := user.DisplayName
	if name == "" {
		name = user.Username
	}
	return adminBaseData{
		Locale:    locale,
		BlogTitle: blogTitle,
		PageTitle: pageTitle,
		ActiveNav: activeNav,
		UserName:  name,
		CSRFToken: sess.CSRFToken,
	}
}

func (s *Server) renderAdmin(w http.ResponseWriter, viewFile, locale string, status int, data any) {
	layoutRaw, err := fs.ReadFile(s.assets.Admin, "templates/layout.html")
	if err != nil {
		s.logger.Error("read admin layout failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	viewRaw, err := fs.ReadFile(s.assets.Admin, "templates/"+viewFile)
	if err != nil {
		s.logger.Error("read admin view failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	funcs := template.FuncMap{
		"t": func(key string, args ...any) string {
			return s.i18n.T(locale, key, args...)
		},
	}

	tmpl, err := template.New("admin_layout").Funcs(funcs).Parse(string(layoutRaw))
	if err != nil {
		s.logger.Error("parse admin layout failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if _, err := tmpl.Parse(string(viewRaw)); err != nil {
		s.logger.Error("parse admin view failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "admin_layout", data); err != nil {
		s.logger.Error("execute admin template failed", "view", viewFile, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	locale := s.activeLocale(r.Context())
	csrfToken, err := s.ensureCSRFCookie(w, r)
	if err != nil {
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	s.renderTemplate(w, s.assets.Admin, "templates/login.html", locale, http.StatusOK, loginViewData{
		Locale:    locale,
		CSRFToken: csrfToken,
	})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)

	if !s.verifyCSRFCookie(w, r) {
		http.Error(w, s.i18n.T(locale, "errors.csrf_invalid"), http.StatusForbidden)
		return
	}

	if !s.loginLimiter.Allow(clientIP(r)) {
		http.Error(w, s.i18n.T(locale, "errors.rate_limited"), http.StatusTooManyRequests)
		return
	}

	csrfToken, err := s.ensureCSRFCookie(w, r)
	if err != nil {
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	login := strings.TrimSpace(r.FormValue("login"))
	password := r.FormValue("password")

	renderInvalid := func() {
		s.renderTemplate(w, s.assets.Admin, "templates/login.html", locale, http.StatusUnauthorized, loginViewData{
			Locale:    locale,
			CSRFToken: csrfToken,
			Login:     login,
			Error:     s.i18n.T(locale, "errors.invalid_credentials"),
		})
	}

	user, err := s.store.GetUserByLogin(ctx, login)
	if err != nil {
		// Equalize response timing to prevent username enumeration.
		auth.DummyVerify(password)
		renderInvalid()
		return
	}
	ok, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		renderInvalid()
		return
	}

	if err := s.issueSessionCookie(w, r, user.ID); err != nil {
		s.logger.Error("issue session failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (s *Server) handleLogoutPost(w http.ResponseWriter, r *http.Request) {
	if sess, ok := r.Context().Value(ctxKeySession).(store.Session); ok {
		if err := s.store.DeleteSession(r.Context(), sess.TokenHash); err != nil {
			s.logger.Error("delete session failed", "err", err)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCook,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (s *Server) handleAdminPosts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))
	kindFilter := strings.TrimSpace(r.URL.Query().Get("kind"))
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	activeNav := "posts"
	if kindFilter == store.KindPage {
		activeNav = "pages"
	}
	locale := s.activeLocale(ctx)
	base := s.buildAdminBase(ctx, activeNav, s.i18n.T(locale, "admin.posts.title"))

	posts, _, err := s.store.ListPosts(ctx, store.PostFilter{
		Kind:   kindFilter,
		Status: statusFilter,
		Limit:  200,
	})
	if err != nil {
		s.logger.Error("admin list posts failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	if query != "" {
		lq := strings.ToLower(query)
		filtered := make([]store.Post, 0, len(posts))
		for _, p := range posts {
			if strings.Contains(strings.ToLower(p.Title), lq) || strings.Contains(strings.ToLower(p.Slug), lq) {
				filtered = append(filtered, p)
			}
		}
		posts = filtered
	}

	s.renderAdmin(w, "posts.html", locale, http.StatusOK, adminPostsData{
		adminBaseData: base,
		Posts:         posts,
		StatusFilter:  statusFilter,
		KindFilter:    kindFilter,
		Query:         query,
	})
}

func (s *Server) handleAdminEditorNew(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	kind := store.KindPost
	activeNav := "posts"
	if r.URL.Query().Get("kind") == store.KindPage {
		kind = store.KindPage
		activeNav = "pages"
	}
	base := s.buildAdminBase(ctx, activeNav, s.i18n.T(locale, "admin.editor.new_title"))
	s.renderAdmin(w, "editor.html", locale, http.StatusOK, adminEditorData{
		adminBaseData: base,
		Post: store.Post{
			Kind:   kind,
			Status: store.StatusDraft,
		},
	})
}

func (s *Server) handleAdminEditorEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}

	post, err := s.store.GetPostByID(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.logger.Error("get post for edit failed", "id", id, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	activeNav := "posts"
	if post.Kind == store.KindPage {
		activeNav = "pages"
	}
	base := s.buildAdminBase(ctx, activeNav, s.i18n.T(locale, "admin.editor.edit_title"))
	s.renderAdmin(w, "editor.html", locale, http.StatusOK, adminEditorData{
		adminBaseData:    base,
		Post:             post,
		TagsInput:        joinTagNames(post.Tags),
		PublishedAtInput: formatDatetimeLocal(post.PublishedAt),
	})
}

func (s *Server) handleAdminPostSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	user := ctx.Value(ctxKeyUser).(store.User)

	post, tagNames, pubInput := s.parsePostForm(r, locale, user.ID, false)

	renderErr := func(msg string) {
		activeNav := "posts"
		if post.Kind == store.KindPage {
			activeNav = "pages"
		}
		base := s.buildAdminBase(ctx, activeNav, s.i18n.T(locale, "admin.editor.edit_title"))
		s.renderAdmin(w, "editor.html", locale, http.StatusBadRequest, adminEditorData{
			adminBaseData:    base,
			Post:             post,
			TagsInput:        strings.Join(tagNames, ", "),
			PublishedAtInput: pubInput,
			Error:            msg,
		})
	}

	if post.Title == "" {
		renderErr(s.i18n.T(locale, "errors.required_fields"))
		return
	}

	if _, err := store.ValidateSlug(post.Slug); err != nil {
		renderErr(s.localizedPostError(locale, err))
		return
	}

	if post.ID == 0 {
		id, err := s.store.CreatePost(ctx, post, tagNames)
		if err != nil {
			s.logger.Error("create post failed", "err", err)
			renderErr(s.localizedPostError(locale, err))
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/admin/posts/%d/edit", id), http.StatusSeeOther)
		return
	}

	if err := s.store.UpdatePost(ctx, post, tagNames); err != nil {
		s.logger.Error("update post failed", "id", post.ID, "err", err)
		renderErr(s.localizedPostError(locale, err))
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/posts/%d/edit", post.ID), http.StatusSeeOther)
}

func (s *Server) localizedPostError(locale string, err error) string {
	switch {
	case errors.Is(err, store.ErrReservedSlug):
		return s.i18n.T(locale, "errors.slug_reserved")
	case errors.Is(err, store.ErrInvalidSlug):
		return s.i18n.T(locale, "errors.slug_invalid")
	case strings.Contains(err.Error(), "UNIQUE constraint failed"):
		return s.i18n.T(locale, "errors.slug_taken")
	default:
		return s.i18n.T(locale, "errors.internal")
	}
}

func (s *Server) handleAdminPostAutosave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	user := ctx.Value(ctxKeyUser).(store.User)

	post, tagNames, _ := s.parsePostForm(r, locale, user.ID, true)
	if post.Title == "" && post.BodyMD == "" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(s.i18n.T(locale, "admin.editor.autosave_ready")))
		return
	}

	// Ensure a valid unique slug for brand-new drafts during autosave.
	if post.ID == 0 {
		if _, err := store.ValidateSlug(post.Slug); err != nil {
			post.Slug = fmt.Sprintf("draft-%d", time.Now().UTC().UnixNano())
		}
		// Always start autosaved new entries as draft unless explicitly scheduled/published on full save.
		if post.Status == "" {
			post.Status = store.StatusDraft
		}
		id, err := s.store.CreatePost(ctx, post, tagNames)
		if err != nil {
			// Handle slug collision with timestamp suffix
			post.Slug = fmt.Sprintf("%s-%d", store.NormalizeSlug(post.Slug), time.Now().UTC().Unix()%100000)
			id, err = s.store.CreatePost(ctx, post, tagNames)
			if err != nil {
				s.logger.Error("autosave create failed", "err", err)
				http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("HX-Replace-Url", fmt.Sprintf("/admin/posts/%d/edit", id))
		nowStr := time.Now().UTC().Format("15:04:05")
		fmt.Fprintf(w, `%s<input type="hidden" name="id" id="post-id" value="%d" hx-swap-oob="true">`,
			template.HTMLEscapeString(s.i18n.T(locale, "admin.editor.saved_at", nowStr)), id)
		return
	}

	if _, err := store.ValidateSlug(post.Slug); err != nil {
		if existing, gerr := s.store.GetPostByID(ctx, post.ID); gerr == nil {
			post.Slug = existing.Slug
		}
	}
	if err := s.store.UpdatePost(ctx, post, tagNames); err != nil {
		s.logger.Error("autosave update failed", "id", post.ID, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	nowStr := time.Now().UTC().Format("15:04:05")
	_, _ = w.Write([]byte(template.HTMLEscapeString(s.i18n.T(locale, "admin.editor.saved_at", nowStr))))
}

func (s *Server) handleAdminPostDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	if err := s.store.DeletePost(ctx, id); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.logger.Error("delete post failed", "id", id, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/posts", http.StatusSeeOther)
}

func (s *Server) handleAdminPreview(w http.ResponseWriter, r *http.Request) {
	locale := s.activeLocale(r.Context())
	bodyMD := r.FormValue("body_md")
	res, err := s.markdown.Render(bodyMD, markdown.Options{Locale: locale})
	if err != nil {
		s.logger.Error("preview render failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(res.HTML))
}

func (s *Server) handleAdminSettingsGet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		s.logger.Error("load settings failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	theme := settings[store.SettingTheme]
	if theme == "" {
		theme = "default"
	}
	base := s.buildAdminBase(ctx, "settings", s.i18n.T(locale, "admin.settings.title"))
	s.renderAdmin(w, "settings.html", locale, http.StatusOK, adminSettingsData{
		adminBaseData:   base,
		BlogDescription: settings[store.SettingBlogDescription],
		BlogURL:         settings[store.SettingBlogURL],
		Theme:           theme,
		Locales:         s.i18n.Locales(),
		Themes:          s.availableThemes(),
		Saved:           r.URL.Query().Get("saved") == "1",
	})
}

func (s *Server) handleAdminSettingsPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)

	blogTitle := strings.TrimSpace(r.FormValue("blog_title"))
	blogDesc := strings.TrimSpace(r.FormValue("blog_description"))
	blogURL := strings.TrimRight(strings.TrimSpace(r.FormValue("blog_url")), "/")
	newLocale := strings.TrimSpace(r.FormValue("locale"))
	newTheme := strings.TrimSpace(r.FormValue("theme"))

	themes := s.availableThemes()
	renderSettingsErr := func(errKey string) {
		base := s.buildAdminBase(ctx, "settings", s.i18n.T(locale, "admin.settings.title"))
		s.renderAdmin(w, "settings.html", locale, http.StatusBadRequest, adminSettingsData{
			adminBaseData:   base,
			BlogDescription: blogDesc,
			BlogURL:         blogURL,
			Theme:           newTheme,
			Locales:         s.i18n.Locales(),
			Themes:          themes,
			Error:           s.i18n.T(locale, errKey),
		})
	}

	if blogTitle == "" || blogURL == "" {
		renderSettingsErr("errors.required_fields")
		return
	}
	if !isValidHTTPURL(blogURL) {
		renderSettingsErr("errors.invalid_url")
		return
	}
	if !s.i18n.HasLocale(newLocale) {
		renderSettingsErr("errors.invalid_locale")
		return
	}
	validTheme := false
	for _, th := range themes {
		if th == newTheme {
			validTheme = true
			break
		}
	}
	if !validTheme {
		renderSettingsErr("errors.invalid_theme")
		return
	}

	err := s.store.SetSettings(ctx, map[string]string{
		store.SettingBlogTitle:       blogTitle,
		store.SettingBlogDescription: blogDesc,
		store.SettingBlogURL:         blogURL,
		store.SettingLocale:          newLocale,
		store.SettingTheme:           newTheme,
	})
	if err != nil {
		s.logger.Error("save settings failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/settings?saved=1", http.StatusSeeOther)
}

func (s *Server) handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)

	tmpDir, err := os.MkdirTemp("", "inkbin-backup-*")
	if err != nil {
		s.logger.Error("create backup temp dir failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	dst := filepath.Join(tmpDir, "inkbin.db")
	if err := s.store.BackupTo(ctx, dst); err != nil {
		s.logger.Error("sqlite hot backup failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	f, err := os.Open(dst)
	if err != nil {
		s.logger.Error("open backup file failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	filename := fmt.Sprintf("inkbin-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	if _, err := io.Copy(w, f); err != nil {
		s.logger.Error("stream backup failed", "err", err)
	}
}

func (s *Server) parsePostForm(r *http.Request, locale string, authorID int64, isAutosave bool) (store.Post, []string, string) {
	id, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("id")), 10, 64)
	title := strings.TrimSpace(r.FormValue("title"))
	slug := strings.TrimSpace(r.FormValue("slug"))
	if slug == "" && title != "" {
		slug = store.NormalizeSlug(title)
	}
	kind := strings.TrimSpace(r.FormValue("kind"))
	if kind != store.KindPage {
		kind = store.KindPost
	}
	status := strings.TrimSpace(r.FormValue("status"))
	switch status {
	case store.StatusDraft, store.StatusScheduled, store.StatusPublished:
	default:
		status = store.StatusDraft
	}
	if isAutosave && id == 0 {
		status = store.StatusDraft
	}

	bodyMD := r.FormValue("body_md")
	rendered, err := s.markdown.Render(bodyMD, markdown.Options{Locale: locale})
	if err != nil {
		s.logger.Error("markdown render during save failed", "err", err)
	}

	excerpt := strings.TrimSpace(r.FormValue("excerpt"))
	if excerpt == "" && rendered.PlainText != "" {
		excerpt = markdown.MakeExcerpt(rendered.PlainText, 200)
	}

	pubInput := strings.TrimSpace(r.FormValue("published_at"))
	var pubAt *time.Time
	if pubInput != "" {
		if t, err := time.Parse("2006-01-02T15:04", pubInput); err == nil {
			u := t.UTC()
			pubAt = &u
		}
	}
	if status == store.StatusPublished && pubAt == nil {
		now := time.Now().UTC()
		pubAt = &now
	}

	var tagNames []string
	for _, raw := range strings.Split(r.FormValue("tags"), ",") {
		if t := strings.TrimSpace(raw); t != "" {
			tagNames = append(tagNames, t)
		}
	}

	return store.Post{
		ID:          id,
		Slug:        slug,
		Kind:        kind,
		Status:      status,
		Title:       title,
		Excerpt:     excerpt,
		BodyMD:      bodyMD,
		BodyHTML:    rendered.HTML,
		BodyPlain:   rendered.PlainText,
		ReadingTime: rendered.ReadingTime,
		IsPinned:    r.FormValue("is_pinned") == "1",
		AuthorID:    authorID,
		PublishedAt: pubAt,
	}, tagNames, pubInput
}

func (s *Server) availableThemes() []string {
	entries, err := fs.ReadDir(s.assets.Themes, ".")
	if err != nil {
		return []string{"default"}
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	if len(out) == 0 {
		return []string{"default"}
	}
	sort.Strings(out)
	return out
}

func joinTagNames(tags []store.Tag) string {
	names := make([]string, 0, len(tags))
	for _, tg := range tags {
		names = append(names, tg.Name)
	}
	return strings.Join(names, ", ")
}

func formatDatetimeLocal(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04")
}
