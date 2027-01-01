package server

import (
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/foxymitya/inkbin/internal/auth"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/store"
)

type setupViewData struct {
	Locale          string
	Step            int
	Locales         []i18n.LocaleInfo
	CSRFToken       string
	Error           string
	Username        string
	Email           string
	DisplayName     string
	BlogTitle       string
	BlogDescription string
	BlogURL         string
}

func parseStep(r *http.Request) int {
	v, err := strconv.Atoi(r.URL.Query().Get("step"))
	if err != nil || v < 1 || v > 3 {
		return 1
	}
	return v
}

func (s *Server) handleSetupGet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	step := parseStep(r)

	userCount, err := s.store.CountUsers(ctx)
	if err != nil {
		s.logger.Error("count users failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	// If admin user is already created, jump directly to step 3.
	if step == 2 && userCount > 0 {
		http.Redirect(w, r, "/setup?step=3", http.StatusSeeOther)
		return
	}
	// Prevent skipping step 2 before creating an admin user.
	if step == 3 && userCount == 0 {
		http.Redirect(w, r, "/setup?step=2", http.StatusSeeOther)
		return
	}

	csrfToken, err := s.ensureCSRFCookie(w, r)
	if err != nil {
		s.logger.Error("generate csrf token failed", "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	locale := s.activeLocale(ctx)
	defaultURL := "http://" + r.Host
	if r.TLS != nil {
		defaultURL = "https://" + r.Host
	}

	data := setupViewData{
		Locale:    locale,
		Step:      step,
		Locales:   s.i18n.Locales(),
		CSRFToken: csrfToken,
		BlogURL:   defaultURL,
	}
	s.renderTemplate(w, s.assets.Admin, "templates/setup.html", locale, http.StatusOK, data)
}

func (s *Server) handleSetupPost(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	step := parseStep(r)
	locale := s.activeLocale(ctx)

	if !s.verifyCSRFCookie(w, r) {
		http.Error(w, s.i18n.T(locale, "errors.csrf_invalid"), http.StatusForbidden)
		return
	}

	csrfToken, err := s.ensureCSRFCookie(w, r)
	if err != nil {
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	switch step {
	case 1:
		chosen := strings.TrimSpace(r.FormValue("locale"))
		if !s.i18n.HasLocale(chosen) {
			s.renderTemplate(w, s.assets.Admin, "templates/setup.html", locale, http.StatusBadRequest, setupViewData{
				Locale:    locale,
				Step:      1,
				Locales:   s.i18n.Locales(),
				CSRFToken: csrfToken,
				Error:     s.i18n.T(locale, "errors.invalid_locale"),
			})
			return
		}
		if err := s.store.SetSetting(ctx, store.SettingLocale, chosen); err != nil {
			s.logger.Error("save locale failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/setup?step=2", http.StatusSeeOther)

	case 2:
		userCount, err := s.store.CountUsers(ctx)
		if err != nil {
			s.logger.Error("count users failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
		if userCount > 0 {
			http.Redirect(w, r, "/setup?step=3", http.StatusSeeOther)
			return
		}

		username := strings.TrimSpace(r.FormValue("username"))
		email := strings.TrimSpace(r.FormValue("email"))
		displayName := strings.TrimSpace(r.FormValue("display_name"))
		password := r.FormValue("password")
		passwordConfirm := r.FormValue("password_confirm")

		renderErr := func(errKey string) {
			s.renderTemplate(w, s.assets.Admin, "templates/setup.html", locale, http.StatusBadRequest, setupViewData{
				Locale:      locale,
				Step:        2,
				Locales:     s.i18n.Locales(),
				CSRFToken:   csrfToken,
				Error:       s.i18n.T(locale, errKey),
				Username:    username,
				Email:       email,
				DisplayName: displayName,
			})
		}

		if username == "" || email == "" || password == "" {
			renderErr("errors.required_fields")
			return
		}
		if _, err := mail.ParseAddress(email); err != nil {
			renderErr("errors.invalid_email")
			return
		}
		if len(password) < 8 {
			renderErr("errors.password_short")
			return
		}
		if password != passwordConfirm {
			renderErr("errors.password_mismatch")
			return
		}
		if displayName == "" {
			displayName = username
		}

		pwHash, err := auth.HashPassword(password)
		if err != nil {
			s.logger.Error("hash password failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}

		userID, err := s.store.CreateUser(ctx, store.User{
			Username:     username,
			Email:        email,
			PasswordHash: pwHash,
			DisplayName:  displayName,
		})
		if err != nil {
			s.logger.Error("create admin user failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}

		if err := s.issueSessionCookie(w, r, userID); err != nil {
			s.logger.Error("issue session failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/setup?step=3", http.StatusSeeOther)

	case 3:
		userCount, err := s.store.CountUsers(ctx)
		if err != nil {
			s.logger.Error("count users failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
		if userCount == 0 {
			http.Redirect(w, r, "/setup?step=2", http.StatusSeeOther)
			return
		}
		if _, _, ok := s.authenticatedSession(r); !ok {
			http.Error(w, s.i18n.T(locale, "errors.csrf_invalid"), http.StatusForbidden)
			return
		}

		blogTitle := strings.TrimSpace(r.FormValue("blog_title"))
		blogDesc := strings.TrimSpace(r.FormValue("blog_description"))
		blogURL := strings.TrimRight(strings.TrimSpace(r.FormValue("blog_url")), "/")

		if blogTitle == "" || blogURL == "" {
			s.renderTemplate(w, s.assets.Admin, "templates/setup.html", locale, http.StatusBadRequest, setupViewData{
				Locale:          locale,
				Step:            3,
				Locales:         s.i18n.Locales(),
				CSRFToken:       csrfToken,
				Error:           s.i18n.T(locale, "errors.required_fields"),
				BlogTitle:       blogTitle,
				BlogDescription: blogDesc,
				BlogURL:         blogURL,
			})
			return
		}
		if !isValidHTTPURL(blogURL) {
			s.renderTemplate(w, s.assets.Admin, "templates/setup.html", locale, http.StatusBadRequest, setupViewData{
				Locale:          locale,
				Step:            3,
				Locales:         s.i18n.Locales(),
				CSRFToken:       csrfToken,
				Error:           s.i18n.T(locale, "errors.invalid_url"),
				BlogTitle:       blogTitle,
				BlogDescription: blogDesc,
				BlogURL:         blogURL,
			})
			return
		}

		err = s.store.SetSettings(ctx, map[string]string{
			store.SettingBlogTitle:       blogTitle,
			store.SettingBlogDescription: blogDesc,
			store.SettingBlogURL:         blogURL,
			store.SettingTheme:           "default",
			store.SettingSetupCompleted:  "1",
		})
		if err != nil {
			s.logger.Error("save blog settings failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}
}

func (s *Server) issueSessionCookie(w http.ResponseWriter, r *http.Request, userID int64) error {
	rawToken, tokenHash, err := auth.NewToken()
	if err != nil {
		return err
	}
	csrfTok, err := auth.NewCSRFToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().UTC().Add(sessionDuration)
	if err := s.store.CreateSession(r.Context(), store.Session{
		TokenHash: tokenHash,
		UserID:    userID,
		CSRFToken: csrfTok,
		ExpiresAt: expiresAt,
	}); err != nil {
		return err
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cfg.SecureCook,
		Expires:  expiresAt,
	})
	return nil
}
