package compiler

import (
	"context"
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
