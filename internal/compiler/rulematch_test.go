package compiler

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestCustomRulesNormalizationAndNoResolve(t *testing.T) {
	c := New()
	baseYAML := `
mixed-port: 7892
find-process-mode: off
proxies:
  - name: "HK-01"
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-256-gcm
    password: pass
rules:
  - MATCH,DIRECT
`
	ov := config.DefaultOverrides()
	ov.PrependRules = []config.CustomRule{
		{ID: "r1", Enabled: true, Type: "SRC-IP-CIDR", Payload: "192.168.1.50/32", Target: "DIRECT", NoResolve: true},
		{ID: "r2", Enabled: true, Type: "IP-ASN", Payload: "AS13335", Target: "DIRECT", NoResolve: true},
		{ID: "r3", Enabled: true, Type: "DOMAIN-REGEX", Payload: `^[a-z]{1,5}\.example\.com$`, Target: "DIRECT"},
		{ID: "r4", Enabled: true, Type: "PROCESS-NAME", Payload: "qbittorrent", Target: "DIRECT"},
	}

	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	var parsed struct {
		FindProcessMode string   `yaml:"find-process-mode"`
		Rules           []string `yaml:"rules"`
	}
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if parsed.FindProcessMode != "strict" {
		t.Fatalf("expected find-process-mode upgraded from off -> strict for custom PROCESS-NAME, got %q", parsed.FindProcessMode)
	}

	wantRules := []string{
		"SRC-IP-CIDR,192.168.1.50/32,DIRECT",
		"IP-ASN,13335,DIRECT,no-resolve",
		`DOMAIN-REGEX,^[a-z]{1,5}\.example\.com$,DIRECT`,
		"PROCESS-NAME,qbittorrent,DIRECT",
	}
	for i, want := range wantRules {
		if i >= len(parsed.Rules) || parsed.Rules[i] != want {
			t.Fatalf("rule[%d]: want %q, got %q (all=%v)", i, want, parsed.Rules[i], parsed.Rules)
		}
	}

	// Explicit YAMLOverride setting find-process-mode: off must be respected.
	ov.YAMLOverride = "find-process-mode: off\n"
	out2, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with explicit YAML override failed: %v", err)
	}
	var parsed2 struct {
		FindProcessMode string `yaml:"find-process-mode"`
	}
	if err := yaml.Unmarshal(out2, &parsed2); err != nil {
		t.Fatalf("unmarshal2 failed: %v", err)
	}
	if parsed2.FindProcessMode != "off" {
		t.Fatalf("expected explicit YAMLOverride find-process-mode=off preserved, got %q", parsed2.FindProcessMode)
	}
}

func TestDetectRequiredGeoAssets(t *testing.T) {
	yamlASN := `
rules:
  - IP-ASN,13335,DIRECT,no-resolve
  - MATCH,DIRECT
`
	req := DetectRequiredGeoAssets([]byte(yamlASN))
	if !req.NeedASN || req.NeedGeoSite || req.NeedGeoIP {
		t.Fatalf("unexpected geo req for ASN: %+v", req)
	}

	yamlAll := `
dns:
  fake-ip-filter:
    - geosite:private
  fallback-filter:
    geoip: true
rules:
  - AND,((SRC-IP-ASN,4134),(DST-PORT,443)),DIRECT
  - MATCH,DIRECT
`
	req2 := DetectRequiredGeoAssets([]byte(yamlAll))
	if !req2.NeedASN || !req2.NeedGeoSite || !req2.NeedGeoIP {
		t.Fatalf("expected all geo requirements true, got %+v", req2)
	}
}

func TestSimulateRuleMatchAllTypes(t *testing.T) {
	runtimeYAML := []byte(`
rules:
  - "DOMAIN-REGEX,^[a-z]{1,4}\\.comma\\.test$,ProxyRegex"
  - "SRC-PORT,6881/51413,DirectPT"
  - "DST-PORT,8000-8080,DirectRange"
  - "PROCESS-NAME,qbittorrent,DirectProc"
  - "IP-CIDR6,2001:db8::/32,DirectV6,no-resolve"
  - "SRC-IP-CIDR,192.168.1.50/32,DirectLAN"
  - "IP-ASN,13335,DirectCF,no-resolve"
  - "GEOIP,TELEGRAM,ProxyTG,no-resolve"
  - "GEOSITE,cn,DIRECT"
  - "MATCH,Fallback"
`)

	// 1. DOMAIN-REGEX containing comma quantifier {1,4}
	res, err := SimulateRuleMatch(runtimeYAML, RuleMatchInput{Host: "abc.comma.test"}, nil)
	if err != nil || !res.Matched || res.Target != "ProxyRegex" {
		t.Fatalf("expected DOMAIN-REGEX with comma hit, got %+v err=%v", res, err)
	}

	// 2. SRC-PORT
	res, err = SimulateRuleMatch(runtimeYAML, RuleMatchInput{SrcPort: 51413}, nil)
	if err != nil || !res.Matched || res.RuleType != "SRC-PORT" || res.Target != "DirectPT" {
		t.Fatalf("expected SRC-PORT hit, got %+v err=%v", res, err)
	}

	// 3. PROCESS-NAME
	res, err = SimulateRuleMatch(runtimeYAML, RuleMatchInput{Process: "qBittorrent"}, nil)
	if err != nil || !res.Matched || res.RuleType != "PROCESS-NAME" || res.Target != "DirectProc" {
		t.Fatalf("expected PROCESS-NAME hit, got %+v err=%v", res, err)
	}

	// 4. IP-CIDR6
	res, err = SimulateRuleMatch(runtimeYAML, RuleMatchInput{IP: "2001:db8::1"}, nil)
	if err != nil || !res.Matched || res.RuleType != "IP-CIDR6" || res.Target != "DirectV6" {
		t.Fatalf("expected IP-CIDR6 hit, got %+v err=%v", res, err)
	}

	// 5. IP-ASN matched via callback
	res, err = SimulateRuleMatchWithOptions(runtimeYAML, RuleMatchInput{IP: "1.1.1.1"}, RuleMatchOptions{
		ASNLookup: func(ip netip.Addr) (string, string, bool) {
			if ip.String() == "1.1.1.1" {
				return "13335", "CLOUDFLARENET", true
			}
			return "", "", false
		},
	})
	if err != nil || !res.Matched || res.RuleType != "IP-ASN" || res.Target != "DirectCF" || !strings.Contains(res.MatchedEntry, "AS13335") {
		t.Fatalf("expected IP-ASN hit, got %+v err=%v", res, err)
	}

	// 6. GEOIP multi-tag matched via callback
	res, err = SimulateRuleMatchWithOptions(runtimeYAML, RuleMatchInput{IP: "149.154.167.50"}, RuleMatchOptions{
		ASNLookup: func(ip netip.Addr) (string, string, bool) { return "62041", "Telegram", true },
		GeoIPLookup: func(ip netip.Addr) ([]string, bool) {
			return []string{"NL", "TELEGRAM"}, true
		},
	})
	if err != nil || !res.Matched || res.RuleType != "GEOIP" || res.Target != "ProxyTG" || res.MatchedEntry != "TELEGRAM" {
		t.Fatalf("expected GEOIP TELEGRAM hit, got %+v err=%v", res, err)
	}

	// 7. Without MMDB lookup, IP-ASN / GEOIP / GEOSITE must be reported in Note instead of silently ignored.
	res, err = SimulateRuleMatch(runtimeYAML, RuleMatchInput{Host: "example.org"}, nil)
	if err != nil || !res.Matched || res.RuleType != "MATCH" {
		t.Fatalf("expected MATCH fallback, got %+v err=%v", res, err)
	}
	if !strings.Contains(res.Note, "IP-ASN,13335") || !strings.Contains(res.Note, "GEOIP,TELEGRAM") || !strings.Contains(res.Note, "GEOSITE,cn") {
		t.Fatalf("expected skipped note to list IP-ASN, GEOIP, GEOSITE, got %q", res.Note)
	}
}

func TestPureGoMMDBASNAndGeoIPLookup(t *testing.T) {
	dir := t.TempDir()

	// Build minimal valid MaxMind DB v2 file (IPv4, 24-bit records, 1 node: bit 0 -> data, bit 1 -> empty).
	asnData := encodeMMDBMap(map[string][]byte{
		"autonomous_system_number":       encodeMMDBUint32(13335),
		"autonomous_system_organization": encodeMMDBString("CLOUDFLARENET"),
	})
	asnDB := buildMinimalMMDBv4(asnData)
	if err := os.WriteFile(filepath.Join(dir, "ASN.mmdb"), asnDB, 0o644); err != nil {
		t.Fatalf("write ASN.mmdb: %v", err)
	}

	asn, org, ok := LookupASNInDir(dir, netip.MustParseAddr("1.1.1.1"))
	if !ok || asn != "13335" || org != "CLOUDFLARENET" {
		t.Fatalf("expected 1.1.1.1 -> AS13335 CLOUDFLARENET, got ok=%v asn=%q org=%q", ok, asn, org)
	}
	if _, _, ok := LookupASNInDir(dir, netip.MustParseAddr("128.0.0.1")); ok {
		t.Fatal("expected 128.0.0.1 (bit 0 = 1) not found in synthetic MMDB")
	}

	// Build minimal geoip.metadb with array tags ["US", "CLOUDFLARE"].
	geoData := encodeMMDBArray([][]byte{
		encodeMMDBString("US"),
		encodeMMDBString("CLOUDFLARE"),
	})
	geoDB := buildMinimalMMDBv4(geoData)
	if err := os.WriteFile(filepath.Join(dir, "geoip.metadb"), geoDB, 0o644); err != nil {
		t.Fatalf("write geoip.metadb: %v", err)
	}
	codes, ok := LookupGeoIPCodesInDir(dir, netip.MustParseAddr("1.1.1.1"))
	if !ok || len(codes) != 2 || codes[0] != "US" || codes[1] != "CLOUDFLARE" {
		t.Fatalf("expected [US CLOUDFLARE], got ok=%v codes=%v", ok, codes)
	}
}

func TestMMDBCorruptedOverflowAndHugeSizeSafety(t *testing.T) {
	// 1. Huge node_count that would overflow uint32 multiplication (0xFFFFFFFF * 8).
	var overflowBuf bytes.Buffer
	overflowBuf.Write(make([]byte, 32))
	overflowBuf.Write(mmdbMetadataMarker)
	overflowBuf.Write(encodeMMDBMap(map[string][]byte{
		"node_count":  encodeMMDBUint32(0xFFFFFFFF),
		"record_size": encodeMMDBUint16(32),
		"ip_version":  encodeMMDBUint16(6),
	}))
	if _, err := parseMMDB(overflowBuf.Bytes()); err == nil {
		t.Fatal("expected parseMMDB to reject overflowing node_count")
	}

	// 2. Huge map item count inside data section must be rejected without OOM panic.
	hugeMapData := encodeMMDBCtrl(7, 50000) // > mmdbMaxContainerItems (1024)
	hugeDB := buildMinimalMMDBv4(hugeMapData)
	reader, err := parseMMDB(hugeDB)
	if err != nil {
		t.Fatalf("expected valid header on hugeMapData fixture, got %v", err)
	}
	if _, _, ok := reader.LookupASN(netip.MustParseAddr("1.1.1.1")); ok {
		t.Fatal("expected oversized map record to fail gracefully")
	}

	// 3. Truncated / garbage data must fail gracefully.
	if _, err := parseMMDB([]byte("not an mmdb file")); err == nil {
		t.Fatal("expected garbage bytes to return error")
	}
}

func TestDetectRequiredGeoAssetsForOverrides(t *testing.T) {
	ov := config.DefaultOverrides()
	ov.PrependRules = []config.CustomRule{
		{Enabled: false, Type: "IP-ASN", Payload: "13335", Target: "DIRECT"},
	}
	if req := DetectRequiredGeoAssetsForOverrides(ov); req.Any() {
		t.Fatalf("disabled custom rule should not trigger geo asset requirement: %+v", req)
	}
	ov.PrependRules[0].Enabled = true
	if req := DetectRequiredGeoAssetsForOverrides(ov); !req.NeedASN || req.NeedGeoSite {
		t.Fatalf("expected NeedASN=true, got %+v", req)
	}
	ov2 := config.DefaultOverrides()
	ov2.ScriptEnabled = true
	ov2.Script = `function main(cfg) { cfg.rules.unshift("GEOSITE,openai,Proxy"); return cfg; }`
	if req := DetectRequiredGeoAssetsForOverrides(ov2); !req.NeedGeoSite {
		t.Fatalf("expected NeedGeoSite=true from enabled JS script, got %+v", req)
	}
}

func buildMinimalMMDBv4(dataRecord []byte) []byte {
	var buf bytes.Buffer
	// 1 node, 24-bit record size (6 bytes total):
	// left record (bit 0 = 0): nodeCount + 16 = 17 (offset 0 in data section)
	// right record (bit 0 = 1): nodeCount = 1 (not found)
	buf.Write([]byte{0x00, 0x00, 0x11, 0x00, 0x00, 0x01})
	// 16-byte null separator
	buf.Write(make([]byte, 16))
	// Data section
	buf.Write(dataRecord)
	// Metadata marker + metadata map
	buf.Write(mmdbMetadataMarker)
	meta := encodeMMDBMap(map[string][]byte{
		"node_count":  encodeMMDBUint32(1),
		"record_size": encodeMMDBUint16(24),
		"ip_version":  encodeMMDBUint16(4),
	})
	buf.Write(meta)
	return buf.Bytes()
}

func encodeMMDBCtrl(typ int, size int) []byte {
	var out []byte
	var sizeBits byte
	var extSize []byte
	switch {
	case size < 29:
		sizeBits = byte(size)
	case size < 285:
		sizeBits = 29
		extSize = []byte{byte(size - 29)}
	default:
		sizeBits = 30
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(size-285))
		extSize = b[:]
	}
	if typ <= 7 {
		out = append(out, byte(typ<<5)|sizeBits)
	} else {
		out = append(out, sizeBits, byte(typ-7))
	}
	return append(out, extSize...)
}

func encodeMMDBString(s string) []byte {
	out := encodeMMDBCtrl(2, len(s))
	return append(out, s...)
}

func encodeMMDBUint16(v uint16) []byte {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], v)
	out := encodeMMDBCtrl(5, 2)
	return append(out, b[:]...)
}

func encodeMMDBUint32(v uint32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	out := encodeMMDBCtrl(6, 4)
	return append(out, b[:]...)
}

func encodeMMDBMap(entries map[string][]byte) []byte {
	out := encodeMMDBCtrl(7, len(entries))
	for k, v := range entries {
		out = append(out, encodeMMDBString(k)...)
		out = append(out, v...)
	}
	return out
}

func encodeMMDBArray(items [][]byte) []byte {
	out := encodeMMDBCtrl(11, len(items))
	for _, it := range items {
		out = append(out, it...)
	}
	return out
}
