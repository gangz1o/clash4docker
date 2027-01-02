package api

import (
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/mcp"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

type Server struct {
	svc              *app.Service
	auth             *authManager
	mcp              *mcp.Server
	ui               http.Handler
	root             http.Handler
	localTarget      *url.URL
	localProxy       *httputil.ReverseProxy
	localStreamProxy *httputil.ReverseProxy

	remoteProxyMu    sync.Mutex
	remoteProxyCache map[string]*cachedRemoteProxy
	wsSem            chan struct{}
}

func NewServer(svc *app.Service) *Server {
	wsLimit := maxConcurrentWSStreams
	if memguard.IsTightMemory() {
		wsLimit = tightMaxConcurrentWSStreams
	}
	s := &Server{
		svc:              svc,
		auth:             newAuthManager(svc.Store().LoadOrCreateSessionKey(), svc.ActiveSecret),
		mcp:              mcp.NewServer(svc),
		ui:               newUIHandler(),
		remoteProxyCache: map[string]*cachedRemoteProxy{},
		wsSem:            make(chan struct{}, wsLimit),
	}
	s.initLocalReverseProxies()
	s.root = s.buildRouter()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.root
}

func (s *Server) buildRouter() http.Handler {
	protected := http.NewServeMux()
	// Core & state
	protected.HandleFunc("/api/glash/overview", s.handleOverview)
	protected.HandleFunc("/api/glash/ui-icons", s.handleUIIcons)
	protected.HandleFunc("/api/glash/events", s.handleEvents)
	protected.HandleFunc("/api/glash/mode", s.handleProxyMode)
	protected.HandleFunc("/api/glash/settings", s.handleSettings)
	protected.HandleFunc("/api/glash/overrides", s.handleOverrides)
	protected.HandleFunc("/api/glash/overrides/preview", s.handleOverridesPreview)
	protected.HandleFunc("/api/glash/runtime-config", s.handleRuntimeConfig)

	// Inventory
	protected.HandleFunc("/api/glash/inventory", s.handleInventory)
	protected.HandleFunc("/api/glash/inventory/proxies", s.handleInventoryProxy)
	protected.HandleFunc("/api/glash/inventory/proxies/reset", s.handleInventoryProxyReset)
	protected.HandleFunc("/api/glash/inventory/groups", s.handleInventoryGroup)
	protected.HandleFunc("/api/glash/inventory/groups/reset", s.handleInventoryGroupReset)
	protected.HandleFunc("/api/glash/inventory/chains", s.handleInventoryChains)
	protected.HandleFunc("/api/glash/inventory/chains/toggle", s.handleInventoryChainToggle)

	// RuleSets & Rule Providers
	protected.HandleFunc("/api/glash/rulesets/sources", s.handleRuleSetSources)
	protected.HandleFunc("/api/glash/rulesets/browse", s.handleRuleSetBrowse)
	protected.HandleFunc("/api/glash/rulesets/preview", s.handleRuleSetPreview)
	protected.HandleFunc("/api/glash/rulesets/provider", s.handleRuleProviderInspect)
	protected.HandleFunc("/api/glash/rulesets/provider-search", s.handleRuleProviderSearch)

	// Profiles & Snapshots
	protected.HandleFunc("/api/glash/profiles", s.handleProfilesRoot)
	protected.HandleFunc("/api/glash/profiles/refresh-active", s.handleRefreshActive)
	protected.HandleFunc("/api/glash/profiles/parse-links", s.handleParseShareLinks)
	protected.HandleFunc("/api/glash/profiles/node-catalog", s.handleProfileNodeCatalog)
	protected.HandleFunc("/api/glash/profiles/", s.handleProfileItem)
	protected.HandleFunc("/api/glash/snapshots", s.handleSnapshots)
	protected.HandleFunc("/api/glash/snapshots/", s.handleSnapshots)

	// Network probes & AutoSwitch
	protected.HandleFunc("/api/glash/network/egress", s.handleNetworkEgress)
	protected.HandleFunc("/api/glash/network/connectivity", s.handleNetworkConnectivity)
	protected.HandleFunc("/api/glash/network/purity", s.handleNetworkPurity)
	protected.HandleFunc("/api/glash/network/geoip", s.handleNetworkGeoIP)
	protected.HandleFunc("/api/glash/autoswitch", s.handleAutoSwitchStatus)
	protected.HandleFunc("/api/glash/autoswitch/policies", s.handleAutoSwitchPoliciesRoot)
	protected.HandleFunc("/api/glash/autoswitch/policies/", s.handleAutoSwitchPolicyItem)

	// Maintenance & Backup
	protected.HandleFunc("/api/glash/maintenance/start", s.handleStartMihomo)
	protected.HandleFunc("/api/glash/maintenance/stop", s.handleStopMihomo)
	protected.HandleFunc("/api/glash/maintenance/restart", s.handleRestartMihomo)
	protected.HandleFunc("/api/glash/maintenance/geodata", s.handleUpdateGeodata)
	protected.HandleFunc("/api/glash/maintenance/smart-model", s.handleUpdateSmartModel)
	protected.HandleFunc("/api/glash/maintenance/core/check", s.handleCheckCoreUpdate)
	protected.HandleFunc("/api/glash/maintenance/core/update", s.handleUpgradeCore)
	protected.HandleFunc("/api/glash/maintenance/app/check", s.handleCheckAppUpdate)
	protected.HandleFunc("/api/glash/maintenance/app/update", s.handleUpgradeApp)
	protected.HandleFunc("/api/glash/maintenance/app/watchtower", s.handleTriggerWatchtower)
	protected.HandleFunc("/api/glash/maintenance/backup", s.handleBackup)

	// Diagnostics Lab, Telemetry, LAN Devices & Notifications
	protected.HandleFunc("/api/glash/tools/dns-query", s.handleDNSQuery)
	protected.HandleFunc("/api/glash/tools/rule-match", s.handleRuleMatch)
	protected.HandleFunc("/api/glash/telemetry", s.handleTelemetry)
	protected.HandleFunc("/api/glash/devices", s.handleDevices)
	protected.HandleFunc("/api/glash/notify/test", s.handleNotifyTest)

	// Plugin Market & Lifecycle
	protected.HandleFunc("/api/glash/plugins/market", s.handlePluginMarket)
	protected.HandleFunc("/api/glash/plugins/market/detail", s.handlePluginMarketDetail)
	protected.HandleFunc("/api/glash/plugins/alliance", s.handlePluginAlliance)
	protected.HandleFunc("/api/glash/plugins/icon", s.handlePluginIcon)
	protected.HandleFunc("/api/glash/plugins/repos", s.handlePluginRepos)
	protected.HandleFunc("/api/glash/plugins/installed", s.handlePluginsInstalled)
	protected.HandleFunc("/api/glash/plugins/installed/", s.handlePluginItem)
	protected.HandleFunc("/api/glash/plugins/install", s.handlePluginInstall)
	protected.HandleFunc("/api/glash/plugins/order", s.handlePluginOrder)

	// Built-in MCP control-plane management
	protected.HandleFunc("/api/glash/mcp/info", s.handleMCPInfo)
	protected.HandleFunc("/api/glash/mcp/rotate-token", s.handleMCPRotateToken)

	// Home Gateway (A: Mihomo Listeners + B1: Tailscale + B2: Pure-Go Relay)
	protected.HandleFunc("/api/glash/home", s.handleHomeGateway)
	protected.HandleFunc("/api/glash/home/endpoints", s.handleHomeEndpoints)
	protected.HandleFunc("/api/glash/home/endpoints/toggle", s.handleHomeEndpointToggle)
	protected.HandleFunc("/api/glash/home/endpoints/rotate", s.handleHomeEndpointRotate)
	protected.HandleFunc("/api/glash/home/export", s.handleHomeExport)
	protected.HandleFunc("/api/glash/home/relay/rotate-token", s.handleHomeRelayRotateToken)

	// WebDAV Cloud Sync & Backup
	protected.HandleFunc("/api/glash/webdav", s.handleWebDAV)
	protected.HandleFunc("/api/glash/webdav/test", s.handleWebDAVTest)
	protected.HandleFunc("/api/glash/webdav/sync", s.handleWebDAVSync)
	protected.HandleFunc("/api/glash/webdav/backups", s.handleWebDAVBackups)
	protected.HandleFunc("/api/glash/webdav/backups/restore", s.handleWebDAVRestore)

	// Catch-all JSON 404 inside /api/glash/
	protected.HandleFunc("/api/glash/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "endpoint not found")
	})

	rootMux := http.NewServeMux()
	// Public operational endpoints
	rootMux.HandleFunc("/healthz", s.handleHealthz)
	rootMux.HandleFunc("/proxy.pac", s.handlePAC)
	rootMux.HandleFunc("/mcp", s.handleMCPEndpoint)
	rootMux.HandleFunc("/api/glash/auth/status", s.handleAuthStatus)
	rootMux.HandleFunc("/api/glash/auth/login", s.handleLogin)
	rootMux.HandleFunc("/api/glash/auth/logout", s.handleLogout)
	rootMux.HandleFunc("/api/glash/setup", s.handleSetup)
	rootMux.HandleFunc("/api/glash/setup/restore", s.handleSetupRestore)
	rootMux.HandleFunc("/api/glash/setup/webdav/list", s.handleSetupWebDAVList)
	rootMux.HandleFunc("/api/glash/setup/webdav/restore", s.handleSetupWebDAVRestore)

	// Authenticated Mihomo proxy & control-plane APIs
	rootMux.HandleFunc("/api/glash/mihomo/", s.proxyMihomoHandler)
	rootMux.Handle("/api/glash/", s.requireAuth(protected))

	// Fallback: legacy Mihomo-compatible root API paths or embedded Web Console SPA
	rootMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if isLegacyMihomoPath(r.URL.Path) {
			s.legacyMihomoProxyHandler(w, r)
			return
		}
		s.ui.ServeHTTP(w, r)
	})

	return withRecover(withSecurityHeaders(withGzip(rootMux)))
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.isAuthenticated(r) {
			writeJSONError(w, http.StatusUnauthorized, "未授权，请先登录")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		if !isWebSocketUpgrade(r) {
			if csp := resolveFrameAncestorsCSP(os.Getenv("GLASH_FRAME_ANCESTORS"), r.Host); csp != "" {
				w.Header().Set("Content-Security-Policy", csp)
			} else {
				w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			}
		}
		next.ServeHTTP(w, r)
	})
}

func resolveFrameAncestorsCSP(policy, reqHost string) string {
	p := strings.TrimSpace(policy)
	if p == "" {
		return ""
	}
	if strings.EqualFold(p, "same-host") {
		host := strings.TrimSpace(reqHost)
		if host == "" {
			return ""
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		} else {
			host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
		}
		if host == "" || strings.ContainsAny(host, " \t\r\n;'\"/\\") {
			return ""
		}
		fmtHost := host
		if strings.Contains(host, ":") {
			fmtHost = "[" + host + "]"
		}
		return "frame-ancestors 'self' http://" + fmtHost + " https://" + fmtHost + " http://" + fmtHost + ":* https://" + fmtHost + ":*"
	}
	clean := strings.TrimSpace(strings.NewReplacer(";", "", "\r", "", "\n", "").Replace(p))
	if clean == "" {
		return ""
	}
	return "frame-ancestors 'self' " + clean
}

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[glashd] HTTP panic on %s %s: %v\n%s", r.Method, r.URL.Path, rec, string(debug.Stack()))
				writeJSONError(w, http.StatusInternalServerError, "服务器内部异常")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
