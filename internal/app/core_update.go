package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const coreUpdateCacheTTL = 6 * time.Hour

type managedCoreMeta struct {
	Version     string    `json:"version"`
	Variant     string    `json:"variant"`
	InstalledAt time.Time `json:"installedAt"`
	AssetName   string    `json:"assetName,omitempty"`
}

type CoreUpdateInfo struct {
	Variant             string    `json:"variant"` // "official" | "smart"
	SmartModelInstalled bool      `json:"smartModelInstalled"`
	CurrentVersion      string    `json:"currentVersion"`
	LatestVersion       string    `json:"latestVersion"`
	UpdateAvailable     bool      `json:"updateAvailable"`
	ReleaseURL          string    `json:"releaseUrl,omitempty"`
	ReleaseNotes        string    `json:"releaseNotes,omitempty"`
	PublishedAt         time.Time `json:"publishedAt,omitzero"`
	AssetName           string    `json:"assetName,omitempty"`
	AssetSize           int64     `json:"assetSize,omitempty"`
	Platform            string    `json:"platform"`
	BinaryPath          string    `json:"binaryPath"`
	Source              string    `json:"source"` // "bundled" | "managed"
	CanUpgrade          bool      `json:"canUpgrade"`
	UpgradeBlocked      string    `json:"upgradeBlocked,omitempty"`
	CheckedAt           time.Time `json:"checkedAt,omitzero"`
	CheckSource         string    `json:"checkSource,omitempty"`
}

type CoreUpgradeResult struct {
	Upgraded        bool           `json:"upgraded"`
	PreviousVersion string         `json:"previousVersion"`
	CurrentVersion  string         `json:"currentVersion"`
	Overview        Overview       `json:"overview"`
	CoreUpdate      CoreUpdateInfo `json:"coreUpdate"`
}

func resolveInitialMihomoBin(bundledBin string, store *config.Store) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	bundledVer := mihomo.ProbeBinaryVersion(ctx, bundledBin)
	if store == nil || store.IsReadOnly() {
		return bundledBin, bundledVer
	}

	managedPath := managedMihomoBinPath(store)
	managedVer := mihomo.ProbeBinaryVersion(ctx, managedPath)
	if managedVer == "" {
		return bundledBin, bundledVer
	}
	if bundledVer == "" {
		return managedPath, managedVer
	}
	// If the container image switched core flavor (official <-> smart), always prefer the image's bundled binary.
	envHint := os.Getenv("GLASH_CORE_VARIANT")
	bundledVariant := mihomo.DetectCoreVariant(bundledVer, envHint)
	managedVariant := mihomo.DetectCoreVariant(managedVer, "")
	if bundledVariant != managedVariant {
		return bundledBin, bundledVer
	}
	if cmp, ok := mihomo.CompareVersions(managedVer, bundledVer); ok {
		if cmp >= 0 {
			return managedPath, managedVer
		}
		return bundledBin, bundledVer
	}
	// Non-semver builds (e.g. alpha-smart-<hash>): prefer glash/bin/meta.json timestamp over filesystem ModTime.
	if managedVer != bundledVer {
		bInfo, errB := os.Stat(bundledBin)
		if errB == nil {
			if meta, ok := readManagedCoreMeta(store); ok && meta.Version == managedVer && !meta.InstalledAt.IsZero() {
				if meta.InstalledAt.After(bInfo.ModTime()) {
					return managedPath, managedVer
				}
				return bundledBin, bundledVer
			}
			// Legacy fallback when meta.json does not exist yet.
			if mInfo, errM := os.Stat(managedPath); errM == nil && mInfo.ModTime().After(bInfo.ModTime()) {
				return managedPath, managedVer
			}
		}
	}
	return bundledBin, bundledVer
}

func managedMihomoBinPath(store *config.Store) string {
	if override := strings.TrimSpace(os.Getenv("GLASH_MANAGED_MIHOMO_BIN")); override != "" {
		return override
	}
	return filepath.Join(store.StateDir(), "bin", "mihomo")
}

func managedCoreMetaPath(store *config.Store) string {
	return filepath.Join(filepath.Dir(managedMihomoBinPath(store)), "meta.json")
}

func readManagedCoreMeta(store *config.Store) (managedCoreMeta, bool) {
	if store == nil || store.IsReadOnly() {
		return managedCoreMeta{}, false
	}
	raw, err := os.ReadFile(managedCoreMetaPath(store))
	if err != nil {
		return managedCoreMeta{}, false
	}
	var meta managedCoreMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return managedCoreMeta{}, false
	}
	return meta, true
}

func writeManagedCoreMeta(store *config.Store, meta managedCoreMeta) error {
	if store == nil || store.IsReadOnly() {
		return nil
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(managedCoreMetaPath(store), raw, 0o644)
}

func (s *Service) activeMihomoBin() string {
	s.coreMu.Lock()
	defer s.coreMu.Unlock()
	if s.activeBin != "" {
		return s.activeBin
	}
	return s.opts.MihomoBin
}

func (s *Service) setActiveMihomoBin(path string) {
	s.coreMu.Lock()
	s.activeBin = path
	s.coreMu.Unlock()

	if s.supervisor != nil {
		s.supervisor.SetBinaryPath(path)
	}
	if s.ruleInspector != nil {
		s.ruleInspector.SetMihomoBin(path)
	}
}

func (s *Service) currentCoreVersion(ctx context.Context) string {
	if st := s.supervisor.Status(); strings.TrimSpace(st.Version) != "" {
		return mihomo.NormalizeVersion(st.Version)
	}
	ver := mihomo.ProbeBinaryVersion(ctx, s.activeMihomoBin())
	if ver != "" {
		s.supervisor.SetKnownVersion(ver)
	}
	return ver
}

func (s *Service) coreBinarySource(binPath string) string {
	if !s.store.IsReadOnly() && filepath.Clean(binPath) == filepath.Clean(managedMihomoBinPath(s.store)) {
		return "managed"
	}
	return "bundled"
}

func (s *Service) coreVariant(ctx context.Context) string {
	return mihomo.DetectCoreVariant(s.currentCoreVersion(ctx), os.Getenv("GLASH_CORE_VARIANT"))
}

func (s *Service) hasSmartModel() bool {
	_, err := os.Stat(filepath.Join(s.opts.ConfigDir, "Model.bin"))
	return err == nil
}

func (s *Service) buildCoreUpdateInfo(ctx context.Context, rel mihomo.ReleaseInfo, checkedAt time.Time) CoreUpdateInfo {
	binPath := s.activeMihomoBin()
	currentVer := s.currentCoreVersion(ctx)
	latestVer := mihomo.NormalizeVersion(rel.TagName)
	variant := s.coreVariant(ctx)
	if rel.Variant != "" {
		variant = rel.Variant
	}

	updateAvailable := false
	if latestVer != "" && currentVer != "" {
		if cmp, ok := mihomo.CompareVersions(currentVer, latestVer); ok {
			updateAvailable = cmp < 0
		} else {
			updateAvailable = currentVer != latestVer
		}
	}

	canUpgrade := true
	blocked := ""
	platformSupported := len(mihomo.AssetCandidates(runtime.GOOS, runtime.GOARCH, rel.TagName)) > 0
	if variant == mihomo.CoreVariantSmart {
		platformSupported = len(mihomo.SmartAssetPrefixes(runtime.GOOS, runtime.GOARCH)) > 0
	}
	switch {
	case currentManagedBy() == managedByAndroid:
		canUpgrade = false
		blocked = "Android 端受系统安全策略 (W^X) 限制，Mihomo 内核随 APK 打包分发，请通过上方应用更新升级 APK"
	case s.store.IsReadOnly():
		canUpgrade = false
		blocked = "只读挂载模式下不可在线替换内核"
	case !platformSupported:
		canUpgrade = false
		blocked = fmt.Sprintf("暂不支持当前平台 (%s/%s) 在线更新", runtime.GOOS, runtime.GOARCH)
	case rel.DownloadURL == "":
		canUpgrade = false
		blocked = "未在对应 Release 中找到匹配当前架构的内核包"
	}

	return CoreUpdateInfo{
		Variant:             variant,
		SmartModelInstalled: s.hasSmartModel(),
		CurrentVersion:      currentVer,
		LatestVersion:       latestVer,
		UpdateAvailable:     updateAvailable,
		ReleaseURL:          rel.HTMLURL,
		ReleaseNotes:        rel.Body,
		PublishedAt:         rel.PublishedAt,
		AssetName:           rel.AssetName,
		AssetSize:           rel.AssetSize,
		Platform:            runtime.GOOS + "/" + runtime.GOARCH,
		BinaryPath:          binPath,
		Source:              s.coreBinarySource(binPath),
		CanUpgrade:          canUpgrade,
		UpgradeBlocked:      blocked,
		CheckedAt:           checkedAt,
		CheckSource:         rel.CheckSource,
	}
}

func (s *Service) CheckCoreUpdate(ctx context.Context, force bool) (CoreUpdateInfo, error) {
	if !force {
		s.coreMu.Lock()
		cachedRel := s.coreReleaseCache
		checkedAt := s.coreCheckedAt
		s.coreMu.Unlock()
		if cachedRel != nil && time.Since(checkedAt) < coreUpdateCacheTTL {
			return s.buildCoreUpdateInfo(ctx, *cachedRel, checkedAt), nil
		}
	}

	rel, err := s.fetchLatestCoreRelease(ctx, 20*time.Second)
	if err != nil {
		return CoreUpdateInfo{}, err
	}
	now := time.Now().UTC()
	s.coreMu.Lock()
	relCopy := rel
	s.coreReleaseCache = &relCopy
	s.coreCheckedAt = now
	s.coreMu.Unlock()

	return s.buildCoreUpdateInfo(ctx, rel, now), nil
}

// UpgradeCore downloads & verifies the new core outside applyMu, then acquires applyMu
// briefly only for the atomic binary swap and supervisor restart.
func (s *Service) UpgradeCore(ctx context.Context) (CoreUpgradeResult, error) {
	if currentManagedBy() == managedByAndroid {
		return CoreUpgradeResult{}, errors.New("Android 端 Mihomo 内核随 APK 打包分发，请通过应用更新升级 APK")
	}
	if s.store.IsReadOnly() {
		return CoreUpgradeResult{}, errors.New("只读挂载模式下无法在线更新 Mihomo 内核")
	}
	if !s.acquireTask("core-upgrade") {
		return CoreUpgradeResult{}, errors.New("Mihomo 内核更新正在进行中，请稍候")
	}
	defer s.releaseTask("core-upgrade")
	defer memguard.ReleaseOSMemory()

	rel, err := s.fetchLatestCoreRelease(ctx, 20*time.Second)
	if err != nil {
		return CoreUpgradeResult{}, err
	}
	if rel.DownloadURL == "" {
		return CoreUpgradeResult{}, fmt.Errorf("未找到适用于 %s/%s 的 Mihomo 发布包", runtime.GOOS, runtime.GOARCH)
	}

	prevBin := s.activeMihomoBin()
	prevVer := s.currentCoreVersion(ctx)
	latestVer := mihomo.NormalizeVersion(rel.TagName)

	if prevVer != "" && latestVer != "" {
		sameOrNewer := false
		if cmp, ok := mihomo.CompareVersions(prevVer, latestVer); ok {
			sameOrNewer = cmp >= 0
		} else {
			sameOrNewer = prevVer == latestVer
		}
		if sameOrNewer {
			now := time.Now().UTC()
			s.coreMu.Lock()
			relCopy := rel
			s.coreReleaseCache = &relCopy
			s.coreCheckedAt = now
			s.coreMu.Unlock()
			info := s.buildCoreUpdateInfo(ctx, rel, now)
			return CoreUpgradeResult{
				Upgraded:        false,
				PreviousVersion: prevVer,
				CurrentVersion:  prevVer,
				Overview:        s.GetOverview(),
				CoreUpdate:      info,
			}, nil
		}
	}

	targetPath := managedMihomoBinPath(s.store)
	targetDir := filepath.Dir(targetPath)
	tmpPath, err := s.downloadCoreWithFallback(ctx, rel.DownloadURL, rel.SHA256, targetDir)
	if err != nil {
		return CoreUpgradeResult{}, err
	}
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	detectedVer := mihomo.ProbeBinaryVersion(ctx, tmpPath)
	if detectedVer == "" {
		// If persistent volume is mounted noexec, fallback to replacing bundled binary dir.
		bundledDir := filepath.Dir(s.opts.MihomoBin)
		if bundledDir != "" && filepath.Clean(bundledDir) != filepath.Clean(targetDir) {
			if movedPath, mvErr := copyExecutableToDir(tmpPath, bundledDir); mvErr == nil {
				if ver2 := mihomo.ProbeBinaryVersion(ctx, movedPath); ver2 != "" {
					_ = os.Remove(tmpPath)
					tmpPath = movedPath
					targetPath = s.opts.MihomoBin
					detectedVer = ver2
					s.audit.Warn("core", "持久化目录禁止执行二进制，已回退更新容器内默认内核路径")
				} else {
					_ = os.Remove(movedPath)
				}
			}
		}
	}
	if detectedVer == "" {
		return CoreUpgradeResult{}, errors.New("下载的新内核无法执行（可能架构不匹配或文件损坏），已取消更新")
	}

	// Short critical section: decouple binary swap, restart, and rollback from HTTP request cancellation
	// so client disconnect or reverse-proxy timeout (e.g. Nginx 60s) never aborts rollback.
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	opCtx := context.WithoutCancel(ctx)
	wasRunning := s.supervisor.Status().Running
	stoppedForSwap := false

	// In tight-memory containers, stop the running Mihomo process BEFORE running `mihomo -t`
	// on the new binary so two Mihomo processes never coexist in the same cgroup.
	if wasRunning && memguard.IsTightMemory() {
		s.audit.Info("core", "低内存模式：先停止旧内核再校验新内核，避免双进程内存峰值 OOM")
		_ = s.supervisor.Stop()
		stoppedForSwap = true
	}

	if s.store.HasRuntimeConfig() {
		valCtx, valCancel := context.WithTimeout(opCtx, 30*time.Second)
		err := compiler.ValidateWithMihomo(valCtx, tmpPath, s.opts.ConfigDir, s.store.ConfigFile(), s.legacyEnv.SafePaths)
		valCancel()
		if err != nil {
			if stoppedForSwap {
				rollbackCtx, rollbackCancel := context.WithTimeout(opCtx, 30*time.Second)
				_ = s.supervisor.Start(rollbackCtx)
				rollbackCancel()
			}
			return CoreUpgradeResult{}, fmt.Errorf("新内核与当前运行配置不兼容，已取消更新: %w", err)
		}
	}

	backupPath := targetPath + ".bak"
	hadExistingTarget := false
	if _, statErr := os.Stat(targetPath); statErr == nil {
		_ = os.Remove(backupPath)
		if err := copyFileAtomic(targetPath, backupPath, 0o755); err == nil {
			hadExistingTarget = true
		}
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		if wasRunning && !stoppedForSwap && isTextFileBusy(err) {
			s.audit.Info("core", "目标二进制正在运行中 (ETXTBSY/EBUSY)，先停止 Mihomo 再执行替换")
			_ = s.supervisor.Stop()
			stoppedForSwap = true
			if retryErr := os.Rename(tmpPath, targetPath); retryErr != nil {
				if hadExistingTarget {
					_ = os.Remove(backupPath)
				}
				rollbackCtx, rollbackCancel := context.WithTimeout(opCtx, 30*time.Second)
				_ = s.supervisor.Start(rollbackCtx)
				rollbackCancel()
				return CoreUpgradeResult{}, fmt.Errorf("替换 Mihomo 内核文件失败: %w", retryErr)
			}
		} else {
			if hadExistingTarget {
				_ = os.Remove(backupPath)
			}
			if stoppedForSwap {
				rollbackCtx, rollbackCancel := context.WithTimeout(opCtx, 30*time.Second)
				_ = s.supervisor.Start(rollbackCtx)
				rollbackCancel()
			}
			return CoreUpgradeResult{}, fmt.Errorf("替换 Mihomo 内核文件失败: %w", err)
		}
	}
	tmpPath = "" // ownership transferred to targetPath

	s.setActiveMihomoBin(targetPath)

	if wasRunning {
		restartCtx, restartCancel := context.WithTimeout(opCtx, 45*time.Second)
		var startErr error
		if stoppedForSwap {
			startErr = s.supervisor.Start(restartCtx)
		} else {
			startErr = s.supervisor.Restart(restartCtx)
		}
		restartCancel()

		if startErr != nil {
			s.audit.Error("core", fmt.Sprintf("新内核 %s 启动失败，正在回滚: %v", detectedVer, startErr))
			// Ensure no lingering process holds targetPath before restoring backup.
			_ = s.supervisor.Stop()
			if hadExistingTarget {
				_ = os.Rename(backupPath, targetPath)
			} else {
				_ = os.Remove(targetPath)
			}
			s.setActiveMihomoBin(prevBin)
			if prevVer != "" {
				s.supervisor.SetKnownVersion(prevVer)
			}
			rollbackCtx, rollbackCancel := context.WithTimeout(opCtx, 30*time.Second)
			if rbErr := s.supervisor.Start(rollbackCtx); rbErr != nil {
				s.audit.Error("core", fmt.Sprintf("回滚启动旧内核 (%s) 失败: %v", prevVer, rbErr))
			}
			rollbackCancel()
			return CoreUpgradeResult{}, fmt.Errorf("新内核启动失败，已自动回滚至旧版本 (%s): %w", prevVer, startErr)
		}
	} else {
		s.supervisor.SetKnownVersion(detectedVer)
	}

	if hadExistingTarget {
		_ = os.Remove(backupPath)
	}

	now := time.Now().UTC()
	if filepath.Clean(targetPath) == filepath.Clean(managedMihomoBinPath(s.store)) {
		variant := rel.Variant
		if variant == "" {
			variant = mihomo.DetectCoreVariant(detectedVer, os.Getenv("GLASH_CORE_VARIANT"))
		}
		_ = writeManagedCoreMeta(s.store, managedCoreMeta{
			Version:     detectedVer,
			Variant:     variant,
			InstalledAt: now,
			AssetName:   rel.AssetName,
		})
	}

	s.coreMu.Lock()
	relCopy := rel
	s.coreReleaseCache = &relCopy
	s.coreCheckedAt = now
	s.coreMu.Unlock()

	s.prober.InvalidateCache()
	probeCtx, probeCancel := context.WithTimeout(opCtx, 10*time.Second)
	finalVer := s.currentCoreVersion(probeCtx)
	probeCancel()
	if finalVer == "" {
		finalVer = detectedVer
	}

	// For Smart core upgrades, ensure LightGBM Model.bin is present/refreshed via streaming download.
	if mihomo.DetectCoreVariant(finalVer, os.Getenv("GLASH_CORE_VARIANT")) == mihomo.CoreVariantSmart || rel.Variant == mihomo.CoreVariantSmart {
		modelCtx, modelCancel := context.WithTimeout(opCtx, 2*time.Minute)
		if err := s.syncSmartModelStreaming(modelCtx); err != nil {
			s.audit.Warn("core", fmt.Sprintf("Smart 内核升级完成，但同步 Model.bin 失败（可在维护区重试）: %v", err))
		}
		modelCancel()
	}

	s.audit.Info("core", fmt.Sprintf("Mihomo 内核已更新：%s -> %s", prevVer, finalVer))

	return CoreUpgradeResult{
		Upgraded:        true,
		PreviousVersion: prevVer,
		CurrentVersion:  finalVer,
		Overview:        s.GetOverview(),
		CoreUpdate:      s.buildCoreUpdateInfo(opCtx, rel, now),
	}, nil
}

func (s *Service) fetchLatestCoreRelease(ctx context.Context, timeout time.Duration) (mihomo.ReleaseInfo, error) {
	variant := s.coreVariant(ctx)
	settings, _ := s.store.LoadSettings()
	mirror := settings.Geodata.GithubMirror

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if rel, err := mihomo.CheckLatestReleaseForVariantWithMirror(ctx, client, runtime.GOOS, runtime.GOARCH, variant, mirror); err == nil {
					return rel, nil
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	return mihomo.CheckLatestReleaseForVariantWithMirror(ctx, directClient, runtime.GOOS, runtime.GOARCH, variant, mirror)
}

func (s *Service) downloadCoreWithFallback(ctx context.Context, dlURL, expectedSHA256, destDir string) (string, error) {
	timeout := 3 * time.Minute
	settings, _ := s.store.LoadSettings()

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if tmpPath, err := mihomo.DownloadAndExtractGzip(ctx, client, dlURL, expectedSHA256, destDir); err == nil {
					return tmpPath, nil
				}
			}
		}
	}
	directClient, _ := netutil.NewHTTPClient("", timeout)
	if tmpPath, err := mihomo.DownloadAndExtractGzip(ctx, directClient, dlURL, expectedSHA256, destDir); err == nil {
		return tmpPath, nil
	} else if mirrored := netutil.ApplyGithubMirror(dlURL, settings.Geodata.GithubMirror); mirrored != dlURL {
		return mihomo.DownloadAndExtractGzip(ctx, directClient, mirrored, expectedSHA256, destDir)
	} else {
		return "", err
	}
}

func (s *Service) syncSmartModelStreaming(ctx context.Context) error {
	settings, _ := s.store.LoadSettings()
	destPath := filepath.Join(s.opts.ConfigDir, "Model.bin")
	dlURL := mihomo.SmartModelDownloadURL
	timeout := 2 * time.Minute

	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client, err := netutil.NewHTTPClient(proxyURL, timeout); err == nil {
				if n, err := mihomo.DownloadFileAtomic(ctx, client, dlURL, destPath, 0o644, 1024, 128*1024*1024); err == nil {
					s.audit.Info("core", fmt.Sprintf("已同步 Smart LightGBM Model.bin (%d bytes)", n))
					return nil
				}
			}
		}
	}

	directClient, _ := netutil.NewHTTPClient("", timeout)
	if n, err := mihomo.DownloadFileAtomic(ctx, directClient, dlURL, destPath, 0o644, 1024, 128*1024*1024); err == nil {
		s.audit.Info("core", fmt.Sprintf("已同步 Smart LightGBM Model.bin (%d bytes)", n))
		return nil
	} else if mirrored := netutil.ApplyGithubMirror(dlURL, settings.Geodata.GithubMirror); mirrored != dlURL {
		if n2, err2 := mihomo.DownloadFileAtomic(ctx, directClient, mirrored, destPath, 0o644, 1024, 128*1024*1024); err2 == nil {
			s.audit.Info("core", fmt.Sprintf("已通过镜像同步 Smart LightGBM Model.bin (%d bytes)", n2))
			return nil
		} else {
			return err2
		}
	} else {
		return err
	}
}

func copyExecutableToDir(srcPath, destDir string) (string, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(destDir, ".mihomo-upgrade-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

// copyFileAtomic streams srcPath into a temporary file in dstPath's directory and renames atomically,
// avoiding buffering large binaries (~40-60MB) into heap memory.
func copyFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	destDir := filepath.Dir(dstPath)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(destDir, ".glash-copy-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

var _ *http.Client
