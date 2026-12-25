package api

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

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

	targetURL, targetSecret, err := s.resolveMihomoTarget(backendID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// If local Mihomo is not running yet (e.g. setup standby mode), return clean standby status for /version.
	if backendID == "local" && !s.svc.Supervisor().Status().Running {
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

	targetURL, targetSecret, err := s.resolveMihomoTarget("local")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	serveReverseProxy(w, r, targetURL, targetSecret, r.URL.Path, r.URL.EscapedPath())
}

func (s *Server) resolveMihomoTarget(backendID string) (*url.URL, string, error) {
	if backendID == "" || backendID == "local" {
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

// serveReverseProxy reuses the shared DirectTransport pool so repeated controller
// and delay-probe requests never leak TCP pools or ephemeral goroutines.
func serveReverseProxy(w http.ResponseWriter, r *http.Request, target *url.URL, targetSecret, upstreamPath, escapedUpstreamPath string) {
	proxy := &httputil.ReverseProxy{
		Transport: netutil.DirectTransport(),
		Director: func(out *http.Request) {
			out.URL.Scheme = target.Scheme
			out.URL.Host = target.Host
			out.Host = target.Host
			out.URL.Path = upstreamPath
			out.URL.RawPath = escapedUpstreamPath

			// Strip glash session cookie and token query param before forwarding upstream.
			out.Header.Del("Cookie")
			q := out.URL.Query()
			q.Del("token")
			if targetSecret != "" && isWebSocketUpgrade(out) {
				q.Set("token", targetSecret)
			}
			out.URL.RawQuery = q.Encode()

			if targetSecret != "" {
				out.Header.Set("Authorization", "Bearer "+targetSecret)
			} else {
				out.Header.Del("Authorization")
			}
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, err error) {
			writeJSONError(rw, http.StatusBadGateway, fmt.Sprintf("无法连接 Mihomo 后端: %v", err))
		},
	}
	proxy.ServeHTTP(w, r)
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
