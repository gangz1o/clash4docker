package api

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
	"path"
	"strconv"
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

	// Load embedded index.html (strictly prefer pre-compressed .gz over any leftover dev stub)
	// and compute a stable build ETag so browsers hit 304 Not Modified on reloads.
	var indexRaw, indexGzip []byte
	if gz, err := fs.ReadFile(sub, "index.html.gz"); err == nil && len(gz) > 0 {
		indexGzip = gz
	} else if raw, err := fs.ReadFile(sub, "index.html"); err == nil && len(raw) > 0 {
		indexRaw = raw
	}
	indexETag := computeBuildETag(indexGzip, indexRaw)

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
			serveIndex(w, r, indexGzip, indexRaw, indexETag)
			return
		}

		// 1. Prefer pre-compressed `<asset>.gz` embedded at build time (zero runtime gzip CPU/allocs).
		if gzFile, err := sub.Open(clean + ".gz"); err == nil {
			info, statErr := gzFile.Stat()
			if statErr == nil && !info.IsDir() {
				defer gzFile.Close()
				servePrecompressedAsset(w, r, clean, gzFile, info.Size(), indexETag)
				return
			}
			_ = gzFile.Close()
		}

		// 2. Serve uncompressed static asset if it exists in embedded FS (PNGs, ICOs, dev stubs).
		if f, err := sub.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				etag := assetETag(clean, info.Size(), indexETag)
				w.Header().Set("ETag", etag)
				setAssetCacheControl(w, clean)
				if checkETagMatch(r, etag) {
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

		// 3. Return real HTTP 404 for missing static assets instead of SPA index.html fallback.
		if isStaticAssetPath(clean) {
			http.NotFound(w, r)
			return
		}

		// 4. Fallback to index.html for SPA routes.
		serveIndex(w, r, indexGzip, indexRaw, indexETag)
	})
}

func isStaticAssetPath(clean string) bool {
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

func servePrecompressedAsset(w http.ResponseWriter, r *http.Request, clean string, gzFile fs.File, gzSize int64, buildTag string) {
	w.Header().Set("Content-Type", contentTypeForAsset(clean))
	w.Header().Set("Vary", "Accept-Encoding")
	setAssetCacheControl(w, clean)

	etag := assetETag(clean, gzSize, buildTag)
	w.Header().Set("ETag", etag)
	if checkETagMatch(r, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if acceptsGzip(r) {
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

	// Rare fallback for clients without Accept-Encoding: gzip (e.g. BusyBox wget).
	gzr, err := gzip.NewReader(gzFile)
	if err != nil {
		http.Error(w, "failed to decompress asset", http.StatusInternalServerError)
		return
	}
	defer gzr.Close()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, gzr)
	}
}

func serveIndex(w http.ResponseWriter, r *http.Request, indexGzip, indexRaw []byte, etag string) {
	if len(indexGzip) == 0 && len(indexRaw) == 0 {
		http.Error(w, "UI assets missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Vary", "Accept-Encoding")
	if etag != "" {
		w.Header().Set("ETag", etag)
		if checkETagMatch(r, etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	if len(indexGzip) > 0 && acceptsGzip(r) {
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

	// Decompress pre-compressed index.html.gz for non-gzip clients (e.g. curl/wget without --compressed).
	gzr, err := gzip.NewReader(bytes.NewReader(indexGzip))
	if err != nil {
		http.Error(w, "failed to decompress index", http.StatusInternalServerError)
		return
	}
	defer gzr.Close()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, gzr)
	}
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

func setAssetCacheControl(w http.ResponseWriter, clean string) {
	if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "flags/") || strings.HasPrefix(clean, "flags-rect/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

func contentTypeForAsset(clean string) string {
	switch strings.ToLower(path.Ext(clean)) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".html":
		return "text/html; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	default:
		if ct := mime.TypeByExtension(path.Ext(clean)); ct != "" {
			return ct
		}
		return "application/octet-stream"
	}
}

func computeBuildETag(gz, raw []byte) string {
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

func assetETag(clean string, size int64, buildTag string) string {
	h := sha256.New()
	_, _ = h.Write([]byte(buildTag))
	_, _ = h.Write([]byte(clean))
	_, _ = h.Write([]byte(strconv.FormatInt(size, 10)))
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}

func checkETagMatch(r *http.Request, etag string) bool {
	inm := strings.TrimSpace(r.Header.Get("If-None-Match"))
	if inm == "" || etag == "" {
		return false
	}
	if inm == "*" || inm == etag || inm == "W/"+etag {
		return true
	}
	for _, part := range strings.Split(inm, ",") {
		p := strings.TrimSpace(part)
		if p == etag || p == "W/"+etag {
			return true
		}
	}
	return false
}
