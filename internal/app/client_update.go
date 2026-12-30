package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/selfupdate"
)

const (
	managedByDesktop = "desktop-app"
	managedByAndroid = "android-apk"
)

// SetInstallerOpenHandler registers a host callback (used by Desktop) to launch a downloaded
// installer package (.dmg / .exe / .AppImage / .deb / .zip) after SHA256 verification.
func (s *Service) SetInstallerOpenHandler(fn func(filePath string) error) {
	s.appUpdateMu.Lock()
	s.onOpenInstaller = fn
	s.appUpdateMu.Unlock()
}

func currentManagedBy() string {
	return strings.ToLower(strings.TrimSpace(os.Getenv("GLASH_MANAGED_BY")))
}

func isClientManagedApp() bool {
	m := currentManagedBy()
	return m == managedByDesktop || m == managedByAndroid
}

func (s *Service) appUpdateTargetKind() selfupdate.TargetKind {
	switch currentManagedBy() {
	case managedByDesktop:
		return selfupdate.TargetDesktop
	case managedByAndroid:
		return selfupdate.TargetAndroid
	default:
		return selfupdate.TargetServer
	}
}

func resolveClientUpgradePolicy(managedBy, downloadURL string) (upgradeMode, platformStr, blocked string, canUpgrade, handled bool) {
	switch managedBy {
	case managedByDesktop:
		if downloadURL == "" {
			return "installer", runtime.GOOS + "/" + runtime.GOARCH, "该 Release 暂未附带当前系统的桌面端安装包，请点击 GitHub Release 手动下载", false, true
		}
		return "installer", runtime.GOOS + "/" + runtime.GOARCH, "", true, true
	case managedByAndroid:
		if downloadURL == "" {
			return "android-apk", "android/" + runtime.GOARCH, "该 Release 暂未附带适配本机架构的 Android APK，请点击 GitHub Release 手动下载", false, true
		}
		return "android-apk", "android/" + runtime.GOARCH, "", true, true
	default:
		return "", "", "", false, false
	}
}

func (s *Service) clientUpdateDownloadDir() string {
	if d := strings.TrimSpace(s.opts.UpdateDownloadDir); d != "" {
		return d
	}
	base := filepath.Dir(filepath.Clean(s.opts.ConfigDir))
	if base == "" || base == "." {
		base = s.opts.ConfigDir
	}
	return filepath.Join(base, "updates")
}

func (s *Service) upgradeClientPackage(
	ctx context.Context,
	managedBy string,
	rel selfupdate.ReleaseInfo,
	checkedAt time.Time,
	currentVer string,
	latestVer string,
) (AppUpgradeResult, error) {
	if rel.DownloadURL == "" || rel.AssetName == "" {
		if managedBy == managedByAndroid {
			return AppUpgradeResult{}, errors.New("该 Release 暂未附带适配本机的 Android APK，请前往 GitHub Release 页面手动下载")
		}
		return AppUpgradeResult{}, errors.New("该 Release 暂未附带当前系统的桌面端安装包，请前往 GitHub Release 页面手动下载")
	}

	expectedSHA := rel.SHA256
	if expectedSHA == "" && rel.ChecksumsURL != "" {
		if fetched, fetchErr := s.fetchAppChecksumWithFallback(ctx, rel.ChecksumsURL, rel.AssetName); fetchErr == nil && fetched != "" {
			expectedSHA = fetched
		}
	}

	destDir := s.clientUpdateDownloadDir()
	cleanOldClientInstallers(destDir, rel.AssetName)

	savedPath, err := s.downloadClientAssetWithFallback(ctx, rel.DownloadURL, expectedSHA, destDir, rel.AssetName)
	if err != nil {
		return AppUpgradeResult{}, err
	}

	info := s.buildAppUpdateInfo(rel, checkedAt)
	if managedBy == managedByAndroid {
		s.audit.Info("app-update", fmt.Sprintf("Android APK (%s) 已下载校验完成，等待系统安装器确认升级", rel.AssetName))
		return AppUpgradeResult{
			Upgraded:        true,
			Restarting:      false,
			Method:          "android-apk",
			PreviousVersion: currentVer,
			TargetVersion:   latestVer,
			DownloadedPath:  savedPath,
			Message:         fmt.Sprintf("已下载 %s，正在拉起系统安装器...", rel.AssetName),
			AppUpdate:       info,
		}, nil
	}

	// Desktop client: open downloaded installer via registered OS shell handler when available.
	s.appUpdateMu.Lock()
	openFn := s.onOpenInstaller
	s.appUpdateMu.Unlock()

	msg := fmt.Sprintf("安装包已下载至 %s", savedPath)
	if openFn != nil {
		if err := openFn(savedPath); err != nil {
			s.audit.Warn("app-update", fmt.Sprintf("桌面安装包已下载至 %s，但自动打开失败: %v", savedPath, err))
			msg = fmt.Sprintf("安装包已下载至 %s，请手动双击打开完成升级", savedPath)
		} else {
			s.audit.Info("app-update", fmt.Sprintf("桌面安装包 (%s) 已下载并调用系统安装器打开", rel.AssetName))
			msg = fmt.Sprintf("已下载 %s 并打开安装程序，请按系统提示完成更新", rel.AssetName)
		}
	}

	return AppUpgradeResult{
		Upgraded:        true,
		Restarting:      false,
		Method:          "desktop-installer",
		PreviousVersion: currentVer,
		TargetVersion:   latestVer,
		DownloadedPath:  savedPath,
		Message:         msg,
		AppUpdate:       info,
	}, nil
}

func (s *Service) downloadClientAssetWithFallback(
	ctx context.Context,
	dlURL string,
	expectedSHA256 string,
	destDir string,
	fileName string,
) (string, error) {
	timeout := 5 * time.Minute
	settings, _ := s.store.LoadSettings()

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if p, err := selfupdate.DownloadAssetFile(ctx, client, dlURL, expectedSHA256, destDir, fileName); err == nil {
					return p, nil
				}
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	if p, err := selfupdate.DownloadAssetFile(ctx, directClient, dlURL, expectedSHA256, destDir, fileName); err == nil {
		return p, nil
	} else if ctx.Err() != nil {
		return "", ctx.Err()
	} else if mirrored := netutil.ApplyGithubMirror(dlURL, settings.Geodata.GithubMirror); mirrored != dlURL {
		return selfupdate.DownloadAssetFile(ctx, directClient, mirrored, expectedSHA256, destDir, fileName)
	} else {
		return "", err
	}
}

func cleanOldClientInstallers(destDir, keepName string) {
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == keepName {
			continue
		}
		_ = os.Remove(filepath.Join(destDir, entry.Name()))
	}
}
