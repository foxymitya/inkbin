package server

import (
	"net/http"
	"strings"

	"github.com/foxymitya/inkbin/internal/auth"
	"github.com/foxymitya/inkbin/internal/store"
)

type loginViewData struct {
	Locale    string
	CSRFToken string
	Login     string
	Error     string
}

type dashboardViewData struct {
	Locale    string
	BlogTitle string
	UserName  string
	CSRFToken string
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

	if !s.verifyCSRFCookie(r) {
		http.Error(w, s.i18n.T(locale, "errors.csrf_invalid"), http.StatusForbidden)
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

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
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

	s.renderTemplate(w, s.assets.Admin, "templates/dashboard.html", locale, http.StatusOK, dashboardViewData{
		Locale:    locale,
		BlogTitle: blogTitle,
		UserName:  name,
		CSRFToken: sess.CSRFToken,
	})
}
