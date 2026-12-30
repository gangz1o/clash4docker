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

const testSampleMihomoYAML = `mixed-port: 7892
allow-lan: true
mode: rule
proxies:
  - name: HK-01
    type: ss
    server: 1.2.3.4
    port: 443
    cipher: aes-128-gcm
    password: secret
  - name: JP-LowRate
    type: ss
    server: 5.6.7.8
    port: 443
    cipher: aes-128-gcm
    password: secret
proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - HK-01
      - JP-LowRate
      - DIRECT
  - name: LowRate
    type: select
    proxies:
      - JP-LowRate
      - DIRECT
rules:
  - DOMAIN-SUFFIX,google.com,PROXY
  - MATCH,PROXY
`

func setupMCPTestServer(t *testing.T) (*app.Service, http.Handler, string) {
	t.Helper()
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	cfgDir := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if err := svc.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap failed: %v", err)
	}
	t.Cleanup(func() { svc.Shutdown() })

	// Seed a local profile + runtime config and a subscription profile with secret token to test redaction.
	if err := svc.Store().WriteProfileContent("prof-local", []byte(testSampleMihomoYAML)); err != nil {
		t.Fatalf("WriteProfileContent failed: %v", err)
	}
	if err := svc.Store().WriteRuntimeConfig([]byte(testSampleMihomoYAML)); err != nil {
		t.Fatalf("WriteRuntimeConfig failed: %v", err)
	}
	if err := svc.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "prof-local",
		Items: []config.Profile{
			{ID: "prof-local", Name: "本地测试配置", Type: config.ProfileTypeLocal, LastStatus: "ok"},
			{ID: "prof-sub", Name: "私密机场", Type: config.ProfileTypeSubscription, URL: "https://airport.example.com/sub?token=SUPER_SECRET_TOKEN_999"},
		},
	}); err != nil {
		t.Fatalf("SaveProfiles failed: %v", err)
	}

	settings := config.DefaultSettings()
	settings.Initialized = true
	settings.Secret = "admin-panel-secret"
	settings.MCP = config.MCPSettings{
		Enabled:       false,
		AccessMode:    config.MCPAccessStandard,
		ExposePlugins: true,
	}
	if err := svc.Store().SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	srv := NewServer(svc)
	return svc, srv.Handler(), "admin-panel-secret"
}

func doMCPRequest(t *testing.T, handler http.Handler, method, token, sessionID, origin string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, "http://192.168.1.2:9090/mcp", rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestMCPAuthLifecyclePermissionsAndTools(t *testing.T) {
	svc, handler, adminSecret := setupMCPTestServer(t)

	// 1. Disabled by default -> 404.
	rec := doMCPRequest(t, handler, http.MethodPost, "any", "", "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when MCP disabled, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Enable MCP with blank token via UpdateSettings -> auto-generates dedicated glash_mcp_* token.
	st, err := svc.Store().LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings failed: %v", err)
	}
	st.MCP.Enabled = true
	st.MCP.Token = ""
	st.MCP.AccessMode = config.MCPAccessStandard
	if err := svc.UpdateSettings(context.Background(), st); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}
	saved, _ := svc.Store().LoadSettings()
	mcpToken := saved.MCP.Token
	if !strings.HasPrefix(mcpToken, "glash_mcp_") || len(mcpToken) < 30 {
		t.Fatalf("expected auto-generated glash_mcp_ token, got %q", mcpToken)
	}

	// 3. Security checks: admin secret must NOT work for /mcp; bad Origin must return 403.
	rec = doMCPRequest(t, handler, http.MethodPost, adminSecret, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when using admin panel secret on /mcp, got %d", rec.Code)
	}
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, "", "https://evil.example.org", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "ping",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Origin, got %d", rec.Code)
	}

	// 4. GET /mcp returns 405 with Allow header.
	rec = doMCPRequest(t, handler, http.MethodGet, mcpToken, "", "", nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET /mcp, got %d", rec.Code)
	}

	// 5. Initialize session + notifications/initialized.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, "", "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"clientInfo":      map[string]any{"name": "WorkBuddy", "version": "1.0"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize failed: %d %s", rec.Code, rec.Body.String())
	}
	sessionID := rec.Header().Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatal("expected Mcp-Session-Id header on initialize")
	}
	if !strings.Contains(rec.Body.String(), `"name":"glash"`) || !strings.Contains(rec.Body.String(), `"instructions"`) {
		t.Fatalf("unexpected initialize payload: %s", rec.Body.String())
	}

	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for notification, got %d", rec.Code)
	}

	// 6. Verify tools/list under standard mode excludes full-tier tools like glash_restart_core.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("tools/list failed: %d %s", rec.Code, rec.Body.String())
	}
	listBody := rec.Body.String()
	if !strings.Contains(listBody, `"glash_add_custom_rules"`) || !strings.Contains(listBody, `"glash_browse_rulesets"`) {
		t.Fatalf("expected standard tools in tools/list, got: %s", listBody)
	}
	if strings.Contains(listBody, `"glash_restart_core"`) {
		t.Fatalf("full-tier tool glash_restart_core should not appear in standard mode")
	}

	// 7. Calling full-tier tool directly must be blocked by permission guard.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "glash_restart_core", "arguments": map[string]any{}},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("expected isError:true for unauthorized full-tier tool call, got %d %s", rec.Code, rec.Body.String())
	}

	// 8. Verify subscription URL redaction in glash_list_profiles.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{"name": "glash_list_profiles", "arguments": map[string]any{}},
	})
	if strings.Contains(rec.Body.String(), "SUPER_SECRET_TOKEN_999") {
		t.Fatalf("subscription token leaked in glash_list_profiles: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "https://airport.example.com/***") {
		t.Fatalf("expected redacted URL in glash_list_profiles: %s", rec.Body.String())
	}

	// 9. PT site routing flow: reject unknown target, then add valid DIRECT + LowRate rules, then verify rule match.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name": "glash_add_custom_rules",
			"arguments": map[string]any{
				"rules": []map[string]any{
					{"type": "DOMAIN-SUFFIX", "payload": "m-team.cc", "target": "NON_EXISTENT_GROUP"},
				},
			},
		},
	})
	if !strings.Contains(rec.Body.String(), `"isError":true`) || !strings.Contains(rec.Body.String(), "LowRate") {
		t.Fatalf("expected invalid target error listing valid groups, got: %s", rec.Body.String())
	}

	// Add valid PT rules (note: unit test uses nonexistent mihomo bin, so validate runs basic YAML validation via dry_run=false? Wait: commitOverridesLocked calls mihomo -t unless skipped; let's verify behavior).
	// For this test without real mihomo binary, test browse_rulesets, prompts, resources, and token rotation first.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_browse_rulesets",
			"arguments": map[string]any{"source": "curated", "query": "openai"},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mcx_openai") {
		t.Fatalf("expected curated openai ruleset in browse result: %s", rec.Body.String())
	}

	// 10. Simulate rule match for google.com -> PROXY.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_simulate_rule_match",
			"arguments": map[string]any{"host": "www.google.com"},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PROXY") {
		t.Fatalf("expected rule match to hit PROXY: %s", rec.Body.String())
	}

	// 11. Prompts & Resources.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "prompts/get",
		"params": map[string]any{
			"name":      "route_pt_sites",
			"arguments": map[string]any{"domains": "m-team.cc, hdsky.me", "policy": "DIRECT"},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "m-team.cc") {
		t.Fatalf("prompts/get route_pt_sites failed: %s", rec.Body.String())
	}

	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "resources/read",
		"params": map[string]any{"uri": "glash://groups"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "LowRate") {
		t.Fatalf("resources/read glash://groups failed: %s", rec.Body.String())
	}

	// 12. DELETE /mcp invalidates session.
	rec = doMCPRequest(t, handler, http.MethodDelete, mcpToken, sessionID, "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on DELETE /mcp, got %d", rec.Code)
	}
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, sessionID, "", map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "ping",
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for deleted session ID, got %d", rec.Code)
	}

	// 13. Admin API: /api/glash/mcp/info and /api/glash/mcp/rotate-token.
	infoReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.2:9090/api/glash/mcp/info", nil)
	infoReq.Header.Set("Authorization", "Bearer "+adminSecret)
	infoRec := httptest.NewRecorder()
	handler.ServeHTTP(infoRec, infoReq)
	if infoRec.Code != http.StatusOK || !strings.Contains(infoRec.Body.String(), `"endpoint":"/mcp"`) || !strings.Contains(infoRec.Body.String(), `"http://192.168.1.2:9090/mcp"`) {
		t.Fatalf("GET /api/glash/mcp/info failed: %d %s", infoRec.Code, infoRec.Body.String())
	}

	rotReq := httptest.NewRequest(http.MethodPost, "/api/glash/mcp/rotate-token", nil)
	rotReq.Header.Set("Authorization", "Bearer "+adminSecret)
	rotRec := httptest.NewRecorder()
	handler.ServeHTTP(rotRec, rotReq)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("POST /api/glash/mcp/rotate-token failed: %d %s", rotRec.Code, rotRec.Body.String())
	}
	var rotResp struct {
		MCP config.MCPSettings `json:"mcp"`
	}
	if err := json.Unmarshal(rotRec.Body.Bytes(), &rotResp); err != nil {
		t.Fatalf("decode rotate response: %v", err)
	}
	if rotResp.MCP.Token == "" || rotResp.MCP.Token == mcpToken {
		t.Fatalf("expected new rotated MCP token, got %q", rotResp.MCP.Token)
	}

	// Old token must fail immediately; new token must succeed.
	rec = doMCPRequest(t, handler, http.MethodPost, mcpToken, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "ping",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with old rotated token, got %d", rec.Code)
	}
	rec = doMCPRequest(t, handler, http.MethodPost, rotResp.MCP.Token, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 12, "method": "ping",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with new rotated token, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestMCPAtomicRuleAndRuleSetMutations(t *testing.T) {
	// Test atomic rule & ruleset mutations, proxy selection, and snapshot rollback end-to-end
	// with a mock Mihomo controller + fake binary that passes `-t`.
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	selectedNode := "HK-01"
	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/version":
			_, _ = w.Write([]byte(`{"version":"v1.19.33","meta":true}`))
		case r.URL.Path == "/configs" && (r.Method == http.MethodPut || r.Method == http.MethodPatch):
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/proxies" && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"proxies": map[string]any{
					"PROXY":      map[string]any{"name": "PROXY", "type": "Selector", "now": selectedNode, "all": []string{"HK-01", "JP-LowRate", "DIRECT"}, "alive": true},
					"LowRate":    map[string]any{"name": "LowRate", "type": "Selector", "now": "JP-LowRate", "all": []string{"JP-LowRate", "DIRECT"}, "alive": true},
					"HK-01":      map[string]any{"name": "HK-01", "type": "Shadowsocks", "alive": true},
					"JP-LowRate": map[string]any{"name": "JP-LowRate", "type": "Shadowsocks", "alive": true},
				},
			})
		case r.URL.Path == "/proxies/PROXY" && r.Method == http.MethodPut:
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			selectedNode = body.Name
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/dns/query":
			_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"name":"kp.m-team.cc","type":1,"TTL":60,"data":"104.21.1.2"}]}`))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockCtl.Close()

	cfgDir := t.TempDir()
	fakeBin := cfgDir + "/fake-mihomo"
	fakeScript := "#!/bin/sh\nfor arg in \"$@\"; do\n  if [ \"$arg\" = \"-t\" ]; then exit 0; fi\ndone\ntrap 'exit 0' TERM INT\nwhile true; do sleep 1; done\n"
	if err := config.WriteFileAtomic(fakeBin, []byte(fakeScript), 0o755); err != nil {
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

	if err := svc.Store().WriteProfileContent("prof-local", []byte(testSampleMihomoYAML)); err != nil {
		t.Fatalf("WriteProfileContent failed: %v", err)
	}
	if err := svc.Store().WriteRuntimeConfig([]byte(testSampleMihomoYAML)); err != nil {
		t.Fatalf("WriteRuntimeConfig failed: %v", err)
	}
	if err := svc.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "prof-local",
		Items:    []config.Profile{{ID: "prof-local", Name: "本地测试", Type: config.ProfileTypeLocal, LastStatus: "ok"}},
	}); err != nil {
		t.Fatalf("SaveProfiles failed: %v", err)
	}

	st := config.DefaultSettings()
	st.Initialized = true
	st.MCP = config.MCPSettings{
		Enabled:       true,
		Token:         "glash_mcp_testtoken1234567890",
		AccessMode:    config.MCPAccessStandard,
		ExposePlugins: true,
	}
	if err := svc.Store().SaveSettings(st); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	handler := NewServer(svc).Handler()
	tok := st.MCP.Token

	// 1. Dry-run add PT rules -> validates without saving.
	rec := doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{
			"name": "glash_add_custom_rules",
			"arguments": map[string]any{
				"dry_run": true,
				"rules": []map[string]any{
					{"type": "DOMAIN-SUFFIX", "payload": "m-team.cc", "target": "DIRECT", "comment": "PT直连"},
				},
			},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("dry_run add rules failed: %d %s", rec.Code, rec.Body.String())
	}
	ov, _ := svc.GetOverrides("")
	if len(ov.PrependRules) != 0 {
		t.Fatalf("expected 0 rules persisted after dry_run, got %d", len(ov.PrependRules))
	}

	// 2. Real add PT rules (DIRECT + LowRate) and verify rule match hits DIRECT!
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name": "glash_add_custom_rules",
			"arguments": map[string]any{
				"rules": []map[string]any{
					{"type": "DOMAIN-SUFFIX", "payload": "m-team.cc", "target": "DIRECT", "comment": "PT直连"},
					{"type": "DOMAIN-SUFFIX", "payload": "hdsky.me", "target": "LowRate", "comment": "PT低倍率"},
				},
			},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("add rules failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_simulate_rule_match",
			"arguments": map[string]any{"host": "kp.m-team.cc"},
		},
	})
	if !strings.Contains(rec.Body.String(), "DIRECT") || !strings.Contains(rec.Body.String(), "m-team.cc") {
		t.Fatalf("expected kp.m-team.cc to match DIRECT rule, got: %s", rec.Body.String())
	}

	// 3. Bind external ruleset + remove it atomically without touching PT rules.
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "glash_bind_ruleset",
			"arguments": map[string]any{
				"name":     "mcx_openai",
				"url":      "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/openai.mrs",
				"target":   "PROXY",
				"behavior": "domain",
				"format":   "mrs",
				"source":   "metacubex",
				"comment":  "OpenAI 分流",
			},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("bind ruleset failed: %d %s", rec.Code, rec.Body.String())
	}
	ov, _ = svc.GetOverrides("")
	if len(ov.RuleSets) != 1 || len(ov.PrependRules) != 2 {
		t.Fatalf("expected 1 ruleset and 2 prepend rules, got %d / %d", len(ov.RuleSets), len(ov.PrependRules))
	}

	// 4. Manage (remove) one custom rule by payload and remove ruleset by name.
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_manage_custom_rules",
			"arguments": map[string]any{"payloads": []string{"hdsky.me"}, "action": "remove"},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("manage custom rules failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_manage_ruleset",
			"arguments": map[string]any{"id_or_name": "mcx_openai", "action": "remove"},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("manage ruleset failed: %d %s", rec.Code, rec.Body.String())
	}
	ov, _ = svc.GetOverrides("")
	if len(ov.RuleSets) != 0 || len(ov.PrependRules) != 1 || ov.PrependRules[0].Payload != "m-team.cc" {
		t.Fatalf("unexpected final overrides state: %+v", ov)
	}

	// 5. Switch proxy node and verify live DNS query.
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_select_proxy",
			"arguments": map[string]any{"group": "PROXY", "node": "JP-LowRate"},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) || selectedNode != "JP-LowRate" {
		t.Fatalf("select proxy failed: %d %s (selected=%s)", rec.Code, rec.Body.String(), selectedNode)
	}

	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_query_dns",
			"arguments": map[string]any{"name": "kp.m-team.cc", "type": "A"},
		},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "104.21.1.2") {
		t.Fatalf("query dns failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Verify snapshots exist and rollback works.
	snaps, err := svc.Store().ListSnapshots()
	if err != nil || len(snaps) == 0 {
		t.Fatalf("expected snapshots after mutations, got %d err=%v", len(snaps), err)
	}
	rec = doMCPRequest(t, handler, http.MethodPost, tok, "", "", map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "tools/call",
		"params": map[string]any{
			"name":      "glash_rollback_snapshot",
			"arguments": map[string]any{"snapshot_id": snaps[len(snaps)-1].ID},
		},
	})
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("rollback snapshot failed: %d %s", rec.Code, rec.Body.String())
	}
}
