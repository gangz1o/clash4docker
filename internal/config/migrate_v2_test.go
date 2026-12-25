package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLegacyEnvValidation(t *testing.T) {
	base := map[string]string{
		"SUB_URL":            `"https://example.com/sub"`,
		"SECRET":             `'my-secret'`,
		"ALLOW_LAN":          "true",
		"IPV6_ENABLED":       "false",
		"MODE":               "global",
		"HTTP_PORT":          "17890",
		"SOCKS_PORT":         "17891",
		"MIXED_PORT":         "17892",
		"AUTHENTICATION":     "alice:pass1, bob:pass2",
		"TUN_ENABLED":        "true",
		"TUN_AUTO_REDIRECT":  "false",
		"DNS_OVERRIDE":       "true",
		"SUB_CRON":           "0 */6 * * *",
		"SUB_USER_AGENT":     "clash.meta",
		"SAFE_PATHS":         "/custom/path",
	}
	env, err := ParseLegacyEnv(func(k string) string { return base[k] })
	if err != nil {
		t.Fatalf("expected valid env, got error: %v", err)
	}
	if env.SubURL != "https://example.com/sub" || env.Secret != "my-secret" {
		t.Fatalf("quotes not stripped properly: %+v", env)
	}

	settings := DefaultSettings()
	if err := env.ApplyToSettings(&settings); err != nil {
		t.Fatalf("ApplyToSettings failed: %v", err)
	}
	if settings.Ports.HTTPPort != 17890 || settings.Ports.MixedPort != 17892 {
		t.Fatalf("unexpected ports: %+v", settings.Ports)
	}
	if settings.General.IPv6 == nil || *settings.General.IPv6 != false {
		t.Fatalf("expected ipv6=false")
	}
	if !settings.TUN.Managed || !settings.TUN.Enable || settings.TUN.AutoRedirect {
		t.Fatalf("unexpected tun settings: %+v", settings.TUN)
	}
	if len(settings.Authentication) != 2 || settings.Authentication[1] != "bob:pass2" {
		t.Fatalf("unexpected auth entries: %+v", settings.Authentication)
	}

	// Reject invalid values.
	badCases := []map[string]string{
		{"MODE": "invalid"},
		{"ALLOW_LAN": "maybe"},
		{"HTTP_PORT": "70000"},
		{"SECRET": "line1\nline2"},
	}
	for _, tc := range badCases {
		if _, err := ParseLegacyEnv(func(k string) string { return tc[k] }); err == nil {
			t.Fatalf("expected error for invalid env %+v", tc)
		}
	}
}

func TestStorePersistenceAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := store.Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if store.IsReadOnly() {
		t.Fatalf("expected writable store")
	}

	s := DefaultSettings()
	s.Secret = "s3cr3t"
	s.Initialized = true
	if err := store.SaveSettings(s); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	loaded, err := store.LoadSettings()
	if err != nil || loaded.Secret != "s3cr3t" || !loaded.Initialized {
		t.Fatalf("LoadSettings mismatch: %+v err=%v", loaded, err)
	}

	for i := 0; i < 12; i++ {
		if _, err := store.SaveSnapshot("test", []byte("mixed-port: 7892\nproxies: []\n")); err != nil {
			t.Fatalf("SaveSnapshot failed: %v", err)
		}
	}
	snaps, err := store.ListSnapshots()
	if err != nil {
		t.Fatalf("ListSnapshots failed: %v", err)
	}
	if len(snaps) != maxSnapshots {
		t.Fatalf("expected %d pruned snapshots, got %d", maxSnapshots, len(snaps))
	}

	// Verify path traversal guard.
	if _, err := store.ReadSnapshot("../settings"); err == nil {
		t.Fatalf("expected unsafe snapshot id to be rejected")
	}
	if _, err := os.Stat(filepath.Join(dir, "glash", "settings.yaml")); err != nil {
		t.Fatalf("expected settings.yaml to exist: %v", err)
	}
}
