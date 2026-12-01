package server

import (
	"io/fs"
	"net/http"

	"github.com/foxymitya/inkbin/internal/store"
)

type homeViewData struct {
	Locale          string
	BlogTitle       string
	BlogDescription string
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		s.logger.Error("load settings failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	themeName := settings[store.SettingTheme]
	if themeName == "" {
		themeName = "default"
	}
	themeFS, err := fs.Sub(s.assets.Themes, themeName)
	if err != nil {
		themeFS, err = fs.Sub(s.assets.Themes, "default")
		if err != nil {
			s.logger.Error("load default theme failed", "err", err)
			http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}

	blogTitle := settings[store.SettingBlogTitle]
	if blogTitle == "" {
		blogTitle = "Inkbin"
	}

	s.renderTemplate(w, themeFS, "templates/index.html", locale, http.StatusOK, homeViewData{
		Locale:          locale,
		BlogTitle:       blogTitle,
		BlogDescription: settings[store.SettingBlogDescription],
	})
}
