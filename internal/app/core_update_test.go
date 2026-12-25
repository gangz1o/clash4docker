package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

func writeFakeMihomo(t *testing.T, path, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	script := "#!/bin/sh\necho 'Mihomo Meta " + version + " linux amd64 with go1.24.0'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake mihomo %s: %v", path, err)
	}
}

func TestResolveInitialMihomoBinPrefersNewerVersion(t *testing.T) {
	cfgDir := t.TempDir()
	store := config.NewStore(cfgDir)
	if err := store.Init(); err != nil {
		t.Fatalf("store.Init: %v", err)
	}

	bundled := filepath.Join(t.TempDir(), "mihomo")
	managed := managedMihomoBinPath(store)

	// 1. Only bundled exists -> picks bundled.
	writeFakeMihomo(t, bundled, "v1.19.33")
	bin, ver := resolveInitialMihomoBin(bundled, store)
	if bin != bundled || ver != "v1.19.33" {
		t.Fatalf("only bundled: got (%s, %s)", bin, ver)
	}

	// 2. Managed binary is newer -> picks managed (survives container restart).
	writeFakeMihomo(t, managed, "v1.19.35")
	bin, ver = resolveInitialMihomoBin(bundled, store)
	if bin != managed || ver != "v1.19.35" {
		t.Fatalf("newer managed: got (%s, %s), want (%s, v1.19.35)", bin, ver, managed)
	}

	// 3. Docker image updated with newer bundled binary -> prefers newer bundled.
	writeFakeMihomo(t, bundled, "v1.20.0")
	bin, ver = resolveInitialMihomoBin(bundled, store)
	if bin != bundled || ver != "v1.20.0" {
		t.Fatalf("newer bundled image: got (%s, %s), want (%s, v1.20.0)", bin, ver, bundled)
	}

	// 4. Container switched to Smart image while managed binary is official -> prefers bundled Smart binary.
	writeFakeMihomo(t, bundled, "alpha-smart-15d3fbb")
	writeFakeMihomo(t, managed, "v1.20.1")
	bin, ver = resolveInitialMihomoBin(bundled, store)
	if bin != bundled || ver != "alpha-smart-15d3fbb" {
		t.Fatalf("variant switch to smart: got (%s, %s), want (%s, alpha-smart-15d3fbb)", bin, ver, bundled)
	}
}

func TestBuildCoreUpdateInfoDetectsUpdate(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	cfgDir := t.TempDir()
	bundled := filepath.Join(t.TempDir(), "mihomo")
	writeFakeMihomo(t, bundled, "v1.19.33")

	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: bundled,
	}, "3.0.0-test")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	if got := svc.GetOverview().Mihomo.Version; got != "v1.19.33" {
		t.Fatalf("expected initial probed version v1.19.33 even while stopped, got %q", got)
	}

	info := svc.buildCoreUpdateInfo(context.Background(), mihomo.ReleaseInfo{
		TagName:     "v1.19.35",
		HTMLURL:     "https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.35",
		DownloadURL: "https://example.invalid/mihomo.gz",
		AssetName:   "mihomo.gz",
		CheckSource: "github-api",
	}, time.Now().UTC())

	if !info.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=true for v1.19.33 -> v1.19.35: %+v", info)
	}
	if info.Source != "bundled" {
		t.Fatalf("expected source=bundled, got %q", info.Source)
	}

	sameInfo := svc.buildCoreUpdateInfo(context.Background(), mihomo.ReleaseInfo{
		TagName:     "v1.19.33",
		DownloadURL: "https://example.invalid/mihomo.gz",
	}, time.Now().UTC())
	if sameInfo.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false for same version: %+v", sameInfo)
	}
}
