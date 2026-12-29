package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/selfupdate"
)

func TestUpgradeAppEndToEndAndConfirmHealthy(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")
	t.Setenv(selfupdate.EnvSelfExec, "")

	plat := selfupdate.ArchSuffix(runtime.GOOS, runtime.GOARCH)
	if plat == "" {
		t.Skipf("unsupported test platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	assetName := fmt.Sprintf("glashd-%s-v9.9.9.gz", plat)
	fakeBin := []byte("#!/bin/sh\necho 'glashd v9.9.9 (" + runtime.GOOS + "/" + runtime.GOARCH + ")'\n")
	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	_, _ = gz.Write(fakeBin)
	_ = gz.Close()
	gzBytes := gzBuf.Bytes()
	sum := sha256.Sum256(gzBytes)
	digest := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/gangz1o/clash4docker/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v9.9.9",
				"html_url":     "https://github.com/gangz1o/clash4docker/releases/tag/v9.9.9",
				"body":         "Automated self-update test release",
				"published_at": time.Now().UTC(),
				"assets": []map[string]any{
					{
						"name":                 assetName,
						"browser_download_url": srv.URL + "/assets/" + assetName,
						"size":                 len(gzBytes),
					},
					{
						"name":                 "checksums.txt",
						"browser_download_url": srv.URL + "/assets/checksums.txt",
						"size":                 100,
					},
				},
			})
		case "/assets/checksums.txt":
			_, _ = w.Write([]byte(digest + "  " + assetName + "\n"))
		case "/assets/" + assetName:
			_, _ = w.Write(gzBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	restore := selfupdate.SetEndpointsForTest(srv.URL, srv.URL)
	defer restore()

	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "3.2.0")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	var mu sync.Mutex
	var requestedTarget string
	restartDone := make(chan struct{}, 1)
	svc.SetRestartHandler(func(targetBin string) {
		mu.Lock()
		requestedTarget = targetBin
		mu.Unlock()
		select {
		case restartDone <- struct{}{}:
		default:
		}
	})

	info, err := svc.CheckAppUpdate(context.Background(), true)
	if err != nil {
		t.Fatalf("CheckAppUpdate: %v", err)
	}
	if !info.UpdateAvailable || !info.CanUpgrade || info.LatestVersion != "v9.9.9" {
		t.Fatalf("unexpected AppUpdateInfo: %+v", info)
	}

	res, err := svc.UpgradeApp(context.Background())
	if err != nil {
		t.Fatalf("UpgradeApp: %v", err)
	}
	if !res.Upgraded || !res.Restarting || res.TargetVersion != "v9.9.9" || res.Method != "self-update" {
		t.Fatalf("unexpected UpgradeApp result: %+v", res)
	}

	// Verify managed binary, metadata, and pending boot marker were written.
	managedPath := selfupdate.ManagedBinaryPath(cfgDir)
	if ver := selfupdate.ProbeGlashdVersion(context.Background(), managedPath); ver != "v9.9.9" {
		t.Fatalf("managed binary probe = %q, want v9.9.9", ver)
	}
	if meta, ok := selfupdate.ReadMeta(cfgDir); !ok || meta.Version != "v9.9.9" {
		t.Fatalf("unexpected managed meta: (%+v, %v)", meta, ok)
	}
	if pending, ok := selfupdate.ReadPendingBoot(cfgDir); !ok || pending.TargetVersion != "v9.9.9" || pending.Attempts != 1 {
		t.Fatalf("unexpected pending boot: (%+v, %v)", pending, ok)
	}

	// Restart handler should fire after the brief HTTP flush delay.
	select {
	case <-restartDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for restart handler")
	}
	mu.Lock()
	gotTarget := requestedTarget
	mu.Unlock()
	if gotTarget != managedPath {
		t.Fatalf("restart target = %q, want %q", gotTarget, managedPath)
	}

	// Simulate the newly launched v9.9.9 process confirming boot health.
	svc2, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "9.9.9")
	if err != nil {
		t.Fatalf("NewService v9.9.9: %v", err)
	}
	svc2.ConfirmSelfUpdateHealthy()
	if _, stillPending := selfupdate.ReadPendingBoot(cfgDir); stillPending {
		t.Fatal("pending boot should be cleared after ConfirmSelfUpdateHealthy")
	}
}

func TestAutoUpdateSettingsAndWatchtowerTrigger(t *testing.T) {
	t.Setenv("SUB_URL", "")
	t.Setenv("SECRET", "")

	var hit int
	wtSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/update" && r.Header.Get("Authorization") == "Bearer wt-tok" {
			hit++
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer wtSrv.Close()

	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "3.2.0")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	// Unconfigured Watchtower should fail cleanly.
	if _, err := svc.TriggerWatchtowerUpdate(context.Background()); err == nil {
		t.Fatal("expected error when Watchtower URL is not configured")
	}

	// Invalid auto-update cron must be rejected.
	badSettings := config.DefaultSettings()
	badSettings.AutoUpdate.Cron = "bad-cron"
	if err := svc.UpdateSettings(context.Background(), badSettings); err == nil {
		t.Fatal("expected error for invalid auto-update cron")
	}

	// Valid AutoUpdate + Watchtower settings save cleanly and trigger works.
	goodSettings := config.DefaultSettings()
	goodSettings.AutoUpdate = config.AutoUpdateSettings{
		AutoUpdateApp:   true,
		AutoUpdateCore:  true,
		Cron:            "",
		WatchtowerURL:   wtSrv.URL,
		WatchtowerToken: "wt-tok",
	}
	if err := svc.UpdateSettings(context.Background(), goodSettings); err != nil {
		t.Fatalf("UpdateSettings valid autoUpdate: %v", err)
	}
	saved, err := svc.Store().LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	if saved.AutoUpdate.Cron != "0 4 * * *" {
		t.Fatalf("expected default cron 0 4 * * * when enabled with blank cron, got %q", saved.AutoUpdate.Cron)
	}

	res, err := svc.TriggerWatchtowerUpdate(context.Background())
	if err != nil {
		t.Fatalf("TriggerWatchtowerUpdate: %v", err)
	}
	if !res.Upgraded || !res.Restarting || res.Method != "watchtower" || hit != 1 {
		t.Fatalf("unexpected Watchtower trigger result: %+v (hit=%d)", res, hit)
	}

	// Verify lightweightRuntimePatch treats AutoUpdate changes as control-plane only (no Mihomo reload).
	prev := config.DefaultSettings()
	next := config.DefaultSettings()
	next.AutoUpdate.AutoUpdateApp = true
	if patch, ok := lightweightRuntimePatch(prev, next); !ok || len(patch) != 0 {
		t.Fatalf("expected empty lightweight patch for AutoUpdate-only change, got (%v, %v)", patch, ok)
	}
	_ = os.RemoveAll(cfgDir)
}

func TestOpenWrtManagedBlocksSelfUpdate(t *testing.T) {
	t.Setenv("GLASH_MANAGED_BY", "openwrt-pkg")
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "3.4.1")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	info := svc.buildAppUpdateInfo(selfupdate.ReleaseInfo{
		TagName:     "v9.9.9",
		DownloadURL: "https://example.com/glashd.gz",
	}, time.Now().UTC())
	if info.CanUpgrade || !strings.Contains(info.UpgradeBlocked, "OpenWrt") {
		t.Fatalf("expected self-update blocked under openwrt-pkg, got %+v", info)
	}
	if _, err := svc.UpgradeApp(context.Background()); err == nil {
		t.Fatal("expected UpgradeApp error under openwrt-pkg")
	}
}

func TestMerlinManagedBlocksSelfUpdate(t *testing.T) {
	t.Setenv("GLASH_MANAGED_BY", "merlin-pkg")
	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
		MihomoBin: "/nonexistent-mihomo",
	}, "3.5.0")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	info := svc.buildAppUpdateInfo(selfupdate.ReleaseInfo{
		TagName:     "v9.9.9",
		DownloadURL: "https://example.com/glashd.gz",
	}, time.Now().UTC())
	if info.CanUpgrade || !strings.Contains(info.UpgradeBlocked, "梅林") {
		t.Fatalf("expected self-update blocked under merlin-pkg, got %+v", info)
	}
	if _, err := svc.UpgradeApp(context.Background()); err == nil {
		t.Fatal("expected UpgradeApp error under merlin-pkg")
	}
}
