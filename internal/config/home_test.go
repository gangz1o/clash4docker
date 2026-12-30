package config

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
)

func TestNormalizeAndValidateHomeEndpointsAllProtocols(t *testing.T) {
	cases := []struct {
		name  string
		input HomeEndpoint
		check func(t *testing.T, ep HomeEndpoint)
	}{
		{
			name: "snell defaults",
			input: HomeEndpoint{
				Enabled:  true,
				Protocol: HomeProtocolSnell,
				Port:     10815,
			},
			check: func(t *testing.T, ep HomeEndpoint) {
				if ep.SnellVersion != 4 {
					t.Fatalf("expected snell version 4, got %d", ep.SnellVersion)
				}
				if len(ep.PSK) < 16 {
					t.Fatalf("expected generated PSK, got %q", ep.PSK)
				}
				if ep.RouteMode != HomeRouteLANOnly {
					t.Fatalf("expected default lan_only route mode, got %q", ep.RouteMode)
				}
				if ep.RelayTransport() != "tcp" {
					t.Fatalf("expected tcp relay transport for snell, got %q", ep.RelayTransport())
				}
			},
		},
		{
			name: "shadowsocks 2022 auto key",
			input: HomeEndpoint{
				Enabled:  true,
				Protocol: HomeProtocolShadowsocks,
				Port:     10816,
				Cipher:   "2022-blake3-aes-128-gcm",
				UDP:      true,
			},
			check: func(t *testing.T, ep HomeEndpoint) {
				raw, err := base64.StdEncoding.DecodeString(ep.Password)
				if err != nil || len(raw) != 16 {
					t.Fatalf("expected 16-byte base64 key, got %q (%v)", ep.Password, err)
				}
				if ep.RelayTransport() != "both" {
					t.Fatalf("expected both transport for ss+udp, got %q", ep.RelayTransport())
				}
			},
		},
		{
			name: "vless reality auto x25519 keypair",
			input: HomeEndpoint{
				Enabled:  true,
				Protocol: HomeProtocolVLESS,
				Port:     10817,
			},
			check: func(t *testing.T, ep HomeEndpoint) {
				if !isValidUUID(ep.UUID) {
					t.Fatalf("invalid UUID: %q", ep.UUID)
				}
				pub, err := DeriveRealityPublicKey(ep.RealityPrivKey)
				if err != nil || pub != ep.RealityPubKey || pub == "" {
					t.Fatalf("derived public key mismatch: pub=%q expected=%q err=%v", pub, ep.RealityPubKey, err)
				}
				if len(ep.RealityShortID) != 16 {
					t.Fatalf("expected 16-hex short id, got %q", ep.RealityShortID)
				}
			},
		},
		{
			name: "hysteria2 self-signed cert and sha256",
			input: HomeEndpoint{
				Enabled:  true,
				Protocol: HomeProtocolHysteria2,
				Port:     18443,
				Hy2SNI:   "home.example.com",
				Hy2Obfs:  "salamander",
			},
			check: func(t *testing.T, ep HomeEndpoint) {
				if ep.Hy2CertPEM == "" || ep.Hy2KeyPEM == "" {
					t.Fatalf("expected generated PEM cert and key")
				}
				blk, _ := pem.Decode([]byte(ep.Hy2CertPEM))
				if blk == nil {
					t.Fatalf("invalid cert PEM")
				}
				cert, err := x509.ParseCertificate(blk.Bytes)
				if err != nil {
					t.Fatalf("parse cert failed: %v", err)
				}
				if len(cert.DNSNames) != 1 || cert.DNSNames[0] != "home.example.com" {
					t.Fatalf("unexpected SAN DNSNames: %+v", cert.DNSNames)
				}
				if len(strings.Split(ep.Hy2CertSHA256, ":")) != 32 {
					t.Fatalf("unexpected fingerprint: %q", ep.Hy2CertSHA256)
				}
				if ep.Hy2ObfsPass == "" {
					t.Fatalf("expected auto-generated obfs password")
				}
				if ep.RelayTransport() != "udp" {
					t.Fatalf("expected udp relay transport for hy2, got %q", ep.RelayTransport())
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeAndValidateHomeEndpoint(tc.input, nil)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			tc.check(t, got)
		})
	}
}

func TestHomeConfigValidationAndPortConflicts(t *testing.T) {
	// Invalid SS-2022 password length must fail
	if _, err := NormalizeAndValidateHomeEndpoint(HomeEndpoint{
		Enabled:  true,
		Protocol: HomeProtocolShadowsocks,
		Port:     10820,
		Cipher:   "2022-blake3-aes-256-gcm",
		Password: "not-a-valid-32-byte-key",
	}, nil); err == nil {
		t.Fatalf("expected ss-2022 invalid password error")
	}

	// Duplicate enabled ports must fail
	_, err := NormalizeAndValidateHomeConfig(HomeGatewayConfig{
		Endpoints: []HomeEndpoint{
			{Name: "A", Enabled: true, Protocol: HomeProtocolSnell, Port: 10815},
			{Name: "B", Enabled: true, Protocol: HomeProtocolShadowsocks, Port: 10815},
		},
	}, nil)
	if err == nil {
		t.Fatalf("expected duplicate port error")
	}

	// Port conflict with core settings
	cfg, err := NormalizeAndValidateHomeConfig(HomeGatewayConfig{
		Endpoints: []HomeEndpoint{
			{Name: "A", Enabled: true, Protocol: HomeProtocolSnell, Port: 7892},
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected config error: %v", err)
	}
	settings := DefaultSettings()
	settings.Ports.MixedPort = 7892
	if err := ValidateHomePortConflicts(cfg, settings, map[int]string{DefaultAutoSwitchProbePort: "内部隔离探测端口"}); err == nil {
		t.Fatalf("expected port conflict with mixed-port 7892")
	}
}

func TestStoreHomeGatewayRoundTripAndCertPreservation(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := store.Init(); err != nil {
		t.Fatalf("store init: %v", err)
	}
	initial, err := NormalizeAndValidateHomeConfig(HomeGatewayConfig{
		PublicHost: "home.example.com",
		Endpoints: []HomeEndpoint{
			{ID: "home-hy2", Name: "Hy2", Enabled: true, Protocol: HomeProtocolHysteria2, Port: 18443, Hy2SNI: "home.glash.local"},
		},
		Tailscale: HomeTailscaleConfig{
			CoexistGuard:    true,
			DirectRules:     true,
			AdvertiseRoutes: []string{"192.168.1.0/24"},
		},
		Relay: HomeRelayConfig{
			Enabled:    true,
			ServerAddr: "vps.example.com:9443",
			Mappings:   []HomeRelayMapping{{EndpointID: "home-hy2", RemotePort: 28443}},
		},
	}, nil)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if err := store.SaveHomeGateway(initial); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.LoadHomeGateway()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Endpoints[0].Hy2CertPEM != initial.Endpoints[0].Hy2CertPEM {
		t.Fatalf("expected cert PEM persisted across store reload")
	}

	// Simulate JSON API update where PEM fields are omitted (json:"-")
	incoming := CloneHomeGatewayConfig(loaded)
	incoming.Endpoints[0].Hy2CertPEM = ""
	incoming.Endpoints[0].Hy2KeyPEM = ""
	incoming.Endpoints[0].Name = "Hy2-Updated"
	merged, err := NormalizeAndValidateHomeConfig(incoming, &loaded)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if merged.Endpoints[0].Hy2CertPEM != loaded.Endpoints[0].Hy2CertPEM {
		t.Fatalf("expected existing PEM cert preserved when SNI unchanged")
	}
}
