package compiler

import (
	"context"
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
