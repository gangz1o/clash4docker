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

	// 5. Non-semver Smart builds use glash/bin/meta.json timestamp instead of unreliable ModTime.
	writeFakeMihomo(t, managed, "alpha-smart-99aa11b")
	bInfo, err := os.Stat(bundled)
	if err != nil {
		t.Fatalf("stat bundled: %v", err)
	}
	// Make managed file mtime older than bundled, but record a newer InstalledAt in meta.json.
	older := bInfo.ModTime().Add(-2 * time.Hour)
	_ = os.Chtimes(managed, older, older)
	if err := writeManagedCoreMeta(store, managedCoreMeta{
		Version:     "alpha-smart-99aa11b",
		Variant:     mihomo.CoreVariantSmart,
		InstalledAt: bInfo.ModTime().Add(time.Hour),
	}); err != nil {
		t.Fatalf("writeManagedCoreMeta: %v", err)
	}
	bin, ver = resolveInitialMihomoBin(bundled, store)
	if bin != managed || ver != "alpha-smart-99aa11b" {
		t.Fatalf("meta.json newer smart managed: got (%s, %s), want (%s, alpha-smart-99aa11b)", bin, ver, managed)
	}

	// If image is rebuilt newer than meta.json InstalledAt, bundled wins even if managed mtime is newer.
	newer := bInfo.ModTime().Add(2 * time.Hour)
	_ = os.Chtimes(managed, newer, newer)
	if err := writeManagedCoreMeta(store, managedCoreMeta{
		Version:     "alpha-smart-99aa11b",
		Variant:     mihomo.CoreVariantSmart,
		InstalledAt: bInfo.ModTime().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("writeManagedCoreMeta older: %v", err)
	}
	bin, ver = resolveInitialMihomoBin(bundled, store)
	if bin != bundled || ver != "alpha-smart-15d3fbb" {
		t.Fatalf("meta.json older smart managed: got (%s, %s), want (%s, alpha-smart-15d3fbb)", bin, ver, bundled)
	}
}

func TestCopyFileAtomicStreaming(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	dst := filepath.Join(dir, "dst.bin")
	want := []byte("streaming-copy-payload-0123456789")
	if err := os.WriteFile(src, want, 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	if err := copyFileAtomic(src, dst, 0o755); err != nil {
		t.Fatalf("copyFileAtomic: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(want) {
		t.Fatalf("copied content mismatch: err=%v got=%q", err, string(got))
	}
	info, err := os.Stat(dst)
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("expected executable permission on dst, mode=%v err=%v", info.Mode(), err)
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

func TestManagedMihomoBinEnvOverrideAndSymlinkGeodata(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	cfgDir := t.TempDir()
	ramDir := t.TempDir()
	ramBin := filepath.Join(ramDir, "bin", "mihomo")
	ramGeo := filepath.Join(ramDir, "geodata")
	if err := os.MkdirAll(ramGeo, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ramGeo, "geoip.metadb"), []byte("fake-geoip"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFakeMihomo(t, ramBin, "v1.19.33")
	t.Setenv("GLASH_MANAGED_MIHOMO_BIN", ramBin)

	svc, err := NewService(Options{
		ConfigDir:      cfgDir,
		GeodataDir:     ramGeo,
		MihomoBin:      ramBin,
		SymlinkGeodata: true,
	}, "3.5.0")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	if got := managedMihomoBinPath(svc.store); got != ramBin {
		t.Fatalf("expected managedMihomoBinPath=%q, got %q", ramBin, got)
	}
	if got := svc.geodataWriteDir(); got != ramGeo {
		t.Fatalf("expected geodataWriteDir=%q when SymlinkGeodata=true, got %q", ramGeo, got)
	}

	// Verify bundled geodata in RAM dir was linked (NOT copied) into cfgDir.
	svc.installBundledGeodata()
	targetGeo := filepath.Join(cfgDir, "geoip.metadb")
	info, err := os.Lstat(targetGeo)
	if err != nil {
		t.Fatalf("expected geoip.metadb symlink in cfgDir: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected geoip.metadb to be a zero-copy symlink, got mode %v", info.Mode())
	}
	linkTarget, err := os.Readlink(targetGeo)
	if err != nil || linkTarget != filepath.Join(ramGeo, "geoip.metadb") {
		t.Fatalf("unexpected symlink target: %q (err=%v)", linkTarget, err)
	}
}
