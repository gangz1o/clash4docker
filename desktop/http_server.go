package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strings"

	"github.com/gangz1o/clash4docker/internal/app"
)

type desktopHTTPServer struct {
	svc           *app.Service
	apiHandler    http.Handler
	uiHandler     http.Handler
	uiSource      string
	bootNonce     string
	sysProxy      *systemProxyManager
	settingsStore *desktopSettingsStore
	onSettings    func(DesktopSettings)
	mihomoBin     string
	configDir     string
}

func newDesktopHTTPServer(svc *app.Service, apiHandler http.Handler, explicitWebDist string, sysProxy *systemProxyManager, settingsStore *desktopSettingsStore, onSettings func(DesktopSettings), mihomoBin, configDir string) *desktopHTTPServer {
	uiFS, source := resolveWebDistFS(explicitWebDist)
	return &desktopHTTPServer{
		svc:           svc,
		apiHandler:    apiHandler,
		uiHandler:     newDesktopUIHandler(uiFS),
		uiSource:      source,
		bootNonce:     generateDesktopNonce(),
		sysProxy:      sysProxy,
		settingsStore: settingsStore,
		onSettings:    onSettings,
		mihomoBin:     mihomoBin,
		configDir:     configDir,
	}
}

func (s *desktopHTTPServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch p {
	case "/desktop/boot":
		s.handleDesktopBoot(w, r)
		return
	case "/desktop/info":
		s.handleDesktopInfo(w, r)
		return
	case "/desktop/settings":
		s.handleDesktopSettings(w, r)
		return
	case "/ui", "/ui/":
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
		return
	}
	if shouldForwardToGlashAPI(p) {
		s.apiHandler.ServeHTTP(w, r)
		return
	}
	s.uiHandler.ServeHTTP(w, r)
}

func (s *desktopHTTPServer) handleDesktopBoot(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	nonce := strings.TrimSpace(r.URL.Query().Get("nonce"))
	if nonce == "" || subtle.ConstantTimeCompare([]byte(nonce), []byte(s.bootNonce)) != 1 {
		http.Error(w, "invalid desktop boot token", http.StatusForbidden)
		return
	}

	if secret := s.svc.ActiveSecret(); secret != "" {
		payload, _ := json.Marshal(map[string]string{"secret": secret})
		loginReq := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(payload))
		loginReq.Header.Set("Content-Type", "application/json")
		loginReq.RemoteAddr = r.RemoteAddr
		rec := httptest.NewRecorder()
		s.apiHandler.ServeHTTP(rec, loginReq)
		for _, cookie := range rec.Header().Values("Set-Cookie") {
			w.Header().Add("Set-Cookie", cookie)
		}
	}

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *desktopHTTPServer) handleDesktopInfo(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"desktop":           true,
		"version":           desktopVersion,
		"platform":          runtime.GOOS + "/" + runtime.GOARCH,
		"uiSource":          s.uiSource,
		"configDir":         s.configDir,
		"mihomoBin":         s.mihomoBin,
		"mihomoExists":      isExecutableFile(s.mihomoBin),
		"sysProxySupported": s.sysProxy != nil && s.sysProxy.Supported(),
		"sysProxyEnabled":   s.sysProxy != nil && s.sysProxy.Enabled(),
		"settings":          s.currentSettings(),
	})
}

func (s *desktopHTTPServer) currentSettings() DesktopSettings {
	if s.settingsStore == nil {
		return defaultDesktopSettings()
	}
	return s.settingsStore.Get()
}

func (s *desktopHTTPServer) handleDesktopSettings(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(s.currentSettings())
	case http.MethodPut, http.MethodPost:
		if origins := r.Header.Values("Origin"); len(origins) > 0 {
			if len(origins) != 1 || !isAllowedLoopbackOrigin(origins[0], r.Host) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		if !hasJSONContentType(r) {
			http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
			return
		}
		if s.settingsStore == nil {
			http.Error(w, "settings store unavailable", http.StatusServiceUnavailable)
			return
		}
		var next DesktopSettings
		if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&next); err != nil {
			http.Error(w, "invalid settings JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		saved, err := s.settingsStore.Save(next)
		if err != nil {
			http.Error(w, "failed to save settings: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if s.onSettings != nil {
			s.onSettings(saved)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(saved)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func shouldForwardToGlashAPI(p string) bool {
	if p == "/healthz" || p == "/proxy.pac" || p == "/mcp" || strings.HasPrefix(p, "/api/") {
		return true
	}
	switch p {
	case "/version", "/configs", "/proxies", "/rules", "/connections",
		"/traffic", "/memory", "/logs", "/restart", "/upgrade", "/flush":
		return true
	}
	for _, prefix := range []string{"/proxies/", "/providers/", "/connections/", "/group/", "/dns/", "/cache/", "/meta/"} {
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

func isAllowedLoopbackOrigin(origin, reqHost string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Scheme != "http" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	origHost, origPort, ok := normalizeHTTPAuthority(u.Host)
	if !ok {
		return false
	}
	if origHost != "localhost" {
		if ip := net.ParseIP(origHost); ip == nil || !ip.IsLoopback() {
			return false
		}
	}
	reqHostNorm, reqPort, ok := normalizeHTTPAuthority(reqHost)
	return ok && origHost == reqHostNorm && origPort == reqPort
}

func normalizeHTTPAuthority(hostport string) (host, port string, ok bool) {
	hp := strings.TrimSpace(hostport)
	if hp == "" {
		return "", "", false
	}
	if h, p, err := net.SplitHostPort(hp); err == nil {
		return strings.ToLower(strings.Trim(h, "[]")), p, p != ""
	}
	if strings.HasPrefix(hp, "[") && strings.HasSuffix(hp, "]") {
		return strings.ToLower(hp[1 : len(hp)-1]), "80", true
	}
	if strings.Contains(hp, ":") {
		return "", "", false
	}
	return strings.ToLower(hp), "80", true
}

func hasJSONContentType(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(r.Header.Get("Content-Type")))
	return err == nil && mediaType == "application/json"
}

func generateDesktopNonce() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "glash-desktop-boot"
	}
	return hex.EncodeToString(b[:])
}
