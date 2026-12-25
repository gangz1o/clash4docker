package config

import (
	"bytes"
	"testing"
)

func TestStoreCacheSessionKeyAndScopedOverrides(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	if err := st.Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	// 1. Session key persists across fresh Store instances.
	k1 := st.LoadOrCreateSessionKey()
	if len(k1) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(k1))
	}
	st2 := NewStore(dir)
	if err := st2.Init(); err != nil {
		t.Fatalf("st2 Init failed: %v", err)
	}
	k2 := st2.LoadOrCreateSessionKey()
	if !bytes.Equal(k1, k2) {
		t.Fatal("expected persisted session key to match across reloads")
	}

	// 2. Write-through cache isolation (mutating returned copy does not corrupt cache).
	settings := DefaultSettings()
	settings.Secret = "s1"
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	loaded, err := st.LoadSettings()
	if err != nil || loaded.Secret != "s1" {
		t.Fatalf("LoadSettings mismatch: %+v %v", loaded, err)
	}
	loaded.Secret = "mutated-local-copy"
	loaded2, _ := st.LoadSettings()
	if loaded2.Secret != "s1" {
		t.Fatalf("cache was mutated externally: got %q", loaded2.Secret)
	}

	// 3. Per-profile isolated overrides and LAN devices persistence.
	ov := DefaultOverrides()
	ov.YAMLOverride = "mode: global"
	if err := st.SaveProfileOverrides("prof-abc", ov); err != nil {
		t.Fatalf("SaveProfileOverrides failed: %v", err)
	}
	gotOv, err := st2.LoadProfileOverrides("prof-abc")
	if err != nil || gotOv.YAMLOverride != "mode: global" {
		t.Fatalf("LoadProfileOverrides mismatch: %+v %v", gotOv, err)
	}

	devs := []DeviceAlias{{IP: "192.168.1.88", Name: "Apple TV", Target: "DIRECT"}}
	if err := st.SaveDevices(devs); err != nil {
		t.Fatalf("SaveDevices failed: %v", err)
	}
	gotDevs, err := st2.LoadDevices()
	if err != nil || len(gotDevs) != 1 || gotDevs[0].Name != "Apple TV" {
		t.Fatalf("LoadDevices mismatch: %+v %v", gotDevs, err)
	}
}
