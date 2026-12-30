package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

func (s *Server) handleMCPInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	info := s.mcp.InfoSnapshot()
	info.SuggestedEndpoints = s.buildSuggestedMCPEndpoints(r)
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) buildSuggestedMCPEndpoints(r *http.Request) []string {
	trustedProxy := false
	if remoteHost, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil {
		if addr, pErr := netip.ParseAddr(remoteHost); pErr == nil {
			trustedProxy = s.auth.isTrustedProxy(addr)
		}
	}

	scheme := "http"
	if r.TLS != nil || (trustedProxy && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")) {
		scheme = "https"
	}

	reqHost := strings.TrimSpace(r.Host)
	if trustedProxy {
		if xfHost := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfHost != "" {
			if idx := strings.IndexByte(xfHost, ','); idx >= 0 {
				xfHost = strings.TrimSpace(xfHost[:idx])
			}
			if xfHost != "" {
				reqHost = xfHost
			}
		}
	}

	reqHostName, reqPort := splitHostAndPort(reqHost)
	listenPort := resolveListenPort(reqPort, scheme)

	// Only expose container/host LAN IPs when running directly on host network (Linux / OpenWrt / Merlin / Docker host mode).
	// In Docker bridge mode, container IPs (e.g. 172.17.0.x) are internal and unreachable from LAN clients; the browser's r.Host has the real host IP & mapped port.
	lanEndpoints := make([]string, 0, 4)
	ov := s.svc.GetOverview()
	if ov.Diagnostics.Network.NetworkMode != "bridge" {
		for _, ip := range ov.Diagnostics.Network.HostIPs {
			cleanIP := strings.TrimSpace(ip)
			if cleanIP == "" {
				continue
			}
			hostPart := cleanIP
			if strings.Contains(cleanIP, ":") {
				hostPart = "[" + cleanIP + "]"
			}
			if listenPort == "" || listenPort == "80" {
				lanEndpoints = append(lanEndpoints, "http://"+hostPart+"/mcp")
			} else {
				lanEndpoints = append(lanEndpoints, "http://"+hostPart+":"+listenPort+"/mcp")
			}
		}
	}

	reqEndpoint := ""
	if reqHost != "" {
		reqEndpoint = scheme + "://" + reqHost + "/mcp"
	}

	seen := map[string]bool{}
	out := make([]string, 0, len(lanEndpoints)+1)
	add := func(u string) {
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}

	if isLoopbackHost(reqHostName) && len(lanEndpoints) > 0 {
		for _, ep := range lanEndpoints {
			add(ep)
		}
		add(reqEndpoint)
	} else {
		add(reqEndpoint)
		for _, ep := range lanEndpoints {
			add(ep)
		}
	}
	return out
}

func resolveListenPort(reqPort, scheme string) string {
	if listen := strings.TrimSpace(os.Getenv("GLASH_LISTEN")); listen != "" {
		if _, p, err := net.SplitHostPort(listen); err == nil && p != "" {
			return p
		}
		if strings.HasPrefix(listen, ":") && len(listen) > 1 {
			return listen[1:]
		}
	}
	if reqPort != "" && !(scheme == "https" && reqPort == "443") {
		return reqPort
	}
	return "9090"
}

func splitHostAndPort(hostport string) (string, string) {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return "", ""
	}
	if host, port, err := net.SplitHostPort(h); err == nil {
		return strings.TrimPrefix(strings.TrimSuffix(host, "]"), "["), port
	}
	return strings.TrimPrefix(strings.TrimSuffix(h, "]"), "["), ""
}

func isLoopbackHost(host string) bool {
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().IsLoopback()
	}
	return false
}

func (s *Server) handleMCPRotateToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	updated, err := s.svc.RotateMCPToken(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mcp": updated,
	})
}

func (s *Server) handleMCPEndpoint(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.svc.Store().LoadMCPSettings()
	if err != nil || !cfg.Enabled {
		writeJSONError(w, http.StatusNotFound, "MCP 服务未启用，请在 Glash 控制台「设置 → AI / MCP」中开启")
		return
	}

	// DNS rebinding defense: reject browser requests from untrusted external Origins.
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && !isAllowedMCPOrigin(origin, r.Host) {
		writeJSONError(w, http.StatusForbidden, "不允许来自该 Origin 的 MCP 请求")
		return
	}

	// Fail closed: MCP always requires a dedicated non-empty token regardless of Web UI login secret.
	expectedToken := strings.TrimSpace(cfg.Token)
	if expectedToken == "" {
		writeJSONError(w, http.StatusForbidden, "MCP 访问 Token 未配置，请先在 Glash 设置中生成 Token")
		return
	}

	if allowed, retryAfter := s.auth.allowScopedAttempt("mcp", r); !allowed {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfter))
		writeJSONError(w, http.StatusTooManyRequests, fmt.Sprintf("MCP 鉴权失败次数过多，请在 %d 秒后重试", retryAfter))
		return
	}

	candidate := extractMCPToken(r)
	if candidate == "" || !constantTimeEqual(candidate, expectedToken) {
		s.auth.recordScopedFailure("mcp", r)
		w.Header().Set("WWW-Authenticate", `Bearer realm="glash-mcp"`)
		writeJSONError(w, http.StatusUnauthorized, "MCP 访问令牌无效，请检查 Authorization: Bearer <token>")
		return
	}
	s.auth.resetScopedFailures("mcp", r)

	s.mcp.HandleHTTP(w, r)
}

func extractMCPToken(r *http.Request) string {
	if authHeader := r.Header.Get("Authorization"); len(authHeader) > 7 && strings.EqualFold(authHeader[:7], "Bearer ") {
		if tok := strings.TrimSpace(authHeader[7:]); tok != "" {
			return tok
		}
	}
	if hdr := strings.TrimSpace(r.Header.Get("X-MCP-Token")); hdr != "" {
		return hdr
	}
	return strings.TrimSpace(r.URL.Query().Get("token"))
}

func isAllowedMCPOrigin(origin, reqHost string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	origHost := stripPort(u.Host)
	targetHost := stripPort(reqHost)
	if origHost == "" {
		return false
	}
	if targetHost != "" && strings.EqualFold(origHost, targetHost) {
		return true
	}
	// Permit local loopback tools (e.g. MCP Inspector running on localhost).
	if strings.EqualFold(origHost, "localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(origHost); err == nil && addr.Unmap().IsLoopback() {
		return true
	}
	return false
}

func stripPort(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	return strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
}
