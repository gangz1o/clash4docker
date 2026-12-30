package selfupdate

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFakeGlashd(t *testing.T, path, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	script := "#!/bin/sh\necho 'glashd " + version + " (linux/amd64)'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake glashd %s: %v", path, err)
	}
}

func makeGzipBytes(t *testing.T, payload []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(payload); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestNormalizeAndCompareVersions(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"3.2.0", "v3.2.0"},
		{"v3.2.0", "v3.2.0"},
		{"glashd v3.3.1 (linux/amd64)\n", "v3.3.1"},
		{"glashd v3.4.0-rc.1 (linux/arm64)", "v3.4.0-rc.1"},
		{"3.8.0-desktop", "v3.8.0"},
		{"v3.8.0-android", "v3.8.0"},
	}
	for _, tc := range cases {
		if got := NormalizeVersion(tc.raw); got != tc.want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	if cmp, ok := CompareVersions("3.8.0-desktop", "v3.8.0"); !ok || cmp != 0 {
		t.Fatalf("expected 3.8.0-desktop == v3.8.0, got (%d, %v)", cmp, ok)
	}
	if cmp, ok := CompareVersions("3.8.0-android", "v3.8.0"); !ok || cmp != 0 {
		t.Fatalf("expected 3.8.0-android == v3.8.0, got (%d, %v)", cmp, ok)
	}
	if cmp, ok := CompareVersions("3.8.0-desktop", "v3.9.0"); !ok || cmp != -1 {
		t.Fatalf("expected 3.8.0-desktop < v3.9.0, got (%d, %v)", cmp, ok)
	}
	if cmp, ok := CompareVersions("3.9.0-rc.1", "v3.9.0"); !ok || cmp != -1 {
		t.Fatalf("expected real prerelease 3.9.0-rc.1 < v3.9.0, got (%d, %v)", cmp, ok)
	}

	if cmp, ok := CompareVersions("3.2.0", "v3.3.0"); !ok || cmp != -1 {
		t.Fatalf("expected 3.2.0 < v3.3.0, got (%d, %v)", cmp, ok)
	}
	if cmp, ok := CompareVersions("v3.3.0", "3.3.0"); !ok || cmp != 0 {
		t.Fatalf("expected v3.3.0 == 3.3.0, got (%d, %v)", cmp, ok)
	}
	if cmp, ok := CompareVersions("v3.4.0", "v3.3.9"); !ok || cmp != 1 {
		t.Fatalf("expected v3.4.0 > v3.3.9, got (%d, %v)", cmp, ok)
	}
}

func TestCheckLatestReleaseAPIAndRedirectFallback(t *testing.T) {
	var srv *httptest.Server
	apiFail := false
	includeAsset := true

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/gangz1o/clash4docker/releases/latest":
			if apiFail {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			assets := []map[string]any{
				{
					"name":                 "checksums.txt",
					"browser_download_url": srv.URL + "/dl/checksums.txt",
					"size":                 128,
				},
			}
			if includeAsset {
				assets = append(assets, map[string]any{
					"name":                 "glashd-linux-amd64-v3.5.0.gz",
					"browser_download_url": srv.URL + "/dl/glashd-linux-amd64-v3.5.0.gz",
					"size":                 4096,
					"digest":               "sha256:" + strings.Repeat("a", 64),
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v3.5.0",
				"html_url":     "https://github.com/gangz1o/clash4docker/releases/tag/v3.5.0",
				"body":         "Release notes <!-- requires-image-rebuild -->",
				"published_at": time.Now().UTC(),
				"assets":       assets,
			})
		case "/gangz1o/clash4docker/releases/latest":
			w.Header().Set("Location", srv.URL+"/gangz1o/clash4docker/releases/tag/v3.6.0")
			w.WriteHeader(http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	restore := SetEndpointsForTest(srv.URL, srv.URL)
	defer restore()

	// 1. GitHub API with matching asset & rebuild hint.
	info, err := CheckLatestRelease(context.Background(), srv.Client(), "gangz1o/clash4docker", "linux", "amd64", "")
	if err != nil {
		t.Fatalf("CheckLatestRelease API: %v", err)
	}
	if info.TagName != "v3.5.0" || info.AssetName != "glashd-linux-amd64-v3.5.0.gz" || info.SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("unexpected API release info: %+v", info)
	}
	if !info.RequiresImageRebuild {
		t.Fatalf("expected RequiresImageRebuild=true")
	}

	// 2. GitHub API without matching binary asset -> DownloadURL stays empty (never fabricated).
	includeAsset = false
	infoNoBin, err := CheckLatestRelease(context.Background(), srv.Client(), "gangz1o/clash4docker", "linux", "amd64", "")
	if err != nil {
		t.Fatalf("CheckLatestRelease without asset: %v", err)
	}
	if infoNoBin.DownloadURL != "" {
		t.Fatalf("expected empty DownloadURL when asset missing, got %q", infoNoBin.DownloadURL)
	}

	// 3. API rate-limited -> redirect fallback succeeds.
	apiFail = true
	fb, err := CheckLatestRelease(context.Background(), srv.Client(), "gangz1o/clash4docker", "linux", "amd64", "")
	if err != nil {
		t.Fatalf("CheckLatestRelease redirect fallback: %v", err)
	}
	if fb.TagName != "v3.6.0" || fb.CheckSource != "github-redirect" || !strings.HasSuffix(fb.DownloadURL, "/glashd-linux-amd64-v3.6.0.gz") {
		t.Fatalf("unexpected redirect release info: %+v", fb)
	}
}

func TestDownloadAndExtractGzipChecksum(t *testing.T) {
	payload := []byte("#!/bin/sh\necho 'glashd v3.9.0 (linux/amd64)'\n")
	gzData, digest := makeGzipBytes(t, payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.gz":
			_, _ = w.Write(gzData)
		case "/checksums.txt":
			_, _ = w.Write([]byte(digest + "  glashd-linux-amd64-v3.9.0.gz\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// ParseChecksum via FetchChecksumForAsset
	gotHash, err := FetchChecksumForAsset(context.Background(), srv.Client(), srv.URL+"/checksums.txt", "glashd-linux-amd64-v3.9.0.gz")
	if err != nil || gotHash != digest {
		t.Fatalf("FetchChecksumForAsset: got (%q, %v), want %q", gotHash, err, digest)
	}

	// Matching checksum succeeds.
	destDir := t.TempDir()
	binPath, err := DownloadAndExtractGzip(context.Background(), srv.Client(), srv.URL+"/ok.gz", digest, destDir)
	if err != nil {
		t.Fatalf("DownloadAndExtractGzip valid: %v", err)
	}
	defer os.Remove(binPath)
	if ver := ProbeGlashdVersion(context.Background(), binPath); ver != "v3.9.0" {
		t.Fatalf("probed version = %q, want v3.9.0", ver)
	}

	// Mismatched checksum fails cleanly.
	if _, err := DownloadAndExtractGzip(context.Background(), srv.Client(), srv.URL+"/ok.gz", strings.Repeat("0", 64), destDir); err == nil {
		t.Fatal("expected SHA256 mismatch error")
	}
}

func TestPrepareManagedExecHandoffAndCrashRollback(t *testing.T) {
	t.Setenv(EnvSelfExec, "")
	cfgDir := t.TempDir()
	managed := ManagedBinaryPath(cfgDir)

	// 1. No managed binary -> stay on bundled.
	dec := PrepareManagedExec(context.Background(), cfgDir, "3.2.0")
	if dec.ShouldExec {
		t.Fatalf("expected no exec without managed binary: %+v", dec)
	}

	// 2. Newer managed binary -> exec managed.
	writeFakeGlashd(t, managed, "v3.3.0")
	dec = PrepareManagedExec(context.Background(), cfgDir, "3.2.0")
	if !dec.ShouldExec || dec.BinaryPath != managed || dec.TargetVersion != "v3.3.0" {
		t.Fatalf("expected exec to v3.3.0, got %+v", dec)
	}

	// 3. Pending boot within retry budget increments Attempts and still tries exec.
	backupPath := managed + ".bak"
	writeFakeGlashd(t, backupPath, "v3.2.5")
	if err := WritePendingBoot(cfgDir, PendingBoot{
		TargetVersion:   "v3.3.0",
		PreviousVersion: "v3.2.5",
		TargetPath:      managed,
		BackupPath:      backupPath,
		Attempts:        1,
		MaxAttempts:     2,
		StartedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("WritePendingBoot: %v", err)
	}

	dec = PrepareManagedExec(context.Background(), cfgDir, "3.2.0")
	if !dec.ShouldExec || dec.TargetVersion != "v3.3.0" {
		t.Fatalf("attempt 1->2 should retry v3.3.0, got %+v", dec)
	}
	p, ok := ReadPendingBoot(cfgDir)
	if !ok || p.Attempts != 2 {
		t.Fatalf("expected Attempts incremented to 2, got (%+v, %v)", p, ok)
	}

	// 4. Exceeding MaxAttempts triggers automatic rollback to backup v3.2.5 and records rollback notice.
	dec = PrepareManagedExec(context.Background(), cfgDir, "3.2.0")
	if dec.RolledBack == nil || dec.RolledBack.FailedVersion != "v3.3.0" || dec.RolledBack.RestoredVersion != "v3.2.5" {
		t.Fatalf("expected rollback from v3.3.0 to v3.2.5, got %+v", dec)
	}
	if !dec.ShouldExec || dec.TargetVersion != "v3.2.5" {
		t.Fatalf("expected exec restored backup v3.2.5, got %+v", dec)
	}
	notice, ok := ConsumeRollbackNotice(cfgDir)
	if !ok || notice.FailedVersion != "v3.3.0" || notice.RestoredVersion != "v3.2.5" {
		t.Fatalf("unexpected rollback notice: (%+v, %v)", notice, ok)
	}
	if _, again := ConsumeRollbackNotice(cfgDir); again {
		t.Fatal("rollback notice should be consumed once")
	}

	// 5. Newer Docker image bundled version (3.5.0) supersedes older managed binary (v3.2.5) and cleans it up.
	dec = PrepareManagedExec(context.Background(), cfgDir, "3.5.0")
	if dec.ShouldExec {
		t.Fatalf("newer bundled 3.5.0 should not exec older managed v3.2.5: %+v", dec)
	}
	if _, err := os.Stat(managed); !os.IsNotExist(err) {
		t.Fatalf("expected stale managed binary removed, err=%v", err)
	}
}

func TestConfirmBootHealthyCleansBackup(t *testing.T) {
	cfgDir := t.TempDir()
	bak := filepath.Join(BinDir(cfgDir), "glashd.bak")
	writeFakeGlashd(t, bak, "v3.2.0")
	if err := WritePendingBoot(cfgDir, PendingBoot{
		TargetVersion:   "v3.3.0",
		PreviousVersion: "v3.2.0",
		TargetPath:      ManagedBinaryPath(cfgDir),
		BackupPath:      bak,
		Attempts:        1,
		MaxAttempts:     2,
	}); err != nil {
		t.Fatalf("WritePendingBoot: %v", err)
	}

	confirmed, ok := ConfirmBootHealthy(cfgDir, "3.3.0")
	if !ok || confirmed.TargetVersion != "v3.3.0" {
		t.Fatalf("expected ConfirmBootHealthy ok, got (%+v, %v)", confirmed, ok)
	}
	if _, stillPending := ReadPendingBoot(cfgDir); stillPending {
		t.Fatal("pending.json should be removed after healthy confirm")
	}
	if _, err := os.Stat(bak); !os.IsNotExist(err) {
		t.Fatalf("backup binary should be removed after healthy confirm, err=%v", err)
	}
}

func TestPrepareManagedExecInPlaceNoexecFallbackAndRollback(t *testing.T) {
	t.Setenv(EnvSelfExec, "")
	cfgDir := t.TempDir()
	exeDir := t.TempDir()
	inPlaceTarget := filepath.Join(exeDir, "glashd")
	inPlaceBackup := inPlaceTarget + ".bak"
	writeFakeGlashd(t, inPlaceTarget, "v3.3.0")
	writeFakeGlashd(t, inPlaceBackup, "v3.2.0")

	if err := WritePendingBoot(cfgDir, PendingBoot{
		TargetVersion:   "v3.3.0",
		PreviousVersion: "v3.2.0",
		TargetPath:      inPlaceTarget,
		BackupPath:      inPlaceBackup,
		Attempts:        1,
		MaxAttempts:     2,
		StartedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("WritePendingBoot: %v", err)
	}

	// Attempt 1 -> should NOT treat empty managed dir as broken; increments Attempts to 2 and continues booting.
	dec := PrepareManagedExec(context.Background(), cfgDir, "3.3.0")
	if dec.RolledBack != nil || dec.ShouldExec {
		t.Fatalf("attempt 1 in-place fallback should not falsely roll back: %+v", dec)
	}
	if p, ok := ReadPendingBoot(cfgDir); !ok || p.Attempts != 2 {
		t.Fatalf("expected Attempts=2, got (%+v, %v)", p, ok)
	}

	// Attempt 2 exceeded -> restores inPlaceBackup onto inPlaceTarget cleanly (same dir, no EXDEV) and execs it.
	dec = PrepareManagedExec(context.Background(), cfgDir, "3.3.0")
	if dec.RolledBack == nil || dec.RolledBack.RestoredVersion != "v3.2.0" {
		t.Fatalf("expected in-place rollback to v3.2.0, got %+v", dec)
	}
	if !dec.ShouldExec || dec.BinaryPath != inPlaceTarget || dec.TargetVersion != "v3.2.0" {
		t.Fatalf("expected exec restored in-place binary, got %+v", dec)
	}
	if ver := ProbeGlashdVersion(context.Background(), inPlaceTarget); ver != "v3.2.0" {
		t.Fatalf("inPlaceTarget version after rollback = %q, want v3.2.0", ver)
	}
}

func TestTriggerWatchtower(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if gotAuth != "Bearer secret-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := TriggerWatchtower(context.Background(), srv.Client(), srv.URL, "secret-token"); err != nil {
		t.Fatalf("TriggerWatchtower valid: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/update" || gotAuth != "Bearer secret-token" {
		t.Fatalf("unexpected Watchtower request: %s %s auth=%q", gotMethod, gotPath, gotAuth)
	}

	if err := TriggerWatchtower(context.Background(), srv.Client(), srv.URL, "wrong"); err == nil {
		t.Fatal("expected error for 401 unauthorized Watchtower response")
	}
}

func TestCheckLatestReleaseForDesktopAndAndroidAssets(t *testing.T) {
	var srv *httptest.Server
	assets := []map[string]any{
		{"name": "checksums.txt", "browser_download_url": "https://example.com/checksums.txt", "size": 256},
		{"name": "glashd-linux-amd64-v3.9.0.gz", "browser_download_url": "https://example.com/glashd-linux-amd64-v3.9.0.gz", "size": 1024},
		{"name": "glashd-linux-arm64-v3.9.0.gz", "browser_download_url": "https://example.com/glashd-linux-arm64-v3.9.0.gz", "size": 1024},
		{"name": "glash_3.9.0_aarch64_generic.apk", "browser_download_url": "https://example.com/openwrt.apk", "size": 2048},
		{"name": "luci-app-glash_3.9.0_all.apk", "browser_download_url": "https://example.com/luci.apk", "size": 2048},
		{"name": "glash-3.9.0-arm64.dmg", "browser_download_url": "https://example.com/mac-arm64.dmg", "size": 20000},
		{"name": "glash-3.9.0-amd64.dmg", "browser_download_url": "https://example.com/mac-amd64.dmg", "size": 20000},
		{"name": "glash-3.9.0-windows-amd64-portable.zip", "browser_download_url": "https://example.com/win-portable.zip", "size": 18000},
		{"name": "Glash-3.9.0-windows-amd64-setup.exe", "browser_download_url": "https://example.com/win-setup.exe", "size": 19000},
		{"name": "glash-3.9.0-linux-amd64.deb", "browser_download_url": "https://example.com/linux.deb", "size": 17000},
		{"name": "Glash-3.9.0-linux-x86_64.AppImage", "browser_download_url": "https://example.com/linux.AppImage", "size": 21000},
		{"name": "Glash-3.9.0-android-arm64-v8a-release.apk", "browser_download_url": "https://example.com/android-arm64.apk", "size": 25000},
	}

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/gangz1o/clash4docker/releases/latest" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v3.9.0",
				"html_url":     "https://github.com/gangz1o/clash4docker/releases/tag/v3.9.0",
				"published_at": time.Now().UTC(),
				"assets":       assets,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	restore := SetEndpointsForTest(srv.URL, srv.URL)
	defer restore()

	// macOS arm64 -> .dmg
	mac, err := CheckLatestReleaseForTarget(context.Background(), srv.Client(), "gangz1o/clash4docker", TargetDesktop, "darwin", "arm64", "")
	if err != nil || mac.AssetName != "glash-3.9.0-arm64.dmg" {
		t.Fatalf("macOS desktop match failed: err=%v got=%+v", err, mac)
	}

	// Windows amd64 -> prefers .exe setup over portable .zip
	win, err := CheckLatestReleaseForTarget(context.Background(), srv.Client(), "gangz1o/clash4docker", TargetDesktop, "windows", "amd64", "")
	if err != nil || win.AssetName != "Glash-3.9.0-windows-amd64-setup.exe" {
		t.Fatalf("Windows desktop match failed: err=%v got=%+v", err, win)
	}

	// Linux amd64 -> prefers .AppImage over .deb and ignores glashd-*.gz
	lin, err := CheckLatestReleaseForTarget(context.Background(), srv.Client(), "gangz1o/clash4docker", TargetDesktop, "linux", "amd64", "")
	if err != nil || lin.AssetName != "Glash-3.9.0-linux-x86_64.AppImage" {
		t.Fatalf("Linux desktop match failed: err=%v got=%+v", err, lin)
	}

	// Android arm64 -> matches Android APK and strictly ignores OpenWrt .apk packages
	and, err := CheckLatestReleaseForTarget(context.Background(), srv.Client(), "gangz1o/clash4docker", TargetAndroid, "linux", "arm64", "")
	if err != nil || and.AssetName != "Glash-3.9.0-android-arm64-v8a-release.apk" {
		t.Fatalf("Android APK match failed: err=%v got=%+v", err, and)
	}

	// When only OpenWrt .apk exists (no Android APK), Android match must stay empty!
	assets = assets[:5]
	andEmpty, err := CheckLatestReleaseForTarget(context.Background(), srv.Client(), "gangz1o/clash4docker", TargetAndroid, "linux", "arm64", "")
	if err != nil || andEmpty.DownloadURL != "" {
		t.Fatalf("expected empty Android downloadUrl when only OpenWrt .apk exists, err=%v got=%+v", err, andEmpty)
	}
}

func TestDownloadAssetFileChecksum(t *testing.T) {
	payload := []byte("fake-apk-binary-contents")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	destDir := t.TempDir()
	saved, err := DownloadAssetFile(context.Background(), srv.Client(), srv.URL+"/Glash.apk", digest, destDir, "Glash-3.9.0-android-arm64-v8a-release.apk")
	if err != nil {
		t.Fatalf("DownloadAssetFile valid failed: %v", err)
	}
	if filepath.Base(saved) != "Glash-3.9.0-android-arm64-v8a-release.apk" {
		t.Fatalf("unexpected saved path: %s", saved)
	}
	raw, err := os.ReadFile(saved)
	if err != nil || !bytes.Equal(raw, payload) {
		t.Fatalf("saved content mismatch: err=%v", err)
	}

	if _, err := DownloadAssetFile(context.Background(), srv.Client(), srv.URL+"/Glash.apk", strings.Repeat("f", 64), destDir, "bad.apk"); err == nil {
		t.Fatal("expected SHA256 mismatch error")
	}
}
