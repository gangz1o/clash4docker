package api

import (
	"bufio"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// minGzipBytes avoids checking out a ~350KB flate/gzip.Writer from sync.Pool for tiny
// JSON control responses (e.g. `{"ok":true}`, errors, /auth/status) where gzip adds latency
// and header overhead without meaningful size savings.
const minGzipBytes = 512

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

// withGzip transparently compresses compressible HTTP responses >= minGzipBytes
// using a pooled BestSpeed gzip writer while bypassing WebSockets, streams, /healthz,
// tiny payloads, and already-encoded/pre-compressed static assets.
func withGzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldAttemptGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		if w.Header().Get("Vary") == "" {
			w.Header().Add("Vary", "Accept-Encoding")
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}

func shouldAttemptGzip(r *http.Request) bool {
	if r.Method == http.MethodHead || isWebSocketUpgrade(r) {
		return false
	}
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return false
	}
	// Bypass dynamic gzip on direct loopback clients (Android / Desktop WebView) to avoid
	// ~300KB flate buffer churn over local memory sockets; pre-compressed .gz assets still serve directly.
	if isDirectLoopbackRequest(r) {
		return false
	}
	p := r.URL.Path
	// Never wrap /healthz, /mcp (Streamable HTTP), Mihomo reverse-proxied streams, or WebSocket-capable endpoints.
	if p == "/healthz" || p == "/mcp" || strings.HasPrefix(p, "/mcp/") || strings.HasPrefix(p, "/api/glash/mihomo/") || isLegacyMihomoPath(p) {
		return false
	}
	// Skip already-compressed binary assets.
	lower := strings.ToLower(p)
	for _, ext := range []string{".png", ".ico", ".jpg", ".jpeg", ".webp", ".woff2", ".gz", ".br"} {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	return true
}

func isDirectLoopbackRequest(r *http.Request) bool {
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" {
		return false
	}
	host := strings.TrimSpace(r.RemoteAddr)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isCompressibleContentType(ct string) bool {
	ct = strings.ToLower(ct)
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = strings.TrimSpace(ct[:idx])
	}
	switch ct {
	case "application/json",
		"application/javascript",
		"text/javascript",
		"application/manifest+json",
		"application/x-ns-proxy-autoconfig",
		"image/svg+xml":
		return true
	default:
		return strings.HasPrefix(ct, "text/")
	}
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	status      int
	wroteHeader bool
	decided     bool
	compressing bool
	buf         [minGzipBytes]byte
	bufLen      int
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code

	// Never compress bodiless status codes or already-encoded responses (e.g. pre-compressed .gz assets).
	if code == http.StatusNoContent || code == http.StatusNotModified || (code >= 100 && code < 200) ||
		w.Header().Get("Content-Encoding") != "" {
		w.decided = true
		w.ResponseWriter.WriteHeader(code)
		return
	}

	if ct := w.Header().Get("Content-Type"); ct != "" && !isCompressibleContentType(ct) {
		w.decided = true
		w.ResponseWriter.WriteHeader(code)
		return
	}

	if clStr := w.Header().Get("Content-Length"); clStr != "" {
		if cl, err := strconv.ParseInt(clStr, 10, 64); err == nil && cl >= 0 && cl < minGzipBytes {
			w.decided = true
			w.ResponseWriter.WriteHeader(code)
			return
		}
	}
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", http.DetectContentType(p))
		}
		w.WriteHeader(http.StatusOK)
	}
	if w.decided {
		if w.compressing && w.gz != nil {
			return w.gz.Write(p)
		}
		return w.ResponseWriter.Write(p)
	}

	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", http.DetectContentType(p))
	}
	if !isCompressibleContentType(w.Header().Get("Content-Type")) {
		w.flushRawHeader()
		return w.ResponseWriter.Write(p)
	}

	if w.bufLen+len(p) < minGzipBytes {
		copy(w.buf[w.bufLen:], p)
		w.bufLen += len(p)
		return len(p), nil
	}

	// Threshold reached: enable gzip compression lazily.
	w.decided = true
	w.compressing = true
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Encoding", "gzip")
	w.ResponseWriter.WriteHeader(w.status)

	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz

	if w.bufLen > 0 {
		if _, err := w.gz.Write(w.buf[:w.bufLen]); err != nil {
			return 0, err
		}
		w.bufLen = 0
	}
	return w.gz.Write(p)
}

func (w *gzipResponseWriter) flushRawHeader() {
	if w.decided {
		return
	}
	w.decided = true
	w.ResponseWriter.WriteHeader(w.status)
	if w.bufLen > 0 {
		_, _ = w.ResponseWriter.Write(w.buf[:w.bufLen])
		w.bufLen = 0
	}
}

func (w *gzipResponseWriter) Flush() {
	if !w.decided && w.wroteHeader {
		w.flushRawHeader()
	}
	if w.compressing && w.gz != nil {
		_ = w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (w *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *gzipResponseWriter) Close() {
	if !w.decided && w.wroteHeader {
		w.flushRawHeader()
	}
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
	}
}
