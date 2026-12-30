package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestServiceGetLiteStatusAndPowerSaveLifecycle(t *testing.T) {
	cfgDir := t.TempDir()
	fakeBin := filepath.Join(t.TempDir(), "mihomo")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write fake mihomo: %v", err)
	}

	svc, err := NewService(Options{
		ConfigDir:   cfgDir,
		MihomoBin:   fakeBin,
		InternalCtl: "127.0.0.1:19191",
	}, "3.8.0-test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	// Write a runtime config and active profile to verify LiteStatus populates ports, bind-address, auth, and activeProfile.
	runtimeYAML := `
mixed-port: 17892
socks-port: 17891
port: 17890
bind-address: "127.0.0.1"
authentication:
  - "alice:s3cr3t"
proxies: []
rules:
  - MATCH,DIRECT
`
	if err := svc.Store().WriteRuntimeConfig([]byte(runtimeYAML)); err != nil {
		t.Fatalf("WriteRuntimeConfig: %v", err)
	}
	if err := svc.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "p1",
		Items:    []config.Profile{{ID: "p1", Name: "Primary Sub", Type: config.ProfileTypeLocal}},
	}); err != nil {
		t.Fatalf("SaveProfiles: %v", err)
	}

	lite := svc.GetLiteStatus()
	if lite.Running || lite.PID != 0 {
		t.Fatalf("expected not running, got %+v", lite)
	}
	if lite.ActiveProfile != "Primary Sub" {
		t.Fatalf("expected ActiveProfile='Primary Sub', got %q", lite.ActiveProfile)
	}
	if lite.MixedPort != 17892 || lite.SocksPort != 17891 || lite.HTTPPort != 17890 {
		t.Fatalf("unexpected ports in LiteStatus: %+v", lite)
	}
	if lite.ControlAddr != "127.0.0.1:19191" || lite.ControlSecret == "" {
		t.Fatalf("unexpected control addr/secret: %+v", lite)
	}
	if lite.BindAddress != "127.0.0.1" || !lite.HasCore {
		t.Fatalf("unexpected bindAddress/hasCore: %+v", lite)
	}
	if !lite.HasAuth || lite.AuthUser != "alice" || lite.AuthPass != "s3cr3t" {
		t.Fatalf("unexpected auth credentials in LiteStatus: hasAuth=%v user=%q", lite.HasAuth, lite.AuthUser)
	}

	// SetPowerSaveMode propagates cleanly to telemetry and autoswitch.
	svc.SetPowerSaveMode(true)
	if !svc.IsPowerSaveMode() || !svc.telemetry.IsPaused() || !svc.autoSwitch.IsPaused() {
		t.Fatal("expected SetPowerSaveMode(true) to pause telemetry and autoswitch")
	}
	svc.SetPowerSaveMode(false)
	if svc.IsPowerSaveMode() || svc.telemetry.IsPaused() || svc.autoSwitch.IsPaused() {
		t.Fatal("expected SetPowerSaveMode(false) to resume telemetry and autoswitch")
	}

	// Shutdown cancels baseCtx, unregisters pressure hook & supervisor listener, and purges prober cache cleanly.
	svc.Shutdown()
	if svc.baseCtx.Err() == nil {
		t.Fatal("expected Shutdown() to cancel service baseCtx")
	}
}
