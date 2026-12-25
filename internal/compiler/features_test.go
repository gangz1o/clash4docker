package compiler

import (
	"context"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestIncrementalListMergeSnifferTunAndSmart(t *testing.T) {
	base := []byte(`
mixed-port: 7892
dns:
  enable: true
  fake-ip-filter:
    - "*.lan"
proxies:
  - name: JP-1
    type: socks5
    server: 1.1.1.1
    port: 1080
proxy-groups:
  - name: SMART-G
    type: smart
    proxies:
      - JP-1
rules:
  - MATCH,SMART-G
`)
	settings := config.DefaultSettings()
	settings.Ports.RedirPort = 7893
	settings.Ports.TProxyPort = 7894
	settings.TUN.Managed = true
	settings.TUN.Enable = true
	settings.TUN.Device = "glash0"
	settings.TUN.RouteExcludeAddress = []string{"100.64.0.0/10"}
	settings.TUN.ExcludeInterface = []string{"docker0"}
	settings.Sniffer.Override = true
	settings.Sniffer.Enable = true
	settings.Smart.Override = true
	settings.Smart.UseLightGBM = true
	settings.Smart.Strategy = "sticky-sessions"

	overrides := config.DefaultOverrides()
	overrides.YAMLOverride = `
dns:
  +fake-ip-filter:
    - "first.local"
  fake-ip-filter+:
    - "last.local"
`
	c := New()
	out, err := c.Compile(context.Background(), base, settings, overrides, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		"redir-port: 7893",
		"tproxy-port: 7894",
		"device: glash0",
		"100.64.0.0/10",
		"docker0",
		"sniffer:",
		"force-dns-mapping: true",
		"uselightgbm: true",
		"strategy: sticky-sessions",
		"first.local",
		"*.lan",
		"last.local",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("compiled YAML missing %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "first.local") > strings.Index(text, "*.lan") ||
		strings.Index(text, "*.lan") > strings.Index(text, "last.local") {
		t.Fatalf("unexpected incremental list merge order:\n%s", text)
	}
}

func TestCompositeMergeAndRuleMatch(t *testing.T) {
	srcA := CompositeSource{
		ID:   "a",
		Name: "机场A",
		YAML: []byte("proxies:\n  - name: HK-01\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n"),
	}
	srcB := CompositeSource{
		ID:   "b",
		Name: "机场B",
		YAML: []byte("proxies:\n  - name: HK-01\n    type: socks5\n    server: 2.2.2.2\n    port: 1080\n"),
	}
	merged, err := MergeCompositeProfiles([]CompositeSource{srcA, srcB}, nil)
	if err != nil {
		t.Fatalf("MergeCompositeProfiles failed: %v", err)
	}
	text := string(merged)
	if !strings.Contains(text, "HK-01") || !strings.Contains(text, "[机场B] HK-01") {
		t.Fatalf("expected deduplicated proxy names in composite YAML:\n%s", text)
	}
	var doc struct {
		ProxyGroups []struct {
			Name string `yaml:"name"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(merged, &doc); err != nil {
		t.Fatalf("unmarshal composite YAML failed: %v", err)
	}
	groupNames := map[string]bool{}
	for _, g := range doc.ProxyGroups {
		groupNames[g.Name] = true
	}
	if !groupNames["🚀 节点选择"] || !groupNames["📦 机场A"] || !groupNames["📦 机场B"] {
		t.Fatalf("expected auto-synthesized groups, got %+v", groupNames)
	}

	res, err := SimulateRuleMatch(merged, RuleMatchInput{Host: "example.com", IP: "192.168.1.2"}, nil)
	if err != nil {
		t.Fatalf("SimulateRuleMatch failed: %v", err)
	}
	if !res.Matched || res.Target != "DIRECT" || res.RuleType != "IP-CIDR" {
		t.Fatalf("expected private IP CIDR match to DIRECT, got %+v", res)
	}

	// Verify composite default rules include GEOSITE,cn,DIRECT and GEOIP,CN,DIRECT,no-resolve.
	if !strings.Contains(text, "GEOSITE,cn,DIRECT") || !strings.Contains(text, "GEOIP,CN,DIRECT,no-resolve") {
		t.Fatalf("expected GEOSITE,cn,DIRECT and GEOIP,CN,DIRECT,no-resolve in composite defaults:\n%s", text)
	}
	// Verify SimulateRuleMatch warns when skipping GEOSITE/GEOIP before hitting MATCH.
	resGeo, err := SimulateRuleMatch(merged, RuleMatchInput{Host: "www.baidu.com"}, nil)
	if err != nil {
		t.Fatalf("SimulateRuleMatch baidu failed: %v", err)
	}
	if !resGeo.Matched || resGeo.RuleType != "MATCH" || !strings.Contains(resGeo.Note, "GEOSITE,cn,DIRECT") {
		t.Fatalf("expected MATCH with skipped Geo warning in Note, got %+v", resGeo)
	}
}

func TestMergedYAMLOverridesProfileDefaultsNoResolveAndIncrementalGroups(t *testing.T) {
	base := []byte(`
proxies:
  - name: HK-1
    type: socks5
    server: 1.1.1.1
    port: 1080
proxy-groups:
  - name: Main
    type: select
    proxies:
      - HK-1
rules:
  - MATCH,Main
`)
	ov := config.DefaultOverrides()
	ov.PrependRules = []config.CustomRule{
		{ID: "r1", Enabled: true, Type: "IP-CIDR", Payload: "8.8.8.0/24", Target: "DIRECT", NoResolve: true},
	}
	ov.RuleSets = []config.RuleSetBinding{
		{ID: "rs1", Name: "国内直连", Behavior: "classical", URL: "https://example.com/cn.yaml", Target: "DIRECT", NoResolve: true, Enabled: true},
		{ID: "rs2", Name: "国外代理", Behavior: "classical", URL: "https://example.com/proxy.yaml", Target: "Main", NoResolve: true, Enabled: true},
	}
	ov.ProxyPatches["Custom-1"] = "name: Custom-1\ntype: socks5\nserver: 2.2.2.2\nport: 1080\n"
	ov.GroupMemberAdds["Main"] = []string{"Custom-1", "NonExistent-Stale-Node"}
	// Duplicate top-level key `dns:` across global + profile YAML overrides must NOT error!
	ov.YAMLOverride = "dns:\n  enable: true\n  prefer-h3: false\n+proxies:\n  - name: HK-1\n    type: socks5\n    server: 9.9.9.9\n    port: 1080\n"
	ov.ExtraYAMLOverrides = []string{"dns:\n  use-hosts: false\n"}

	c := New()
	out, err := c.Compile(context.Background(), base, config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	text := string(out)
	for _, want := range []string{
		"allow-lan: true",
		"store-selected: true",
		"store-fake-ip: true",
		"IP-CIDR,8.8.8.0/24,DIRECT,no-resolve",
		"prefer-h3: false",
		"use-hosts: false",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected %q in compiled YAML:\n%s", want, text)
		}
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	// Chinese rule-set names must not collide!
	providers := parsed["rule-providers"].(map[string]any)
	if len(providers) != 2 {
		t.Fatalf("expected 2 distinct providers for Chinese names, got %+v", providers)
	}
	// +proxies with duplicate name HK-1 must deduplicate (1x HK-1 + 1x Custom-1 = 2 proxies).
	proxies := parsed["proxies"].([]any)
	if len(proxies) != 2 {
		t.Fatalf("expected 2 deduplicated proxies, got %d: %+v", len(proxies), proxies)
	}
	// Incremental group add adds Custom-1 and skips NonExistent-Stale-Node!
	groups := parsed["proxy-groups"].([]any)
	mainMembers := groups[0].(map[string]any)["proxies"].([]any)
	if len(mainMembers) != 2 || mainMembers[0] != "HK-1" || mainMembers[1] != "Custom-1" {
		t.Fatalf("unexpected Main group members: %+v", mainMembers)
	}
}
