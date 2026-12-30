package home

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestBuildEndpointExportAllProtocolsAndIPv6(t *testing.T) {
	snell, _ := config.NormalizeAndValidateHomeEndpoint(config.HomeEndpoint{
		ID: "ep-snell", Name: "家里Snell", Enabled: true, Protocol: config.HomeProtocolSnell, Port: 10815,
	}, nil)
	bSnell := BuildEndpointExport(snell, "ddns", "home.example.com", 10815, []string{"192.168.1.0/24"})
	if !strings.Contains(bSnell.SurgeLine, "snell, home.example.com, 10815") {
		t.Fatalf("unexpected snell surge line: %s", bSnell.SurgeLine)
	}
	if !strings.Contains(bSnell.ClashYAML, "type: snell") {
		t.Fatalf("unexpected snell clash yaml: %s", bSnell.ClashYAML)
	}

	vless, _ := config.NormalizeAndValidateHomeEndpoint(config.HomeEndpoint{
		ID: "ep-vless", Name: "Home-VLESS", Enabled: true, Protocol: config.HomeProtocolVLESS, Listen: "0.0.0.0", Port: 10817,
	}, nil)
	bVless := BuildEndpointExport(vless, "direct_v6", "240e:123::1", 10817, nil)
	if !strings.Contains(bVless.ShareURI, "@[240e:123::1]:10817?") || !strings.Contains(bVless.ShareURI, "security=reality") {
		t.Fatalf("unexpected vless ipv6 uri: %s", bVless.ShareURI)
	}
	if len(bVless.Warnings) == 0 {
		t.Fatalf("expected ipv6 listen=0.0.0.0 warning")
	}

	hy2, _ := config.NormalizeAndValidateHomeEndpoint(config.HomeEndpoint{
		ID: "ep-hy2", Name: "Home-Hy2", Enabled: true, Protocol: config.HomeProtocolHysteria2, Port: 18443, Hy2Obfs: "salamander",
	}, nil)
	bHy2 := BuildEndpointExport(hy2, "relay", "vps.example.com", 28443, []string{"10.0.0.0/24"})
	if !strings.HasPrefix(bHy2.ShareURI, "hysteria2://") || !strings.Contains(bHy2.ShareURI, "@vps.example.com:28443/") {
		t.Fatalf("unexpected hy2 relay uri: %s", bHy2.ShareURI)
	}
	if !strings.Contains(bHy2.ShareURI, "obfs=salamander") || !strings.Contains(bHy2.ShareURI, "pinSHA256=") {
		t.Fatalf("missing hy2 obfs/pin in uri: %s", bHy2.ShareURI)
	}
	if len(bHy2.ClashRules) != 1 || !strings.Contains(bHy2.ClashRules[0], "10.0.0.0/24") {
		t.Fatalf("unexpected clash rules: %+v", bHy2.ClashRules)
	}
}

func TestProbeTailscaleUnixSocket(t *testing.T) {
	// Keep unix socket path short (<104 bytes for macOS sun_path limit).
	dir, err := os.MkdirTemp("/tmp", "glash-ts-*")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	defer os.RemoveAll(dir)
	sockPath := filepath.Join(dir, "ts.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	defer ln.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/localapi/v0/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"BackendState": "Running",
			"TailscaleIPs": []string{"100.64.10.20", "fd7a:115c:a1e0::10"},
			"Self": map[string]any{
				"HostName":       "home-nas",
				"DNSName":        "home-nas.tail1234.ts.net.",
				"Online":         true,
				"ExitNodeOption": true,
				"PrimaryRoutes":  []string{"192.168.1.0/24"},
			},
			"CurrentTailnet": map[string]any{
				"Name":           "demo.ts.net",
				"MagicDNSSuffix": "tail1234.ts.net",
			},
			"Peer": map[string]any{
				"p1": map[string]any{"Online": true},
				"p2": map[string]any{"Online": false},
			},
		})
	})
	mux.HandleFunc("/localapi/v0/prefs", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"AdvertiseRoutes": []string{"192.168.1.0/24", "10.0.0.0/24", "0.0.0.0/0"},
		})
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	st := ProbeTailscale(context.Background(), sockPath)
	if !st.Available || st.DetectionSource != "localapi" || !st.Online {
		t.Fatalf("unexpected tailscale status: %+v", st)
	}
	if st.TailscaleIPv4 != "100.64.10.20" || st.SelfHostname != "home-nas" || st.DNSName != "home-nas.tail1234.ts.net" {
		t.Fatalf("unexpected tailscale identity: %+v", st)
	}
	if st.PeerCount != 2 || st.OnlinePeerCount != 1 || !st.IsExitNode {
		t.Fatalf("unexpected peer/exit state: %+v", st)
	}
	if len(st.AdvertisedRoutes) != 2 {
		t.Fatalf("expected 2 merged advertised routes (excluding 0.0.0.0/0), got %+v", st.AdvertisedRoutes)
	}
}
