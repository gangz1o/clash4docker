package api

import (
	"net/http"
	"strings"

	"github.com/gangz1o/clash4docker/internal/app"
)

type Server struct {
	svc  *app.Service
	auth *authManager
	ui   http.Handler
}

func NewServer(svc *app.Service) *Server {
	return &Server{
		svc:  svc,
		auth: newAuthManager(svc.ActiveSecret),
		ui:   newUIHandler(),
	}
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		switch {
		case p == "/api/glash/auth/status":
			s.handleAuthStatus(w, r)
		case p == "/api/glash/auth/login":
			s.handleLogin(w, r)
		case p == "/api/glash/auth/logout":
			s.handleLogout(w, r)
		case p == "/api/glash/setup":
			s.handleSetup(w, r)
		case strings.HasPrefix(p, "/api/glash/mihomo/"):
			s.proxyMihomoHandler(w, r)
		case strings.HasPrefix(p, "/api/glash/"):
			s.handleProtectedAPI(w, r)
		case isLegacyMihomoPath(p):
			s.legacyMihomoProxyHandler(w, r)
		default:
			s.ui.ServeHTTP(w, r)
		}
	})
}

func (s *Server) handleProtectedAPI(w http.ResponseWriter, r *http.Request) {
	if !s.auth.isAuthenticated(r) {
		writeJSONError(w, http.StatusUnauthorized, "未授权，请先登录")
		return
	}

	p := r.URL.Path
	switch {
	case p == "/api/glash/overview":
		s.handleOverview(w, r)
	case p == "/api/glash/ui-icons":
		s.handleUIIcons(w, r)
	case p == "/api/glash/events":
		s.handleEvents(w, r)
	case p == "/api/glash/settings":
		s.handleSettings(w, r)
	case p == "/api/glash/overrides":
		s.handleOverrides(w, r)
	case p == "/api/glash/overrides/preview":
		s.handleOverridesPreview(w, r)
	case p == "/api/glash/inventory":
		s.handleInventory(w, r)
	case p == "/api/glash/inventory/proxies":
		s.handleInventoryProxy(w, r)
	case p == "/api/glash/inventory/proxies/reset":
		s.handleInventoryProxyReset(w, r)
	case p == "/api/glash/inventory/groups":
		s.handleInventoryGroup(w, r)
	case p == "/api/glash/inventory/groups/reset":
		s.handleInventoryGroupReset(w, r)
	case p == "/api/glash/rulesets/sources":
		s.handleRuleSetSources(w, r)
	case p == "/api/glash/rulesets/browse":
		s.handleRuleSetBrowse(w, r)
	case p == "/api/glash/rulesets/preview":
		s.handleRuleSetPreview(w, r)
	case p == "/api/glash/rulesets/provider":
		s.handleRuleProviderInspect(w, r)
	case p == "/api/glash/rulesets/provider-search":
		s.handleRuleProviderSearch(w, r)
	case p == "/api/glash/runtime-config":
		s.handleRuntimeConfig(w, r)
	case p == "/api/glash/profiles":
		s.handleProfilesRoot(w, r)
	case p == "/api/glash/profiles/refresh-active":
		s.handleRefreshActive(w, r)
	case strings.HasPrefix(p, "/api/glash/profiles/"):
		s.handleProfileItem(w, r)
	case p == "/api/glash/snapshots" || strings.HasPrefix(p, "/api/glash/snapshots/"):
		s.handleSnapshots(w, r)
	case p == "/api/glash/network/egress":
		s.handleNetworkEgress(w, r)
	case p == "/api/glash/network/connectivity":
		s.handleNetworkConnectivity(w, r)
	case p == "/api/glash/network/purity":
		s.handleNetworkPurity(w, r)
	case p == "/api/glash/autoswitch":
		s.handleAutoSwitchStatus(w, r)
	case p == "/api/glash/autoswitch/policies":
		s.handleAutoSwitchPoliciesRoot(w, r)
	case strings.HasPrefix(p, "/api/glash/autoswitch/policies/"):
		s.handleAutoSwitchPolicyItem(w, r)
	case p == "/api/glash/maintenance/start":
		s.handleStartMihomo(w, r)
	case p == "/api/glash/maintenance/stop":
		s.handleStopMihomo(w, r)
	case p == "/api/glash/maintenance/restart":
		s.handleRestartMihomo(w, r)
	case p == "/api/glash/maintenance/geodata":
		s.handleUpdateGeodata(w, r)
	case p == "/api/glash/maintenance/core/check":
		s.handleCheckCoreUpdate(w, r)
	case p == "/api/glash/maintenance/core/update":
		s.handleUpgradeCore(w, r)
	case p == "/api/glash/maintenance/backup":
		s.handleBackup(w, r)
	default:
		writeJSONError(w, http.StatusNotFound, "endpoint not found")
	}
}
