package webui

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
)

//go:embed all:assets
var embeddedAssets embed.FS

func EmbeddedFS() fs.FS {
	sub, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		panic("webui: failed to mount embedded assets: " + err.Error())
	}
	return sub
}

func EmbeddedHandler() http.Handler {
	return spaFSHandler(EmbeddedFS())
}

func Handler(externalDirs ...string) http.Handler {
	for _, dir := range externalDirs {
		d := strings.TrimSpace(dir)
		if d == "" {
			continue
		}
		if fi, err := os.Stat(filepath.Join(d, "index.html")); err == nil && !fi.IsDir() {
			return StaticDirHandler(d)
		}
	}
	return EmbeddedHandler()
}

func HandlerForDataDir(dataDir string) (http.Handler, string) {
	loader := contract.NewLoader(dataDir)
	if dir, ok := loader.ResolveWebUIAssets(); ok {
		return StaticDirHandler(dir), dir
	}
	return EmbeddedHandler(), "embedded"
}

func StaticDirHandler(assetsDir string) http.Handler {
	fsys := os.DirFS(assetsDir)
	fileServer := http.FileServer(http.FS(fsys))
	indexPath := filepath.Join(assetsDir, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if p != "/" {
			trimmed := strings.TrimPrefix(p, "/")
			if trimmed == "locales" || strings.HasPrefix(trimmed, "locales/") {
				if strings.HasPrefix(trimmed, "locales/") && serveEmbeddedLocale(w, strings.TrimPrefix(trimmed, "locales/")) {
					return
				}
				http.NotFound(w, r)
				return
			}
			full := filepath.Join(assetsDir, filepath.FromSlash(trimmed))
			if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
				if strings.HasSuffix(trimmed, ".html") {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.Header().Set("Cache-Control", "no-store")
				} else if strings.HasSuffix(trimmed, ".js") || strings.HasSuffix(trimmed, ".css") || strings.HasSuffix(trimmed, ".json") {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
			if isStaticAssetPath(trimmed) {
				http.NotFound(w, r)
				return
			}
		}
		raw, err := os.ReadFile(indexPath)
		if err != nil {
			http.Error(w, "Umbramux index.html missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})
}

func ExportAssets(dstDir string) (int, error) {
	if strings.TrimSpace(dstDir) == "" {
		return 0, fmt.Errorf("destination directory is required")
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return 0, err
	}
	sub := EmbeddedFS()
	written := 0
	err := fs.WalkDir(sub, ".", func(rel string, d fs.DirEntry, wErr error) error {
		if wErr != nil || rel == "." {
			return wErr
		}
		target := filepath.Join(dstDir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(sub, rel)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		written++
		return nil
	})
	if err != nil {
		return written, err
	}
	locDir := filepath.Join(dstDir, "locales")
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		return written, err
	}
	for _, code := range locales.BuiltinCodes() {
		raw, ok := locales.ReadRaw(code)
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(locDir, code+".json"), raw, 0o644); err != nil {
			return written, err
		}
		written++
	}
	return written, nil
}

func serveEmbeddedLocale(w http.ResponseWriter, fileName string) bool {
	if fileName != "en-US.json" && fileName != "zh-CN.json" && fileName != "zh-TW.json" {
		return false
	}
	code := strings.TrimSuffix(fileName, ".json")
	raw, ok := locales.ReadRaw(code)
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	return true
}

func isStaticAssetPath(trimmed string) bool {
	ext := strings.ToLower(path.Ext(trimmed))
	switch ext {
	case ".js", ".css", ".json", ".map", ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".ico", ".woff", ".woff2", ".ttf", ".txt":
		return true
	default:
		return false
	}
}

func spaFSHandler(sub fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if p == "/" {
			serveIndex(w, sub)
			return
		}
		trimmed := strings.TrimPrefix(p, "/")
		if trimmed == "locales" || strings.HasPrefix(trimmed, "locales/") {
			if strings.HasPrefix(trimmed, "locales/") && serveEmbeddedLocale(w, strings.TrimPrefix(trimmed, "locales/")) {
				return
			}
			http.NotFound(w, r)
			return
		}
		if info, statErr := fs.Stat(sub, trimmed); statErr == nil && !info.IsDir() {
			if strings.HasSuffix(trimmed, ".html") {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
			} else if strings.HasSuffix(trimmed, ".js") || strings.HasSuffix(trimmed, ".css") || strings.HasSuffix(trimmed, ".json") {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		if isStaticAssetPath(trimmed) {
			http.NotFound(w, r)
			return
		}
		serveIndex(w, sub)
	})
}

func serveIndex(w http.ResponseWriter, sub fs.FS) {
	raw, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "Web UI index.html missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
