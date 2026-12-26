package compiler

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestExtractTopLevelYAMLAndFallbacks(t *testing.T) {
	raw := []byte("\xef\xbb\xbf" + `
port: 7890
mixed-port: 7892
dns:
  enable: true
  enhanced-mode: fake-ip
proxies:
  - name: "Node-1"
    type: ss
    server: 1.1.1.1
    port: 443
rules:
- DOMAIN,example.com,DIRECT
- MATCH,DIRECT
`)

	sliced, ok := ExtractTopLevelYAML(raw, "mixed-port", "dns")
	if !ok {
		t.Fatal("expected ExtractTopLevelYAML to succeed on standard YAML")
	}
	s := string(sliced)
	if !strings.Contains(s, "mixed-port: 7892") || !strings.Contains(s, "enhanced-mode: fake-ip") {
		t.Fatalf("missing requested keys in sliced YAML:\n%s", s)
	}
	if strings.Contains(s, "Node-1") || strings.Contains(s, "example.com") {
		t.Fatalf("unrelated sections must be excluded:\n%s", s)
	}

	// Unindented sequence under `rules:` must still be captured cleanly.
	rulesSlice, ok := ExtractTopLevelYAML(raw, "rules")
	if !ok || !strings.Contains(string(rulesSlice), "DOMAIN,example.com,DIRECT") {
		t.Fatalf("expected unindented sequence under rules to be preserved: ok=%v\n%s", ok, string(rulesSlice))
	}

	// Anchors / merge keys must safely fall back (ok=false).
	anchorYAML := []byte("base: &b\n  type: http\nrule-providers:\n  p:\n    <<: *b\n")
	if _, ok := ExtractTopLevelYAML(anchorYAML, "rule-providers"); ok {
		t.Fatal("expected anchor YAML to bail out cleanly to full parser")
	}

	// Flow-style root must fall back cleanly.
	if _, ok := ExtractTopLevelYAML([]byte(`{"mixed-port": 7892}`), "mixed-port"); ok {
		t.Fatal("expected flow-style root to bail out cleanly")
	}
}

func TestCompileWithMetaMatchesExtractRuntimeMeta(t *testing.T) {
	baseYAML := []byte(`
mixed-port: 7892
port: 7890
socks-port: 7891
dns:
  enable: true
  enhanced-mode: fake-ip
proxies:
  - name: HK-01
    type: ss
    server: 1.1.1.1
    port: 443
rules:
  - MATCH,DIRECT
`)
	c := New()
	out, meta, err := c.CompileWithMeta(context.Background(), baseYAML, config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("CompileWithMeta failed: %v", err)
	}
	if !strings.Contains(string(out), "cache-algorithm: arc") {
		t.Fatalf("expected dns.cache-algorithm: arc default in compiled YAML:\n%s", string(out))
	}
	extracted := ExtractRuntimeMeta(out)
	if meta != extracted {
		t.Fatalf("CompileWithMeta mismatch: got=%+v extracted=%+v", meta, extracted)
	}
}

func buildLargeBenchmarkConfig(proxiesCount, rulesCount int) []byte {
	var buf bytes.Buffer
	buf.WriteString("port: 7890\nsocks-port: 7891\nmixed-port: 7892\nallow-lan: true\nmode: rule\n")
	buf.WriteString("dns:\n  enable: true\n  enhanced-mode: fake-ip\n  nameserver:\n    - 223.5.5.5\n")
	buf.WriteString("proxies:\n")
	for i := 0; i < proxiesCount; i++ {
		fmt.Fprintf(&buf, "  - name: Node-%03d\n    type: ss\n    server: 10.0.%d.%d\n    port: %d\n    cipher: aes-256-gcm\n    password: secret-%d\n",
			i, i/250, i%250+1, 10000+i, i)
	}
	buf.WriteString("proxy-groups:\n  - name: PROXY\n    type: select\n    proxies:\n      - Node-000\n      - DIRECT\n")
	buf.WriteString("rules:\n")
	for i := 0; i < rulesCount; i++ {
		fmt.Fprintf(&buf, "  - DOMAIN-SUFFIX,service-%05d.example.com,PROXY\n", i)
	}
	buf.WriteString("  - MATCH,DIRECT\n")
	return buf.Bytes()
}

func BenchmarkExtractRuntimeMetaLargeConfig(b *testing.B) {
	raw := buildLargeBenchmarkConfig(200, 5000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		meta := ExtractRuntimeMeta(raw)
		if meta.MixedPort != 7892 {
			b.Fatalf("unexpected mixed port: %d", meta.MixedPort)
		}
	}
}

func BenchmarkExtractInventoryLargeConfig(b *testing.B) {
	raw := buildLargeBenchmarkConfig(150, 5000)
	ov := config.DefaultOverrides()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		inv, err := ExtractInventory(raw, ov)
		if err != nil || len(inv.Proxies) != 150 {
			b.Fatalf("unexpected inventory: len=%d err=%v", len(inv.Proxies), err)
		}
	}
}
