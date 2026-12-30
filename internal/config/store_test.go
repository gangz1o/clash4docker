package config

import (
	"bytes"
	"errors"
	"os"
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

	// 4. Small runtime config caches in RAM; oversized (>256KiB) config bypasses heap cache.
	small := []byte("mixed-port: 7892\nproxies: []\n")
	if err := st.WriteRuntimeConfig(small); err != nil {
		t.Fatalf("WriteRuntimeConfig small failed: %v", err)
	}
	if !st.runtimeCached || len(st.runtimeCache) != len(small) {
		t.Fatal("expected small runtime config to be cached")
	}
	if stamp := st.RuntimeConfigStamp(); !stamp.Exists || stamp.Size != int64(len(small)) {
		t.Fatalf("unexpected RuntimeConfigStamp: %+v", stamp)
	}

	large := bytes.Repeat([]byte("# filler line for large subscription config\n"), 8000) // ~352KiB
	if err := st.WriteRuntimeConfig(large); err != nil {
		t.Fatalf("WriteRuntimeConfig large failed: %v", err)
	}
	if st.runtimeCached || st.runtimeCache != nil {
		t.Fatal("expected oversized runtime config (>256KiB) NOT to pin Go heap cache")
	}
	readBack, err := st.ReadRuntimeConfig()
	if err != nil || !bytes.Equal(readBack, large) {
		t.Fatalf("ReadRuntimeConfig large mismatch: err=%v len=%d", err, len(readBack))
	}
	if st.runtimeCached || st.runtimeCache != nil {
		t.Fatal("expected ReadRuntimeConfig on oversized file not to populate heap cache")
	}

	// 5. Fast zero-clone getters and streaming snapshot/restore roundtrip.
	sec, err := st.LoadSettingsSecret()
	if err != nil || sec != "s1" {
		t.Fatalf("LoadSettingsSecret mismatch: sec=%q err=%v", sec, err)
	}
	snapMeta, err := st.SaveSnapshotFromFileWithState("streaming-test", st.ConfigFile(), nil)
	if err != nil || snapMeta.SizeBytes != int64(len(large)) {
		t.Fatalf("SaveSnapshotFromFileWithState failed: meta=%+v err=%v", snapMeta, err)
	}
	if err := st.WriteRuntimeConfig([]byte("mixed-port: 1111\n")); err != nil {
		t.Fatalf("overwrite config failed: %v", err)
	}
	if err := st.RestoreRuntimeConfigFromSnapshot(snapMeta.ID); err != nil {
		t.Fatalf("RestoreRuntimeConfigFromSnapshot failed: %v", err)
	}
	restored, err := st.ReadRuntimeConfig()
	if err != nil || !bytes.Equal(restored, large) {
		t.Fatalf("restored config mismatch: err=%v len=%d", err, len(restored))
	}

	// 6. PurgeMemoryCache drops runtime cache cleanly.
	_ = st.WriteRuntimeConfig(small)
	st.PurgeMemoryCache()
	if st.runtimeCached || st.runtimeCache != nil {
		t.Fatal("expected PurgeMemoryCache to clear runtimeCache")
	}
}

func TestStoreRemoveProfileYAMLPreservesOverrides(t *testing.T) {
	st := NewStore(t.TempDir())
	if err := st.Init(); err != nil {
		t.Fatalf("Init failed: %v", err)
	}
	if err := st.WriteProfileContent("prof-comp", []byte("rules:\n  - MATCH,DIRECT\n")); err != nil {
		t.Fatalf("WriteProfileContent failed: %v", err)
	}
	ov := DefaultOverrides()
	ov.YAMLOverride = "mode: rule"
	if err := st.SaveProfileOverrides("prof-comp", ov); err != nil {
		t.Fatalf("SaveProfileOverrides failed: %v", err)
	}

	if err := st.RemoveProfileYAML("prof-comp"); err != nil {
		t.Fatalf("RemoveProfileYAML failed: %v", err)
	}
	if _, err := st.ReadProfileContent("prof-comp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected ErrNotExist after RemoveProfileYAML, got %v", err)
	}
	// Removing again is idempotent.
	if err := st.RemoveProfileYAML("prof-comp"); err != nil {
		t.Fatalf("second RemoveProfileYAML should be idempotent, got %v", err)
	}
	gotOv, err := st.LoadProfileOverrides("prof-comp")
	if err != nil || gotOv.YAMLOverride != "mode: rule" {
		t.Fatalf("RemoveProfileYAML must preserve overrides, got %+v err=%v", gotOv, err)
	}
}
