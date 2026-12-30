package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/selfupdate"
)

func desktopAssetNameForCurrentHost(ver string) string {
	switch runtime.GOOS {
	case "darwin":
		return "glash-" + ver + "-" + runtime.GOARCH + ".dmg"
	case "windows":
		return "Glash-" + ver + "-windows-" + runtime.GOARCH + "-setup.exe"
	default:
		return "Glash-" + ver + "-linux-" + runtime.GOARCH + ".AppImage"
	}
}

func TestDesktopAndAndroidClientUpdateFlows(t *testing.T) {
	desktopPayload := []byte("fake-desktop-installer-payload")
	desktopSum := sha256.Sum256(desktopPayload)
	desktopSHA := hex.EncodeToString(desktopSum[:])
	desktopAsset := desktopAssetNameForCurrentHost("3.9.0")

	apkPayload := []byte("fake-android-apk-payload")
	apkSum := sha256.Sum256(apkPayload)
	apkSHA := hex.EncodeToString(apkSum[:])
	apkAsset := "Glash-3.9.0-android-universal-release.apk"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/gangz1o/clash4docker/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v3.9.0",
				"html_url":     "https://github.com/gangz1o/clash4docker/releases/tag/v3.9.0",
				"published_at": time.Now().UTC(),
				"assets": []map[string]any{
					{
						"name":                 desktopAsset,
						"browser_download_url": srv.URL + "/dl/" + desktopAsset,
						"size":                 len(desktopPayload),
						"digest":               "sha256:" + desktopSHA,
					},
					{
						"name":                 apkAsset,
						"browser_download_url": srv.URL + "/dl/" + apkAsset,
						"size":                 len(apkPayload),
						"digest":               "sha256:" + apkSHA,
					},
				},
			})
		case "/dl/" + desktopAsset:
			_, _ = w.Write(desktopPayload)
		case "/dl/" + apkAsset:
			_, _ = w.Write(apkPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	restore := selfupdate.SetEndpointsForTest(srv.URL, srv.URL)
	defer restore()

	// 1. Desktop flow: CheckAppUpdate + UpgradeApp downloads installer, verifies SHA256, invokes open handler.
	t.Run("desktop-app", func(t *testing.T) {
		t.Setenv("GLASH_MANAGED_BY", "desktop-app")
		root := t.TempDir()
		svc, err := NewService(Options{
			ConfigDir:         filepath.Join(root, "config"),
			UpdateDownloadDir: filepath.Join(root, "updates"),
		}, "3.8.0-desktop")
		if err != nil {
			t.Fatalf("NewService failed: %v", err)
		}
		defer svc.Shutdown()

		var openedPath string
		svc.SetInstallerOpenHandler(func(p string) error {
			openedPath = p
			return nil
		})

		info, err := svc.CheckAppUpdate(context.Background(), true)
		if err != nil {
			t.Fatalf("CheckAppUpdate desktop failed: %v", err)
		}
		if !info.UpdateAvailable || !info.CanUpgrade || info.UpgradeMode != "installer" || info.CurrentVersion != "v3.8.0" || info.ImageTag != "" {
			t.Fatalf("unexpected desktop AppUpdateInfo: %+v", info)
		}

		res, err := svc.UpgradeApp(context.Background())
		if err != nil {
			t.Fatalf("UpgradeApp desktop failed: %v", err)
		}
		if !res.Upgraded || res.Restarting || res.Method != "desktop-installer" || res.DownloadedPath == "" {
			t.Fatalf("unexpected desktop AppUpgradeResult: %+v", res)
		}
		if openedPath != res.DownloadedPath {
			t.Fatalf("expected installer open handler called with %q, got %q", res.DownloadedPath, openedPath)
		}
		if _, err := os.Stat(res.DownloadedPath); err != nil {
			t.Fatalf("downloaded desktop installer missing: %v", err)
		}
	})

	// 2. Android flow: CheckAppUpdate + UpgradeApp downloads APK to updates/, cleans stale APKs, blocks core upgrade.
	t.Run("android-apk", func(t *testing.T) {
		t.Setenv("GLASH_MANAGED_BY", "android-apk")
		root := t.TempDir()
		updatesDir := filepath.Join(root, "updates")
		if err := os.MkdirAll(updatesDir, 0o755); err != nil {
			t.Fatalf("mkdir updates: %v", err)
		}
		staleAPK := filepath.Join(updatesDir, "Glash-3.7.0-old.apk")
		_ = os.WriteFile(staleAPK, []byte("old"), 0o644)

		svc, err := NewService(Options{
			ConfigDir: filepath.Join(root, "config"),
		}, "3.8.0-android")
		if err != nil {
			t.Fatalf("NewService failed: %v", err)
		}
		defer svc.Shutdown()

		info, err := svc.CheckAppUpdate(context.Background(), true)
		if err != nil {
			t.Fatalf("CheckAppUpdate android failed: %v", err)
		}
		if !info.UpdateAvailable || !info.CanUpgrade || info.UpgradeMode != "android-apk" || !strings.HasPrefix(info.Platform, "android/") {
			t.Fatalf("unexpected android AppUpdateInfo: %+v", info)
		}

		res, err := svc.UpgradeApp(context.Background())
		if err != nil {
			t.Fatalf("UpgradeApp android failed: %v", err)
		}
		if !res.Upgraded || res.Restarting || res.Method != "android-apk" || filepath.Dir(res.DownloadedPath) != updatesDir {
			t.Fatalf("unexpected android AppUpgradeResult: %+v", res)
		}
		if _, err := os.Stat(staleAPK); !os.IsNotExist(err) {
			t.Fatalf("expected stale APK cleaned up, err=%v", err)
		}

		// Core upgrade must be cleanly blocked on Android W^X.
		if _, err := svc.UpgradeCore(context.Background()); err == nil {
			t.Fatal("expected UpgradeCore to be blocked on android-apk")
		}
	})

	// 3. Same-version flavor tag (3.9.0-desktop vs v3.9.0) must NOT falsely report an update.
	t.Run("same-version-flavor-no-false-positive", func(t *testing.T) {
		t.Setenv("GLASH_MANAGED_BY", "desktop-app")
		root := t.TempDir()
		svc, err := NewService(Options{ConfigDir: filepath.Join(root, "config")}, "3.9.0-desktop")
		if err != nil {
			t.Fatalf("NewService failed: %v", err)
		}
		defer svc.Shutdown()

		info, err := svc.CheckAppUpdate(context.Background(), true)
		if err != nil {
			t.Fatalf("CheckAppUpdate failed: %v", err)
		}
		if info.UpdateAvailable {
			t.Fatalf("expected UpdateAvailable=false for 3.9.0-desktop vs v3.9.0, got %+v", info)
		}
	})
}
