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

	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/notify"
	"github.com/gangz1o/clash4docker/internal/selfupdate"
)

const appUpdateCacheTTL = 6 * time.Hour

type AppUpdateInfo struct {
	CurrentVersion       string    `json:"currentVersion"`
	BundledVersion       string    `json:"bundledVersion"`
	LatestVersion        string    `json:"latestVersion"`
	UpdateAvailable      bool      `json:"updateAvailable"`
	ReleaseURL           string    `json:"releaseUrl,omitempty"`
	DownloadURL          string    `json:"downloadUrl,omitempty"`
	ReleaseNotes         string    `json:"releaseNotes,omitempty"`
	PublishedAt          time.Time `json:"publishedAt,omitzero"`
	AssetName            string    `json:"assetName,omitempty"`
	AssetSize            int64     `json:"assetSize,omitempty"`
	Platform             string    `json:"platform"`
	ManagedBy            string    `json:"managedBy,omitempty"`   // "desktop-app" | "android-apk" | "openwrt-pkg" | "merlin-pkg" | ""
	UpgradeMode          string    `json:"upgradeMode,omitempty"` // "self-update" | "installer" | "android-apk" | "external"
	BinaryPath           string    `json:"binaryPath"`
	Source               string    `json:"source"` // "bundled" | "managed"
	CanUpgrade           bool      `json:"canUpgrade"`
	UpgradeBlocked       string    `json:"upgradeBlocked,omitempty"`
	RequiresImageRebuild bool      `json:"requiresImageRebuild,omitempty"`
	WatchtowerConfigured bool      `json:"watchtowerConfigured"`
	ImageTag             string    `json:"imageTag"`
	CheckedAt            time.Time `json:"checkedAt,omitzero"`
	CheckSource          string    `json:"checkSource,omitempty"`
}

type AppUpgradeResult struct {
	Upgraded        bool          `json:"upgraded"`
	Restarting      bool          `json:"restarting"`
	Method          string        `json:"method"` // "self-update" | "desktop-installer" | "android-apk" | "watchtower" | "noop"
	PreviousVersion string        `json:"previousVersion"`
	TargetVersion   string        `json:"targetVersion"`
	DownloadedPath  string        `json:"downloadedPath,omitempty"`
	Message         string        `json:"message,omitempty"`
	AppUpdate       AppUpdateInfo `json:"appUpdate"`
}

// SetRestartHandler registers the lifecycle callback invoked after UpgradeApp stages a new binary.
func (s *Service) SetRestartHandler(fn func(targetBin string)) {
	s.appUpdateMu.Lock()
	s.onRequestRestart = fn
	s.appUpdateMu.Unlock()
}

// ConfirmSelfUpdateHealthy clears any pending crash-guard marker and emits completion/rollback audit notices.
func (s *Service) ConfirmSelfUpdateHealthy() {
	if s.store.IsReadOnly() {
		return
	}
	if notice, ok := selfupdate.ConsumeRollbackNotice(s.opts.ConfigDir); ok && notice != nil {
		s.audit.Error("app-update", notice.Reason)
		s.notifier.Emit(notify.Event{
			Key:      "app-update-rollback:" + notice.FailedVersion,
			Category: "app_update",
			Level:    "error",
			Title:    "glash 自更新异常并已自动回滚",
			Message:  notice.Reason,
			Cooldown: 5 * time.Minute,
		})
	}
	if confirmed, ok := selfupdate.ConfirmBootHealthy(s.opts.ConfigDir, s.version); ok && confirmed != nil {
		msg := fmt.Sprintf("glash 已平滑更新并启动就绪：%s -> %s",
			selfupdate.NormalizeVersion(confirmed.PreviousVersion),
			selfupdate.NormalizeVersion(confirmed.TargetVersion))
		s.audit.Info("app-update", msg)
		s.notifier.Emit(notify.Event{
			Key:      "app-update-ok:" + confirmed.TargetVersion,
			Category: "app_update",
			Level:    "info",
			Title:    "glash 已更新至 " + selfupdate.NormalizeVersion(confirmed.TargetVersion),
			Message:  msg,
			Cooldown: 5 * time.Minute,
		})
	}
}

func (s *Service) currentAppBinarySource() (binPath string, source string) {
	exe, _ := os.Executable()
	if exe == "" {
		exe = os.Args[0]
	}
	managed := selfupdate.ManagedBinaryPath(s.opts.ConfigDir)
	if !s.store.IsReadOnly() && (filepath.Clean(exe) == filepath.Clean(managed) || os.Getenv(selfupdate.EnvSelfExec) == "1") {
		return managed, "managed"
	}
	return exe, "bundled"
}

func (s *Service) currentImageTag() string {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("GLASH_CORE_VARIANT")), mihomo.CoreVariantSmart) {
		return "gangz1o/glash:smart"
	}
	return "gangz1o/glash:latest"
}

func (s *Service) buildAppUpdateInfo(rel selfupdate.ReleaseInfo, checkedAt time.Time) AppUpdateInfo {
	currentVer := selfupdate.NormalizeVersion(s.version)
	bundledVer := selfupdate.BundledVersionFromEnv(s.version)
	latestVer := selfupdate.NormalizeVersion(rel.TagName)
	binPath, source := s.currentAppBinarySource()

	settings, _ := s.store.LoadSettings()
	wtConfigured := strings.TrimSpace(settings.AutoUpdate.WatchtowerURL) != ""

	updateAvailable := false
	if currentVer != "" && latestVer != "" {
		if cmp, ok := selfupdate.CompareVersions(currentVer, latestVer); ok {
			updateAvailable = cmp < 0
		} else {
			updateAvailable = currentVer != latestVer
		}
	}

	canUpgrade := true
	blocked := ""
	managedBy := currentManagedBy()
	upgradeMode := "self-update"
	platformStr := runtime.GOOS + "/" + runtime.GOARCH
	imageTag := s.currentImageTag()

	if cMode, cPlat, cBlocked, cCan, ok := resolveClientUpgradePolicy(managedBy, rel.DownloadURL); ok {
		upgradeMode, platformStr, blocked, canUpgrade, imageTag = cMode, cPlat, cBlocked, cCan, ""
	} else {
		platformSupported := selfupdate.ArchSuffix(runtime.GOOS, runtime.GOARCH) != ""
		switch {
		case externalPkgManagedReason() != "":
			upgradeMode = "external"
			canUpgrade = false
			blocked = externalPkgManagedReason()
		case s.store.IsReadOnly():
			canUpgrade = false
			blocked = "只读挂载模式下无法原地更新控制面，请使用 Watchtower 或 Docker 镜像更新"
		case !platformSupported:
			canUpgrade = false
			blocked = fmt.Sprintf("暂不支持当前平台 (%s/%s) 原地自更新", runtime.GOOS, runtime.GOARCH)
		case rel.DownloadURL == "":
			canUpgrade = false
			blocked = "该 Release 未附带独立 glashd 二进制包，请使用 Watchtower 或 Docker 镜像更新"
		}
	}

	return AppUpdateInfo{
		CurrentVersion:       currentVer,
		BundledVersion:       bundledVer,
		LatestVersion:        latestVer,
		UpdateAvailable:      updateAvailable,
		ReleaseURL:           rel.HTMLURL,
		DownloadURL:          rel.DownloadURL,
		ReleaseNotes:         rel.Body,
		PublishedAt:          rel.PublishedAt,
		AssetName:            rel.AssetName,
		AssetSize:            rel.AssetSize,
		Platform:             platformStr,
		ManagedBy:            managedBy,
		UpgradeMode:          upgradeMode,
		BinaryPath:           binPath,
		Source:               source,
		CanUpgrade:           canUpgrade,
		UpgradeBlocked:       blocked,
		RequiresImageRebuild: rel.RequiresImageRebuild && upgradeMode == "self-update",
		WatchtowerConfigured: wtConfigured && upgradeMode == "self-update",
		ImageTag:             imageTag,
		CheckedAt:            checkedAt,
		CheckSource:          rel.CheckSource,
	}
}

func (s *Service) CheckAppUpdate(ctx context.Context, force bool) (AppUpdateInfo, error) {
	if !force {
		s.appUpdateMu.Lock()
		cached := s.appReleaseCache
		checkedAt := s.appCheckedAt
		s.appUpdateMu.Unlock()
		if cached != nil && time.Since(checkedAt) < appUpdateCacheTTL {
			return s.buildAppUpdateInfo(*cached, checkedAt), nil
		}
	}

	rel, err := s.fetchLatestAppRelease(ctx, 20*time.Second)
	if err != nil {
		return AppUpdateInfo{}, err
	}
	now := time.Now().UTC()
	s.appUpdateMu.Lock()
	relCopy := rel
	s.appReleaseCache = &relCopy
	s.appCheckedAt = now
	s.appUpdateMu.Unlock()

	return s.buildAppUpdateInfo(rel, now), nil
}

func externalPkgManagedReason() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GLASH_MANAGED_BY"))) {
	case "openwrt-pkg":
		return "当前由 OpenWrt 软件包管理（opkg/apk），请通过最新 .ipk / .apk 安装包或软件源升级 glash"
	case "merlin-pkg":
		return "当前由梅林 Koolcenter 软件中心管理，请在软件中心 Glash 插件页点击「检查 / 更新插件」一键在线升级，或上传最新离线包 (.tar.gz)"
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GLASH_DISABLE_SELF_UPDATE"))) {
	case "1", "true", "yes", "on":
		return "当前环境已禁用在线自更新，请通过外部包管理器或离线安装包升级 glash"
	default:
		return ""
	}
}

func isExternalPkgManaged() bool {
	return externalPkgManagedReason() != ""
}

// UpgradeApp downloads and verifies the latest glashd binary, stages it atomically with a crash-guard
// rollback marker, and triggers an in-place graceful restart after returning to the caller.
func (s *Service) UpgradeApp(ctx context.Context) (AppUpgradeResult, error) {
	managedBy := currentManagedBy()
	isClientApp := managedBy == managedByDesktop || managedBy == managedByAndroid
	if !isClientApp {
		if reason := externalPkgManagedReason(); reason != "" {
			return AppUpgradeResult{}, errors.New(reason)
		}
		if s.store.IsReadOnly() {
			return AppUpgradeResult{}, errors.New("只读挂载模式下无法在线自更新 glashd")
		}
	}
	if !s.acquireTask("app-upgrade") {
		return AppUpgradeResult{}, errors.New("glash 更新正在进行中，请稍候")
	}
	keepTaskLocked := false
	defer func() {
		if !keepTaskLocked {
			s.releaseTask("app-upgrade")
		}
		memguard.ReleaseOSMemory()
	}()

	rel, err := s.fetchLatestAppRelease(ctx, 20*time.Second)
	if err != nil {
		return AppUpgradeResult{}, err
	}
	now := time.Now().UTC()
	s.appUpdateMu.Lock()
	relCopy := rel
	s.appReleaseCache = &relCopy
	s.appCheckedAt = now
	s.appUpdateMu.Unlock()

	currentVer := selfupdate.NormalizeVersion(s.version)
	latestVer := selfupdate.NormalizeVersion(rel.TagName)
	if currentVer != "" && latestVer != "" {
		if cmp, ok := selfupdate.CompareVersions(currentVer, latestVer); ok && cmp >= 0 {
			info := s.buildAppUpdateInfo(rel, now)
			return AppUpgradeResult{
				Upgraded:        false,
				Restarting:      false,
				Method:          "noop",
				PreviousVersion: currentVer,
				TargetVersion:   currentVer,
				Message:         "当前已是最新版本",
				AppUpdate:       info,
			}, nil
		}
	}

	if isClientApp {
		return s.upgradeClientPackage(ctx, managedBy, rel, now, currentVer, latestVer)
	}

	if rel.DownloadURL == "" {
		return AppUpgradeResult{}, errors.New("该 Release 暂未附带当前架构的独立 glashd 安装包，请使用 Watchtower 或 Docker 镜像更新")
	}

	expectedSHA := rel.SHA256
	if expectedSHA == "" && rel.ChecksumsURL != "" && rel.AssetName != "" {
		if fetched, fetchErr := s.fetchAppChecksumWithFallback(ctx, rel.ChecksumsURL, rel.AssetName); fetchErr == nil && fetched != "" {
			expectedSHA = fetched
		}
	}
	if expectedSHA == "" {
		s.audit.Warn("app-update", "未获取到安装包 SHA256 摘要，将在下载后执行可执行与版本探活校验")
	}

	targetPath := selfupdate.ManagedBinaryPath(s.opts.ConfigDir)
	targetDir := filepath.Dir(targetPath)
	tmpPath, err := s.downloadAppWithFallback(ctx, rel.DownloadURL, expectedSHA, targetDir)
	if err != nil {
		return AppUpgradeResult{}, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	// Decouple verification, atomic swap, and pending-boot persistence from HTTP request cancellation
	// so browser disconnect or reverse-proxy timeout never leaves partial upgrade state.
	opCtx := context.WithoutCancel(ctx)
	detectedVer := selfupdate.ProbeGlashdVersion(opCtx, tmpPath)
	if detectedVer == "" {
		// If persistent volume is mounted noexec, fallback to replacing the running binary directory.
		if curExe, exeErr := os.Executable(); exeErr == nil && curExe != "" {
			exeDir := filepath.Dir(curExe)
			if exeDir != "" && filepath.Clean(exeDir) != filepath.Clean(targetDir) {
				if movedPath, mvErr := copyExecutableToDir(tmpPath, exeDir); mvErr == nil {
					if ver2 := selfupdate.ProbeGlashdVersion(opCtx, movedPath); ver2 != "" {
						_ = os.Remove(tmpPath)
						tmpPath = movedPath
						targetPath = curExe
						detectedVer = ver2
						s.audit.Warn("app-update", "持久化目录禁止执行二进制，已回退更新当前运行路径的 glashd")
					} else {
						_ = os.Remove(movedPath)
					}
				}
			}
		}
	}
	if detectedVer == "" {
		return AppUpgradeResult{}, errors.New("下载的新版 glashd 无法执行（可能架构不匹配或文件损坏），已取消更新")
	}
	if cmp, ok := selfupdate.CompareVersions(detectedVer, currentVer); ok && cmp <= 0 {
		return AppUpgradeResult{}, fmt.Errorf("下载的 glashd 版本 (%s) 不高于当前版本 (%s)，已取消更新", detectedVer, currentVer)
	}

	backupPath := targetPath + ".bak"
	hadExisting := false
	if _, statErr := os.Stat(targetPath); statErr == nil {
		_ = os.Remove(backupPath)
		if copyErr := copyFileAtomic(targetPath, backupPath, 0o755); copyErr == nil {
			hadExisting = true
		}
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		if hadExisting {
			_ = os.Remove(backupPath)
		}
		return AppUpgradeResult{}, fmt.Errorf("替换 glashd 二进制文件失败: %w", err)
	}
	tmpPath = "" // ownership transferred

	if filepath.Clean(targetPath) == filepath.Clean(selfupdate.ManagedBinaryPath(s.opts.ConfigDir)) {
		_ = selfupdate.WriteMeta(s.opts.ConfigDir, selfupdate.ManagedMeta{
			Version:      detectedVer,
			InstalledAt:  time.Now().UTC(),
			AssetName:    rel.AssetName,
			ImageVersion: selfupdate.BundledVersionFromEnv(s.version),
		})
	}

	pending := selfupdate.PendingBoot{
		TargetVersion:   detectedVer,
		PreviousVersion: currentVer,
		TargetPath:      targetPath,
		Attempts:        1,
		MaxAttempts:     selfupdate.DefaultMaxBootAttempts,
		StartedAt:       time.Now().UTC(),
	}
	if hadExisting {
		pending.BackupPath = backupPath
	}
	_ = selfupdate.WritePendingBoot(s.opts.ConfigDir, pending)

	s.audit.Info("app-update", fmt.Sprintf("glash 新版本 %s 已下载校验完成，即将平滑重启切换（%s -> %s）", detectedVer, currentVer, detectedVer))

	s.appUpdateMu.Lock()
	restartFn := s.onRequestRestart
	s.appUpdateMu.Unlock()

	restarting := false
	if restartFn != nil {
		restarting = true
		keepTaskLocked = true
		go func(bin string) {
			// Leave a brief window for the HTTP 200 JSON response to flush cleanly to the browser.
			time.Sleep(600 * time.Millisecond)
			restartFn(bin)
		}(targetPath)
	}

	return AppUpgradeResult{
		Upgraded:        true,
		Restarting:      restarting,
		Method:          "self-update",
		PreviousVersion: currentVer,
		TargetVersion:   detectedVer,
		Message:         fmt.Sprintf("已准备切换至 %s，控制面正在平滑重启", detectedVer),
		AppUpdate:       s.buildAppUpdateInfo(rel, now),
	}, nil
}

// TriggerWatchtowerUpdate sends an authenticated POST /v1/update request to the configured Watchtower instance.
func (s *Service) TriggerWatchtowerUpdate(ctx context.Context) (AppUpgradeResult, error) {
	if !s.acquireTask("watchtower-update") {
		return AppUpgradeResult{}, errors.New("Watchtower 镜像更新请求正在进行中，请稍候")
	}
	defer s.releaseTask("watchtower-update")

	settings, err := s.store.LoadSettings()
	if err != nil {
		return AppUpgradeResult{}, err
	}
	wtURL := strings.TrimSpace(settings.AutoUpdate.WatchtowerURL)
	if wtURL == "" {
		return AppUpgradeResult{}, errors.New("请先在下方配置 Watchtower HTTP API 地址并保存")
	}

	client, err := netutil.NewHTTPClient("", 25*time.Second)
	if err != nil {
		return AppUpgradeResult{}, err
	}
	if err := selfupdate.TriggerWatchtower(ctx, client, wtURL, settings.AutoUpdate.WatchtowerToken); err != nil {
		return AppUpgradeResult{}, err
	}

	currentVer := selfupdate.NormalizeVersion(s.version)
	s.audit.Info("app-update", "已向 Watchtower 发送镜像更新指令，宿主机正在检查并重建最新容器镜像")
	return AppUpgradeResult{
		Upgraded:        true,
		Restarting:      true,
		Method:          "watchtower",
		PreviousVersion: currentVer,
		TargetVersion:   "latest",
		Message:         "已通知 Watchtower 拉取最新 Docker 镜像并重建容器，页面将在新容器就绪后自动重连",
	}, nil
}

// runScheduledAutoUpdate executes scheduled Mihomo core and/or glash app auto-updates.
// Core is upgraded before glashd so an in-place glashd restart never cuts off the core upgrade.
func (s *Service) runScheduledAutoUpdate() {
	if s.store.IsReadOnly() {
		return
	}
	if !s.acquireTask("auto-update") {
		return
	}
	defer s.releaseTask("auto-update")

	settings, err := s.store.LoadSettings()
	if err != nil {
		return
	}
	au := settings.AutoUpdate
	if !au.AutoUpdateCore && !au.AutoUpdateApp {
		return
	}

	if au.AutoUpdateCore && currentManagedBy() != managedByAndroid {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		res, coreErr := s.UpgradeCore(ctx)
		cancel()
		if coreErr != nil {
			s.audit.Warn("auto-update", "定时自动更新 Mihomo 内核失败: "+coreErr.Error())
		} else if res.Upgraded {
			s.notifier.Emit(notify.Event{
				Key:      "core-auto-update:" + res.CurrentVersion,
				Category: "app_update",
				Level:    "info",
				Title:    "Mihomo 内核已自动更新",
				Message:  fmt.Sprintf("Mihomo 内核已自动升级：%s -> %s", res.PreviousVersion, res.CurrentVersion),
				Cooldown: 5 * time.Minute,
			})
		}
	}

	if au.AutoUpdateApp && !isClientManagedApp() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		info, checkErr := s.CheckAppUpdate(ctx, true)
		if checkErr != nil {
			s.audit.Warn("auto-update", "定时检测 glash 新版本失败: "+checkErr.Error())
			return
		}
		if !info.UpdateAvailable {
			return
		}

		// If the release requires an image rebuild and Watchtower is configured, prefer full image rebuild.
		if info.RequiresImageRebuild && info.WatchtowerConfigured {
			if _, wtErr := s.TriggerWatchtowerUpdate(ctx); wtErr != nil {
				s.audit.Warn("auto-update", "定时触发 Watchtower 重建镜像失败: "+wtErr.Error())
			}
			return
		}

		if info.CanUpgrade {
			if _, upErr := s.UpgradeApp(ctx); upErr != nil {
				s.audit.Warn("auto-update", "定时自动更新 glash 失败: "+upErr.Error())
			}
			return
		}

		if info.WatchtowerConfigured {
			if _, wtErr := s.TriggerWatchtowerUpdate(ctx); wtErr != nil {
				s.audit.Warn("auto-update", "定时触发 Watchtower 更新镜像失败: "+wtErr.Error())
			}
			return
		}

		s.audit.Warn("auto-update", fmt.Sprintf("检测到 glash 新版本 %s，但当前环境无法自动热更新：%s", info.LatestVersion, info.UpgradeBlocked))
	}
}

func (s *Service) fetchLatestAppRelease(ctx context.Context, timeout time.Duration) (selfupdate.ReleaseInfo, error) {
	settings, _ := s.store.LoadSettings()
	mirror := settings.Geodata.GithubMirror
	repo := selfupdate.EffectiveRepo()
	target := s.appUpdateTargetKind()

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if rel, err := selfupdate.CheckLatestReleaseForTarget(ctx, client, repo, target, runtime.GOOS, runtime.GOARCH, mirror); err == nil {
					return rel, nil
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	return selfupdate.CheckLatestReleaseForTarget(ctx, directClient, repo, target, runtime.GOOS, runtime.GOARCH, mirror)
}

func (s *Service) fetchAppChecksumWithFallback(ctx context.Context, checksumsURL, assetName string) (string, error) {
	timeout := 20 * time.Second
	settings, _ := s.store.LoadSettings()

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if sum, err := selfupdate.FetchChecksumForAsset(ctx, client, checksumsURL, assetName); err == nil && sum != "" {
					return sum, nil
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	if sum, err := selfupdate.FetchChecksumForAsset(ctx, directClient, checksumsURL, assetName); err == nil && sum != "" {
		return sum, nil
	}
	if mirrored := netutil.ApplyGithubMirror(checksumsURL, settings.Geodata.GithubMirror); mirrored != checksumsURL {
		return selfupdate.FetchChecksumForAsset(ctx, directClient, mirrored, assetName)
	}
	return "", errors.New("无法获取 checksums.txt")
}

func (s *Service) downloadAppWithFallback(ctx context.Context, dlURL, expectedSHA256, destDir string) (string, error) {
	timeout := 3 * time.Minute
	settings, _ := s.store.LoadSettings()

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if tmpPath, err := selfupdate.DownloadAndExtractGzip(ctx, client, dlURL, expectedSHA256, destDir); err == nil {
					return tmpPath, nil
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	if tmpPath, err := selfupdate.DownloadAndExtractGzip(ctx, directClient, dlURL, expectedSHA256, destDir); err == nil {
		return tmpPath, nil
	} else if mirrored := netutil.ApplyGithubMirror(dlURL, settings.Geodata.GithubMirror); mirrored != dlURL {
		return selfupdate.DownloadAndExtractGzip(ctx, directClient, mirrored, expectedSHA256, destDir)
	} else {
		return "", err
	}
}
