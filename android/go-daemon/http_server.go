package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

//go:embed all:webdist
var embeddedAndroidWebFS embed.FS

const (
	androidProxyModeCacheTTL = 30 * time.Second
	httpCopyBufSize          = 16 * 1024
)

var httpCopyBufPool = sync.Pool{
	New: func() any { return new([httpCopyBufSize]byte) },
}

type httpReaderOnly struct {
	io.Reader
}

type androidHTTPServer struct {
	svc        *app.Service
	apiHandler http.Handler
	uiHandler  http.Handler
	uiSource   string
	bootNonce  string
	mihomoBin  string
	configDir  string
	dnsListen  string
	tun        *tunEngine

	loopbackHTTP  *http.Client
	proxyModeMu   sync.RWMutex
	proxyModeVal  string
	proxyModeAt   time.Time
	proxyModeOK   bool
	unsubSupState func()
}

func newAndroidHTTPServer(
	svc *app.Service,
	apiHandler http.Handler,
	explicitWebDist string,
	bootNonce string,
	mihomoBin string,
	configDir string,
	dnsListen string,
	tun *tunEngine,
) *androidHTTPServer {
	uiFS, source := resolveWebDistFS(explicitWebDist)
	if strings.TrimSpace(bootNonce) == "" {
		bootNonce = generateNonce()
	}
	srv := &androidHTTPServer{
		svc:        svc,
		apiHandler: apiHandler,
		uiHandler:  newAndroidUIHandler(uiFS),
		uiSource:   source,
		bootNonce:  bootNonce,
		mihomoBin:  mihomoBin,
		configDir:  configDir,
		dnsListen:  dnsListen,
		tun:        tun,
		loopbackHTTP: &http.Client{
			Transport: netutil.LoopbackTransport(),
			Timeout:   1500 * time.Millisecond,
		},
	}
	if svc != nil && svc.Supervisor() != nil {
		srv.unsubSupState = svc.Supervisor().AddStateListener(func(bool) {
			srv.invalidateProxyMode()
		})
	}
	return srv
}

func (s *androidHTTPServer) Close() {
	if s != nil && s.unsubSupState != nil {
		s.unsubSupState()
	}
}

func (s *androidHTTPServer) invalidateProxyMode() {
	s.proxyModeMu.Lock()
	s.proxyModeOK = false
	s.proxyModeAt = time.Time{}
	s.proxyModeMu.Unlock()
}

func (s *androidHTTPServer) setCachedProxyMode(mode string) {
	s.proxyModeMu.Lock()
	s.proxyModeVal = mode
	s.proxyModeAt = time.Now()
	s.proxyModeOK = true
	s.proxyModeMu.Unlock()
}

func (s *androidHTTPServer) getProxyMode(ctx context.Context, running bool) string {
	if !running || s.svc == nil {
		s.invalidateProxyMode()
		return "rule"
	}
	s.proxyModeMu.RLock()
	if s.proxyModeOK && time.Since(s.proxyModeAt) < androidProxyModeCacheTTL {
		val := s.proxyModeVal
		s.proxyModeMu.RUnlock()
		return val
	}
	s.proxyModeMu.RUnlock()

	mode, ok := s.fetchLiveProxyMode(ctx)
	if ok {
		s.setCachedProxyMode(mode)
		return mode
	}
	s.proxyModeMu.RLock()
	cached := s.proxyModeVal
	s.proxyModeMu.RUnlock()
	if cached != "" {
		return cached
	}
	return "rule"
}

func (s *androidHTTPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path

	switch p {
	case "/android/boot":
		s.handleAndroidBoot(w, r)
		return
	case "/android/info":
		s.handleAndroidInfo(w, r)
		return
	case "/android/proxy-mode":
		s.handleAndroidProxyMode(w, r)
		return
	}

	if p == "/ui" || p == "/ui/" {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if strings.HasPrefix(p, "/ui/api/") {
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(p, "/ui")
		if r.URL.RawPath != "" {
			r2.URL.RawPath = strings.TrimPrefix(r.URL.RawPath, "/ui")
		}
		s.apiHandler.ServeHTTP(w, r2)
		if (r.Method == http.MethodPatch || r.Method == http.MethodPut || r.Method == http.MethodPost) &&
			(strings.HasSuffix(r2.URL.Path, "/configs") || r2.URL.Path == "/api/glash/mode" || r2.URL.Path == "/api/glash/settings") {
			s.invalidateProxyMode()
		}
		return
	}

	if shouldForwardToGlashAPI(p) {
		s.apiHandler.ServeHTTP(w, r)
		if (r.Method == http.MethodPatch || r.Method == http.MethodPut || r.Method == http.MethodPost) &&
			(p == "/configs" || strings.HasSuffix(p, "/configs") || p == "/api/glash/mode" || p == "/api/glash/settings") {
			s.invalidateProxyMode()
		}
		return
	}

	s.uiHandler.ServeHTTP(w, r)
}

// headerCaptureResponseWriter captures Set-Cookie headers from an internal auth login
// request without importing net/http/httptest in production binaries.
type headerCaptureResponseWriter struct {
	header http.Header
	code   int
}

func (w *headerCaptureResponseWriter) Header() http.Header { return w.header }
func (w *headerCaptureResponseWriter) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return len(p), nil
}
func (w *headerCaptureResponseWriter) WriteHeader(code int) { w.code = code }

func (s *androidHTTPServer) handleAndroidBoot(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	nonce := strings.TrimSpace(r.URL.Query().Get("nonce"))
	if nonce == "" || subtle.ConstantTimeCompare([]byte(nonce), []byte(s.bootNonce)) != 1 {
		http.Error(w, "invalid android boot token", http.StatusForbidden)
		return
	}

	if secret := s.svc.ActiveSecret(); secret != "" {
		payload, _ := json.Marshal(map[string]string{"secret": secret})
		loginReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "http://127.0.0.1/api/glash/auth/login", bytes.NewReader(payload))
		if err == nil {
			loginReq.Header.Set("Content-Type", "application/json")
			loginReq.RemoteAddr = r.RemoteAddr
			rec := &headerCaptureResponseWriter{header: make(http.Header, 4)}
			s.apiHandler.ServeHTTP(rec, loginReq)
			for _, cookie := range rec.header.Values("Set-Cookie") {
				w.Header().Add("Set-Cookie", cookie)
			}
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *androidHTTPServer) handleAndroidInfo(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	st := s.svc.GetLiteStatus()
	proxyMode := s.getProxyMode(r.Context(), st.Running)

	var tunSnap tunStats
	if s.tun != nil {
		tunSnap = s.tun.Stats()
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"android":       true,
		"version":       androidVersion,
		"platform":      runtime.GOOS + "/" + runtime.GOARCH,
		"uiSource":      s.uiSource,
		"configDir":     s.configDir,
		"mihomoBin":     s.mihomoBin,
		"mihomoExists":  isExecutableFile(s.mihomoBin),
		"mihomoRunning": st.Running,
		"mihomoVersion": st.CoreVersion,
		"mihomoError":   st.LastError,
		"appMode":       st.AppMode,
		"initialized":   st.Initialized,
		"activeProfile": st.ActiveProfile,
		"proxyMode":     proxyMode,
		"ports": app.EffectivePorts{
			HTTP:  st.HTTPPort,
			Socks: st.SocksPort,
			Mixed: st.MixedPort,
		},
		"dnsListen": s.dnsListen,
		"tun":       tunSnap,
	})
}

func (s *androidHTTPServer) handleAndroidProxyMode(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	nonce := strings.TrimSpace(r.Header.Get("X-Glash-Nonce"))
	if nonce == "" || subtle.ConstantTimeCompare([]byte(nonce), []byte(s.bootNonce)) != 1 {
		http.Error(w, "invalid nonce", http.StatusForbidden)
		return
	}

	var req struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "rule" && mode != "global" && mode != "direct" {
		http.Error(w, "mode must be rule, global, or direct", http.StatusBadRequest)
		return
	}

	if s.svc == nil {
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, err := s.svc.SwitchProxyMode(ctx, mode, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.setCachedProxyMode(res.Mode)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":                true,
		"mode":              res.Mode,
		"persisted":         res.Persisted,
		"connectionsClosed": res.ConnectionsClosed,
	})
}

func (s *androidHTTPServer) fetchLiveProxyMode(ctx context.Context) (string, bool) {
	if s.svc == nil {
		return "rule", false
	}
	client := s.svc.Supervisor().Client()
	reqCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(client.BaseURL(), "/")+"/configs", nil)
	if err != nil {
		return "rule", false
	}
	if secret := client.Secret(); secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	resp, err := s.loopbackHTTP.Do(req)
	if err != nil {
		return "rule", false
	}
	defer func() {
		_, _ = io.CopyN(io.Discard, resp.Body, 8*1024)
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return "rule", false
	}
	var payload struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload); err == nil {
		if m := strings.ToLower(strings.TrimSpace(payload.Mode)); m != "" {
			return m, true
		}
	}
	return "rule", false
}

func shouldForwardToGlashAPI(p string) bool {
	if p == "/healthz" || p == "/proxy.pac" || p == "/mcp" || strings.HasPrefix(p, "/api/") {
		return true
	}
	if p == "/version" || p == "/configs" || p == "/proxies" || p == "/rules" ||
		p == "/connections" || p == "/traffic" || p == "/memory" || p == "/logs" ||
		p == "/restart" || p == "/upgrade" || p == "/flush" {
		return true
	}
	for _, prefix := range []string{
		"/proxies/", "/providers/", "/connections/", "/group/", "/dns/", "/cache/", "/meta/",
	} {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func isLoopbackRequest(r *http.Request) bool {
	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func generateNonce() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "glash-android-boot"
	}
	return hex.EncodeToString(b[:])
}

func resolveWebDistFS(explicitDir string) (fs.FS, string) {
	if dir := strings.TrimSpace(explicitDir); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return os.DirFS(dir), "dir:" + dir
		}
	}
	embeddedSub, err := fs.Sub(embeddedAndroidWebFS, "webdist")
	if err == nil && hasRealWebBuild(embeddedSub) {
		return embeddedSub, "embedded"
	}
	for _, dir := range []string{
		filepath.Join("..", "..", "web", "dist"),
		filepath.Join("web", "dist"),
	} {
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			candidate := os.DirFS(dir)
			if hasRealWebBuild(candidate) {
				abs, _ := filepath.Abs(dir)
				return candidate, "live:" + abs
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
	if info, err := fs.Stat(fsys, "assets"); err == nil && info.IsDir() {
		return true
	}
	return false
}

func newAndroidUIHandler(sub fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(sub))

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

		if gzFile, err := sub.Open(clean + ".gz"); err == nil {
			info, statErr := gzFile.Stat()
			if statErr == nil && !info.IsDir() {
				defer gzFile.Close()
				servePrecompressed(w, r, clean, gzFile, info.Size(), indexETag)
				return
			}
			_ = gzFile.Close()
		}

		if f, err := sub.Open(clean); err == nil {
			info, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !info.IsDir() {
				etag := assetETag(clean, info.Size(), indexETag)
				w.Header().Set("ETag", etag)
				setCacheControl(w, clean)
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

		// Return real HTTP 404 for missing static assets instead of SPA index.html fallback.
		if isStaticAssetPath(clean) {
			http.NotFound(w, r)
			return
		}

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

func copyPooledHTTP(w io.Writer, src io.Reader) {
	bufPtr := httpCopyBufPool.Get().(*[httpCopyBufSize]byte)
	defer httpCopyBufPool.Put(bufPtr)
	_, _ = io.CopyBuffer(w, httpReaderOnly{src}, bufPtr[:])
}

func servePrecompressed(w http.ResponseWriter, r *http.Request, clean string, gzFile fs.File, gzSize int64, buildTag string) {
	w.Header().Set("Content-Type", contentTypeFor(clean))
	w.Header().Set("Vary", "Accept-Encoding")
	setCacheControl(w, clean)

	etag := assetETag(clean, gzSize, buildTag)
	w.Header().Set("ETag", etag)
	if checkETagMatch(r, etag) {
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
			copyPooledHTTP(w, gzFile)
		}
		return
	}

	gzr, err := gzip.NewReader(gzFile)
	if err != nil {
		http.Error(w, "failed to decompress asset", http.StatusInternalServerError)
		return
	}
	defer gzr.Close()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		copyPooledHTTP(w, gzr)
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
	gzr, err := gzip.NewReader(bytes.NewReader(indexGzip))
	if err != nil {
		http.Error(w, "failed to decompress index", http.StatusInternalServerError)
		return
	}
	defer gzr.Close()
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		copyPooledHTTP(w, gzr)
	}
}

func setCacheControl(w http.ResponseWriter, clean string) {
	if strings.HasPrefix(clean, "assets/") || strings.HasPrefix(clean, "flags/") || strings.HasPrefix(clean, "flags-rect/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
}

func contentTypeFor(clean string) string {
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
