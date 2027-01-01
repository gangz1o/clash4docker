package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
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

func TestSelfBuiltNodeProfileAndProxyChainsAPI(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"version":"v1.19.33","meta":true}`))
		case r.Method == http.MethodPut && r.URL.Path == "/configs":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockCtl.Close()

	cfgDir := t.TempDir()
	fakeBin := filepath.Join(cfgDir, "fake-mihomo.sh")
	fakeScript := "#!/bin/sh\nif [ \"$1\" = \"-t\" ]; then exit 0; fi\nexec sleep 30\n"
	if err := os.WriteFile(fakeBin, []byte(fakeScript), 0o755); err != nil {
		t.Fatalf("write fake mihomo: %v", err)
	}

	svc, err := app.NewService(app.Options{
		ConfigDir:   cfgDir,
		MihomoBin:   fakeBin,
		InternalCtl: strings.TrimPrefix(mockCtl.URL, "http://"),
	}, "3.7.0-test")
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

	srv := NewServer(svc)
	h := srv.Handler()

	// 1. Create & activate primary profile.
	primaryYAML := "mixed-port: 7892\nproxies:\n  - name: HK-01\n    type: ss\n    server: hk.example.com\n    port: 8388\n    cipher: aes-256-gcm\n    password: p\n    udp: true\nproxy-groups:\n  - name: Main\n    type: select\n    proxies:\n      - HK-01\nrules:\n  - MATCH,Main\n"
	createPrimary, _ := json.Marshal(map[string]any{
		"profile":  map[string]any{"name": "主力机场", "type": "local"},
		"rawYaml":  primaryYAML,
		"activate": true,
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/profiles", bytes.NewReader(createPrimary)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create primary profile failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create inactive self-built node profile with WireGuard INI + HTTP proxy.
	rawNodes := "# WARP-US\n[Interface]\nPrivateKey = k1\nAddress = 172.16.0.2/32\n[Peer]\nPublicKey = k2\nEndpoint = 162.159.192.1:2408\n\nhttp://user:pass@198.51.100.20:8080#US-Home-HTTP\n"
	createSelfBuilt, _ := json.Marshal(map[string]any{
		"profile":  map[string]any{"name": "我的自建节点", "type": "local", "sourceFormat": "nodes"},
		"rawYaml":  rawNodes,
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/profiles", bytes.NewReader(createSelfBuilt)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create self-built profile failed: %d %s", rec.Code, rec.Body.String())
	}
	var selfProf config.Profile
	_ = json.Unmarshal(rec.Body.Bytes(), &selfProf)
	if selfProf.SourceFormat != "nodes" || selfProf.NodeCount != 2 {
		t.Fatalf("expected sourceFormat=nodes nodeCount=2, got %+v", selfProf)
	}

	// 3. Node catalog exposes secondary self-built nodes without duplicating the active primary profile.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/node-catalog", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "WARP-US") || !strings.Contains(rec.Body.String(), "US-Home-HTTP") || strings.Contains(rec.Body.String(), "HK-01") {
		t.Fatalf("unexpected node-catalog: %d %s", rec.Code, rec.Body.String())
	}

	// 3b. Saving an empty self-built node profile must be rejected cleanly instead of silently keeping old content.
	emptySelfBuilt, _ := json.Marshal(map[string]any{
		"profile":  map[string]any{"name": "我的自建节点", "type": "local", "sourceFormat": "nodes"},
		"rawYaml":  "   ",
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+selfProf.ID, bytes.NewReader(emptySelfBuilt)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when saving empty self-built node profile, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Create a proxy chain: Main (group) -> WARP-US (from self-built profile).
	chainPayload, _ := json.Marshal(config.ProxyChain{
		Name:    "美国住宅出口",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "Main"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit:    config.ChainHop{Mode: config.ChainHopProfileNode, ProfileID: selfProf.ID, NodeName: "WARP-US"},
		AddToGroups: []string{"Main"},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/inventory/chains", bytes.NewReader(chainPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert chain failed: %d %s", rec.Code, rec.Body.String())
	}
	var chainResp struct {
		Items []app.ChainStatusItem `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &chainResp)
	if len(chainResp.Items) != 1 || chainResp.Items[0].Status != "active" {
		t.Fatalf("expected 1 active chain, got %+v", chainResp.Items)
	}
	chainID := chainResp.Items[0].Chain.ID

	// Verify compiled runtime config has dialer-proxy: Main on the derived exit node.
	rtBytes, _ := svc.Store().ReadRuntimeConfig()
	if !strings.Contains(string(rtBytes), "美国住宅出口") || !strings.Contains(string(rtBytes), "dialer-proxy: Main") {
		t.Fatalf("runtime config missing compiled chain:\n%s", string(rtBytes))
	}

	// 5. Deleting a self-built profile referenced by an active chain must be blocked.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/glash/profiles/"+selfProf.ID, nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "链式代理") {
		t.Fatalf("expected delete guard for chain-referenced profile, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Updating rules overrides (without chains field) preserves existing chains.
	ovPayload, _ := json.Marshal(map[string]any{
		"prependRules": []any{},
		"ruleSets":     []any{},
		"yamlOverride": "",
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/overrides", bytes.NewReader(ovPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("update overrides failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/inventory/chains", nil))
	if !strings.Contains(rec.Body.String(), "美国住宅出口") {
		t.Fatalf("chains were unexpectedly wiped by overrides update: %s", rec.Body.String())
	}

	// 7. Toggle off, then delete chain, then profile deletion succeeds.
	toggleBody, _ := json.Marshal(map[string]any{"id": chainID, "enabled": false})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/inventory/chains/toggle", bytes.NewReader(toggleBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"disabled"`) {
		t.Fatalf("toggle chain failed: %d %s", rec.Code, rec.Body.String())
	}

	delChainBody, _ := json.Marshal(map[string]any{"id": chainID})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/glash/inventory/chains", bytes.NewReader(delChainBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("delete chain failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/glash/profiles/"+selfProf.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected profile delete after chain removal, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestProxyChainWithScriptGeneratedStrategyGroupAPI(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"version":"v1.19.33","meta":true}`))
		case r.Method == http.MethodPut && r.URL.Path == "/configs":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockCtl.Close()

	cfgDir := t.TempDir()
	fakeBin := filepath.Join(cfgDir, "mihomo")
	fakeScript := "#!/bin/sh\nif [ \"$1\" = \"-t\" ]; then exit 0; fi\nexec sleep 30\n"
	if err := os.WriteFile(fakeBin, []byte(fakeScript), 0o755); err != nil {
		t.Fatalf("write fake mihomo: %v", err)
	}

	svc, err := app.NewService(app.Options{
		ConfigDir:   cfgDir,
		MihomoBin:   fakeBin,
		InternalCtl: strings.TrimPrefix(mockCtl.URL, "http://"),
	}, "test")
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

	srv := NewServer(svc)
	h := srv.Handler()

	// 1. Activate a profile whose original proxy-groups do NOT contain 🚀 节点选择 or 🤖 AI 服务.
	baseYAML := "mixed-port: 7892\nproxies:\n  - name: HK-01\n    type: ss\n    server: hk.example.com\n    port: 8388\n    cipher: aes-256-gcm\n    password: p\n    udp: true\nproxy-groups:\n  - name: RawMain\n    type: select\n    proxies:\n      - HK-01\nrules:\n  - MATCH,RawMain\n"
	createBody, _ := json.Marshal(map[string]any{
		"profile":  map[string]any{"name": "主力订阅", "type": "local"},
		"rawYaml":  baseYAML,
		"activate": true,
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/profiles", bytes.NewReader(createBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create profile failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Enable JS override script synthesizing 🚀 节点选择 / ♻️ 自动选择 / 🤖 AI 服务 (same pattern as region-auto-routing).
	ovBody, _ := json.Marshal(map[string]any{
		"prependRules":  []any{},
		"ruleSets":      []any{},
		"yamlOverride":  "",
		"scriptEnabled": true,
		"script": `function main(config) {
  config["proxy-groups"] = [
    { name: "🚀 节点选择", type: "select", proxies: ["♻️ 自动选择", "HK-01", "DIRECT"] },
    { name: "♻️ 自动选择", type: "url-test", proxies: ["HK-01"] },
    { name: "🤖 AI 服务", type: "select", proxies: ["🚀 节点选择"] }
  ];
  config["rules"] = ["MATCH,🚀 节点选择"];
  return config;
}`,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/overrides", bytes.NewReader(ovBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save script overrides failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Create proxy chain using dynamically synthesized strategy group 🚀 节点选择 as Entry (Issue #71).
	chainPayload, _ := json.Marshal(config.ProxyChain{
		Name:    "住宅代理",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "🚀 节点选择"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit: config.ChainHop{
			Mode: config.ChainHopResidential,
			Residential: &config.ResidentialProxySpec{
				Protocol: "socks5",
				Server:   "us-eu.zooproxy.com",
				Port:     5000,
				Username: "u1",
				Password: "p1",
			},
		},
		AddToGroups: []string{"🤖 AI 服务"},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/inventory/chains", bytes.NewReader(chainPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("upsert chain with script-generated strategy group failed: %d %s", rec.Code, rec.Body.String())
	}
	var saveResp struct {
		Items []app.ChainStatusItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saveResp); err != nil {
		t.Fatalf("unmarshal chain save response: %v", err)
	}
	if len(saveResp.Items) != 1 || saveResp.Items[0].Status != "active" || saveResp.Items[0].ResolvedEntry != "策略组 · 🚀 节点选择" {
		t.Fatalf("expected active chain targeting 🚀 节点选择, got %+v", saveResp.Items)
	}

	// 4. Simulate cold daemon restart (fresh Service instance with empty in-memory cache) and verify GET /inventory/chains.
	svcCold, err := app.NewService(app.Options{
		ConfigDir:   cfgDir,
		MihomoBin:   fakeBin,
		InternalCtl: strings.TrimPrefix(mockCtl.URL, "http://"),
	}, "test")
	if err != nil {
		t.Fatalf("cold NewService failed: %v", err)
	}
	defer svcCold.Shutdown()
	hCold := NewServer(svcCold).Handler()
	rec = httptest.NewRecorder()
	hCold.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/inventory/chains", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("cold GET /inventory/chains failed: %d %s", rec.Code, rec.Body.String())
	}
	var coldResp struct {
		Items []app.ChainStatusItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &coldResp); err != nil {
		t.Fatalf("unmarshal cold GET chains: %v", err)
	}
	if len(coldResp.Items) != 1 || coldResp.Items[0].Status != "active" || coldResp.Items[0].ResolvedEntry != "策略组 · 🚀 节点选择" {
		t.Fatalf("expected active chain after cold restart, got %+v", coldResp.Items)
	}
}

func TestCompositeProfileTemplateClearAndContentAPI(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv("GLASH_SETUP_TOKEN", "")

	reloadCount := 0
	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"version":"v1.19.33","meta":true}`))
		case r.Method == http.MethodPut && r.URL.Path == "/configs":
			reloadCount++
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockCtl.Close()

	cfgDir := t.TempDir()
	fakeBin := filepath.Join(cfgDir, "fake-mihomo.sh")
	fakeScript := "#!/bin/sh\nif [ \"$1\" = \"-t\" ]; then exit 0; fi\nexec sleep 30\n"
	if err := os.WriteFile(fakeBin, []byte(fakeScript), 0o755); err != nil {
		t.Fatalf("write fake mihomo: %v", err)
	}

	svc, err := app.NewService(app.Options{
		ConfigDir:   cfgDir,
		MihomoBin:   fakeBin,
		InternalCtl: strings.TrimPrefix(mockCtl.URL, "http://"),
	}, "3.8.0-test")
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

	srv := NewServer(svc)
	h := srv.Handler()

	// 1. Create two upstream profiles.
	srcAYAML := "proxies:\n  - name: HK-A\n    type: ss\n    server: a.example.com\n    port: 8388\n    cipher: aes-256-gcm\n    password: p\nrules:\n  - MATCH,DIRECT\n"
	srcBYAML := "proxies:\n  - name: US-B\n    type: ss\n    server: b.example.com\n    port: 8388\n    cipher: aes-256-gcm\n    password: p\nrules:\n  - MATCH,DIRECT\n"

	createSrc := func(name, yml string) config.Profile {
		body, _ := json.Marshal(map[string]any{
			"profile":  map[string]any{"name": name, "type": "local"},
			"rawYaml":  yml,
			"activate": false,
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/profiles", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("create source %s failed: %d %s", name, rec.Code, rec.Body.String())
		}
		var p config.Profile
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		return p
	}
	srcA := createSrc("源A", srcAYAML)
	srcB := createSrc("源B", srcBYAML)

	// 2. Create composite profile WITHOUT rawYaml field (simulating legacy/empty composite with no template file).
	createCompBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"activate": true,
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/glash/profiles", bytes.NewReader(createCompBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("create composite failed: %d %s", rec.Code, rec.Body.String())
	}
	var comp config.Profile
	_ = json.Unmarshal(rec.Body.Bytes(), &comp)

	// GET /content must return 200 {"content":""} instead of 404 even when no template file exists on disk.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for composite without template file, got %d %s", rec.Code, rec.Body.String())
	}
	var contentResp struct {
		Content string `json:"content"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != "" {
		t.Fatalf("expected empty content for composite without template, got %q", contentResp.Content)
	}

	// Non-existent profile content still returns 404.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/prof-does-not-exist/content", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown profile content, got %d %s", rec.Code, rec.Body.String())
	}

	// Save a per-profile override to verify clearing template does NOT delete <id>.overrides.yaml.
	profOv := config.DefaultOverrides()
	profOv.PrependRules = []config.CustomRule{{ID: "r-keep", Enabled: true, Type: "DOMAIN", Payload: "keep-override.example", Target: "DIRECT"}}
	if err := svc.Store().SaveProfileOverrides(comp.ID, profOv); err != nil {
		t.Fatalf("SaveProfileOverrides failed: %v", err)
	}

	// 3. Save a custom template YAML on the composite profile.
	customTpl := "rules:\n  - \"DOMAIN,custom-tpl.example,DIRECT\"\n  - \"MATCH,🚀 节点选择\"\n"
	setTplBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"rawYaml":  customTpl,
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(setTplBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save composite template failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != customTpl {
		t.Fatalf("expected saved custom template, got %q", contentResp.Content)
	}
	rtBytes, _ := svc.Store().ReadRuntimeConfig()
	if !strings.Contains(string(rtBytes), "custom-tpl.example") || strings.Contains(string(rtBytes), "GEOSITE,cn,DIRECT") {
		t.Fatalf("runtime config should reflect custom template rules:\n%s", string(rtBytes))
	}

	// 4. Metadata-only update omitting rawYaml must preserve the saved template.
	renameBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置-改名",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(renameBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("metadata-only composite update failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != customTpl {
		t.Fatalf("omitting rawYaml must keep existing template, got %q", contentResp.Content)
	}

	// 5. Invalid template YAML must fail AND roll back the previous template on disk.
	invalidTplBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置-改名",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"rawYaml":  "rules: [unclosed",
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(invalidTplBody)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid composite template YAML, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != customTpl {
		t.Fatalf("failed template update must roll back old template, got %q", contentResp.Content)
	}

	// 6. Explicitly clearing template via rawYaml: "" must clear template, trigger hot reload,
	// regenerate default rules/groups, and keep per-profile overrides intact.
	reloadsBeforeClear := reloadCount
	clearBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置-改名",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"rawYaml":  "",
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(clearBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("clear composite template failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 reading cleared composite template, got %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != "" {
		t.Fatalf("expected cleared template content to be empty, got %q", contentResp.Content)
	}
	if reloadCount <= reloadsBeforeClear {
		t.Fatalf("expected Mihomo hot reload after clearing active composite template (before=%d, after=%d)", reloadsBeforeClear, reloadCount)
	}
	rtBytes, _ = svc.Store().ReadRuntimeConfig()
	var parsedRT struct {
		ProxyGroups []struct {
			Name string `yaml:"name"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(rtBytes, &parsedRT); err != nil {
		t.Fatalf("unmarshal runtime config failed: %v\n%s", err, string(rtBytes))
	}
	groupNames := map[string]bool{}
	for _, g := range parsedRT.ProxyGroups {
		groupNames[g.Name] = true
	}
	for _, wantGroup := range []string{"🚀 节点选择", "📦 源A", "📦 源B"} {
		if !groupNames[wantGroup] {
			t.Fatalf("expected auto-generated group %q after clearing template, got %+v", wantGroup, parsedRT.ProxyGroups)
		}
	}
	hasDefaultCNRule := false
	hasOverrideRule := false
	for _, rule := range parsedRT.Rules {
		if strings.Contains(rule, "custom-tpl.example") {
			t.Fatalf("cleared template rule still present in runtime config: %q", rule)
		}
		if rule == "GEOSITE,cn,DIRECT" {
			hasDefaultCNRule = true
		}
		if rule == "DOMAIN,keep-override.example,DIRECT" {
			hasOverrideRule = true
		}
	}
	if !hasDefaultCNRule {
		t.Fatalf("expected default GEOSITE,cn,DIRECT rule after clearing template, got %+v", parsedRT.Rules)
	}
	if !hasOverrideRule {
		t.Fatalf("per-profile isolated overrides were unexpectedly lost after clearing template, got %+v", parsedRT.Rules)
	}

	// 7. Re-set template then clear via whitespace-only rawYaml should also normalize to empty.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(setTplBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("re-set composite template failed: %d %s", rec.Code, rec.Body.String())
	}
	wsClearBody, _ := json.Marshal(map[string]any{
		"profile": map[string]any{
			"name":         "融合配置-改名",
			"type":         "composite",
			"sourceIds":    []string{srcA.ID, srcB.ID},
			"overrideMode": "isolated",
		},
		"rawYaml":  "   \n\t  ",
		"activate": false,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/glash/profiles/"+comp.ID, bytes.NewReader(wsClearBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("whitespace clear composite template failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/glash/profiles/"+comp.ID+"/content", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &contentResp)
	if contentResp.Content != "" {
		t.Fatalf("expected whitespace-cleared template to be empty, got %q", contentResp.Content)
	}
}
