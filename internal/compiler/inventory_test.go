package compiler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestProxyAndGroupOverrides(t *testing.T) {
	baseYAML := `
mixed-port: 7892
proxies:
  - name: "Node-A"
    type: ss
    server: 1.1.1.1
    port: 443
    cipher: aes-256-gcm
    password: old
  - name: "Node-B"
    type: ss
    server: 2.2.2.2
    port: 443
    cipher: aes-256-gcm
    password: old
proxy-groups:
  - name: "Main"
    type: select
    proxies:
      - Node-A
      - Node-B
      - DIRECT
rules:
  - MATCH,Main
`
	ov := config.DefaultOverrides()
	ov.ProxyPatches["Node-A"] = "name: Node-A\ntype: ss\nserver: 9.9.9.9\nport: 8443\ncipher: aes-256-gcm\npassword: new\n"
	ov.ProxyPatches["Custom-C"] = "name: Custom-C\ntype: socks5\nserver: 127.0.0.1\nport: 1080\n"
	ov.DeletedProxies = []string{"Node-B"}
	ov.GroupPatches["Main"] = "name: Main\ntype: select\nproxies:\n  - Node-A\n  - Custom-C\n  - Node-B\n  - DIRECT\n"

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	inv, err := ExtractInventory(out, ov)
	if err != nil {
		t.Fatalf("ExtractInventory failed: %v", err)
	}
	if len(inv.Proxies) != 2 {
		t.Fatalf("expected 2 proxies (Node-A updated + Custom-C added, Node-B deleted), got %+v", inv.Proxies)
	}
	if inv.Proxies[0].Name != "Node-A" || inv.Proxies[0].Server != "9.9.9.9" || !inv.Proxies[0].Customized {
		t.Fatalf("Node-A patch not applied: %+v", inv.Proxies[0])
	}
	if inv.Proxies[1].Name != "Custom-C" {
		t.Fatalf("Custom-C not appended: %+v", inv.Proxies[1])
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	groups := parsed["proxy-groups"].([]any)
	mainGrp := groups[0].(map[string]any)
	members := mainGrp["proxies"].([]any)
	for _, m := range members {
		if m == "Node-B" {
			t.Fatalf("deleted proxy Node-B should be pruned from group members: %+v", members)
		}
	}
}

func TestGroupOverridesPreservedAfterCompilePlugins(t *testing.T) {
	baseYAML := `
mixed-port: 7892
proxies:
  - name: "HK-01"
    type: ss
    server: 1.1.1.1
    port: 443
    cipher: aes-256-gcm
    password: pass
  - name: "US-01"
    type: ss
    server: 2.2.2.2
    port: 443
    cipher: aes-256-gcm
    password: pass
proxy-groups:
  - name: "Default"
    type: select
    proxies:
      - HK-01
      - US-01
rules:
  - MATCH,Default
`
	// Simulate a compile plugin (like region-auto-routing) that replaces proxy-groups entirely.
	pluginHook := PluginCompileEntry{
		ID:      "region-auto-routing",
		Name:    "Region Auto Routing",
		Version: "1.0.0",
		Run: func(_ context.Context, cfgJSON []byte, _ string) ([]byte, []string, error) {
			var doc map[string]any
			if err := json.Unmarshal(cfgJSON, &doc); err != nil {
				return nil, nil, err
			}
			doc["proxy-groups"] = []any{
				map[string]any{"name": "节点选择", "type": "select", "proxies": []any{"香港", "美国", "DIRECT"}},
				map[string]any{"name": "香港", "type": "url-test", "proxies": []any{"HK-01"}},
				map[string]any{"name": "美国", "type": "url-test", "proxies": []any{"US-01"}},
			}
			out, err := json.Marshal(doc)
			return out, nil, err
		},
	}

	ov := config.DefaultOverrides()
	ov.GroupPatches["CustomGroup"] = "name: CustomGroup\ntype: select\nproxies:\n  - HK-01\n"
	ov.GroupPatches["GLOBAL"] = "name: GLOBAL\ntype: select\nproxies:\n  - 节点选择\n  - CustomGroup\n  - 香港\n  - DIRECT\n"
	ov.GroupPatches["节点选择"] = "name: 节点选择\ntype: select\nproxies:\n  - 美国\n  - DIRECT\n"

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults:     true,
		SkipMihomoTest:     true,
		PluginCompileHooks: []PluginCompileEntry{pluginHook},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	inv, err := ExtractInventory(out, ov)
	if err != nil {
		t.Fatalf("ExtractInventory failed: %v", err)
	}
	byName := map[string]GroupItemSummary{}
	for _, g := range inv.Groups {
		byName[g.Name] = g
	}
	globalGrp, ok := byName["GLOBAL"]
	if !ok || !globalGrp.Customized {
		t.Fatalf("expected custom GLOBAL group preserved after plugin compile, got %+v", inv.Groups)
	}
	if len(globalGrp.Proxies) != 4 || globalGrp.Proxies[0] != "节点选择" || globalGrp.Proxies[1] != "CustomGroup" {
		t.Fatalf("unexpected GLOBAL proxies (must keep sibling CustomGroup ref): %+v", globalGrp.Proxies)
	}
	selectorGrp, ok := byName["节点选择"]
	if !ok || !selectorGrp.Customized || len(selectorGrp.Proxies) != 2 || selectorGrp.Proxies[0] != "美国" {
		t.Fatalf("expected edited plugin group preserved, got %+v", selectorGrp)
	}

	// Verify proxies dropped by a plugin (e.g. node-cleaner) are also pruned from patched groups
	// so post-plugin re-application never re-introduces dangling references.
	cleanerHook := PluginCompileEntry{
		ID:      "node-cleaner",
		Name:    "Node Cleaner",
		Version: "1.0.0",
		Run: func(_ context.Context, cfgJSON []byte, _ string) ([]byte, []string, error) {
			var doc map[string]any
			if err := json.Unmarshal(cfgJSON, &doc); err != nil {
				return nil, nil, err
			}
			doc["proxies"] = []any{
				map[string]any{"name": "HK-01", "type": "ss", "server": "1.1.1.1", "port": 443, "cipher": "aes-256-gcm", "password": "pass"},
			}
			out, err := json.Marshal(doc)
			return out, nil, err
		},
	}
	ov2 := config.DefaultOverrides()
	ov2.GroupPatches["GLOBAL"] = "name: GLOBAL\ntype: select\nproxies:\n  - HK-01\n  - US-01\n  - DIRECT\n"
	out2, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov2, Options{
		EnsureDefaults:     true,
		SkipMihomoTest:     true,
		PluginCompileHooks: []PluginCompileEntry{cleanerHook},
	})
	if err != nil {
		t.Fatalf("Compile with node-cleaner + GroupPatches failed: %v", err)
	}
	inv2, err := ExtractInventory(out2, ov2)
	if err != nil {
		t.Fatalf("ExtractInventory after cleaner failed: %v", err)
	}
	for _, g := range inv2.Groups {
		if g.Name == "GLOBAL" {
			for _, m := range g.Proxies {
				if m == "US-01" {
					t.Fatalf("expected plugin-dropped proxy US-01 pruned from patched GLOBAL, got %+v", g.Proxies)
				}
			}
		}
	}
}
