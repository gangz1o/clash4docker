package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestAndroidSandboxCompilerOptionsAndNetworkUpdate(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir:             dir,
		GeodataDir:            filepath.Join(dir, "geodata"),
		HooksDir:              filepath.Join(dir, "hooks"),
		EnsureDNSListen:       "127.0.0.1:1053",
		OpenWrtProxyMode:      "tproxy",
		AndroidSandbox:        true,
		AndroidSystemDNS:      []string{"192.168.1.1", "127.0.0.1", "fe80::1"},
		AndroidPrivateDNSHost: "dns.alidns.com",
	}, "3.9.2-android")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	if !svc.hasOpenWrtCompilerOverrides() {
		t.Fatal("expected hasOpenWrtCompilerOverrides() == true when AndroidSandbox is enabled")
	}

	opts := svc.compilerOptions(false, "test")
	if !opts.AndroidSandbox {
		t.Fatal("expected compilerOptions.AndroidSandbox == true")
	}
	if len(opts.AndroidSystemDNS) != 1 || opts.AndroidSystemDNS[0] != "192.168.1.1" {
		t.Fatalf("unexpected initial AndroidSystemDNS: %v", opts.AndroidSystemDNS)
	}
	if opts.AndroidPrivateDNSHost != "dns.alidns.com" {
		t.Fatalf("unexpected initial AndroidPrivateDNSHost: %q", opts.AndroidPrivateDNSHost)
	}

	// Identical network snapshot is a no-op.
	if changed := svc.UpdateAndroidNetwork([]string{"192.168.1.1", "198.19.0.2"}, "dns.alidns.com"); changed {
		t.Fatal("expected identical UpdateAndroidNetwork to return false")
	}

	// Switching Wi-Fi -> Cellular updates stored network DNS for subsequent compiles.
	if changed := svc.UpdateAndroidNetwork([]string{"10.0.0.2", "223.5.5.5"}, ""); !changed {
		t.Fatal("expected changed UpdateAndroidNetwork to return true")
	}
	opts2 := svc.compilerOptions(false, "test")
	if len(opts2.AndroidSystemDNS) != 2 || opts2.AndroidSystemDNS[0] != "10.0.0.2" || opts2.AndroidPrivateDNSHost != "" {
		t.Fatalf("unexpected updated Android compiler options: dns=%v priv=%q", opts2.AndroidSystemDNS, opts2.AndroidPrivateDNSHost)
	}

	// Verify actual compiled YAML uses the updated Android DNS and strips routing-mark.
	raw := []byte(`
mixed-port: 7892
routing-mark: 255
dns:
  enable: true
  default-nameserver:
    - system
  nameserver:
    - system
proxies:
  - name: N1
    type: socks5
    server: node.example.com
    port: 1080
proxy-groups:
  - name: Main
    type: select
    proxies:
      - N1
rules:
  - MATCH,Main
`)
	compiled, err := svc.compiler.Compile(context.Background(), raw, config.DefaultSettings(), config.DefaultOverrides(), opts2)
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	text := string(compiled)
	if strings.Contains(text, "routing-mark") || strings.Contains(text, "- system") || !strings.Contains(text, "10.0.0.2") {
		t.Fatalf("unexpected compiled Android YAML:\n%s", text)
	}

	// Verify byte-identical check & transient empty DNS (elevator/link loss) guard.
	if !bytesEqualByHash(compiled, append([]byte(nil), compiled...)) {
		t.Fatal("expected bytesEqualByHash to match identical bytes")
	}
	if bytesEqualByHash(compiled, []byte("different")) {
		t.Fatal("expected bytesEqualByHash to reject different bytes")
	}
	if changed := svc.UpdateAndroidNetwork(nil, ""); !changed {
		t.Fatal("expected clearing DNS to update stored state")
	}
	svc.androidNet.mu.RLock()
	hasTimer := svc.androidNet.debounceTimer != nil
	svc.androidNet.mu.RUnlock()
	if hasTimer {
		t.Fatal("expected empty DNS link-loss transition not to schedule a Mihomo reload")
	}
	_ = os.RemoveAll(dir)
}
