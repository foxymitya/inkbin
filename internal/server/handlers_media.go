package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/foxymitya/inkbin/internal/media"
	"github.com/foxymitya/inkbin/internal/ogimage"
	"github.com/foxymitya/inkbin/internal/store"
)

type adminMediaData struct {
	adminBaseData
	Items []store.Media
	Error string
}

type uploadJSONResponse struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Markdown string `json:"markdown"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

func (s *Server) handleUploadsStatic(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.cfg.UploadsDir()); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.StripPrefix("/uploads/", http.FileServer(noDirHTTPFS{base: http.Dir(s.cfg.UploadsDir())})).ServeHTTP(w, r)
}

func (s *Server) handleAdminMediaList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	items, err := s.store.ListMedia(ctx, 100, 0)
	if err != nil {
		s.logger.Error("list media failed", "err", err)
		http.Error(w, s.i18n.T(locale, "errors.internal"), http.StatusInternalServerError)
		return
	}
	base := s.buildAdminBase(ctx, "media", s.i18n.T(locale, "admin.media.title"))
	s.renderAdmin(w, "media.html", locale, http.StatusOK, adminMediaData{
		adminBaseData: base,
		Items:         items,
	})
}

func (s *Server) handleAdminMediaUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locale := s.activeLocale(ctx)
	wantsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")

	file, header, err := r.FormFile("file")
	if err != nil {
		writeUploadError(w, http.StatusBadRequest, s.i18n.T(locale, "errors.upload_missing"), wantsJSON)
		return
	}
	defer file.Close()

	res, err := s.media.ProcessAndSave(file, header.Filename)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrFileTooLarge):
			writeUploadError(w, http.StatusRequestEntityTooLarge, s.i18n.T(locale, "errors.upload_too_large"), wantsJSON)
		case errors.Is(err, media.ErrImageTooLarge):
			writeUploadError(w, http.StatusBadRequest, s.i18n.T(locale, "errors.upload_dimensions"), wantsJSON)
		case errors.Is(err, media.ErrUnsupportedType):
			writeUploadError(w, http.StatusBadRequest, s.i18n.T(locale, "errors.upload_unsupported"), wantsJSON)
		case errors.Is(err, media.ErrInvalidImage):
			writeUploadError(w, http.StatusBadRequest, s.i18n.T(locale, "errors.upload_invalid"), wantsJSON)
		default:
			s.logger.Error("process upload failed", "err", err)
			writeUploadError(w, http.StatusInternalServerError, s.i18n.T(locale, "errors.internal"), wantsJSON)
		}
		return
	}

	id, err := s.store.CreateMedia(ctx, store.Media{
		Filename:    res.Filename,
		StoragePath: res.StoragePath,
		MimeType:    res.MimeType,
		SizeBytes:   res.SizeBytes,
		Width:       res.Width,
		Height:      res.Height,
	})
	if err != nil {
		s.logger.Error("save media record failed", "err", err)
		writeUploadError(w, http.StatusInternalServerError, s.i18n.T(locale, "errors.internal"), wantsJSON)
		return
	}

	if wantsJSON {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(uploadJSONResponse{
			ID:       id,
			URL:      res.URL,
			Filename: res.Filename,
			Markdown: fmt.Sprintf("![%s](%s)", res.Filename, res.URL),
			Width:    res.Width,
			Height:   res.Height,
		})
		return
	}

	http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
}

func (s *Server) handleAdminMediaDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	storagePath, err := s.store.DeleteMedia(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
			return
		}
		s.logger.Error("delete media db failed", "id", id, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if err := s.media.DeleteFile(storagePath); err != nil {
		s.logger.Error("delete media file failed", "path", storagePath, "err", err)
	}
	http.Redirect(w, r, "/admin/media", http.StatusSeeOther)
}

func (s *Server) handleOGImage(w http.ResponseWriter, r *http.Request) {
	if s.og == nil {
		http.NotFound(w, r)
		return
	}
	file := r.PathValue("file")
	if !strings.HasSuffix(file, ".png") {
		http.NotFound(w, r)
		return
	}
	slug := strings.TrimSuffix(file, ".png")
	ctx := r.Context()
	locale := s.activeLocale(ctx)

	blogTitle, _ := s.store.GetSetting(ctx, store.SettingBlogTitle)
	if blogTitle == "" {
		blogTitle = "Inkbin"
	}

	var card ogimage.Card
	if slug == "default" {
		blogDesc, _ := s.store.GetSetting(ctx, store.SettingBlogDescription)
		card = ogimage.Card{
			Slug:      "default",
			Title:     blogTitle,
			BlogTitle: blogTitle,
			Meta:      blogDesc,
		}
	} else {
		post, err := s.store.GetPostBySlug(ctx, slug)
		if err != nil || post.Status != store.StatusPublished {
			http.NotFound(w, r)
			return
		}
		metaParts := []string{}
		if post.PublishedAt != nil {
			metaParts = append(metaParts, formatHumanDate(post.PublishedAt, locale))
		}
		if post.Kind == store.KindPost {
			metaParts = append(metaParts, s.i18n.T(locale, "theme.min_read", post.ReadingTime))
		}
		card = ogimage.Card{
			Slug:      post.Slug,
			Title:     post.Title,
			BlogTitle: blogTitle,
			Meta:      strings.Join(metaParts, " · "),
		}
	}

	pngBytes, err := s.og.RenderOrCached(card)
	if err != nil {
		s.logger.Error("render og image failed", "slug", slug, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	writeCachedResponse(w, r, "image/png", pngBytes)
}

func writeUploadError(w http.ResponseWriter, status int, msg string, wantsJSON bool) {
	if wantsJSON {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	http.Error(w, msg, status)
}
