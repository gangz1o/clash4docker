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

func TestCompileFullPipeline(t *testing.T) {
	baseYAML := "\xef\xbb\xbf" + `
port: 8888
mixed-port: 7890
mode: rule
ipv6: true
dns:
  enable: true
  ipv6: true
  nameserver:
    - 223.5.5.5
proxies: []
rules:
  - MATCH,DIRECT
`
	settings := config.DefaultSettings()
	settings.General.Mode = "global"
	settings.General.AllowLAN = config.BoolPtr(true)
	settings.General.IPv6 = config.BoolPtr(false)
	settings.Ports.HTTPPort = 17890
	settings.Ports.MixedPort = 17892
	settings.Authentication = []string{"alice:pass1", "bob:pass2"}
	settings.DNS.Override = true
	settings.TUN = config.TUNSettings{
		Managed:             true,
		Enable:              true,
		Stack:               "mixed",
		AutoRoute:           true,
		AutoRedirect:        false,
		AutoDetectInterface: true,
	}

	overrides := config.Overrides{
		PrependRules: []config.CustomRule{
			{ID: "r1", Enabled: true, Type: "DST-PORT", Payload: "6881", Target: "DIRECT"},
			{ID: "r2", Enabled: false, Type: "DOMAIN", Payload: "disabled.example", Target: "REJECT"},
		},
		YAMLOverride: "sniffer:\n  enable: true\n",
	}

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), settings, overrides, Options{
		EnsureDefaults: true,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "internal-tok",
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("Unmarshal compiled yaml failed: %v", err)
	}

	if parsed["port"] != 17890 || parsed["mixed-port"] != 17892 {
		t.Fatalf("ports not overridden: port=%v mixed=%v", parsed["port"], parsed["mixed-port"])
	}
	if parsed["mode"] != "global" || parsed["allow-lan"] != true {
		t.Fatalf("mode/allow-lan mismatch: %v %v", parsed["mode"], parsed["allow-lan"])
	}
	if parsed["ipv6"] != false {
		t.Fatalf("expected top-level ipv6=false, got %v", parsed["ipv6"])
	}
	dnsMap := parsed["dns"].(map[string]any)
	if dnsMap["ipv6"] != true || dnsMap["enable"] != true {
		t.Fatalf("expected dns.ipv6=true preserved when DNS.Override=true despite General.IPv6=false, got %+v", dnsMap)
	}
	tunMap := parsed["tun"].(map[string]any)
	if tunMap["enable"] != true || tunMap["auto-redirect"] != false {
		t.Fatalf("unexpected tun map: %+v", tunMap)
	}
	rules := parsed["rules"].([]any)
	if len(rules) != 2 || rules[0] != "DST-PORT,6881,DIRECT" || rules[1] != "MATCH,DIRECT" {
		t.Fatalf("unexpected prepended rules: %+v", rules)
	}
	sniffer := parsed["sniffer"].(map[string]any)
	if sniffer["enable"] != true {
		t.Fatalf("YAML merge override not applied: %+v", sniffer)
	}
	if parsed["external-controller"] != "127.0.0.1:19090" || parsed["secret"] != "internal-tok" {
		t.Fatalf("internal controller not enforced")
	}
}

func TestValidateRejectsHTMLAndMissingFields(t *testing.T) {
	if err := ValidateBasic([]byte("<!DOCTYPE html><html><body>Login</body></html>")); err == nil {
		t.Fatal("expected HTML content to fail validation")
	}
	if err := ValidateBasic([]byte("proxies: []\n")); err == nil {
		t.Fatal("expected config without proxy ports to fail validation")
	}
	if err := ValidateBasic([]byte("mixed-port: 7892\n")); err == nil {
		t.Fatal("expected config without proxies or proxy-providers to fail validation")
	}
}

func TestHooksExecutionAndFailurePropagation(t *testing.T) {
	hooksDir := t.TempDir()
	hookPath := filepath.Join(hooksDir, "10-add-mark.sh")
	script := "#!/bin/sh\necho 'routing-mark: 6666' >> \"$1\"\n"
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write hook failed: %v", err)
	}

	c := New()
	out, err := c.Compile(context.Background(), []byte("mixed-port: 7892\nproxies: []\n"), config.DefaultSettings(), config.DefaultOverrides(), Options{
		RunHooks:       true,
		HooksDir:       hooksDir,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "tok",
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with hook failed: %v", err)
	}
	if !strings.Contains(string(out), "routing-mark: 6666") {
		t.Fatalf("hook output not reflected in compiled YAML:\n%s", string(out))
	}

	failHook := filepath.Join(hooksDir, "20-fail.sh")
	if err := os.WriteFile(failHook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write fail hook: %v", err)
	}
	if _, err := c.Compile(context.Background(), []byte("mixed-port: 7892\nproxies: []\n"), config.DefaultSettings(), config.DefaultOverrides(), Options{
		RunHooks:       true,
		HooksDir:       hooksDir,
		SkipMihomoTest: true,
	}); err == nil {
		t.Fatal("expected failing hook to abort compile")
	}
}

func TestCompileProxiesOnlySubStoreCollection(t *testing.T) {
	subStoreYAML := `
proxies:
  - name: "HK-01"
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-256-gcm
    password: pass
  - name: "JP-01"
    type: ss
    server: 127.0.0.1
    port: 8389
    cipher: aes-256-gcm
    password: pass
`
	if err := ValidateSource([]byte(subStoreYAML)); err != nil {
		t.Fatalf("ValidateSource should accept proxies-only collection: %v", err)
	}

	c := New()
	out, err := c.Compile(context.Background(), []byte(subStoreYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "tok",
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile proxies-only collection failed: %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if parsed["mixed-port"] != 7892 || parsed["mode"] != "rule" {
		t.Fatalf("expected scaffolded mixed-port and mode, got %v / %v", parsed["mixed-port"], parsed["mode"])
	}
	groups, ok := parsed["proxy-groups"].([]any)
	if !ok || len(groups) < 2 {
		t.Fatalf("expected synthesized proxy-groups, got %+v", parsed["proxy-groups"])
	}
	rules, ok := parsed["rules"].([]any)
	if !ok || len(rules) < 2 {
		t.Fatalf("expected synthesized rules, got %+v", parsed["rules"])
	}
}

func TestCompileTUNAutoSynthesizesDNSAndHijack(t *testing.T) {
	baseYAML := `
mixed-port: 7892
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
	settings := config.DefaultSettings()
	settings.TUN.Managed = true
	settings.TUN.Enable = true
	settings.TUN.Stack = "mixed"

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), settings, config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "tok",
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with TUN failed: %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	tunMap, ok := parsed["tun"].(map[string]any)
	if !ok || tunMap["enable"] != true {
		t.Fatalf("expected tun.enable=true, got %+v", parsed["tun"])
	}
	hijack, ok := tunMap["dns-hijack"].([]any)
	if !ok || len(hijack) == 0 {
		t.Fatalf("expected tun.dns-hijack to be populated, got %+v", tunMap["dns-hijack"])
	}
	dnsMap, ok := parsed["dns"].(map[string]any)
	if !ok || dnsMap["enable"] != true {
		t.Fatalf("expected dns.enable=true auto-synthesized for TUN, got %+v", parsed["dns"])
	}
}

func TestMixedPortDoesNotAffectRedirPort(t *testing.T) {
	baseYAML := `
mixed-port: 7890
proxies: []
rules:
  - MATCH,DIRECT
`
	env, err := config.ParseLegacyEnv(func(k string) string {
		if k == "MIXED_PORT" {
			return "17892"
		}
		return ""
	})
	if err != nil {
		t.Fatalf("ParseLegacyEnv failed: %v", err)
	}
	settings := config.DefaultSettings()
	if err := env.ApplyToSettings(&settings); err != nil {
		t.Fatalf("ApplyToSettings failed: %v", err)
	}

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), settings, config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		InternalCtl:    "127.0.0.1:19090",
		InternalSecret: "tok",
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if parsed["mixed-port"] != 17892 {
		t.Fatalf("expected mixed-port=17892, got %v", parsed["mixed-port"])
	}
	if _, hasRedir := parsed["redir-port"]; hasRedir {
		t.Fatalf("MIXED_PORT must never set redir-port, got %v", parsed["redir-port"])
	}
}

func TestCompileProbeListenerInjectionAndInventoryExclusion(t *testing.T) {
	baseYAML := `
mixed-port: 7892
proxies:
  - name: "HK-01"
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-256-gcm
    password: pass
proxy-groups:
  - name: "PROXY"
    type: select
    proxies:
      - "HK-01"
listeners:
  - name: "custom-in"
    type: mixed
    listen: 0.0.0.0
    port: 10808
rules:
  - MATCH,PROXY
`
	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:      true,
		InternalCtl:         "127.0.0.1:19090",
		InternalSecret:      "tok",
		SkipMihomoTest:      true,
		EnableProbeListener: true,
		ProbePort:           17899,
	})
	if err != nil {
		t.Fatalf("Compile with probe listener failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	listeners, ok := parsed["listeners"].([]any)
	if !ok || len(listeners) != 2 {
		t.Fatalf("expected custom listener + probe listener, got %+v", parsed["listeners"])
	}
	foundProbeListener := false
	for _, item := range listeners {
		m := item.(map[string]any)
		if m["name"] == ProbeListenerName && m["port"] == 17899 && m["proxy"] == ProbeGroupName {
			foundProbeListener = true
		}
	}
	if !foundProbeListener {
		t.Fatalf("probe listener missing from compiled YAML: %+v", listeners)
	}

	inv, err := ExtractInventory(out, config.DefaultOverrides())
	if err != nil {
		t.Fatalf("ExtractInventory failed: %v", err)
	}
	for _, g := range inv.Groups {
		if g.Name == ProbeGroupName {
			t.Fatalf("internal probe group %q must be hidden from user inventory", ProbeGroupName)
		}
	}
}

func TestCompileMemoryAndPerformanceDefaults(t *testing.T) {
	c := New()
	baseYAML := `
mixed-port: 7892
proxies:
  - name: "HK-01"
    type: ss
    server: 127.0.0.1
    port: 8388
    cipher: aes-256-gcm
    password: pass
rules:
  - GEOSITE,cn,DIRECT
  - MATCH,DIRECT
`
	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if parsed["geodata-loader"] != "memconservative" {
		t.Fatalf("expected default geodata-loader=memconservative, got %v", parsed["geodata-loader"])
	}
	if parsed["find-process-mode"] != "off" {
		t.Fatalf("expected default find-process-mode=off when no PROCESS rules, got %v", parsed["find-process-mode"])
	}
	if parsed["keep-alive-idle"] != 15 || parsed["keep-alive-interval"] != 15 {
		t.Fatalf("expected default keep-alive-idle/interval=15, got idle=%v interval=%v", parsed["keep-alive-idle"], parsed["keep-alive-interval"])
	}

	// Explicit user overrides must be respected.
	ov := config.DefaultOverrides()
	ov.YAMLOverride = "geodata-loader: standard\nfind-process-mode: strict\n"
	out2, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with overrides failed: %v", err)
	}
	var parsed2 map[string]any
	if err := yaml.Unmarshal(out2, &parsed2); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if parsed2["geodata-loader"] != "standard" || parsed2["find-process-mode"] != "strict" {
		t.Fatalf("user overrides must not be overwritten: loader=%v proc=%v", parsed2["geodata-loader"], parsed2["find-process-mode"])
	}

	// Configs with PROCESS-NAME rules must NOT have find-process-mode forced to off.
	procYAML := baseYAML + "  - PROCESS-NAME,curl,DIRECT\n"
	out3, err := c.Compile(context.Background(), []byte(procYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with PROCESS-NAME failed: %v", err)
	}
	var parsed3 map[string]any
	if err := yaml.Unmarshal(out3, &parsed3); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if _, exists := parsed3["find-process-mode"]; exists {
		t.Fatalf("must not force find-process-mode=off when PROCESS-NAME rules exist, got %v", parsed3["find-process-mode"])
	}
}

func TestOpenWrtGatewayConstraints(t *testing.T) {
	baseYAML := `
mixed-port: 7892
proxies: []
rules:
  - MATCH,DIRECT
`
	c := New()

	// 1. TProxy mode: forces routing-mark, tproxy-port, disables TUN, and synthesizes DNS on :1053.
	outTProxy, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ProxyMode:       "tproxy",
		RoutingMark:     255,
		ForceTProxyPort: 7894,
		EnsureDNSListen: ":1053",
	})
	if err != nil {
		t.Fatalf("Compile tproxy failed: %v", err)
	}
	var parsedTP map[string]any
	if err := yaml.Unmarshal(outTProxy, &parsedTP); err != nil {
		t.Fatalf("unmarshal tproxy failed: %v", err)
	}
	if parsedTP["routing-mark"] != 255 || parsedTP["tproxy-port"] != 7894 {
		t.Fatalf("expected routing-mark=255 and tproxy-port=7894, got mark=%v port=%v", parsedTP["routing-mark"], parsedTP["tproxy-port"])
	}
	tunTP := parsedTP["tun"].(map[string]any)
	if tunTP["enable"] != false {
		t.Fatalf("expected tun.enable=false in tproxy mode, got %+v", tunTP)
	}
	dnsTP := parsedTP["dns"].(map[string]any)
	if dnsTP["enable"] != true || dnsTP["listen"] != ":1053" {
		t.Fatalf("expected dns.enable=true listen=:1053, got %+v", dnsTP)
	}

	// 2. TUN mode: enables TUN with forced device name while preserving user TUN tweaks.
	settings := config.DefaultSettings()
	settings.TUN = config.TUNSettings{
		Managed:             true,
		Enable:              false,
		Stack:               "system",
		AutoRoute:           true,
		AutoRedirect:        false,
		AutoDetectInterface: true,
		StrictRoute:         true,
	}
	outTUN, err := c.Compile(context.Background(), []byte(baseYAML), settings, config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ProxyMode:       "tun",
		RoutingMark:     255,
		ForceTUNDevice:  "glash0",
		EnsureDNSListen: ":1053",
	})
	if err != nil {
		t.Fatalf("Compile tun failed: %v", err)
	}
	var parsedTUN map[string]any
	if err := yaml.Unmarshal(outTUN, &parsedTUN); err != nil {
		t.Fatalf("unmarshal tun failed: %v", err)
	}
	tunMap := parsedTUN["tun"].(map[string]any)
	if tunMap["enable"] != true || tunMap["device"] != "glash0" || tunMap["stack"] != "system" || tunMap["auto-redirect"] != false {
		t.Fatalf("unexpected tun config in OpenWrt TUN mode: %+v", tunMap)
	}

	// 3. Merlin redir-tproxy mode: forces redir-port + tproxy-port + routing-mark and disables TUN.
	outRedir, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ProxyMode:       "redir-tproxy",
		RoutingMark:     255,
		ForceRedirPort:  7893,
		ForceTProxyPort: 7894,
		EnsureDNSListen: ":1053",
	})
	if err != nil {
		t.Fatalf("Compile redir-tproxy failed: %v", err)
	}
	var parsedRedir map[string]any
	if err := yaml.Unmarshal(outRedir, &parsedRedir); err != nil {
		t.Fatalf("unmarshal redir-tproxy failed: %v", err)
	}
	if parsedRedir["routing-mark"] != 255 || parsedRedir["redir-port"] != 7893 || parsedRedir["tproxy-port"] != 7894 {
		t.Fatalf("expected routing-mark=255 redir-port=7893 tproxy-port=7894, got %v/%v/%v",
			parsedRedir["routing-mark"], parsedRedir["redir-port"], parsedRedir["tproxy-port"])
	}
	if tunR := parsedRedir["tun"].(map[string]any); tunR["enable"] != false {
		t.Fatalf("expected tun.enable=false in redir-tproxy mode, got %+v", tunR)
	}

	// 4. Merlin TUN mode with DisableTUNAutoRedirect + LAN route-exclude-address protection.
	outMerlinTUN, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:         true,
		SkipMihomoTest:         true,
		ProxyMode:              "tun",
		RoutingMark:            255,
		ForceTUNDevice:         "glash0",
		DisableTUNAutoRedirect: true,
		TUNRouteExcludeCIDRs:   []string{"192.168.50.0/24", "192.168.50.1/32"},
		EnsureDNSListen:        ":1053",
	})
	if err != nil {
		t.Fatalf("Compile merlin tun failed: %v", err)
	}
	var parsedMTUN map[string]any
	if err := yaml.Unmarshal(outMerlinTUN, &parsedMTUN); err != nil {
		t.Fatalf("unmarshal merlin tun failed: %v", err)
	}
	mtun := parsedMTUN["tun"].(map[string]any)
	if mtun["enable"] != true || mtun["device"] != "glash0" || mtun["auto-redirect"] != false {
		t.Fatalf("expected auto-redirect=false on Merlin TUN, got %+v", mtun)
	}
	exclRaw, ok := mtun["route-exclude-address"].([]any)
	if !ok || len(exclRaw) < 2 {
		t.Fatalf("expected route-exclude-address with LAN CIDRs on Merlin TUN, got %+v", mtun["route-exclude-address"])
	}
	mdns := parsedMTUN["dns"].(map[string]any)
	if !containsStringAny(mdns["fake-ip-filter"], "router.asus.com") || !containsStringAny(mdns["fake-ip-filter"], "www.asusrouter.com") {
		t.Fatalf("expected ASUS router admin domains in fake-ip-filter, got %+v", mdns["fake-ip-filter"])
	}

	// 5. DNS takeover enabled while ProxyMode=off must force enhanced-mode=redir-host to avoid fake-ip blackout,
	// even when the subscription YAML explicitly specifies enhanced-mode: fake-ip.
	fakeIPSub := `
mixed-port: 7892
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver:
    - 223.5.5.5
proxies: []
rules:
  - MATCH,DIRECT
`
	outDNSOnly, err := c.Compile(context.Background(), []byte(fakeIPSub), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ProxyMode:       "off",
		EnsureDNSListen: ":1053",
	})
	if err != nil {
		t.Fatalf("Compile dns-only with proxy_mode=off failed: %v", err)
	}
	var parsedDNSOnly map[string]any
	if err := yaml.Unmarshal(outDNSOnly, &parsedDNSOnly); err != nil {
		t.Fatalf("unmarshal dns-only failed: %v", err)
	}
	dnsOnly := parsedDNSOnly["dns"].(map[string]any)
	if dnsOnly["enhanced-mode"] != "redir-host" {
		t.Fatalf("expected enhanced-mode=redir-host when ProxyMode=off & EnsureDNSListen set, got %v", dnsOnly["enhanced-mode"])
	}
	if !containsStringAny(dnsOnly["fake-ip-filter"], "router.asus.com") {
		t.Fatalf("expected router.asus.com injected into existing dns fake-ip-filter, got %+v", dnsOnly["fake-ip-filter"])
	}

	// 6. Compact GeoData mode (ConfigDir without geosite.dat): synthesized DNS must omit geosite:* entries
	// so Mihomo startup never blocks trying to download geosite.dat from GitHub.
	emptyConfigDir := t.TempDir()
	outCompact, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ConfigDir:       emptyConfigDir,
		ProxyMode:       "off",
		EnsureDNSListen: ":1053",
	})
	if err != nil {
		t.Fatalf("Compile compact geodata DNS failed: %v", err)
	}
	var parsedCompact map[string]any
	if err := yaml.Unmarshal(outCompact, &parsedCompact); err != nil {
		t.Fatalf("unmarshal compact failed: %v", err)
	}
	compactDNS := parsedCompact["dns"].(map[string]any)
	if compactDNS["enhanced-mode"] != "redir-host" {
		t.Fatalf("expected synthesized DNS enhanced-mode=redir-host when ProxyMode=off, got %v", compactDNS["enhanced-mode"])
	}
	if containsStringAny(compactDNS["fake-ip-filter"], "geosite:private") {
		t.Fatalf("expected geosite:private stripped when geosite.dat missing, got %+v", compactDNS["fake-ip-filter"])
	}
	if nsp, ok := compactDNS["nameserver-policy"].(map[string]any); ok {
		if _, hasGeo := nsp["geosite:cn"]; hasGeo {
			t.Fatalf("expected geosite:cn stripped from nameserver-policy when geosite.dat missing, got %+v", nsp)
		}
	}
}

func containsStringAny(v any, target string) bool {
	items, ok := v.([]any)
	if !ok {
		return false
	}
	for _, it := range items {
		if s, ok := it.(string); ok && s == target {
			return true
		}
	}
	return false
}
