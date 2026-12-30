package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed all:webdist
var embeddedDesktopWebFS embed.FS

var desktopExtContentTypes = map[string]string{
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".svg":         "image/svg+xml",
	".html":        "text/html; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".png":         "image/png",
	".ico":         "image/x-icon",
}

func resolveWebDistFS(explicitDir string) (fs.FS, string) {
	if dir := strings.TrimSpace(explicitDir); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return os.DirFS(dir), "dir:" + dir
		}
	}

	embeddedSub, err := fs.Sub(embeddedDesktopWebFS, "webdist")
	if err == nil && hasRealWebBuild(embeddedSub) {
		return embeddedSub, "embedded"
	}

	// Dev convenience: pick up ../web/dist when running via `cd desktop && go run .`.
	candidates := []string{filepath.Join("..", "web", "dist"), filepath.Join("web", "dist")}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "webdist"),
			filepath.Join(dir, "..", "Resources", "webdist"),
			filepath.Join(dir, "..", "web", "dist"),
		)
	}
	for _, dir := range candidates {
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			if candidateFS := os.DirFS(dir); hasRealWebBuild(candidateFS) {
				abs, _ := filepath.Abs(dir)
				return candidateFS, "live:" + abs
			}
		}
	}

	if err == nil {
		return embeddedSub, "placeholder"
	}
	return os.DirFS("."), "fallback"
}

func hasRealWebBuild(fsys fs.FS) bool {
	if fsys == nil {
		return false
	}
	if _, err := fs.Stat(fsys, "index.html.gz"); err == nil {
		return true
	}
	info, err := fs.Stat(fsys, "assets")
	return err == nil && info.IsDir()
}

// newDesktopUIHandler serves precompressed (.gz) or raw SPA assets cleanly, mirroring internal/api/ui_embed.go.
func newDesktopUIHandler(sub fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(sub))

	var indexRaw, indexGzip []byte
	if gz, err := fs.ReadFile(sub, "index.html.gz"); err == nil && len(gz) > 0 {
		indexGzip = gz
	} else if raw, err := fs.ReadFile(sub, "index.html"); err == nil && len(raw) > 0 {
		indexRaw = raw
	}
	indexETag := computeDesktopBuildETag(indexGzip, indexRaw)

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
			serveDesktopIndex(w, r, indexGzip, indexRaw, indexETag)
			return
		}

		if gzFile, err := sub.Open(clean + ".gz"); err == nil {
			info, statErr := gzFile.Stat()
			if statErr == nil && !info.IsDir() {
				defer gzFile.Close()
				serveDesktopPrecompressed(w, r, clean, gzFile, info.Size(), indexETag)
				return
			}
			_ = gzFile.Close()
		}

		if f, err := sub.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				etag := desktopAssetETag(clean, info.Size(), indexETag)
				w.Header().Set("ETag", etag)
				setDesktopCacheControl(w, clean)
				if checkDesktopETagMatch(r, etag) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + clean
				if strings.HasSuffix(clean, ".webmanifest") {
					w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
				}
				fileServer.ServeHTTP(w, r2)
				return
			}
		}

		if isDesktopStaticAssetPath(clean) {
			http.NotFound(w, r)
			return
		}

		serveDesktopIndex(w, r, indexGzip, indexRaw, indexETag)
	})
}

func isDesktopStaticAssetPath(clean string) bool {
	if clean == "flags" || strings.HasPrefix(clean, "flags/") ||
		clean == "flags-rect" || strings.HasPrefix(clean, "flags-rect/") ||
		clean == "assets" || strings.HasPrefix(clean, "assets/") {
		return true
	}
	switch strings.ToLower(path.Ext(clean)) {
	case ".svg", ".js", ".mjs", ".css", ".png", ".ico", ".woff2", ".woff", ".webp",
		".jpg", ".jpeg", ".gif", ".map", ".json", ".webmanifest":
		return true
	default:
		return false
	}
}

func serveDesktopPrecompressed(w http.ResponseWriter, r *http.Request, clean string, gzFile fs.File, gzSize int64, buildTag string) {
	w.Header().Set("Content-Type", desktopContentType(clean))
	w.Header().Set("Vary", "Accept-Encoding")
	setDesktopCacheControl(w, clean)

	etag := desktopAssetETag(clean, gzSize, buildTag)
	w.Header().Set("ETag", etag)
	if checkDesktopETagMatch(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		if gzSize > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(gzSize, 10))
		}
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, gzFile)
		}
		return
	}
	serveGzipDecompressed(w, r, gzFile, "failed to decompress asset")
}

func serveDesktopIndex(w http.ResponseWriter, r *http.Request, indexGzip, indexRaw []byte, etag string) {
	if len(indexGzip) == 0 && len(indexRaw) == 0 {
		http.Error(w, "UI assets missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Vary", "Accept-Encoding")
	if etag != "" {
		w.Header().Set("ETag", etag)
		if checkDesktopETagMatch(r, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	if len(indexGzip) > 0 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(indexGzip)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(indexGzip)
		}
		return
	}
	if len(indexRaw) > 0 {
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(indexRaw)
		}
		return
	}
	serveGzipDecompressed(w, r, bytes.NewReader(indexGzip), "failed to decompress index")
}

func serveGzipDecompressed(w http.ResponseWriter, r *http.Request, src io.Reader, errMsg string) {
	gzr, err := gzip.NewReader(src)
	if err != nil {
		http.Error(w, errMsg, http.StatusInternalServerError)
		return
	}
	defer gzr.Close()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, gzr)
	}
}

func setDesktopCacheControl(w http.ResponseWriter, clean string) {
	if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "flags/") || strings.HasPrefix(clean, "flags-rect/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
}

func desktopContentType(clean string) string {
	ext := strings.ToLower(path.Ext(clean))
	if ct, ok := desktopExtContentTypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func computeDesktopBuildETag(gz, raw []byte) string {
	data := gz
	if len(data) == 0 {
		data = raw
	}
	if len(data) == 0 {
		return ""
	}
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func desktopAssetETag(clean string, size int64, buildTag string) string {
	sum := sha256.Sum256([]byte(buildTag + "\x00" + clean + "\x00" + strconv.FormatInt(size, 10)))
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func checkDesktopETagMatch(r *http.Request, etag string) bool {
	inm := strings.TrimSpace(r.Header.Get("If-None-Match"))
	if inm == "" || etag == "" {
		return false
	}
	if inm == "*" || inm == etag || inm == "W/"+etag {
		return true
	}
	for _, part := range strings.Split(inm, ",") {
		if p := strings.TrimSpace(part); p == etag || p == "W/"+etag {
			return true
		}
	}
	return false
}
