package api

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:webdist
var embeddedWebFS embed.FS

func newUIHandler() http.Handler {
	sub, err := fs.Sub(embeddedWebFS, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		if reqPath == "/ui" {
			http.Redirect(w, r, "/ui/", http.StatusMovedPermanently)
			return
		}
		trimmed := strings.TrimPrefix(reqPath, "/ui")
		if trimmed == "" {
			trimmed = "/"
		}
		clean := strings.TrimPrefix(path.Clean(trimmed), "/")
		if clean == "" || clean == "." {
			serveIndex(w, sub)
			return
		}

		// Serve static asset if it exists in embedded FS.
		if f, err := sub.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + clean
				if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "flags/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else if strings.HasSuffix(clean, ".webmanifest") {
					w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
				}
				fileServer.ServeHTTP(w, r2)
				return
			}
		}

		// Fallback to index.html for SPA routes.
		serveIndex(w, sub)
	})
}

func serveIndex(w http.ResponseWriter, sub fs.FS) {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "UI assets missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
