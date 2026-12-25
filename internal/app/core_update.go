package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

const coreUpdateCacheTTL = 6 * time.Hour

type CoreUpdateInfo struct {
	Variant             string    `json:"variant"` // "official" | "smart"
	SmartModelInstalled bool      `json:"smartModelInstalled"`
	CurrentVersion      string    `json:"currentVersion"`
	LatestVersion       string    `json:"latestVersion"`
	UpdateAvailable     bool      `json:"updateAvailable"`
	ReleaseURL          string    `json:"releaseUrl,omitempty"`
	ReleaseNotes        string    `json:"releaseNotes,omitempty"`
	PublishedAt         time.Time `json:"publishedAt,omitempty"`
	AssetName           string    `json:"assetName,omitempty"`
	AssetSize           int64     `json:"assetSize,omitempty"`
	Platform            string    `json:"platform"`
	BinaryPath          string    `json:"binaryPath"`
	Source              string    `json:"source"` // "bundled" | "managed"
	CanUpgrade          bool      `json:"canUpgrade"`
	UpgradeBlocked      string    `json:"upgradeBlocked,omitempty"`
	CheckedAt           time.Time `json:"checkedAt"`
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
	// Non-semver builds (e.g. alpha-smart-<hash>): prefer managed when strictly newer on disk.
	if managedVer != bundledVer {
		mInfo, err1 := os.Stat(managedPath)
		bInfo, err2 := os.Stat(bundledBin)
		if err1 == nil && err2 == nil && mInfo.ModTime().After(bInfo.ModTime()) {
			return managedPath, managedVer
		}
	}
	return bundledBin, bundledVer
}

func managedMihomoBinPath(store *config.Store) string {
	return filepath.Join(store.StateDir(), "bin", "mihomo")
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
	} else if latestVer != "" && currentVer == "" {
		updateAvailable = false
	}

	canUpgrade := true
	blocked := ""
	platformSupported := len(mihomo.AssetCandidates(runtime.GOOS, runtime.GOARCH, rel.TagName)) > 0
	if variant == mihomo.CoreVariantSmart {
		platformSupported = len(mihomo.SmartAssetPrefixes(runtime.GOOS, runtime.GOARCH)) > 0
	}
	switch {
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

func (s *Service) UpgradeCore(ctx context.Context) (CoreUpgradeResult, error) {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return CoreUpgradeResult{}, errors.New("只读挂载模式下无法在线更新 Mihomo 内核")
	}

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

	if s.store.HasRuntimeConfig() {
		if err := compiler.ValidateWithMihomo(ctx, tmpPath, s.opts.ConfigDir, s.store.ConfigFile(), s.legacyEnv.SafePaths); err != nil {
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

	wasRunning := s.supervisor.Status().Running
	if err := os.Rename(tmpPath, targetPath); err != nil {
		if hadExistingTarget {
			_ = os.Remove(backupPath)
		}
		return CoreUpgradeResult{}, fmt.Errorf("替换 Mihomo 内核文件失败: %w", err)
	}
	tmpPath = "" // ownership transferred to targetPath

	s.setActiveMihomoBin(targetPath)

	if wasRunning {
		if err := s.supervisor.Restart(ctx); err != nil {
			s.audit.Error("core", fmt.Sprintf("新内核 %s 启动失败，正在回滚: %v", detectedVer, err))
			if hadExistingTarget {
				_ = os.Rename(backupPath, targetPath)
			} else {
				_ = os.Remove(targetPath)
			}
			s.setActiveMihomoBin(prevBin)
			if prevVer != "" {
				s.supervisor.SetKnownVersion(prevVer)
			}
			_ = s.supervisor.Start(ctx)
			return CoreUpgradeResult{}, fmt.Errorf("新内核启动失败，已自动回滚至旧版本 (%s): %w", prevVer, err)
		}
	} else {
		s.supervisor.SetKnownVersion(detectedVer)
	}

	if hadExistingTarget {
		_ = os.Remove(backupPath)
	}

	now := time.Now().UTC()
	s.coreMu.Lock()
	relCopy := rel
	s.coreReleaseCache = &relCopy
	s.coreCheckedAt = now
	s.coreMu.Unlock()

	s.prober.InvalidateCache()
	finalVer := s.currentCoreVersion(ctx)
	if finalVer == "" {
		finalVer = detectedVer
	}
	s.audit.Info("core", fmt.Sprintf("Mihomo 内核已更新：%s -> %s", prevVer, finalVer))

	return CoreUpgradeResult{
		Upgraded:        true,
		PreviousVersion: prevVer,
		CurrentVersion:  finalVer,
		Overview:        s.GetOverview(),
		CoreUpdate:      s.buildCoreUpdateInfo(ctx, rel, now),
	}, nil
}

func (s *Service) fetchLatestCoreRelease(ctx context.Context, timeout time.Duration) (mihomo.ReleaseInfo, error) {
	variant := s.coreVariant(ctx)
	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client := newHTTPClient(proxyURL, timeout); client != nil {
				if rel, err := mihomo.CheckLatestReleaseForVariant(ctx, client, runtime.GOOS, runtime.GOARCH, variant); err == nil {
					return rel, nil
				}
			}
		}
	}
	directClient := newHTTPClient("", timeout)
	return mihomo.CheckLatestReleaseForVariant(ctx, directClient, runtime.GOOS, runtime.GOARCH, variant)
}

func (s *Service) downloadCoreWithFallback(ctx context.Context, dlURL, expectedSHA256, destDir string) (string, error) {
	timeout := 3 * time.Minute
	if s.supervisor.Status().Running {
		if proxyURL := s.localHTTPProxyURL(); proxyURL != "" {
			if client := newHTTPClient(proxyURL, timeout); client != nil {
				if tmpPath, err := mihomo.DownloadAndExtractGzip(ctx, client, dlURL, expectedSHA256, destDir); err == nil {
					return tmpPath, nil
				}
			}
		}
	}
	directClient := newHTTPClient("", timeout)
	return mihomo.DownloadAndExtractGzip(ctx, directClient, dlURL, expectedSHA256, destDir)
}

func newHTTPClient(proxyURL string, timeout time.Duration) *http.Client {
	transport := &http.Transport{Proxy: nil}
	if strings.TrimSpace(proxyURL) != "" {
		parsed, err := url.Parse(proxyURL)
		if err != nil {
			return nil
		}
		transport.Proxy = http.ProxyURL(parsed)
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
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

func copyFileAtomic(srcPath, dstPath string, perm os.FileMode) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(dstPath, data, perm)
}
