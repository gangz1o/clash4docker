package compiler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestApplyProxyChainsTwoHopThreeHopAndIsolation(t *testing.T) {
	baseYAML := []byte(`
mixed-port: 7892
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
    udp: true
  - name: US-Landing
    type: socks5
    server: 198.51.100.10
    port: 1080
    udp: true
proxy-groups:
  - name: 🚀 节点选择
    type: select
    proxies:
      - HK-Group
      - HK-01
  - name: HK-Group
    type: url-test
    url: https://www.gstatic.com/generate_204
    interval: 300
    proxies:
      - HK-01
rules:
  - MATCH,🚀 节点选择
`)

	selfBuiltYAML := []byte(`
proxies:
  - name: WARP-Exit
    type: wireguard
    server: engage.cloudflareclient.com
    port: 2408
    ip: 172.16.0.2/32
    private-key: priv
    public-key: pub
    udp: true
`)

	loader := func(pid, nodeName string) (*yaml.Node, error) {
		if pid == "prof-self" {
			return ExtractNamedProxyFromYAML(selfBuiltYAML, nodeName)
		}
		return nil, nil
	}

	ov := config.DefaultOverrides()
	ov.Chains = []config.ProxyChain{
		{
			ID:      "c1",
			Name:    "美国住宅出口",
			Enabled: true,
			Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "HK-Group"},
			Relay:   config.ChainHop{Mode: config.ChainHopNone},
			Exit: config.ChainHop{
				Mode: config.ChainHopResidential,
				Residential: &config.ResidentialProxySpec{
					Protocol: "socks5",
					Server:   "203.0.113.8",
					Port:     1080,
					Username: "u1",
					Password: "p1",
				},
			},
			AddToGroups: []string{"🚀 节点选择"},
		},
		{
			ID:      "c2",
			Name:    "三跳WARP落地",
			Enabled: true,
			Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "HK-01"},
			Relay:   config.ChainHop{Mode: config.ChainHopExisting, Target: "US-Landing"},
			Exit:    config.ChainHop{Mode: config.ChainHopProfileNode, ProfileID: "prof-self", NodeName: "WARP-Exit"},
			AddToGroups: []string{"🚀 节点选择"},
		},
	}

	c := New()
	compiled, err := c.Compile(context.Background(), baseYAML, config.DefaultSettings(), ov, Options{
		EnsureDefaults:    true,
		SkipMihomoTest:    true,
		ProfileNodeLoader: loader,
		StrictChains:      true,
	})
	if err != nil {
		t.Fatalf("Compile with chains failed: %v", err)
	}

	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
		Groups  []struct {
			Name    string   `yaml:"name"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(compiled, &parsed); err != nil {
		t.Fatalf("unmarshal compiled YAML: %v", err)
	}

	byName := map[string]map[string]any{}
	for _, p := range parsed.Proxies {
		byName[p["name"].(string)] = p
	}

	// 1. Original US-Landing must remain untouched (no dialer-proxy mutation).
	if _, mutated := byName["US-Landing"]["dialer-proxy"]; mutated {
		t.Fatalf("original node US-Landing should NOT be mutated: %#v", byName["US-Landing"])
	}

	// 2. Two-hop chain exit points dialer-proxy to strategy group HK-Group.
	c1Exit := byName["美国住宅出口"]
	if c1Exit == nil || c1Exit["dialer-proxy"] != "HK-Group" || c1Exit["server"] != "203.0.113.8" {
		t.Fatalf("unexpected c1 exit node: %#v", c1Exit)
	}

	// 3. Three-hop chain: WARP exit -> internal relay -> HK-01.
	c2Relay := byName[ChainInternalPrefix+"三跳WARP落地 · 中转"]
	c2Exit := byName["三跳WARP落地"]
	if c2Relay == nil || c2Relay["dialer-proxy"] != "HK-01" {
		t.Fatalf("unexpected c2 relay node: %#v", c2Relay)
	}
	if c2Exit == nil || c2Exit["dialer-proxy"] != ChainInternalPrefix+"三跳WARP落地 · 中转" || c2Exit["type"] != "wireguard" {
		t.Fatalf("unexpected c2 exit node: %#v", c2Exit)
	}

	// 4. Both chain exits attached to 🚀 节点选择.
	foundMain := false
	for _, g := range parsed.Groups {
		if g.Name == "🚀 节点选择" {
			foundMain = true
			joined := strings.Join(g.Proxies, ",")
			if !strings.Contains(joined, "美国住宅出口") || !strings.Contains(joined, "三跳WARP落地") {
				t.Fatalf("expected both chains in main group, got %v", g.Proxies)
			}
		}
	}
	if !foundMain {
		t.Fatalf("main group not found")
	}

	// 5. Inventory marks exit vs internal chain nodes properly.
	inv, err := ExtractInventory(compiled, ov)
	if err != nil {
		t.Fatalf("ExtractInventory failed: %v", err)
	}
	roleByName := map[string]string{}
	for _, p := range inv.Proxies {
		roleByName[p.Name] = p.ChainRole
	}
	if roleByName["美国住宅出口"] != "exit" || roleByName["三跳WARP落地"] != "exit" {
		t.Fatalf("expected exit chainRole, got %+v", roleByName)
	}
	if roleByName[ChainInternalPrefix+"三跳WARP落地 · 中转"] != "internal" {
		t.Fatalf("expected internal chainRole for relay node, got %+v", roleByName)
	}
}

func TestProxyChainsStrictRejectionAndGracefulDegradation(t *testing.T) {
	baseYAML := []byte(`
mixed-port: 7892
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
proxy-groups:
  - name: Main
    type: select
    proxies:
      - HK-01
rules:
  - MATCH,Main
`)

	// Strategy group used as exit must be rejected in strict mode.
	badGroupExit := config.DefaultOverrides()
	badGroupExit.Chains = []config.ProxyChain{{
		ID:      "bad-1",
		Name:    "错误出口链",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "HK-01"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit:    config.ChainHop{Mode: config.ChainHopExisting, Target: "Main"},
	}}
	if _, err := New().Compile(context.Background(), baseYAML, config.DefaultSettings(), badGroupExit, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		StrictChains:   true,
	}); err == nil || !strings.Contains(err.Error(), "仅可用作入口") {
		t.Fatalf("expected strict rejection when group used as exit, got: %v", err)
	}

	// Missing entry node during subscription refresh (StrictChains=false) must NOT fail compile,
	// and InspectProxyChains reports degraded status with clear issue.
	staleEntry := config.DefaultOverrides()
	staleEntry.Chains = []config.ProxyChain{{
		ID:      "stale-1",
		Name:    "失效入口链",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "Deleted-Airport-Node"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit:    config.ChainHop{Mode: config.ChainHopURI, RawURI: "socks5://user:pass@1.2.3.4:1080#Home"},
	}}
	if _, err := New().Compile(context.Background(), baseYAML, config.DefaultSettings(), staleEntry, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		StrictChains:   false,
	}); err != nil {
		t.Fatalf("expected graceful degradation on StrictChains=false, got error: %v", err)
	}
	statuses := InspectProxyChains(baseYAML, staleEntry, nil)
	if len(statuses) != 1 || statuses[0].Status != "degraded" || !strings.Contains(statuses[0].Issue, "Deleted-Airport-Node") {
		t.Fatalf("expected degraded status with missing node message, got %+v", statuses)
	}

	// Nil node returned by ProfileNodeLoader must return clean error instead of panicking.
	nilLoader := func(string, string) (*yaml.Node, error) { return nil, nil }
	nilProfileChain := config.DefaultOverrides()
	nilProfileChain.Chains = []config.ProxyChain{{
		ID:      "nil-1",
		Name:    "空加载链",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "HK-01"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit:    config.ChainHop{Mode: config.ChainHopProfileNode, ProfileID: "missing", NodeName: "ghost"},
	}}
	if _, err := New().Compile(context.Background(), baseYAML, config.DefaultSettings(), nilProfileChain, Options{
		EnsureDefaults:    true,
		SkipMihomoTest:    true,
		ProfileNodeLoader: nilLoader,
		StrictChains:      true,
	}); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("expected clean error on nil loader result, got: %v", err)
	}
}

func TestProxyChainsWithPluginGeneratedStrategyGroups(t *testing.T) {
	// Base subscription uses legacy group names that do NOT include 🚀 节点选择 or 🤖 AI 服务.
	baseYAML := []byte(`
mixed-port: 7892
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
    udp: true
  - name: US-01
    type: ss
    server: us.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
    udp: true
proxy-groups:
  - name: LegacyProxy
    type: select
    proxies:
      - HK-01
      - US-01
rules:
  - MATCH,LegacyProxy
`)

	// Simulate region-auto-routing compile plugin regenerating proxy-groups from config.proxies.
	regionPlugin := PluginCompileEntry{
		ID:      "region-auto-routing",
		Name:    "Region Auto Routing",
		Version: "1.0.0",
		Run: func(_ context.Context, cfgJSON []byte, _ string) ([]byte, []string, error) {
			var doc map[string]any
			if err := json.Unmarshal(cfgJSON, &doc); err != nil {
				return nil, nil, err
			}
			rawProxies, _ := doc["proxies"].([]any)
			names := make([]any, 0, len(rawProxies))
			for _, item := range rawProxies {
				if m, ok := item.(map[string]any); ok {
					names = append(names, m["name"])
				}
			}
			doc["proxy-groups"] = []any{
				map[string]any{"name": "🚀 节点选择", "type": "select", "proxies": []any{"♻️ 自动选择", "🇭🇰 香港", "DIRECT"}},
				map[string]any{"name": "♻️ 自动选择", "type": "url-test", "proxies": names},
				map[string]any{"name": "🤖 AI 服务", "type": "select", "proxies": []any{"🚀 节点选择"}},
				map[string]any{"name": "🇭🇰 香港", "type": "url-test", "proxies": []any{"HK-01"}},
			}
			out, err := json.Marshal(doc)
			return out, nil, err
		},
	}

	ov := config.DefaultOverrides()
	ov.Chains = []config.ProxyChain{{
		ID:      "res-1",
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
				Username: "user1",
				Password: "secret",
			},
		},
		AddToGroups: []string{"🤖 AI 服务", "🚀 节点选择"},
	}}

	res, err := New().CompileDetailed(context.Background(), baseYAML, config.DefaultSettings(), ov, Options{
		EnsureDefaults:     true,
		SkipMihomoTest:     true,
		PluginCompileHooks: []PluginCompileEntry{regionPlugin},
		StrictChains:       true,
	})
	if err != nil {
		t.Fatalf("CompileDetailed with plugin-generated entry strategy group failed: %v", err)
	}
	if len(res.ChainStatuses) != 1 || res.ChainStatuses[0].Status != "active" {
		t.Fatalf("expected active chain status, got %+v", res.ChainStatuses)
	}
	if res.ChainStatuses[0].ResolvedEntry != "策略组 · 🚀 节点选择" {
		t.Fatalf("unexpected resolvedEntry: %+v", res.ChainStatuses[0])
	}
	if len(res.ChainStatuses[0].Warnings) == 0 || !strings.Contains(res.ChainStatuses[0].Warnings[0], "循环依赖") {
		t.Fatalf("expected self-loop warning when entry group is also in AddToGroups, got %+v", res.ChainStatuses[0].Warnings)
	}

	var parsed struct {
		Proxies []map[string]any `yaml:"proxies"`
		Groups  []struct {
			Name    string   `yaml:"name"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(res.YAML, &parsed); err != nil {
		t.Fatalf("unmarshal compiled YAML: %v", err)
	}
	var chainProxy map[string]any
	for _, p := range parsed.Proxies {
		if p["name"] == "住宅代理" {
			chainProxy = p
			break
		}
	}
	if chainProxy == nil || chainProxy["dialer-proxy"] != "🚀 节点选择" {
		t.Fatalf("expected compiled chain exit with dialer-proxy=🚀 节点选择, got %#v", chainProxy)
	}

	groupMembers := map[string][]string{}
	for _, g := range parsed.Groups {
		groupMembers[g.Name] = g.Proxies
	}
	// Plugin-generated auto-test group must NOT be polluted by chain exit node.
	for _, m := range groupMembers["♻️ 自动选择"] {
		if m == "住宅代理" || strings.HasPrefix(m, ChainInternalPrefix) {
			t.Fatalf("chain node leaked into plugin auto-test group: %v", groupMembers["♻️ 自动选择"])
		}
	}
	// AddToGroups must survive plugin proxy-group regeneration.
	for _, gName := range []string{"🤖 AI 服务", "🚀 节点选择"} {
		found := false
		for _, m := range groupMembers[gName] {
			if m == "住宅代理" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected 住宅代理 attached to plugin-generated group %q, got %v", gName, groupMembers[gName])
		}
	}

	// Cold-restart inspection against runtime YAML must also report active.
	inspected := InspectProxyChainsFromRuntime(res.YAML, ov.Chains, nil)
	if len(inspected) != 1 || inspected[0].Status != "active" || inspected[0].ResolvedEntry != "策略组 · 🚀 节点选择" {
		t.Fatalf("InspectProxyChainsFromRuntime mismatch: %+v", inspected)
	}
}

func TestProxyChainsWithJSScriptYAMLOverrideAndNodeCleaner(t *testing.T) {
	baseYAML := []byte(`
mixed-port: 7892
proxies:
  - name: HK-Good
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
    udp: true
  - name: HK-Drop-5x
    type: ss
    server: hk2.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
    udp: true
proxy-groups:
  - name: RawGroup
    type: select
    proxies:
      - HK-Good
      - HK-Drop-5x
rules:
  - MATCH,RawGroup
`)

	ov := config.DefaultOverrides()
	ov.YAMLOverride = `
proxy-groups+:
  - name: YAML-Entry-Group
    type: select
    proxies:
      - HK-Good
`
	ov.ScriptEnabled = true
	ov.Script = `
function main(config) {
  config["proxy-groups"] = (config["proxy-groups"] || []).concat([
    { name: "JS-Entry-Group", type: "select", proxies: ["HK-Good"] }
  ]);
  return config;
}
`
	ov.Chains = []config.ProxyChain{
		{
			ID:          "c-yaml",
			Name:        "YAML入口链",
			Enabled:     true,
			Entry:       config.ChainHop{Mode: config.ChainHopExisting, Target: "YAML-Entry-Group"},
			Relay:       config.ChainHop{Mode: config.ChainHopNone},
			Exit:        config.ChainHop{Mode: config.ChainHopResidential, Residential: &config.ResidentialProxySpec{Protocol: "socks5", Server: "198.51.100.1", Port: 1080}},
			AddToGroups: []string{"JS-Entry-Group"},
		},
		{
			ID:      "c-js",
			Name:    "JS入口链",
			Enabled: true,
			Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "JS-Entry-Group"},
			Relay:   config.ChainHop{Mode: config.ChainHopNone},
			Exit:    config.ChainHop{Mode: config.ChainHopResidential, Residential: &config.ResidentialProxySpec{Protocol: "socks5", Server: "198.51.100.2", Port: 1080}},
		},
	}

	res, err := New().CompileDetailed(context.Background(), baseYAML, config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		StrictChains:   true,
	})
	if err != nil {
		t.Fatalf("CompileDetailed with YAMLOverride + JS script groups failed: %v", err)
	}
	if len(res.ChainStatuses) != 2 || res.ChainStatuses[0].Status != "active" || res.ChainStatuses[1].Status != "active" {
		t.Fatalf("expected both chains active, got %+v", res.ChainStatuses)
	}
	inspected := InspectProxyChainsFromRuntime(res.YAML, ov.Chains, nil)
	if len(inspected) != 2 || inspected[0].Status != "active" || inspected[1].Status != "active" {
		t.Fatalf("InspectProxyChainsFromRuntime expected both active, got %+v", inspected)
	}

	// Simulate node-cleaner dropping HK-Drop-5x before chains compile: non-strict refresh degrades cleanly.
	cleanerPlugin := PluginCompileEntry{
		ID:      "node-cleaner",
		Name:    "Node Cleaner",
		Version: "1.0.0",
		Run: func(_ context.Context, cfgJSON []byte, _ string) ([]byte, []string, error) {
			var doc map[string]any
			if err := json.Unmarshal(cfgJSON, &doc); err != nil {
				return nil, nil, err
			}
			doc["proxies"] = []any{
				map[string]any{"name": "HK-Good", "type": "ss", "server": "hk.example.com", "port": 8388, "cipher": "aes-256-gcm", "password": "pass"},
			}
			out, err := json.Marshal(doc)
			return out, nil, err
		},
	}
	ovDropped := config.DefaultOverrides()
	ovDropped.Chains = []config.ProxyChain{{
		ID:      "c-drop",
		Name:    "被过滤入口链",
		Enabled: true,
		Entry:   config.ChainHop{Mode: config.ChainHopExisting, Target: "HK-Drop-5x"},
		Relay:   config.ChainHop{Mode: config.ChainHopNone},
		Exit:    config.ChainHop{Mode: config.ChainHopResidential, Residential: &config.ResidentialProxySpec{Protocol: "socks5", Server: "198.51.100.3", Port: 1080}},
	}}
	resDrop, err := New().CompileDetailed(context.Background(), baseYAML, config.DefaultSettings(), ovDropped, Options{
		EnsureDefaults:     true,
		SkipMihomoTest:     true,
		PluginCompileHooks: []PluginCompileEntry{cleanerPlugin},
		StrictChains:       false,
	})
	if err != nil {
		t.Fatalf("expected non-strict compile to degrade cleanly when plugin drops entry node, got: %v", err)
	}
	if len(resDrop.ChainStatuses) != 1 || resDrop.ChainStatuses[0].Status != "degraded" {
		t.Fatalf("expected degraded status after plugin dropped entry node, got %+v", resDrop.ChainStatuses)
	}
	if strings.Contains(string(resDrop.YAML), "dialer-proxy: HK-Drop-5x") {
		t.Fatalf("degraded chain must not emit dangling dialer-proxy into compiled YAML")
	}
	rtDrop := InspectProxyChainsFromRuntime(resDrop.YAML, ovDropped.Chains, nil)
	if len(rtDrop) != 1 || rtDrop[0].Status != "degraded" {
		t.Fatalf("expected runtime inspection to keep degraded status, got %+v", rtDrop)
	}
}

func TestProxyChainsRawScaffoldAndYAMLAliasGroups(t *testing.T) {
	// Raw node-only subscription relies on ensureMinimalScaffold for 🚀 节点选择.
	rawNodesYAML := []byte(`
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
`)
	ovScaffold := config.DefaultOverrides()
	ovScaffold.Chains = []config.ProxyChain{{
		ID:          "c-scaffold",
		Name:        "脚手架入口链",
		Enabled:     true,
		Entry:       config.ChainHop{Mode: config.ChainHopExisting, Target: "♻️ 自动选择"},
		Relay:       config.ChainHop{Mode: config.ChainHopNone},
		Exit:        config.ChainHop{Mode: config.ChainHopResidential, Residential: &config.ResidentialProxySpec{Protocol: "socks5", Server: "198.51.100.4", Port: 1080}},
		AddToGroups: []string{"🚀 节点选择"},
	}}
	if st := InspectProxyChains(rawNodesYAML, ovScaffold, nil); len(st) != 1 || st[0].Status != "active" {
		t.Fatalf("InspectProxyChains on raw scaffold subscription failed: %+v", st)
	}

	// YAML subscription using anchors & aliases for proxy-group definitions and member lists.
	aliasYAML := []byte(`
mixed-port: 7892
all-nodes: &all_nodes
  - HK-01
group-tpl: &group_tpl
  name: AnchorGroup
  type: select
  proxies: *all_nodes
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 8388
    cipher: aes-256-gcm
    password: pass
proxy-groups:
  - *group_tpl
rules:
  - MATCH,AnchorGroup
`)
	ovAlias := config.DefaultOverrides()
	ovAlias.Chains = []config.ProxyChain{{
		ID:          "c-alias",
		Name:        "别名组链",
		Enabled:     true,
		Entry:       config.ChainHop{Mode: config.ChainHopExisting, Target: "AnchorGroup"},
		Relay:       config.ChainHop{Mode: config.ChainHopNone},
		Exit:        config.ChainHop{Mode: config.ChainHopResidential, Residential: &config.ResidentialProxySpec{Protocol: "socks5", Server: "198.51.100.5", Port: 1080}},
		AddToGroups: []string{"AnchorGroup"},
	}}
	out, err := New().Compile(context.Background(), aliasYAML, config.DefaultSettings(), ovAlias, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
		StrictChains:   true,
	})
	if err != nil {
		t.Fatalf("Compile with YAML alias proxy-group failed: %v", err)
	}
	if strings.Count(string(out), "&group_tpl") > 1 {
		t.Fatalf("cloned alias group must not emit duplicate YAML anchor:\n%s", string(out))
	}
	var parsed struct {
		Groups []struct {
			Name    string   `yaml:"name"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal alias output: %v", err)
	}
	if len(parsed.Groups) != 1 || strings.Join(parsed.Groups[0].Proxies, ",") != "HK-01,别名组链" {
		t.Fatalf("expected aliased group members preserved plus appended chain, got %+v", parsed.Groups)
	}
}
