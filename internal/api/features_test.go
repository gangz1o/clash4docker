package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
)

func TestHealthzPACRateLimitSetupTokenAndV2Backup(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "init-tok-999")

	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.2.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	srv := NewServer(svc)
	h := srv.Handler()

	// 1. /healthz returns 200 in setup mode & includes security headers.
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected /healthz response: %d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}

	// 2. /proxy.pac serves valid PAC script.
	req = httptest.NewRequest(http.MethodGet, "/proxy.pac?host=192.168.1.10", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PROXY 192.168.1.10:7892") {
		t.Fatalf("unexpected /proxy.pac response: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Setup rejects missing GLASH_SETUP_TOKEN.
	setupBody, _ := json.Marshal(map[string]any{
		"profileType": "local",
		"profileName": "本地",
		"rawYaml":     "mixed-port: 7892\nproxies:\n  - name: p1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/glash/setup", bytes.NewReader(setupBody))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without GLASH_SETUP_TOKEN, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Configure secret, verify login rate limiting (429 after 10 failures), then persistent cookie across server recreation.
	settings := config.DefaultSettings()
	settings.Secret = "my-strong-secret"
	settings.Initialized = true
	_ = svc.Store().SaveSettings(settings)

	for i := 0; i < 10; i++ {
		bad, _ := json.Marshal(map[string]string{"secret": "wrong"})
		r := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(bad))
		r.RemoteAddr = "10.0.0.5:12345"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
	bad, _ := json.Marshal(map[string]string{"secret": "wrong"})
	rBlocked := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(bad))
	rBlocked.RemoteAddr = "10.0.0.5:12345"
	wBlocked := httptest.NewRecorder()
	h.ServeHTTP(wBlocked, rBlocked)
	if wBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 10 failures, got %d", wBlocked.Code)
	}

	// Different IP succeeds and cookie remains valid on a newly constructed Server (persisted signing key!).
	good, _ := json.Marshal(map[string]string{"secret": "my-strong-secret"})
	rOk := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(good))
	rOk.RemoteAddr = "10.0.0.6:12345"
	wOk := httptest.NewRecorder()
	h.ServeHTTP(wOk, rOk)
	if wOk.Code != http.StatusOK || len(wOk.Result().Cookies()) == 0 {
		t.Fatalf("expected login success with cookie, got %d", wOk.Code)
	}
	cookie := wOk.Result().Cookies()[0]

	srv2 := NewServer(svc)
	rCheck := httptest.NewRequest(http.MethodGet, "/api/glash/telemetry", nil)
	rCheck.AddCookie(cookie)
	wCheck := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(wCheck, rCheck)
	if wCheck.Code != http.StatusOK {
		t.Fatalf("expected persisted session cookie to work on new Server instance, got %d", wCheck.Code)
	}

	// 5. Device alias CRUD & share-link parsing endpoint.
	devBody, _ := json.Marshal(config.DeviceAlias{IP: "192.168.1.99", Name: "Apple TV", Target: "DIRECT"})
	rDev := httptest.NewRequest(http.MethodPut, "/api/glash/devices", bytes.NewReader(devBody))
	rDev.AddCookie(cookie)
	wDev := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(wDev, rDev)
	if wDev.Code != http.StatusOK || !strings.Contains(wDev.Body.String(), "Apple TV") {
		t.Fatalf("unexpected devices PUT: %d %s", wDev.Code, wDev.Body.String())
	}

	linkBody, _ := json.Marshal(map[string]string{"raw": "trojan://pass@example.com:443#DemoNode"})
	rLink := httptest.NewRequest(http.MethodPost, "/api/glash/profiles/parse-links", bytes.NewReader(linkBody))
	rLink.AddCookie(cookie)
	wLink := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(wLink, rLink)
	if wLink.Code != http.StatusOK || !strings.Contains(wLink.Body.String(), "DemoNode") {
		t.Fatalf("unexpected parse-links response: %d %s", wLink.Code, wLink.Body.String())
	}

	// 6. v2 portable backup includes profile contents, proxy icons, and devices.
	_ = svc.Store().WriteProfileContent("prof-local", []byte("mixed-port: 7892\nproxies:\n  - name: p1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n"))
	_ = svc.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "prof-local",
		Items:    []config.Profile{{ID: "prof-local", Name: "本地", Type: config.ProfileTypeLocal}},
	})
	_, _ = svc.SetProxyIcon("p1", "flag:jp")

	rBak := httptest.NewRequest(http.MethodGet, "/api/glash/maintenance/backup", nil)
	rBak.AddCookie(cookie)
	wBak := httptest.NewRecorder()
	srv2.Handler().ServeHTTP(wBak, rBak)
	if wBak.Code != http.StatusOK {
		t.Fatalf("backup export failed: %d", wBak.Code)
	}
	var bundle app.BackupBundle
	if err := json.Unmarshal(wBak.Body.Bytes(), &bundle); err != nil {
		t.Fatalf("unmarshal backup: %v", err)
	}
	if bundle.SchemaVersion != 2 || bundle.ProfileContents["prof-local"] == "" || bundle.ProxyIcons["p1"] != "flag:jp" || len(bundle.Devices) != 1 {
		t.Fatalf("incomplete v2 backup bundle: %+v", bundle)
	}
}

func TestSecurityFixesPACInjectionXFFSpoofingAndSlashProxyPath(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.2.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	settings := config.DefaultSettings()
	settings.Secret = "sec-123"
	settings.Initialized = true

	// 1. Setup mock remote Mihomo backend to verify `%2F` in proxy names is preserved verbatim!
	var gotEscapedPath string
	mockMihomo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEscapedPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"delay":42}`))
	}))
	defer mockMihomo.Close()

	settings.RemoteBackends = []config.RemoteBackend{
		{ID: "remote1", Name: "Mock", URL: mockMihomo.URL, Secret: "up-sec"},
	}
	_ = svc.Store().SaveSettings(settings)

	srv := NewServer(svc)
	h := srv.Handler()

	// 1a. `/proxy.pac` rejects JS injection payloads (both raw `;` and percent-encoded `%3B`) with 400.
	for _, badPAC := range []string{
		`/proxy.pac?host=evil.com:1%22;alert(1)//`,
		`/proxy.pac?host=evil.com:1%22%3Balert(1)//`,
	} {
		injReq := httptest.NewRequest(http.MethodGet, badPAC, nil)
		injRec := httptest.NewRecorder()
		h.ServeHTTP(injRec, injReq)
		if injRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for PAC JS injection (%s), got %d body=%s", badPAC, injRec.Code, injRec.Body.String())
		}
	}

	// 2. X-Forwarded-For spoofing from an untrusted public RemoteAddr cannot bypass login rate limit.
	for i := 0; i < 10; i++ {
		bad, _ := json.Marshal(map[string]string{"secret": "wrong"})
		r := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(bad))
		r.RemoteAddr = "198.51.100.77:54321" // Public untrusted client IP
		r.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
	bad, _ := json.Marshal(map[string]string{"secret": "wrong"})
	rBlocked := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", bytes.NewReader(bad))
	rBlocked.RemoteAddr = "198.51.100.77:54321"
	rBlocked.Header.Set("X-Forwarded-For", "203.0.113.99")
	wBlocked := httptest.NewRecorder()
	h.ServeHTTP(wBlocked, rBlocked)
	if wBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 despite spoofed XFF from untrusted RemoteAddr, got %d", wBlocked.Code)
	}

	// 3. Reverse proxy preserves `%2F` in node names like `香港 01 | IEPL/IPLC`.
	rawPath := "/api/glash/mihomo/remote1/proxies/%E9%A6%99%E6%B8%AF%2001%20%7C%20IEPL%2FIPLC/delay?timeout=3000"
	proxyReq := httptest.NewRequest(http.MethodGet, rawPath, nil)
	proxyReq.Header.Set("Authorization", "Bearer sec-123")
	proxyRec := httptest.NewRecorder()
	h.ServeHTTP(proxyRec, proxyReq)
	if proxyRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from proxy, got %d body=%s", proxyRec.Code, proxyRec.Body.String())
	}
	wantEscaped := "/proxies/%E9%A6%99%E6%B8%AF%2001%20%7C%20IEPL%2FIPLC/delay"
	if gotEscapedPath != wantEscaped {
		t.Fatalf("expected preserved %%2F escaped path %q, got %q", wantEscaped, gotEscapedPath)
	}
}

func TestOverridesScriptAPIAndPreviewLogs(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.5.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	defer svc.Shutdown()

	settings := config.DefaultSettings()
	settings.Initialized = true
	_ = svc.Store().SaveSettings(settings)

	prof := config.Profile{
		ID:           "prof-script",
		Name:         "测试机场A",
		Type:         config.ProfileTypeLocal,
		OverrideMode: "merged",
	}
	baseYAML := "mixed-port: 7892\nproxies:\n  - name: HK-01\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\nproxy-groups:\n  - name: Main\n    type: select\n    proxies:\n      - HK-01\nrules:\n  - MATCH,Main\n"
	_ = svc.Store().WriteProfileContent(prof.ID, []byte(baseYAML))
	_ = svc.Store().SaveProfiles(config.ProfilesState{
		ActiveID: prof.ID,
		Items:    []config.Profile{prof},
	})

	// Seed a global script override directly so merged preview can verify global + profile chaining.
	globalOv := config.DefaultOverrides()
	globalOv.ScriptEnabled = true
	globalOv.Script = `function main(config, name) { console.log("global:", name); config.rules.unshift("DOMAIN,global.local,DIRECT"); return config; }`
	_ = svc.Store().SaveOverrides(globalOv)

	srv := NewServer(svc)
	h := srv.Handler()

	// 1. Preview profile-scoped script merged on top of global script.
	previewBody, _ := json.Marshal(map[string]any{
		"profileId": prof.ID,
		"validate":  false,
		"overrides": map[string]any{
			"prependRules":  []any{},
			"ruleSets":      []any{},
			"yamlOverride":  "",
			"scriptEnabled": true,
			"script":        `function main(config) { console.info("profile-run"); config.rules.unshift("DOMAIN,profile.local,DIRECT"); return config; }`,
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/glash/overrides/preview", bytes.NewReader(previewBody))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on merged script preview, got %d body=%s", rec.Code, rec.Body.String())
	}
	var previewRes struct {
		YAML       string   `json:"yaml"`
		Valid      bool     `json:"valid"`
		ScriptLogs []string `json:"scriptLogs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &previewRes); err != nil {
		t.Fatalf("unmarshal preview response failed: %v", err)
	}
	if !previewRes.Valid || !strings.Contains(previewRes.YAML, "DOMAIN,profile.local,DIRECT") || !strings.Contains(previewRes.YAML, "DOMAIN,global.local,DIRECT") {
		t.Fatalf("unexpected merged script preview YAML:\n%s", previewRes.YAML)
	}
	if len(previewRes.ScriptLogs) != 2 || !strings.Contains(previewRes.ScriptLogs[0], "测试机场A") {
		t.Fatalf("expected 2 chained script logs including profileName, got %+v", previewRes.ScriptLogs)
	}

	// 2. Preview error still returns captured scriptLogs in 400 payload for debugging.
	errBody, _ := json.Marshal(map[string]any{
		"profileId": prof.ID,
		"validate":  false,
		"overrides": map[string]any{
			"prependRules":  []any{},
			"ruleSets":      []any{},
			"yamlOverride":  "",
			"scriptEnabled": true,
			"script":        `function main(config) { console.warn("before-crash"); throw new Error("boom"); }`,
		},
	})
	reqErr := httptest.NewRequest(http.MethodPost, "/api/glash/overrides/preview", bytes.NewReader(errBody))
	recErr := httptest.NewRecorder()
	h.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on failing script preview, got %d body=%s", recErr.Code, recErr.Body.String())
	}
	if !strings.Contains(recErr.Body.String(), "before-crash") || !strings.Contains(recErr.Body.String(), "boom") {
		t.Fatalf("expected error response to preserve scriptLogs and message, got %s", recErr.Body.String())
	}

	// 3. GET /api/glash/overrides returns persisted scriptEnabled & script.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/glash/overrides", nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"scriptEnabled":true`) {
		t.Fatalf("unexpected GET /api/glash/overrides: %d %s", recGet.Code, recGet.Body.String())
	}
}
