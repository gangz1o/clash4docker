package compiler

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestCompileHomeGatewayListenersSubRulesAndTailscaleCoexist(t *testing.T) {
	dir := t.TempDir()
	baseYAML := []byte(`
mixed-port: 7892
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
tun:
  enable: true
  stack: mixed
  auto-route: true
rules:
  - MATCH,Proxy
`)

	homeCfg, err := config.NormalizeAndValidateHomeConfig(config.HomeGatewayConfig{
		Endpoints: []config.HomeEndpoint{
			{
				ID:           "home-snell",
				Name:         "Home-Snell",
				Enabled:      true,
				Protocol:     config.HomeProtocolSnell,
				Listen:       "::",
				Port:         10815,
				RouteMode:    config.HomeRouteLANOnly,
				AllowedLANs:  []string{"192.168.50.0/24", "fd00::/8"},
				SnellVersion: 4,
				UDP:          true,
			},
			{
				ID:        "home-ss",
				Name:      "Home-SS",
				Enabled:   true,
				Protocol:  config.HomeProtocolShadowsocks,
				Port:      10816,
				RouteMode: config.HomeRouteHomeDirect,
				Cipher:    "2022-blake3-aes-128-gcm",
				UDP:       true,
			},
			{
				ID:        "home-vless",
				Name:      "Home-VLESS",
				Enabled:   true,
				Protocol:  config.HomeProtocolVLESS,
				Port:      10817,
				RouteMode: config.HomeRouteFullRules,
			},
			{
				ID:          "home-hy2",
				Name:        "Home-Hy2",
				Enabled:     true,
				Protocol:    config.HomeProtocolHysteria2,
				Port:        18443,
				RouteMode:   config.HomeRouteCustomGroup,
				TargetGroup: "Proxy",
				Hy2Obfs:     "salamander",
				Hy2UpMbps:   100,
				Hy2DownMbps: 500,
			},
			{
				ID:       "home-disabled",
				Name:     "Disabled",
				Enabled:  false,
				Protocol: config.HomeProtocolSnell,
				Port:     10899,
			},
		},
		Tailscale: config.HomeTailscaleConfig{
			CoexistGuard: true,
			DirectRules:  true,
			ControlURL:   "https://hs.example.com",
		},
	}, nil)
	if err != nil {
		t.Fatalf("normalize home config: %v", err)
	}

	c := New()
	settings := config.DefaultSettings()
	settings.TUN.Managed = true
	settings.TUN.Enable = true
	compiled, err := c.Compile(context.Background(), baseYAML, settings, config.DefaultOverrides(), Options{
		EnsureDefaults:      true,
		ConfigDir:           dir,
		SkipMihomoTest:      true,
		RoutingMark:         255,
		EnableProbeListener: true,
		ProbePort:           17899,
		HomeGateway:         &homeCfg,
	})
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(compiled, &parsed); err != nil {
		t.Fatalf("unmarshal compiled yaml: %v", err)
	}

	listeners, ok := parsed["listeners"].([]any)
	if !ok || len(listeners) != 5 { // 4 enabled home listeners + 1 probe listener
		t.Fatalf("expected 5 listeners, got %d (%+v)", len(listeners), parsed["listeners"])
	}

	byName := map[string]map[string]any{}
	for _, raw := range listeners {
		m := raw.(map[string]any)
		byName[m["name"].(string)] = m
	}

	snell := byName[HomeListenerPrefix+"home-snell"]
	if snell == nil || snell["type"] != "snell" || snell["rule"] != HomeSubRulePrefix+"home-snell" || snell["routing-mark"] != 255 {
		t.Fatalf("unexpected snell listener: %+v", snell)
	}
	ss := byName[HomeListenerPrefix+"home-ss"]
	if ss == nil || ss["proxy"] != "DIRECT" || ss["cipher"] != "2022-blake3-aes-128-gcm" {
		t.Fatalf("unexpected ss listener: %+v", ss)
	}
	vless := byName[HomeListenerPrefix+"home-vless"]
	if vless == nil || vless["reality-config"] == nil {
		t.Fatalf("unexpected vless listener: %+v", vless)
	}
	if _, hasRule := vless["rule"]; hasRule {
		t.Fatalf("full_rules listener should not set rule")
	}
	if _, hasProxy := vless["proxy"]; hasProxy {
		t.Fatalf("full_rules listener should not set proxy")
	}
	hy2 := byName[HomeListenerPrefix+"home-hy2"]
	if hy2 == nil || hy2["proxy"] != "Proxy" || hy2["obfs"] != "salamander" {
		t.Fatalf("unexpected hy2 listener: %+v", hy2)
	}
	certPath := filepath.Join(dir, "glash", "home", "certs", "home-hy2.crt")
	if _, err := os.Stat(certPath); err != nil {
		t.Fatalf("expected materialized hy2 cert at %s: %v", certPath, err)
	}

	// Verify sub-rules
	subRules, ok := parsed["sub-rules"].(map[string]any)
	if !ok {
		t.Fatalf("missing sub-rules")
	}
	lanRules, ok := subRules[HomeSubRulePrefix+"home-snell"].([]any)
	if !ok || len(lanRules) < 3 {
		t.Fatalf("unexpected lan sub-rules: %+v", subRules)
	}
	if lanRules[0] != "IP-CIDR,192.168.50.0/24,DIRECT,no-resolve" || lanRules[1] != "IP-CIDR6,fd00::/8,DIRECT,no-resolve" {
		t.Fatalf("unexpected lan CIDR sub-rules: %+v", lanRules)
	}
	if lanRules[len(lanRules)-1] != "MATCH,REJECT" {
		t.Fatalf("expected final MATCH,REJECT in lan sub-rules, got %v", lanRules[len(lanRules)-1])
	}

	// Verify Tailscale coexistence guards
	yamlStr := string(compiled)
	for _, want := range []string{
		"+.ts.net",
		"hs.example.com",
		"100.64.0.0/10",
		"fd7a:115c:a1e0::/48",
		"tailscale0",
		"IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
		"DOMAIN,hs.example.com,DIRECT",
	} {
		if !strings.Contains(yamlStr, want) {
			t.Fatalf("expected compiled YAML to contain Tailscale coexist entry %q", want)
		}
	}
}
