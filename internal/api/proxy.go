package api

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

// sharedProxyBufPool reuses 32KB copy buffers across concurrent ReverseProxy calls
// (e.g. batch node delay probes and streaming controller endpoints) to cut GC churn.
type proxyBufferPool struct {
	pool sync.Pool
}

func (p *proxyBufferPool) Get() []byte {
	if bp, ok := p.pool.Get().(*[]byte); ok && bp != nil {
		return *bp
	}
	buf := make([]byte, 32*1024)
	return buf
}

func (p *proxyBufferPool) Put(b []byte) {
	if cap(b) < 32*1024 {
		return
	}
	b = b[:32*1024]
	p.pool.Put(&b)
}

var sharedProxyBufPool = &proxyBufferPool{}

func (s *Server) initLocalReverseProxies() {
	raw := s.svc.InternalCtl()
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	s.localTarget = u
	secret := s.svc.InternalSecret()
	s.localProxy = buildReverseProxy(u, secret, netutil.LoopbackTransport(), 0)
	s.localStreamProxy = buildReverseProxy(u, secret, netutil.LoopbackTransport(), -1)
}

func (s *Server) proxyMihomoHandler(w http.ResponseWriter, r *http.Request) {
	if !s.auth.isAuthenticated(r) {
		writeJSONError(w, http.StatusUnauthorized, "未授权，请先登录或提供 Bearer Token")
		return
	}

	// Expected path: /api/glash/mihomo/{backendId}/{rest...}
	// Use EscapedPath() so proxy/group names containing `/` (encoded as `%2F`) are preserved verbatim.
	escapedFull := r.URL.EscapedPath()
	escapedTrimmed := strings.TrimPrefix(escapedFull, "/api/glash/mihomo/")
	slash := strings.IndexByte(escapedTrimmed, '/')
	rawBackendID := escapedTrimmed
	escapedUpstreamPath := "/"
	if slash >= 0 {
		rawBackendID = escapedTrimmed[:slash]
		escapedUpstreamPath = escapedTrimmed[slash:]
	}
	backendID, err := url.PathUnescape(rawBackendID)
	if err != nil {
		backendID = rawBackendID
	}
	upstreamPath, err := url.PathUnescape(escapedUpstreamPath)
	if err != nil {
		upstreamPath = escapedUpstreamPath
	}

	// Fast path for local Mihomo backend: reuse pre-built ReverseProxy with zero url.Parse / struct allocations.
	if backendID == "" || backendID == "local" {
		if !s.svc.Supervisor().Status().Running {
			if upstreamPath == "/version" {
				writeJSON(w, http.StatusOK, map[string]any{
					"version": "glash-standby",
					"meta":    true,
					"standby": true,
				})
				return
			}
			writeJSONError(w, http.StatusServiceUnavailable, "本机 Mihomo 尚未启动，请先完成初始化或激活配置")
			return
		}
		if s.localProxy != nil {
			r.URL.Path = upstreamPath
			r.URL.RawPath = escapedUpstreamPath
			if isStreamingMihomoPath(upstreamPath) {
				s.localStreamProxy.ServeHTTP(w, r)
			} else {
				s.localProxy.ServeHTTP(w, r)
			}
			return
		}
	}

	targetURL, targetSecret, err := s.resolveMihomoTarget(backendID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	serveReverseProxy(w, r, targetURL, targetSecret, upstreamPath, escapedUpstreamPath)
}

func (s *Server) legacyMihomoProxyHandler(w http.ResponseWriter, r *http.Request) {
	if !s.auth.isAuthenticated(r) {
		writeJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if !s.svc.Supervisor().Status().Running {
		if r.URL.Path == "/version" {
			writeJSON(w, http.StatusOK, map[string]any{
				"version": "glash-standby",
				"meta":    true,
				"standby": true,
			})
			return
		}
		writeJSONError(w, http.StatusServiceUnavailable, "Mihomo is not running")
		return
	}

	if s.localProxy != nil {
		if isStreamingMihomoPath(r.URL.Path) {
			s.localStreamProxy.ServeHTTP(w, r)
		} else {
			s.localProxy.ServeHTTP(w, r)
		}
		return
	}

	targetURL, targetSecret, err := s.resolveMihomoTarget("local")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	serveReverseProxy(w, r, targetURL, targetSecret, r.URL.Path, r.URL.EscapedPath())
}

func (s *Server) resolveMihomoTarget(backendID string) (*url.URL, string, error) {
	if backendID == "" || backendID == "local" {
		if s.localTarget != nil {
			return s.localTarget, s.svc.InternalSecret(), nil
		}
		raw := s.svc.InternalCtl()
		if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
			raw = "http://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, "", err
		}
		return u, s.svc.InternalSecret(), nil
	}

	settings, err := s.svc.Store().LoadSettings()
	if err != nil {
		return nil, "", err
	}
	for _, b := range settings.RemoteBackends {
		if b.ID == backendID {
			u, err := url.Parse(b.URL)
			if err != nil {
				return nil, "", fmt.Errorf("远端后端地址无效: %w", err)
			}
			return u, b.Secret, nil
		}
	}
	return nil, "", fmt.Errorf("未找到已注册的 Mihomo 后端: %s", backendID)
}

func isStreamingMihomoPath(p string) bool {
	return p == "/traffic" || p == "/memory" || p == "/logs"
}

func buildReverseProxy(target *url.URL, targetSecret string, transport http.RoundTripper, flushInterval time.Duration) *httputil.ReverseProxy {
	authHeader := ""
	if targetSecret != "" {
		authHeader = "Bearer " + targetSecret
	}
	return &httputil.ReverseProxy{
		Transport:     transport,
		BufferPool:    sharedProxyBufPool,
		FlushInterval: flushInterval,
		Director: func(out *http.Request) {
			out.URL.Scheme = target.Scheme
			out.URL.Host = target.Host
			out.Host = target.Host

			// Strip glash session cookie before forwarding upstream.
			out.Header.Del("Cookie")

			// Fast-path RawQuery: only allocate url.Values when removing an inbound `token`
			// or injecting a WebSocket auth token.
			ws := isWebSocketUpgrade(out)
			if (targetSecret != "" && ws) || strings.Contains(out.URL.RawQuery, "token") {
				q := out.URL.Query()
				q.Del("token")
				if targetSecret != "" && ws {
					q.Set("token", targetSecret)
				}
				out.URL.RawQuery = q.Encode()
			}

			if authHeader != "" {
				out.Header.Set("Authorization", authHeader)
			} else {
				out.Header.Del("Authorization")
			}
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, err error) {
			writeJSONError(rw, http.StatusBadGateway, fmt.Sprintf("无法连接 Mihomo 后端: %v", err))
		},
	}
}

// serveReverseProxy reuses the shared DirectTransport and BufferPool for remote backends.
func serveReverseProxy(w http.ResponseWriter, r *http.Request, target *url.URL, targetSecret, upstreamPath, escapedUpstreamPath string) {
	var flushInterval time.Duration
	if isStreamingMihomoPath(upstreamPath) {
		flushInterval = -1
	}
	r.URL.Path = upstreamPath
	r.URL.RawPath = escapedUpstreamPath
	buildReverseProxy(target, targetSecret, netutil.DirectTransport(), flushInterval).ServeHTTP(w, r)
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

func isLegacyMihomoPath(p string) bool {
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

var _ config.RemoteBackend
