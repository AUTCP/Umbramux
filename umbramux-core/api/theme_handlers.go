package api

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

func (s *Server) themeResponsePayload(th config.UIThemeConfig) map[string]any {
	wpURL := ""
	if th.HasWallpaper {
		wpURL = "/api/admin/theme/wallpaper"
		if th.WallpaperUpdatedAt != "" {
			wpURL += "?v=" + url.QueryEscape(th.WallpaperUpdatedAt)
		}
	}
	return map[string]any{
		"theme":         th,
		"wallpaper_url": wpURL,
	}
}

func (s *Server) handleGetTheme(w http.ResponseWriter, _ *http.Request) {
	th := config.LoadUITheme(s.cfg.DataDir)
	writeJSON(w, http.StatusOK, s.themeResponsePayload(th))
}

func (s *Server) handlePutTheme(w http.ResponseWriter, r *http.Request) {
	body := config.DefaultUITheme()
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := config.SaveUITheme(s.cfg.DataDir, body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.themeResponsePayload(saved))
}

func (s *Server) handleResetTheme(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PurgeWallpaper bool `json:"purge_wallpaper"`
	}
	_ = decodeJSON(r, &body)
	saved, err := config.ResetUITheme(s.cfg.DataDir, body.PurgeWallpaper)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.themeResponsePayload(saved))
}

func (s *Server) handleUploadWallpaper(w http.ResponseWriter, r *http.Request) {
	maxBody := int64(config.MaxWallpaperBytes) + 128*1024
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)

	var raw []byte
	var err error
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err = r.ParseMultipartForm(maxBody); err != nil {
			writeErrCode(w, http.StatusBadRequest, "INVALID_WALLPAPER", fmt.Errorf("failed to parse multipart upload: %w", err))
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		f, _, fErr := r.FormFile("file")
		if fErr != nil {
			writeErrCode(w, http.StatusBadRequest, "INVALID_WALLPAPER", fmt.Errorf("missing multipart field 'file'"))
			return
		}
		defer f.Close()
		raw, err = io.ReadAll(io.LimitReader(f, config.MaxWallpaperBytes+1))
	} else {
		raw, err = io.ReadAll(io.LimitReader(r.Body, config.MaxWallpaperBytes+1))
	}
	if err != nil {
		writeErrCode(w, http.StatusBadRequest, "INVALID_WALLPAPER", err)
		return
	}
	saved, err := config.SaveWallpaper(s.cfg.DataDir, raw)
	if err != nil {
		writeErrCode(w, http.StatusBadRequest, "INVALID_WALLPAPER", err)
		return
	}
	writeJSON(w, http.StatusOK, s.themeResponsePayload(saved))
}

func (s *Server) handleGetWallpaper(w http.ResponseWriter, _ *http.Request) {
	raw, mime, err := config.ReadWallpaper(s.cfg.DataDir)
	if err != nil {
		if os.IsNotExist(err) {
			writeErr(w, http.StatusNotFound, fmt.Errorf("no custom wallpaper uploaded"))
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleDeleteWallpaper(w http.ResponseWriter, _ *http.Request) {
	saved, err := config.DeleteWallpaper(s.cfg.DataDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.themeResponsePayload(saved))
}
