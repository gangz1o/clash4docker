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
	"github.com/gangz1o/clash4docker/internal/home"
)

func newHomeTestServer(t *testing.T) (*Server, *app.Service) {
	t.Helper()
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	cfgDir := t.TempDir()
	baseYAML := `mixed-port: 7892
proxies:
  - name: HK-01
    type: ss
    server: 1.2.3.4
    port: 443
    cipher: aes-128-gcm
    password: pass
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - HK-01
      - DIRECT
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-filter:
    - "*.lan"
rules:
  - MATCH,Proxy
`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(baseYAML), 0o600); err != nil {
		t.Fatalf("write base config: %v", err)
	}
	// Provide a stub executable script that succeeds for `mihomo -t` and exits cleanly for start.
	fakeMihomo := filepath.Join(cfgDir, "fake-mihomo.sh")
	if err := os.WriteFile(fakeMihomo, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake mihomo: %v", err)
	}
	svc, err := app.NewService(app.Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo-for-unit-test",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	_ = svc.Bootstrap(context.Background())
	t.Cleanup(func() { svc.Shutdown() })
	return NewServer(svc), svc
}

func TestHomeGatewayAPIFullFlow(t *testing.T) {
	srv, _ := newHomeTestServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Initial GET returns empty endpoints and healthy structure
	resp, err := http.Get(ts.URL + "/api/glash/home")
	if err != nil {
		t.Fatalf("GET /api/glash/home: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var initSt app.HomeGatewayStatus
	if err := json.NewDecoder(resp.Body).Decode(&initSt); err != nil {
		t.Fatalf("decode init home status: %v", err)
	}
	_ = resp.Body.Close()
	if len(initSt.Config.Endpoints) != 0 {
		t.Fatalf("expected 0 initial endpoints, got %d", len(initSt.Config.Endpoints))
	}

	// 2. Create Snell endpoint via POST /api/glash/home/endpoints
	// Note: since Mihomo binary is nonexistent in unit test, Start fails if profile is active & Mihomo stopped;
	// verify our active profile compilation via /api/glash/home when profile has no running core OR skip core start cleanly.
	createBody, _ := json.Marshal(config.HomeEndpoint{
		Name:        "家里Snell",
		Enabled:     false, // create disabled first to test CRUD independent of core start
		Protocol:    config.HomeProtocolSnell,
		Port:        10815,
		RouteMode:   config.HomeRouteLANOnly,
		AllowedLANs: []string{"192.168.10.0/24"},
		UDP:         true,
	})
	resp, err = http.Post(ts.URL+"/api/glash/home/endpoints", "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatalf("POST endpoint: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on create endpoint, got %d", resp.StatusCode)
	}
	var afterCreate app.HomeGatewayStatus
	_ = json.NewDecoder(resp.Body).Decode(&afterCreate)
	_ = resp.Body.Close()
	if len(afterCreate.Config.Endpoints) != 1 {
		t.Fatalf("expected 1 endpoint, got %d", len(afterCreate.Config.Endpoints))
	}
	ep := afterCreate.Config.Endpoints[0]
	if ep.PSK == "" {
		t.Fatalf("expected auto-generated PSK")
	}

	// 3. Export endpoint for DDNS host
	expResp, err := http.Get(ts.URL + "/api/glash/home/export?id=" + ep.ID + "&channel=ddns&host=home.example.com")
	if err != nil {
		t.Fatalf("GET export: %v", err)
	}
	var bundle home.ExportBundle
	_ = json.NewDecoder(expResp.Body).Decode(&bundle)
	_ = expResp.Body.Close()
	if !strings.Contains(bundle.SurgeLine, "snell, home.example.com, 10815") {
		t.Fatalf("unexpected exported SurgeLine: %s", bundle.SurgeLine)
	}

	// 4. Rotate relay token (control-plane only, no Mihomo reload)
	rotRelayResp, err := http.Post(ts.URL+"/api/glash/home/relay/rotate-token", "application/json", nil)
	if err != nil || rotRelayResp.StatusCode != http.StatusOK {
		t.Fatalf("rotate relay token failed: %v %v", err, rotRelayResp)
	}
	var afterRelayRot app.HomeGatewayStatus
	_ = json.NewDecoder(rotRelayResp.Body).Decode(&afterRelayRot)
	_ = rotRelayResp.Body.Close()
	if !strings.HasPrefix(afterRelayRot.Config.Relay.Token, "glr_") {
		t.Fatalf("expected glr_ relay token, got %q", afterRelayRot.Config.Relay.Token)
	}

	// 5. Save PublicHost (control-plane only, no Mihomo reload)
	nextCfg := afterRelayRot.Config
	nextCfg.PublicHost = "home.example.com"
	putBody, _ := json.Marshal(nextCfg)
	putReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/glash/home", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil || putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/glash/home failed: %v %v", err, putResp)
	}
	_ = putResp.Body.Close()

	// 6. Verify MCP info snapshot includes the new Home Gateway tools
	mcpResp, err := http.Get(ts.URL + "/api/glash/mcp/info")
	if err != nil || mcpResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/glash/mcp/info failed: %v %v", err, mcpResp)
	}
	var mcpInfo struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	_ = json.NewDecoder(mcpResp.Body).Decode(&mcpInfo)
	_ = mcpResp.Body.Close()
	foundHomeMCP := false
	for _, tool := range mcpInfo.Tools {
		if tool.Name == "glash_get_home_gateway" {
			foundHomeMCP = true
			break
		}
	}
	if !foundHomeMCP {
		t.Fatalf("expected glash_get_home_gateway in MCP tool list, got %+v", mcpInfo.Tools)
	}

	// 7. Delete endpoint
	delBody, _ := json.Marshal(map[string]string{"id": ep.ID})
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/glash/home/endpoints", bytes.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/json")
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete endpoint failed: err=%v resp=%v", err, delResp)
	}
	_ = delResp.Body.Close()
}
