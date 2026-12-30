package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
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

func TestSetupWizardSkipAndAtomicFailureRollback(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "init-token-123")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.7.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	handler := NewServer(svc).Handler()

	// 1. Failing Mihomo startup during setup must NOT mark initialized or persist secret.
	failBody, _ := json.Marshal(map[string]any{
		"setupToken":  "init-token-123",
		"secret":      "should-not-stick",
		"profileType": "local",
		"profileName": "测试配置",
		"rawYaml":     "mode: rule\nproxies: []\nrules:\n  - MATCH,DIRECT\n",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(failBody))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when mihomo binary fails to start, got %d %s", rec.Code, rec.Body.String())
	}
	if st := svc.GetAuthStatus(); st.Initialized || st.Mode != config.AppModeSetup || st.AuthEnabled {
		t.Fatalf("failed setup must stay cleanly uninitialized, got %+v", st)
	}
	if svc.Store().HasRuntimeConfig() {
		t.Fatal("failed initial setup must clean up temporary runtime config.yaml")
	}

	// 2. Skip with invalid setup token returns 401 and stays uninitialized.
	badSkip, _ := json.Marshal(map[string]any{"skip": true, "setupToken": "wrong-token"})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(badSkip))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong setup token, got %d %s", rec.Code, rec.Body.String())
	}
	if svc.GetAuthStatus().Initialized {
		t.Fatal("wrong setup token must not initialize instance")
	}

	// 3. Skip with valid setup token enters managed standby cleanly and keeps /healthz healthy.
	okSkip, _ := json.Marshal(map[string]any{
		"skip":       true,
		"setupToken": "init-token-123",
		"secret":     "skip-secret",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(okSkip))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on setup skip, got %d %s", rec.Code, rec.Body.String())
	}
	if st := svc.GetAuthStatus(); !st.Initialized || st.Mode != config.AppModeManaged || !st.AuthEnabled {
		t.Fatalf("unexpected status after skip: %+v", st)
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("expected session cookie when secret is set during skip")
	}
	if rep := svc.HealthCheck(); !rep.Healthy {
		t.Fatalf("expected healthy standby after skipping setup, got %+v", rep)
	}
}

func TestSetupRestoreBackupFlow(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "restore-token")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.7.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	handler := NewServer(svc).Handler()

	bundle := map[string]any{
		"schemaVersion": 2,
		"settings": map[string]any{
			"secret": "restored-secret",
		},
		"profiles": map[string]any{
			"activeId": "",
			"items":    []any{},
		},
		"overrides": map[string]any{},
	}

	// Wrong setup token rejected with 401.
	badBody, _ := json.Marshal(map[string]any{"setupToken": "bad", "bundle": bundle})
	req := httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(badBody))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad setup token on restore, got %d", rec.Code)
	}

	// Valid setup token restores backup, marks initialized, and sets session cookie for restored secret.
	okBody, _ := json.Marshal(map[string]any{"setupToken": "restore-token", "bundle": bundle})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(okBody))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on setup restore, got %d %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after restoring backup with secret")
	}
	if st := svc.GetAuthStatus(); !st.Initialized || st.Mode != config.AppModeManaged {
		t.Fatalf("unexpected auth status after restore: %+v", st)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/glash/settings", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected restored session cookie to authorize settings GET, got %d", rec.Code)
	}
}

func TestSetupRestoreAtomicRollbackOnFailure(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "restore-rollback-tok")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.7.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	handler := NewServer(svc).Handler()

	// Case 1: Invalid active profile YAML fails compile and must roll back cleanly.
	invalidYAMLBundle := map[string]any{
		"schemaVersion": 2,
		"settings": map[string]any{
			"secret": "leaked-secret-1",
		},
		"profiles": map[string]any{
			"activeId": "prof-bad-yaml",
			"items": []map[string]any{
				{
					"id":   "prof-bad-yaml",
					"name": "Broken YAML",
					"type": "local",
				},
			},
		},
		"overrides": map[string]any{},
		"profileContents": map[string]string{
			"prof-bad-yaml": ":::not valid yaml [\n",
		},
		"proxyIcons": map[string]string{
			"HK": "flag:hk",
		},
		"devices": []map[string]any{
			{"ip": "192.168.1.50", "name": "NAS"},
		},
	}
	body1, _ := json.Marshal(map[string]any{"setupToken": "restore-rollback-tok", "bundle": invalidYAMLBundle})
	req := httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(body1))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid YAML backup restore, got %d %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("failed restore must not issue session cookie")
	}
	if st := svc.GetAuthStatus(); st.Initialized || st.Mode != config.AppModeSetup || st.AuthEnabled {
		t.Fatalf("failed invalid-YAML restore must stay cleanly uninitialized, got %+v", st)
	}
	if svc.Store().HasRuntimeConfig() {
		t.Fatal("failed invalid-YAML restore must not leave runtime config.yaml")
	}
	if profs, _ := svc.Store().LoadProfiles(); profs.ActiveID != "" || len(profs.Items) != 0 {
		t.Fatalf("expected profiles rolled back to empty, got %+v", profs)
	}
	if _, readErr := svc.Store().ReadProfileContent("prof-bad-yaml"); !errors.Is(readErr, os.ErrNotExist) {
		t.Fatalf("expected newly written profile content to be removed on rollback, got err=%v", readErr)
	}
	if icons, _ := svc.Store().LoadProxyIcons(); len(icons) != 0 {
		t.Fatalf("expected proxy icons rolled back to empty, got %+v", icons)
	}
	if devices, _ := svc.Store().LoadDevices(); len(devices) != 0 {
		t.Fatalf("expected devices rolled back to empty, got %+v", devices)
	}

	// Case 2: Valid active profile YAML whose Mihomo startup fails must also roll back completely.
	unstartableBundle := map[string]any{
		"schemaVersion": 2,
		"settings": map[string]any{
			"secret": "leaked-secret-2",
		},
		"profiles": map[string]any{
			"activeId": "prof-unstartable",
			"items": []map[string]any{
				{
					"id":   "prof-unstartable",
					"name": "Unstartable Active Config",
					"type": "local",
				},
			},
		},
		"overrides": map[string]any{},
		"profileContents": map[string]string{
			"prof-unstartable": "mode: rule\nproxies: []\nrules:\n  - MATCH,DIRECT\n",
		},
	}
	body2, _ := json.Marshal(map[string]any{"setupToken": "restore-rollback-tok", "bundle": unstartableBundle})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(body2))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when mihomo fails to start during restore, got %d %s", rec.Code, rec.Body.String())
	}
	if st := svc.GetAuthStatus(); st.Initialized || st.Mode != config.AppModeSetup || st.AuthEnabled {
		t.Fatalf("failed unstartable restore must stay cleanly uninitialized, got %+v", st)
	}
	if svc.Store().HasRuntimeConfig() {
		t.Fatal("failed unstartable restore must clean up newly written runtime config.yaml")
	}
	if _, readErr := svc.Store().ReadProfileContent("prof-unstartable"); !errors.Is(readErr, os.ErrNotExist) {
		t.Fatalf("expected unstartable profile content removed on rollback, got err=%v", readErr)
	}

	// Case 3: Retry without any cookie must NOT be locked out with 401 and must succeed cleanly.
	retryBundle := map[string]any{
		"schemaVersion": 2,
		"settings": map[string]any{
			"secret": "recovered-secret",
		},
		"profiles": map[string]any{
			"activeId": "",
			"items":    []any{},
		},
		"overrides": map[string]any{},
	}
	body3, _ := json.Marshal(map[string]any{"setupToken": "restore-rollback-tok", "bundle": retryBundle})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(body3))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on retry after failed restore (no lockout), got %d %s", rec.Code, rec.Body.String())
	}
	if st := svc.GetAuthStatus(); !st.Initialized || st.Mode != config.AppModeManaged || !st.AuthEnabled {
		t.Fatalf("unexpected auth status after successful retry restore: %+v", st)
	}
}

func TestSetupTokenRateLimiting(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "strict-setup-token")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.7.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	handler := NewServer(svc).Handler()

	badSetupBody, _ := json.Marshal(map[string]any{"skip": true, "setupToken": "wrong"})
	badRestoreBody, _ := json.Marshal(map[string]any{
		"setupToken": "wrong",
		"bundle": map[string]any{
			"schemaVersion": 2,
			"settings":      map[string]any{},
			"profiles":      map[string]any{"activeId": "", "items": []any{}},
			"overrides":     map[string]any{},
		},
	})

	// Alternate bad attempts across both /setup and /setup/restore from the same client IP.
	for i := 0; i < maxLoginFailuresInIP; i++ {
		path := "/api/glash/setup"
		payload := badSetupBody
		if i%2 == 1 {
			path = "/api/glash/setup/restore"
			payload = badRestoreBody
		}
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
		req.RemoteAddr = "198.51.100.10:42000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d to %s: expected 401, got %d %s", i+1, path, rec.Code, rec.Body.String())
		}
	}

	// Next attempt on either endpoint must hit 429 with Retry-After.
	for _, tc := range []struct {
		path string
		body []byte
	}{
		{"/api/glash/setup", badSetupBody},
		{"/api/glash/setup/restore", badRestoreBody},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(tc.body))
		req.RemoteAddr = "198.51.100.10:42001"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("expected 429 rate limit on %s, got %d %s", tc.path, rec.Code, rec.Body.String())
		}
		retryAfter, convErr := strconv.Atoi(rec.Header().Get("Retry-After"))
		if convErr != nil || retryAfter <= 0 {
			t.Fatalf("expected positive Retry-After header on %s, got %q", tc.path, rec.Header().Get("Retry-After"))
		}
	}

	// A valid setup token from another IP resets prior failures for that IP even if setup apply later fails.
	for i := 0; i < maxLoginFailuresInIP-1; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(badSetupBody))
		req.RemoteAddr = "198.51.100.20:42000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("pre-reset attempt %d: expected 401, got %d", i+1, rec.Code)
		}
	}
	validButFailingSetup, _ := json.Marshal(map[string]any{
		"setupToken":  "strict-setup-token",
		"profileType": "local",
		"rawYaml":     "mode: rule\nproxies: []\nrules:\n  - MATCH,DIRECT\n",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(validButFailingSetup))
	req.RemoteAddr = "198.51.100.20:42001"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 (valid token, mihomo start failed), got %d %s", rec.Code, rec.Body.String())
	}
	// After reset, another bad token should return 401 (not 429).
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(badSetupBody))
	req.RemoteAddr = "198.51.100.20:42002"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected failure counter reset after valid token (401, not 429), got %d %s", rec.Code, rec.Body.String())
	}
}

func TestConcurrentInitialSetupAndRestoreTOCTOU(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	svc, err := app.NewService(app.Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.7.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	handler := NewServer(svc).Handler()

	const workers = 8
	start := make(chan struct{})
	codes := make([]int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			var req *http.Request
			if idx%2 == 0 {
				body, _ := json.Marshal(map[string]any{
					"skip":   true,
					"secret": "winner-" + strconv.Itoa(idx),
				})
				req = httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(body))
			} else {
				body, _ := json.Marshal(map[string]any{
					"bundle": map[string]any{
						"schemaVersion": 2,
						"settings":      map[string]any{"secret": "restore-" + strconv.Itoa(idx)},
						"profiles":      map[string]any{"activeId": "", "items": []any{}},
						"overrides":     map[string]any{},
					},
				})
				req = httptest.NewRequest(http.MethodPost, "/api/glash/setup/restore", bytes.NewReader(body))
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			codes[idx] = rec.Code
		}(i)
	}
	close(start)
	wg.Wait()

	okCount := 0
	for i, code := range codes {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusUnauthorized, http.StatusConflict:
		default:
			t.Fatalf("worker %d got unexpected status %d (all codes: %v)", i, code, codes)
		}
	}
	if okCount != 1 {
		t.Fatalf("expected exactly 1 concurrent initial setup/restore to succeed, got %d (codes: %v)", okCount, codes)
	}

	// Direct TOCTOU guard checks inside applyMu must reject with ErrAlreadyInitialized.
	if err := svc.CompleteInitialSetup(context.Background(), app.SetupRequest{Skip: true, Secret: "hijack"}); !errors.Is(err, app.ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized from CompleteInitialSetup, got %v", err)
	}
	if err := svc.ImportSetupBackup(context.Background(), app.BackupBundle{}); !errors.Is(err, app.ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized from ImportSetupBackup, got %v", err)
	}
}
