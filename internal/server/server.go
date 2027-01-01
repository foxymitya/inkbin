package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"github.com/foxymitya/inkbin/internal/assets"
	"github.com/foxymitya/inkbin/internal/config"
	"github.com/foxymitya/inkbin/internal/i18n"
	"github.com/foxymitya/inkbin/internal/markdown"
	"github.com/foxymitya/inkbin/internal/media"
	"github.com/foxymitya/inkbin/internal/ogimage"
	"github.com/foxymitya/inkbin/internal/store"
)

const (
	sessionCookieName = "inkbin_session"
	csrfCookieName    = "inkbin_csrf"
	sessionDuration   = 14 * 24 * time.Hour
)

// Server wires together HTTP routing, templates, assets, i18n, and storage.
type Server struct {
	cfg          config.Config
	store        *store.Store
	assets       *assets.Manager
	i18n         *i18n.Bundle
	markdown     *markdown.Renderer
	media        *media.Processor
	og           *ogimage.Generator
	loginLimiter *rateLimiter
	logger       *slog.Logger
	mux          *http.ServeMux
}

// New constructs a configured Inkbin HTTP Server.
func New(cfg config.Config, st *store.Store, am *assets.Manager, bundle *i18n.Bundle, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	ogGen, err := ogimage.NewGenerator(am.Fonts, cfg.OGCacheDir())
	if err != nil {
		logger.Error("init ogimage generator failed", "err", err)
	}
	s := &Server{
		cfg:          cfg,
		store:        st,
		assets:       am,
		i18n:         bundle,
		markdown:     markdown.New(),
		media:        media.NewProcessor(cfg.UploadsDir(), media.DefaultMaxUploadBytes, media.DefaultMaxWidth),
		og:           ogGen,
		loginLimiter: newRateLimiter(15, 5*time.Minute),
		logger:       logger,
		mux:          http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	// Health check
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// Admin static assets
	adminStatic, err := fs.Sub(s.assets.Admin, "static")
	if err == nil {
		s.mux.Handle("GET /admin/static/", http.StripPrefix("/admin/static/", http.FileServerFS(adminStatic)))
	}

	// Setup wizard
	s.mux.HandleFunc("GET /setup", s.handleSetupGet)
	s.mux.HandleFunc("POST /setup", s.handleSetupPost)

	// Admin auth
	s.mux.HandleFunc("GET /admin/login", s.handleLoginGet)
	s.mux.HandleFunc("POST /admin/login", s.handleLoginPost)
	s.mux.HandleFunc("POST /admin/logout", s.requireAuth(s.requireSessionCSRF(s.handleLogoutPost)))

	// Admin dashboard, posts, editor, preview & settings
	s.mux.HandleFunc("GET /admin", s.requireAuth(s.handleAdminPosts))
	s.mux.HandleFunc("GET /admin/", s.requireAuth(s.handleAdminPosts))
	s.mux.HandleFunc("GET /admin/posts", s.requireAuth(s.handleAdminPosts))
	s.mux.HandleFunc("GET /admin/posts/new", s.requireAuth(s.handleAdminEditorNew))
	s.mux.HandleFunc("GET /admin/posts/{id}/edit", s.requireAuth(s.handleAdminEditorEdit))
	s.mux.HandleFunc("POST /admin/posts/save", s.requireAuth(s.requireSessionCSRF(s.handleAdminPostSave)))
	s.mux.HandleFunc("POST /admin/posts/autosave", s.requireAuth(s.requireSessionCSRF(s.handleAdminPostAutosave)))
	s.mux.HandleFunc("POST /admin/posts/{id}/delete", s.requireAuth(s.requireSessionCSRF(s.handleAdminPostDelete)))
	s.mux.HandleFunc("POST /admin/preview", s.requireAuth(s.requireSessionCSRF(s.handleAdminPreview)))
	s.mux.HandleFunc("GET /admin/media", s.requireAuth(s.handleAdminMediaList))
	s.mux.HandleFunc("POST /admin/media/upload", s.requireAuth(s.requireSessionCSRF(s.handleAdminMediaUpload)))
	s.mux.HandleFunc("POST /admin/media/{id}/delete", s.requireAuth(s.requireSessionCSRF(s.handleAdminMediaDelete)))
	s.mux.HandleFunc("GET /admin/settings", s.requireAuth(s.handleAdminSettingsGet))
	s.mux.HandleFunc("POST /admin/settings", s.requireAuth(s.requireSessionCSRF(s.handleAdminSettingsPost)))
	s.mux.HandleFunc("POST /admin/backup", s.requireAuth(s.requireSessionCSRF(s.handleAdminBackup)))

	// Public uploads & OpenGraph images
	s.mux.HandleFunc("GET /uploads/", s.handleUploadsStatic)
	s.mux.HandleFunc("GET /og/{file}", s.handleOGImage)

	// Public theme static assets
	s.mux.HandleFunc("GET /theme/static/", s.handleThemeStatic)

	// Public feeds & SEO
	s.mux.HandleFunc("GET /rss.xml", s.handleRSS)
	s.mux.HandleFunc("GET /feed.json", s.handleJSONFeed)
	s.mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	s.mux.HandleFunc("GET /robots.txt", s.handleRobots)

	// Public blog pages
	s.mux.HandleFunc("GET /{$}", s.handleHome)
	s.mux.HandleFunc("GET /tag/{slug}", s.handleTag)
	s.mux.HandleFunc("GET /search", s.handleSearch)
	s.mux.HandleFunc("GET /{slug}", s.handlePostOrPage)
}

// Handler returns the root HTTP handler wrapped with global middleware.
func (s *Server) Handler() http.Handler {
	var h http.Handler = s.mux
	h = s.setupGuardMiddleware(h)
	h = s.securityHeadersMiddleware(h)
	h = s.recoveryMiddleware(h)
	return h
}

// ListenAndServe starts the HTTP (or Auto-HTTPS when cfg.Domain is set) server
// and gracefully shuts down when ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if s.cfg.Domain != "" {
		return s.listenAndServeAutoHTTPS(ctx)
	}

	httpSrv := &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("inkbin server starting", "addr", s.cfg.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server error: %w", err)
	case <-ctx.Done():
		s.logger.Info("shutting down inkbin server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		return nil
	}
}

func (s *Server) listenAndServeAutoHTTPS(ctx context.Context) error {
	if err := os.MkdirAll(s.cfg.CertsDir(), 0o700); err != nil {
		return fmt.Errorf("create certs dir: %w", err)
	}

	mgr := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(s.cfg.Domain),
		Cache:      autocert.DirCache(s.cfg.CertsDir()),
	}

	httpRedirectSrv := &http.Server{
		Addr:              ":80",
		Handler:           mgr.HTTPHandler(nil),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	httpsSrv := &http.Server{
		Addr:              ":443",
		Handler:           s.Handler(),
		TLSConfig:         &tls.Config{GetCertificate: mgr.GetCertificate, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		s.logger.Info("inkbin ACME HTTP redirect server starting", "addr", ":80", "domain", s.cfg.Domain)
		if err := httpRedirectSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("http redirect server: %w", err)
		}
	}()
	go func() {
		s.logger.Info("inkbin Auto-HTTPS server starting", "addr", ":443", "domain", s.cfg.Domain)
		if err := httpsSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("https server: %w", err)
		}
	}()

	select {
	case err := <-errCh:
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpRedirectSrv.Shutdown(shutdownCtx)
		_ = httpsSrv.Shutdown(shutdownCtx)
		return err
	case <-ctx.Done():
		s.logger.Info("shutting down inkbin Auto-HTTPS server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpRedirectSrv.Shutdown(shutdownCtx)
		if err := httpsSrv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful https shutdown: %w", err)
		}
		return nil
	}
}

func (s *Server) activeLocale(ctx context.Context) string {
	loc, err := s.store.GetSetting(ctx, store.SettingLocale)
	if err == nil && s.i18n.HasLocale(loc) {
		return loc
	}
	return i18n.DefaultLocale
}

func (s *Server) renderTemplate(w http.ResponseWriter, fsys fs.FS, tmplPath, locale string, status int, data any) {
	raw, err := fs.ReadFile(fsys, tmplPath)
	if err != nil {
		s.logger.Error("read template failed", "path", tmplPath, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	t, err := template.New(tmplPath).Funcs(template.FuncMap{
		"t": func(key string, args ...any) string {
			return s.i18n.T(locale, key, args...)
		},
	}).Parse(string(raw))
	if err != nil {
		s.logger.Error("parse template failed", "path", tmplPath, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		s.logger.Error("execute template failed", "path", tmplPath, "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
