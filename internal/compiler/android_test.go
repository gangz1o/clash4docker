package compiler

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestFilterAndroidSystemDNS(t *testing.T) {
	got := FilterAndroidSystemDNS([]string{
		"127.0.0.1",
		"::1",
		"0.0.0.0",
		"169.254.1.1",
		"fe80::1",
		"198.18.0.5",
		"198.19.0.2",
		"fdfe:dcba:9876::2",
		"224.0.0.251",
		"not-an-ip",
		"192.168.1.1:53",
		"192.168.1.1",
		"10.0.0.1:5353",
		"2400:3200::1",
		"[2400:3200::1]:53",
	})
	want := []string{"192.168.1.1", "10.0.0.1:5353", "2400:3200::1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterAndroidSystemDNS() = %v, want %v", got, want)
	}
}

func TestAndroidSandboxHardeningRewritesBrokenDNSAndHostileFields(t *testing.T) {
	base := []byte(`
mixed-port: 7892
allow-lan: false
bind-address: 192.168.50.10
routing-mark: 255
interface-name: eth0
tun:
  enable: true
  stack: system
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/15
  respect-rules: true
  default-nameserver:
    - system
    - https://doh.pub/dns-query
  nameserver:
    - system
    - dhcp://eth0
    - https://doh.pub/dns-query
  direct-nameserver:
    - system#DIRECT
  proxy-server-nameserver:
    - system
  nameserver-policy:
    "geosite:cn": system
    "*.corp.local":
      - dhcp://system
      - 10.10.0.1
    "ads.example.com": rcode://refused
proxies:
  - name: HK-1
    type: socks5
    server: hk.example.com
    port: 1080
    routing-mark: 666
    interface-name: pppoe-wan
proxy-groups:
  - name: Main
    type: select
    proxies:
      - HK-1
rules:
  - MATCH,Main
`)

	c := New()
	out, err := c.Compile(context.Background(), base, config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:        true,
		SkipMihomoTest:        true,
		ProxyMode:             "tproxy",
		EnsureDNSListen:       "127.0.0.1:1053",
		AndroidSandbox:        true,
		AndroidSystemDNS:      []string{"192.168.1.1", "fe80::1", "198.19.0.2"},
		AndroidPrivateDNSHost: "dns.alidns.com",
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if _, exists := parsed["routing-mark"]; exists {
		t.Fatalf("top-level routing-mark should be stripped on Android:\n%s", string(out))
	}
	if _, exists := parsed["interface-name"]; exists {
		t.Fatalf("top-level interface-name should be stripped on Android:\n%s", string(out))
	}
	if ba, _ := parsed["bind-address"].(string); ba != "127.0.0.1" {
		t.Fatalf("expected non-loopback bind-address to reset to 127.0.0.1, got %q", ba)
	}
	tunMap := parsed["tun"].(map[string]any)
	if en, _ := tunMap["enable"].(bool); en {
		t.Fatalf("expected tun.enable=false on Android, got %+v", tunMap)
	}

	proxies := parsed["proxies"].([]any)
	p0 := proxies[0].(map[string]any)
	if _, exists := p0["routing-mark"]; exists {
		t.Fatalf("proxy routing-mark should be stripped on Android: %+v", p0)
	}
	if _, exists := p0["interface-name"]; exists {
		t.Fatalf("proxy interface-name should be stripped on Android: %+v", p0)
	}

	dnsMap := parsed["dns"].(map[string]any)
	if listen, _ := dnsMap["listen"].(string); listen != "127.0.0.1:1053" {
		t.Fatalf("unexpected dns.listen: %q", listen)
	}
	if fpr, _ := dnsMap["fake-ip-range"].(string); fpr != "198.18.0.1/16" {
		t.Fatalf("expected overlapping 198.18.0.1/15 fake-ip-range clamped to 198.18.0.1/16, got %q", fpr)
	}

	toStrs := func(v any) []string {
		arr, ok := v.([]any)
		if !ok {
			return nil
		}
		res := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok {
				res = append(res, s)
			}
		}
		return res
	}

	defaultNS := toStrs(dnsMap["default-nameserver"])
	if slices.Contains(defaultNS, "system") || slices.Contains(defaultNS, "https://doh.pub/dns-query") {
		t.Fatalf("default-nameserver must not contain system or domain DoH: %v", defaultNS)
	}
	if len(defaultNS) == 0 || defaultNS[0] != "192.168.1.1" || !slices.Contains(defaultNS, "223.5.5.5") {
		t.Fatalf("expected live Android DNS + fallback IP in default-nameserver, got %v", defaultNS)
	}

	ns := toStrs(dnsMap["nameserver"])
	if slices.Contains(ns, "system") || slices.Contains(ns, "dhcp://eth0") {
		t.Fatalf("nameserver must replace system and dhcp://: %v", ns)
	}
	if !slices.Contains(ns, "192.168.1.1") || !slices.Contains(ns, "223.5.5.5") || !slices.Contains(ns, "https://doh.pub/dns-query") {
		t.Fatalf("unexpected nameserver: %v", ns)
	}

	directNS := toStrs(dnsMap["direct-nameserver"])
	if !slices.Contains(directNS, "192.168.1.1#DIRECT") || !slices.Contains(directNS, "223.5.5.5#DIRECT") {
		t.Fatalf("expected #DIRECT tag preserved on rewritten direct-nameserver, got %v", directNS)
	}

	proxyNS := toStrs(dnsMap["proxy-server-nameserver"])
	if slices.Contains(proxyNS, "system") || !slices.Contains(proxyNS, "192.168.1.1") || !slices.Contains(proxyNS, "223.5.5.5") {
		t.Fatalf("unexpected proxy-server-nameserver: %v", proxyNS)
	}

	pol := dnsMap["nameserver-policy"].(map[string]any)
	cnPol := toStrs(pol["geosite:cn"])
	if !slices.Contains(cnPol, "192.168.1.1") || !slices.Contains(cnPol, "223.5.5.5") {
		t.Fatalf("expected geosite:cn policy system rewritten to IPs, got %#v", pol["geosite:cn"])
	}
	corpPol := toStrs(pol["*.corp.local"])
	if slices.Contains(corpPol, "dhcp://system") || !slices.Contains(corpPol, "10.10.0.1") || !slices.Contains(corpPol, "192.168.1.1") {
		t.Fatalf("unexpected *.corp.local policy: %v", corpPol)
	}
	if ads, _ := pol["ads.example.com"].(string); ads != "rcode://refused" {
		t.Fatalf("expected rcode://refused preserved, got %#v", pol["ads.example.com"])
	}

	fakeIPFilter := toStrs(dnsMap["fake-ip-filter"])
	if !slices.Contains(fakeIPFilter, "dns.alidns.com") {
		t.Fatalf("expected AndroidPrivateDNSHost in fake-ip-filter, got %v", fakeIPFilter)
	}
}

func TestAndroidSandboxSynthesizedDNSWithoutGeoDataAndDoHBackup(t *testing.T) {
	emptyDir := t.TempDir()
	base := []byte(`
proxies:
  - name: JP-1
    type: socks5
    server: jp.example.com
    port: 1080
proxy-groups:
  - name: Main
    type: select
    proxies:
      - JP-1
rules:
  - MATCH,Main
`)

	c := New()
	out, err := c.Compile(context.Background(), base, config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:   true,
		SkipMihomoTest:   true,
		ConfigDir:        emptyDir,
		ProxyMode:        "tproxy",
		EnsureDNSListen:  "127.0.0.1:1053",
		AndroidSandbox:   true,
		AndroidSystemDNS: []string{"10.1.1.1"},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	dnsMap := parsed["dns"].(map[string]any)
	fbFilter := dnsMap["fallback-filter"].(map[string]any)
	if geoip, _ := fbFilter["geoip"].(bool); geoip {
		t.Fatalf("expected fallback-filter.geoip=false when no GeoIP DB exists in configDir, got %+v", fbFilter)
	}
	text := string(out)
	if !strings.Contains(text, androidIPDoHPrimary) {
		t.Fatalf("expected IP-DoH safety net %q in synthesized Android DNS:\n%s", androidIPDoHPrimary, text)
	}

	// Once geoip.metadb exists on disk, synthesized DNS keeps fallback-filter.geoip: true.
	if err := os.WriteFile(filepath.Join(emptyDir, "geoip.metadb"), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write geoip stub: %v", err)
	}
	out2, err := c.Compile(context.Background(), base, config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults:  true,
		SkipMihomoTest:  true,
		ConfigDir:       emptyDir,
		ProxyMode:       "tproxy",
		EnsureDNSListen: "127.0.0.1:1053",
		AndroidSandbox:  true,
	})
	if err != nil {
		t.Fatalf("Compile with geoip.metadb failed: %v", err)
	}
	var parsed2 map[string]any
	if err := yaml.Unmarshal(out2, &parsed2); err != nil {
		t.Fatalf("unmarshal2 failed: %v", err)
	}
	fb2 := parsed2["dns"].(map[string]any)["fallback-filter"].(map[string]any)
	if geoip, _ := fb2["geoip"].(bool); !geoip {
		t.Fatalf("expected fallback-filter.geoip=true when geoip.metadb exists, got %+v", fb2)
	}
}

func TestAndroidSandboxDisabledLeavesDesktopRouterConfigUntouched(t *testing.T) {
	base := []byte(`
mixed-port: 7892
routing-mark: 255
interface-name: eth0
dns:
  enable: true
  default-nameserver:
    - system
  nameserver:
    - system
proxies:
  - name: JP-1
    type: socks5
    server: 1.1.1.1
    port: 1080
proxy-groups:
  - name: Main
    type: select
    proxies:
      - JP-1
rules:
  - MATCH,Main
`)
	out, err := New().Compile(context.Background(), base, config.DefaultSettings(), config.DefaultOverrides(), Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	text := string(out)
	for _, want := range []string{"routing-mark: 255", "interface-name: eth0", "- system"} {
		if !strings.Contains(text, want) {
			t.Fatalf("non-Android compile should preserve %q:\n%s", want, text)
		}
	}
}
