package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
)

func TestZeroEnvSetupAndAuthFlow(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.0.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	if svc.AppMode() != config.AppModeSetup {
		t.Fatalf("expected setup mode, got %s", svc.AppMode())
	}

	srv := NewServer(svc)
	handler := srv.Handler()

	// 1. Healthcheck /version works in standby mode.
	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "version") {
		t.Fatalf("unexpected /version standby response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. /ui/ serves embedded HTML.
	req = httptest.NewRequest(http.MethodGet, "/ui/", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("unexpected /ui/ response: %d", rec.Code)
	}

	// 3. Save secret in settings and verify auth enforcement.
	settings := config.DefaultSettings()
	settings.Secret = "top-secret-v3"
	settings.Initialized = true
	if err := svc.Store().SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	// Unauthenticated call must fail with 401.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without credentials, got %d", rec.Code)
	}

	// Bearer token succeeds.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
	req.Header.Set("Authorization", "Bearer top-secret-v3")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with bearer token, got %d %s", rec.Code, rec.Body.String())
	}

	// Session cookie login succeeds and unlocks protected routes.
	loginBody, _ := json.Marshal(map[string]string{"secret": "top-secret-v3"})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(loginBody))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie on login")
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/settings", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with session cookie, got %d", rec.Code)
	}

	// Stop endpoint is idempotent when Mihomo is already stopped and requires auth.
	req = httptest.NewRequest(http.MethodPost, "/api/glash/maintenance/stop", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on idempotent stop, got %d %s", rec.Code, rec.Body.String())
	}

	// Connectivity endpoint reports standby cleanly when Mihomo is stopped.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/network/connectivity", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"proxyRunning":false`) {
		t.Fatalf("unexpected connectivity response when stopped: %d %s", rec.Code, rec.Body.String())
	}

	// Rule provider inspect & cross-provider content search endpoints work with auth.
	sampleCfg := []byte("mode: rule\nrule-providers:\n  ai_cat:\n    type: inline\n    behavior: domain\n    payload:\n      - '+.openai.com'\n      - 'claude.ai'\nrules:\n  - RULE-SET,ai_cat,DIRECT\n  - MATCH,DIRECT\n")
	if err := svc.Store().WriteRuntimeConfig(sampleCfg); err != nil {
		t.Fatalf("WriteRuntimeConfig failed: %v", err)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/rulesets/provider?name=ai_cat&q=openai", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "+.openai.com") {
		t.Fatalf("unexpected provider inspect response: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/rulesets/provider-search?q=claude", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"ai_cat"`) {
		t.Fatalf("unexpected provider search response: %d %s", rec.Code, rec.Body.String())
	}

	// Custom UI icons persist without reloading Mihomo and reject unsafe URLs.
	iconBody, _ := json.Marshal(map[string]string{"name": "美西直连", "icon": "flag:jp"})
	req = httptest.NewRequest(http.MethodPut, "/api/glash/ui-icons", bytes.NewReader(iconBody))
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"flag:jp"`) {
		t.Fatalf("unexpected ui-icons PUT response: %d %s", rec.Code, rec.Body.String())
	}

	badIconBody, _ := json.Marshal(map[string]string{"name": "美西直连", "icon": "url:javascript:alert(1)"})
	req = httptest.NewRequest(http.MethodPut, "/api/glash/ui-icons", bytes.NewReader(badIconBody))
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript URL icon, got %d", rec.Code)
	}

	// Core update endpoints require auth and enforce HTTP methods.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/core/check", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated core check, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/glash/maintenance/core/check", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST core check, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/core/update", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET core update, got %d", rec.Code)
	}

	// App self-update & Watchtower endpoints require auth and enforce HTTP methods.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/app/check", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated app check, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/glash/maintenance/app/check", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST app check, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/app/update", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET app update, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/app/watchtower", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET watchtower trigger, got %d", rec.Code)
	}

	// AutoSwitch policy CRUD endpoints require auth and validate input.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/autoswitch", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated autoswitch GET, got %d", rec.Code)
	}

	policyBody, _ := json.Marshal(map[string]any{
		"name":            "AI 出口优选",
		"enabled":         true,
		"group":           "PROXY",
		"nodeFilter":      "日本|新加坡",
		"mode":            "risk_first",
		"enableRiskCheck": true,
		"riskProvider":    "auto",
		"intervalMinutes": 15,
		"minScoreDelta":   10,
		"cooldownMinutes": 15,
	})
	req = httptest.NewRequest(http.MethodPut, "/api/glash/autoswitch/policies", bytes.NewReader(policyBody))
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on autoswitch PUT, got %d %s", rec.Code, rec.Body.String())
	}
	var savedResp struct {
		Policy struct {
			ID string `json:"id"`
		} `json:"policy"`
		Status struct {
			ProbeEnabled bool `json:"probeEnabled"`
		} `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &savedResp); err != nil || savedResp.Policy.ID == "" || !savedResp.Status.ProbeEnabled {
		t.Fatalf("unexpected autoswitch PUT response: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/glash/autoswitch/policies/"+savedResp.Policy.ID, nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"probeEnabled":false`) {
		t.Fatalf("unexpected autoswitch DELETE response: %d %s", rec.Code, rec.Body.String())
	}

	// Gzip middleware compresses JSON API responses when Accept-Encoding: gzip is requested.
	req = httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip-encoded /overview response, got status=%d encoding=%q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	gzr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader failed: %v", err)
	}
	unzipped, err := io.ReadAll(gzr)
	_ = gzr.Close()
	if err != nil || !strings.Contains(string(unzipped), `"version":"3.0.0-test"`) {
		t.Fatalf("unexpected gunzipped /overview payload: err=%v body=%s", err, string(unzipped))
	}
}

func TestFrameAncestorsSecurityHeaders(t *testing.T) {
	base := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := withSecurityHeaders(base)

	// Default: X-Frame-Options: SAMEORIGIN and no CSP.
	t.Setenv("GLASH_FRAME_ANCESTORS", "")
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.1:9090/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" || rec.Header().Get("Content-Security-Policy") != "" {
		t.Fatalf("unexpected default frame headers: xfo=%q csp=%q", rec.Header().Get("X-Frame-Options"), rec.Header().Get("Content-Security-Policy"))
	}

	// OpenWrt LuCI same-host embedding (IPv4 with port).
	t.Setenv("GLASH_FRAME_ANCESTORS", "same-host")
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.1:9090/", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	wantCSP := "frame-ancestors 'self' http://192.168.1.1 https://192.168.1.1 http://192.168.1.1:* https://192.168.1.1:*"
	if rec.Header().Get("X-Frame-Options") != "" || rec.Header().Get("Content-Security-Policy") != wantCSP {
		t.Fatalf("unexpected same-host IPv4 headers: xfo=%q csp=%q", rec.Header().Get("X-Frame-Options"), rec.Header().Get("Content-Security-Policy"))
	}

	// IPv6 host literal.
	req = httptest.NewRequest(http.MethodGet, "http://[::1]:9090/", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	wantV6 := "frame-ancestors 'self' http://[::1] https://[::1] http://[::1]:* https://[::1]:*"
	if rec.Header().Get("Content-Security-Policy") != wantV6 {
		t.Fatalf("unexpected same-host IPv6 CSP: got %q want %q", rec.Header().Get("Content-Security-Policy"), wantV6)
	}

	// Malformed host falls back to SAMEORIGIN.
	req = httptest.NewRequest(http.MethodGet, "http://example.com:9090/", nil)
	req.Host = "evil.com; script-src *"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" || rec.Header().Get("Content-Security-Policy") != "" {
		t.Fatalf("expected malformed host fallback to SAMEORIGIN, got xfo=%q csp=%q", rec.Header().Get("X-Frame-Options"), rec.Header().Get("Content-Security-Policy"))
	}

	// Explicit allowlist.
	t.Setenv("GLASH_FRAME_ANCESTORS", "http://router.lan https://router.lan")
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.1:9090/", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Security-Policy") != "frame-ancestors 'self' http://router.lan https://router.lan" {
		t.Fatalf("unexpected explicit CSP: %q", rec.Header().Get("Content-Security-Policy"))
	}
}
