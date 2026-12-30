package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/plugins"
	"github.com/gangz1o/clash4docker/internal/scheduler"
)

var geodataDownloadURLs = map[string]string{
	"geoip.metadb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
	"geosite.dat":  "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat",
	"country.mmdb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb",
	"ASN.mmdb":     "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb",
}

// streamDownloadToTemp downloads a file directly to a temporary file on disk using streaming io.Copy
// to prevent OOM on low-memory NAS/router containers.
func streamDownloadToTemp(ctx context.Context, dir, prefix string, opts netutil.FetchOptions) (string, int64, error) {
	var tmpPath string
	var total int64
	status, err := netutil.FetchStream(ctx, opts, func(r io.Reader) error {
		tmp, err := os.CreateTemp(dir, prefix+"-*")
		if err != nil {
			return err
		}
		path := tmp.Name()
		n, cpErr := io.Copy(tmp, r)
		syncErr := tmp.Sync()
		closeErr := tmp.Close()
		if cpErr != nil {
			_ = os.Remove(path)
			return cpErr
		}
		if syncErr != nil {
			_ = os.Remove(path)
			return syncErr
		}
		if closeErr != nil {
			_ = os.Remove(path)
			return closeErr
		}
		if n < 1024 {
			_ = os.Remove(path)
			return fmt.Errorf("文件过小 (%d bytes)", n)
		}
		tmpPath = path
		total = n
		return nil
	})
	if err != nil {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
		return "", 0, fmt.Errorf("HTTP %d: %w", status, err)
	}
	return tmpPath, total, nil
}

// UpdateGeodata downloads GeoIP / GeoSite / Country.mmdb / ASN.mmdb (and Model.bin for Smart core)
// outside applyMu using streaming I/O and proxy -> direct -> github mirror fallback,
// commits atomically, and notifies Mihomo to hot-reload Geo databases.
func (s *Service) UpdateGeodata(ctx context.Context) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法更新 GeoData")
	}
	if !s.acquireTask("geodata") {
		return errors.New("GeoData 正在更新中，请稍候")
	}
	defer s.releaseTask("geodata")
	defer memguard.ReleaseOSMemory()

	settings, _ := s.store.LoadSettings()
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}

	files := make(map[string]string, len(geodataDownloadURLs)+1)
	for name, dlURL := range geodataDownloadURLs {
		files[name] = dlURL
	}
	if s.coreVariant(ctx) == mihomo.CoreVariantSmart || s.hasSmartModel() {
		files["Model.bin"] = mihomo.SmartModelDownloadURL
	}

	destDir := s.geodataWriteDir()
	_ = os.MkdirAll(destDir, 0o755)

	// Serialize GeoData network fetch & atomic file writes under geoDownloadMu (never applyMu).
	s.geoDownloadMu.Lock()
	// Stage all downloads to disk first so partial failures never corrupt existing geodata.
	stagedPaths := make(map[string]string, len(files))
	cleanupStaged := func() {
		for _, p := range stagedPaths {
			_ = os.Remove(p)
		}
	}

	for name, dlURL := range files {
		tmpPath, _, err := streamDownloadToTemp(ctx, destDir, ".glash-geo-"+name, netutil.FetchOptions{
			URL:          dlURL,
			ProxyURL:     proxyURL,
			GithubMirror: settings.Geodata.GithubMirror,
			UserAgent:    "glash-geodata/3.2",
			Timeout:      2 * time.Minute,
			MaxBytes:     128 * 1024 * 1024,
			PreferProxy:  proxyURL != "",
		})
		if err != nil {
			cleanupStaged()
			s.geoDownloadMu.Unlock()
			return fmt.Errorf("下载 %s 失败: %w", name, err)
		}
		stagedPaths[name] = tmpPath
	}

	for name, tmpPath := range stagedPaths {
		f, err := os.Open(tmpPath)
		if err != nil {
			cleanupStaged()
			s.geoDownloadMu.Unlock()
			return err
		}
		_, writeErr := config.WriteReaderAtomic(filepath.Join(destDir, name), f, 0o644)
		_ = f.Close()
		if writeErr != nil {
			cleanupStaged()
			s.geoDownloadMu.Unlock()
			return writeErr
		}
		if filepath.Clean(destDir) != filepath.Clean(s.opts.ConfigDir) {
			s.ensureGeodataSymlink(name)
		}
	}
	cleanupStaged()
	s.geoDownloadMu.Unlock()

	s.applyMu.Lock()
	curSettings, _ := s.store.LoadSettings()
	curSettings.Geodata.LastUpdatedAt = time.Now().UTC()
	if saveErr := s.store.SaveSettings(curSettings); saveErr != nil {
		s.audit.Warn("geodata", "保存 GeoData 更新时间失败: "+saveErr.Error())
	}
	s.applyMu.Unlock()
	s.invalidateDiagnosticsCache()

	if s.supervisor.Status().Running {
		if err := s.supervisor.Client().ReloadGeodata(ctx); err != nil {
			s.audit.Warn("geodata", "GeoData 已写入磁盘，但热重载内核 Geo 数据库失败（重启后生效）: "+err.Error())
		} else {
			s.audit.Info("geodata", "GeoIP / GeoSite / Country.mmdb / ASN.mmdb 已更新并热重载生效")
			return nil
		}
	}
	s.audit.Info("geodata", "GeoIP / GeoSite / Country.mmdb / ASN.mmdb 已更新")
	return nil
}

// EnsureRequiredGeodataForYAML checks whether the compiled Mihomo YAML references Geo databases
// (such as ASN.mmdb for IP-ASN or geosite.dat for GEOSITE) that are missing on disk and downloads
// them outside applyMu using glash's proxy/mirror-aware downloader.
func (s *Service) EnsureRequiredGeodataForYAML(ctx context.Context, renderedYAML []byte) error {
	return s.EnsureRequiredGeodata(ctx, compiler.DetectRequiredGeoAssets(renderedYAML))
}

// EnsureRequiredGeodata downloads any required Geo databases that are missing in ConfigDir.
// Callers MUST invoke this outside applyMu so remote downloads never block control-plane writes.
func (s *Service) EnsureRequiredGeodata(ctx context.Context, req compiler.GeoAssetRequirements) error {
	if s.store.IsReadOnly() || strings.TrimSpace(s.opts.ConfigDir) == "" || !req.Any() {
		return nil
	}
	if len(s.missingGeoAssets(req)) == 0 {
		return nil
	}

	// Singleflight serialize concurrent auto-downloads via geoDownloadMu with double-checked locking.
	s.geoDownloadMu.Lock()
	defer s.geoDownloadMu.Unlock()

	missing := s.missingGeoAssets(req)
	if len(missing) == 0 {
		return nil
	}

	settings, _ := s.store.LoadSettings()
	proxyURL := ""
	if s.supervisor != nil && s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}

	destDir := s.geodataWriteDir()
	_ = os.MkdirAll(destDir, 0o755)
	defer memguard.ReleaseOSMemory()

	for _, name := range missing {
		dlURL, ok := geodataDownloadURLs[name]
		if !ok {
			continue
		}
		tmpPath, _, err := streamDownloadToTemp(ctx, destDir, ".glash-geo-auto-"+name, netutil.FetchOptions{
			URL:          dlURL,
			ProxyURL:     proxyURL,
			GithubMirror: settings.Geodata.GithubMirror,
			UserAgent:    "glash-geodata/3.7",
			Timeout:      90 * time.Second,
			MaxBytes:     128 * 1024 * 1024,
			PreferProxy:  proxyURL != "",
		})
		if err != nil {
			return fmt.Errorf("配置引用了 %s，但自动补全下载失败（可先在「设置 → 系统维护」配置 GitHub 加速镜像或点击「更新 GeoData」）: %w", name, err)
		}
		f, openErr := os.Open(tmpPath)
		if openErr != nil {
			_ = os.Remove(tmpPath)
			return openErr
		}
		_, writeErr := config.WriteReaderAtomic(filepath.Join(destDir, name), f, 0o644)
		_ = f.Close()
		_ = os.Remove(tmpPath)
		if writeErr != nil {
			return writeErr
		}
		if filepath.Clean(destDir) != filepath.Clean(s.opts.ConfigDir) {
			s.ensureGeodataSymlink(name)
		}
	}

	s.invalidateDiagnosticsCache()
	s.audit.Info("geodata", fmt.Sprintf("检测到规则依赖缺失的 GeoData（%s），已自动下载补全", strings.Join(missing, "、")))
	return nil
}

func (s *Service) missingGeoAssets(req compiler.GeoAssetRequirements) []string {
	missing := make([]string, 0, 3)
	if req.NeedASN && compiler.FindAssetCaseInsensitive(s.opts.ConfigDir, "ASN.mmdb") == "" {
		missing = append(missing, "ASN.mmdb")
	}
	if req.NeedGeoSite && compiler.FindAssetCaseInsensitive(s.opts.ConfigDir, "geosite.dat") == "" {
		missing = append(missing, "geosite.dat")
	}
	if req.NeedGeoIP &&
		compiler.FindAssetCaseInsensitive(s.opts.ConfigDir, "geoip.metadb") == "" &&
		compiler.FindAssetCaseInsensitive(s.opts.ConfigDir, "country.mmdb") == "" {
		missing = append(missing, "geoip.metadb")
	}
	return missing
}

func (s *Service) hasExecutableMihomo() bool {
	mihomoBin := s.activeMihomoBin()
	if mihomoBin == "" {
		return false
	}
	info, err := os.Stat(mihomoBin)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func (s *Service) ensureGeodataForOverridesOutsideLock(ctx context.Context, ov config.Overrides) error {
	if !s.hasExecutableMihomo() {
		return nil
	}
	return s.EnsureRequiredGeodata(ctx, compiler.DetectRequiredGeoAssetsForOverrides(ov))
}

func (s *Service) ensureGeodataForYAMLOutsideLock(ctx context.Context, rawYAML []byte) error {
	if !s.hasExecutableMihomo() {
		return nil
	}
	return s.EnsureRequiredGeodataForYAML(ctx, rawYAML)
}

// UpdateSmartModel independently downloads or refreshes LightGBM Model.bin for Smart core.
func (s *Service) UpdateSmartModel(ctx context.Context) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法更新 Smart 模型")
	}
	if !s.acquireTask("smart-model") {
		return errors.New("Smart LightGBM 模型正在更新中，请稍候")
	}
	defer s.releaseTask("smart-model")

	settings, _ := s.store.LoadSettings()
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}

	destDir := s.geodataWriteDir()
	_ = os.MkdirAll(destDir, 0o755)
	tmpPath, size, err := streamDownloadToTemp(ctx, destDir, ".glash-smart-model", netutil.FetchOptions{
		URL:          mihomo.SmartModelDownloadURL,
		ProxyURL:     proxyURL,
		GithubMirror: settings.Geodata.GithubMirror,
		UserAgent:    "glash-smart-model/3.2",
		Timeout:      2 * time.Minute,
		MaxBytes:     128 * 1024 * 1024,
		PreferProxy:  proxyURL != "",
	})
	if err != nil {
		return fmt.Errorf("下载 Model.bin 失败: %w", err)
	}
	defer os.Remove(tmpPath)

	f, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	_, writeErr := config.WriteReaderAtomic(filepath.Join(destDir, "Model.bin"), f, 0o644)
	_ = f.Close()
	if writeErr != nil {
		return writeErr
	}
	if filepath.Clean(destDir) != filepath.Clean(s.opts.ConfigDir) {
		s.ensureGeodataSymlink("Model.bin")
	}
	s.invalidateDiagnosticsCache()
	if s.supervisor.Status().Running {
		if err := s.supervisor.Client().ReloadGeodata(ctx); err != nil {
			s.audit.Warn("core", "Model.bin 已更新，但通知内核热重载失败: "+err.Error())
		}
	}
	s.audit.Info("core", fmt.Sprintf("Smart LightGBM Model.bin 已更新 (%d bytes)", size))
	return nil
}

// ExportBackup creates a complete portable v2 backup including local/cached profile contents,
// per-profile overrides, custom proxy icons, LAN device aliases, settings, and auto-switch policies.
func (s *Service) ExportBackup() (BackupBundle, error) {
	defer memguard.ReleaseOSMemory()
	settings, err := s.store.LoadSettings()
	if err != nil {
		return BackupBundle{}, err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return BackupBundle{}, err
	}
	overrides, err := s.store.LoadOverrides()
	if err != nil {
		return BackupBundle{}, err
	}
	asCfg, _ := s.store.LoadAutoSwitch()
	homeCfg, _ := s.store.LoadHomeGateway()
	icons, _ := s.store.LoadProxyIcons()
	devices, _ := s.store.LoadDevices()

	contents := map[string]string{}
	profOverrides := map[string]config.Overrides{}
	for _, p := range profiles.Items {
		if raw, err := s.store.ReadProfileContent(p.ID); err == nil && len(raw) > 0 {
			contents[p.ID] = string(raw)
		}
		if p.OverrideMode == "isolated" || p.OverrideMode == "merged" {
			if pov, err := s.store.LoadProfileOverrides(p.ID); err == nil {
				profOverrides[p.ID] = pov
			}
		}
	}

	return BackupBundle{
		SchemaVersion:    2,
		ExportedAt:       time.Now().UTC(),
		Settings:         settings,
		Profiles:         profiles,
		Overrides:        overrides,
		ProfileContents:  contents,
		ProfileOverrides: profOverrides,
		ProxyIcons:       icons,
		Devices:          devices,
		AutoSwitch:       &asCfg,
		Home:             &homeCfg,
		Plugins:          s.plugins.ExportBackup(),
	}, nil
}

// ImportBackup validates and restores both v1 (metadata-only) and v2 (full portable) backups cleanly.
func (s *Service) ImportBackup(ctx context.Context, bundle BackupBundle) error {
	return s.importBackupWithOptions(ctx, bundle, false, true, false, true)
}

// ImportSetupBackup validates and restores a backup only while the instance is still uninitialized,
// preventing TOCTOU races between concurrent unauthenticated setup/restore requests.
func (s *Service) ImportSetupBackup(ctx context.Context, bundle BackupBundle) error {
	return s.importBackupWithOptions(ctx, bundle, true, false, true, true)
}

func (s *Service) importBackupWithOptions(ctx context.Context, bundle BackupBundle, requireUninitialized, takePreSnapshot, skipWebDAVNotify, reloadMihomo bool) error {
	defer memguard.ReleaseOSMemory()
	if err := s.validateBackupBundle(&bundle); err != nil {
		return fmt.Errorf("备份文件校验未通过: %w", err)
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法导入备份")
	}

	prevSettings, err := s.store.LoadSettings()
	if err != nil {
		return fmt.Errorf("读取当前系统设置失败: %w", err)
	}
	if requireUninitialized && prevSettings.Initialized {
		return ErrAlreadyInitialized
	}
	prevProfiles, err := s.store.LoadProfiles()
	if err != nil {
		return fmt.Errorf("读取当前配置源列表失败: %w", err)
	}
	prevOverrides, err := s.store.LoadOverrides()
	if err != nil {
		return fmt.Errorf("读取当前覆写配置失败: %w", err)
	}
	prevMode := s.AppMode()
	hadRuntimeConfig := s.store.HasRuntimeConfig()
	if takePreSnapshot && hadRuntimeConfig {
		_, _ = s.store.SaveSnapshotFromFileWithState("恢复/同步配置前自动备份", s.store.ConfigFile(), s.captureSnapshotStateLocked())
	}

	type prevProfileSnapshot struct {
		hadContent  bool
		content     []byte
		hadOverride bool
		override    config.Overrides
	}
	prevProfileData := map[string]prevProfileSnapshot{}
	recordPrevProfile := func(id string) {
		if _, seen := prevProfileData[id]; seen {
			return
		}
		var snap prevProfileSnapshot
		if raw, readErr := s.store.ReadProfileContent(id); readErr == nil {
			snap.hadContent = true
			snap.content = raw
		}
		ovPath := filepath.Join(s.store.StateDir(), "profiles", id+".overrides.yaml")
		if _, statErr := os.Stat(ovPath); statErr == nil {
			if ov, ovErr := s.store.LoadProfileOverrides(id); ovErr == nil {
				snap.hadOverride = true
				snap.override = ov
			}
		}
		prevProfileData[id] = snap
	}

	var (
		prevIcons         map[string]string
		restoreIcons      bool
		prevDevices       []config.DeviceAlias
		restoreDevices    bool
		prevAutoSwitch    config.AutoSwitchConfig
		restoreAutoSwitch bool
		prevHome          config.HomeGatewayConfig
		restoreHome       bool
		prevPlugins       *plugins.BackupState
		restorePlugins    bool
	)
	if bundle.Plugins != nil && s.plugins != nil {
		prevPlugins = s.plugins.ExportBackup()
	}

	rollback := func() {
		_ = s.store.SaveSettings(prevSettings)
		_ = s.store.SaveProfiles(prevProfiles)
		_ = s.store.SaveOverrides(prevOverrides)
		for id, snap := range prevProfileData {
			if !snap.hadContent && !snap.hadOverride {
				_ = s.store.DeleteProfileContent(id)
				continue
			}
			if snap.hadContent {
				_ = s.store.WriteProfileContent(id, snap.content)
			} else {
				_ = s.store.RemoveProfileYAML(id)
			}
			if snap.hadOverride {
				_ = s.store.SaveProfileOverrides(id, snap.override)
			} else {
				_ = os.Remove(filepath.Join(s.store.StateDir(), "profiles", id+".overrides.yaml"))
			}
		}
		if restoreIcons {
			s.iconMu.Lock()
			_ = s.store.SaveProxyIcons(prevIcons)
			s.iconMu.Unlock()
		}
		if restoreDevices {
			s.deviceMu.Lock()
			_ = s.store.SaveDevices(prevDevices)
			s.deviceMu.Unlock()
		}
		if restoreAutoSwitch {
			_ = s.store.SaveAutoSwitch(prevAutoSwitch)
		}
		if restoreHome {
			_ = s.store.SaveHomeGateway(prevHome)
			s.syncRelayManagerWithConfig(prevHome)
		}
		if restorePlugins && prevPlugins != nil && s.plugins != nil {
			_ = s.plugins.RestoreBackup(prevPlugins)
		}
		s.setAppMode(prevMode)
		s.ruleBrowser.SetGithubMirror(prevSettings.Geodata.GithubMirror)
		s.ruleInspector.SetGithubMirror(prevSettings.Geodata.GithubMirror)
		s.syncScheduler()
		if !hadRuntimeConfig {
			_ = os.Remove(s.store.ConfigFile())
			s.invalidateRuntimeMeta()
		}
	}

	// Keep Initialized at prevSettings.Initialized until compile & apply succeeds so a failing
	// setup restore never marks the instance initialized or locks the user out with 401 on retry.
	stagedSettings := bundle.Settings
	stagedSettings.Initialized = prevSettings.Initialized
	if err := s.store.SaveSettings(stagedSettings); err != nil {
		rollback()
		return err
	}
	if err := s.store.SaveProfiles(bundle.Profiles); err != nil {
		rollback()
		return err
	}
	if err := s.store.SaveOverrides(bundle.Overrides); err != nil {
		rollback()
		return err
	}
	for id, raw := range bundle.ProfileContents {
		if raw != "" {
			recordPrevProfile(id)
			if err := s.store.WriteProfileContent(id, []byte(raw)); err != nil {
				rollback()
				return err
			}
		}
	}
	// For v2+ portable backups, clear stale local template files for composite profiles
	// whose template was removed/emptied in the incoming bundle (without touching .overrides.yaml).
	if bundle.SchemaVersion >= 2 {
		for _, p := range bundle.Profiles.Items {
			if p.Type == config.ProfileTypeComposite && strings.TrimSpace(bundle.ProfileContents[p.ID]) == "" {
				if _, readErr := s.store.ReadProfileContent(p.ID); readErr == nil {
					recordPrevProfile(p.ID)
					if err := s.store.WriteProfileContent(p.ID, []byte{}); err != nil {
						rollback()
						return err
					}
				}
			}
		}
	}
	for id, pov := range bundle.ProfileOverrides {
		recordPrevProfile(id)
		if err := s.store.SaveProfileOverrides(id, pov); err != nil {
			rollback()
			return err
		}
	}
	// Remove stale profile files that no longer exist in bundle.Profiles (recording them first for rollback).
	newProfileIDs := make(map[string]bool, len(bundle.Profiles.Items))
	for _, p := range bundle.Profiles.Items {
		newProfileIDs[p.ID] = true
	}
	for _, oldP := range prevProfiles.Items {
		if !newProfileIDs[oldP.ID] {
			recordPrevProfile(oldP.ID)
			_ = s.store.DeleteProfileContent(oldP.ID)
		}
	}
	// Strict lock order: applyMu -> iconMu (never nested with deviceMu).
	if bundle.ProxyIcons != nil {
		s.iconMu.Lock()
		if existing, loadErr := s.store.LoadProxyIcons(); loadErr == nil {
			prevIcons = existing
			restoreIcons = true
		}
		saveErr := s.store.SaveProxyIcons(bundle.ProxyIcons)
		s.iconMu.Unlock()
		if saveErr != nil {
			rollback()
			return saveErr
		}
	}
	// Strict lock order: applyMu -> deviceMu (never nested with iconMu).
	if bundle.Devices != nil {
		s.deviceMu.Lock()
		if existing, loadErr := s.store.LoadDevices(); loadErr == nil {
			prevDevices = existing
			restoreDevices = true
		}
		saveErr := s.store.SaveDevices(bundle.Devices)
		s.deviceMu.Unlock()
		if saveErr != nil {
			rollback()
			return saveErr
		}
	}
	if bundle.AutoSwitch != nil {
		if existing, loadErr := s.store.LoadAutoSwitch(); loadErr == nil {
			prevAutoSwitch = existing
			restoreAutoSwitch = true
		}
		if err := s.store.SaveAutoSwitch(*bundle.AutoSwitch); err != nil {
			rollback()
			return err
		}
		if s.autoSwitch != nil {
			s.autoSwitch.NotifyConfigChanged()
		}
	}
	if bundle.Home != nil {
		if existing, loadErr := s.store.LoadHomeGateway(); loadErr == nil {
			prevHome = existing
			restoreHome = true
		}
		if err := s.store.SaveHomeGateway(*bundle.Home); err != nil {
			rollback()
			return err
		}
	}
	if bundle.Plugins != nil && s.plugins != nil {
		restorePlugins = true
		if err := s.plugins.RestoreBackup(bundle.Plugins); err != nil {
			rollback()
			return err
		}
	}

	s.ruleBrowser.SetGithubMirror(bundle.Settings.Geodata.GithubMirror)
	s.ruleInspector.SetGithubMirror(bundle.Settings.Geodata.GithubMirror)

	if reloadMihomo && bundle.Profiles.ActiveID != "" {
		if _, err := s.resolveProfileSourceYAML(bundle.Profiles, bundle.Profiles.ActiveID); err == nil {
			if err := s.compileAndApplyActiveLocked(ctx, "导入备份应用配置", false); err != nil {
				rollback()
				return err
			}
		}
	}

	if !prevSettings.Initialized {
		bundle.Settings.Initialized = true
		if err := s.store.SaveSettings(bundle.Settings); err != nil {
			rollback()
			return err
		}
	}

	s.setAppMode(config.AppModeManaged)
	s.syncScheduler()
	s.syncRelayManager()
	if !skipWebDAVNotify {
		s.notifyWebDAVConfigChanged("import-backup")
	}
	s.audit.Info("backup", "已导入控制面完整配置备份")
	return nil
}

func (s *Service) validateBackupBundle(bundle *BackupBundle) error {
	if err := scheduler.ValidateCron(bundle.Settings.Geodata.AutoUpdateCron); err != nil {
		return fmt.Errorf("GeoData 定时表达式无效: %w", err)
	}
	if err := scheduler.ValidateCron(bundle.Settings.AutoUpdate.Cron); err != nil {
		return fmt.Errorf("自动更新定时表达式无效: %w", err)
	}
	if wt := strings.TrimSpace(bundle.Settings.AutoUpdate.WatchtowerURL); wt != "" {
		u, err := url.Parse(wt)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("Watchtower 地址无效: %q", bundle.Settings.AutoUpdate.WatchtowerURL)
		}
	}
	if m := bundle.Settings.General.Mode; m != "" && m != "rule" && m != "global" && m != "direct" {
		return fmt.Errorf("无效的运行模式: %s", m)
	}
	for _, entry := range bundle.Settings.Authentication {
		colon := strings.IndexByte(entry, ':')
		if colon <= 0 || colon == len(entry)-1 {
			return fmt.Errorf("代理认证格式无效: %q", entry)
		}
	}
	for _, b := range bundle.Settings.RemoteBackends {
		u, err := url.Parse(strings.TrimSpace(b.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("远端后端地址无效: %q", b.URL)
		}
	}
	if gm := strings.TrimSpace(bundle.Settings.Geodata.GithubMirror); gm != "" {
		u, err := url.Parse(gm)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("GitHub 镜像地址无效: %q", gm)
		}
	}
	for _, p := range bundle.Profiles.Items {
		if _, err := s.store.ProfileContentPath(p.ID); err != nil {
			return fmt.Errorf("配置源 ID 非法: %w", err)
		}
		if err := scheduler.ValidateCron(p.Cron); err != nil {
			return fmt.Errorf("配置源「%s」Cron 表达式无效: %w", p.Name, err)
		}
		if p.Type == config.ProfileTypeSubscription && strings.TrimSpace(p.URL) != "" {
			u, err := url.Parse(strings.TrimSpace(p.URL))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("订阅「%s」URL 无效", p.Name)
			}
		}
		if p.OverrideMode != "" && p.OverrideMode != "global" && p.OverrideMode != "isolated" && p.OverrideMode != "merged" {
			return fmt.Errorf("配置源「%s」覆写模式无效: %s", p.Name, p.OverrideMode)
		}
	}
	for id := range bundle.ProfileContents {
		if _, err := s.store.ProfileContentPath(id); err != nil {
			return fmt.Errorf("备份内容中的配置源 ID 非法: %w", err)
		}
	}
	for id := range bundle.ProfileOverrides {
		if _, err := s.store.ProfileContentPath(id); err != nil {
			return fmt.Errorf("备份覆写中的配置源 ID 非法: %w", err)
		}
	}
	for _, dev := range bundle.Devices {
		if _, err := netip.ParseAddr(strings.TrimSpace(dev.IP)); err != nil {
			return fmt.Errorf("设备 IP 格式无效: %q", dev.IP)
		}
	}
	for _, icon := range bundle.ProxyIcons {
		if strings.TrimSpace(icon) != "" {
			if err := validateProxyIconValue(icon); err != nil {
				return fmt.Errorf("图标配置无效: %w", err)
			}
		}
	}
	if bundle.AutoSwitch != nil {
		enabledGroups := map[string]bool{}
		for i, p := range bundle.AutoSwitch.Policies {
			norm, err := config.NormalizeAndValidateAutoSwitchPolicy(p)
			if err != nil {
				return fmt.Errorf("智能选路策略「%s」校验失败: %w", p.Name, err)
			}
			if norm.Enabled {
				if enabledGroups[norm.Group] {
					return fmt.Errorf("智能选路策略组「%s」存在多条同时启用的冲突策略", norm.Group)
				}
				enabledGroups[norm.Group] = true
			}
			bundle.AutoSwitch.Policies[i] = norm
		}
	}
	if bundle.Home != nil {
		normHome, err := config.NormalizeAndValidateHomeConfig(*bundle.Home, nil)
		if err != nil {
			return fmt.Errorf("回家网关配置校验失败: %w", err)
		}
		bundle.Home = &normHome
	}
	return nil
}
