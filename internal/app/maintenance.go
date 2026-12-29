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

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/scheduler"
)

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

// UpdateGeodata downloads GeoIP / GeoSite / Country.mmdb (and Model.bin for Smart core)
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

	files := map[string]string{
		"geoip.metadb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb",
		"geosite.dat":  "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat",
		"country.mmdb": "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb",
	}
	if s.coreVariant(ctx) == mihomo.CoreVariantSmart || s.hasSmartModel() {
		files["Model.bin"] = mihomo.SmartModelDownloadURL
	}

	destDir := s.geodataWriteDir()
	_ = os.MkdirAll(destDir, 0o755)

	// Stage all downloads to disk first so partial failures never corrupt existing geodata.
	stagedPaths := make(map[string]string, len(files))
	defer func() {
		for _, p := range stagedPaths {
			_ = os.Remove(p)
		}
	}()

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
			return fmt.Errorf("下载 %s 失败: %w", name, err)
		}
		stagedPaths[name] = tmpPath
	}

	for name, tmpPath := range stagedPaths {
		f, err := os.Open(tmpPath)
		if err != nil {
			return err
		}
		_, writeErr := config.WriteReaderAtomic(filepath.Join(destDir, name), f, 0o644)
		_ = f.Close()
		if writeErr != nil {
			return writeErr
		}
		if filepath.Clean(destDir) != filepath.Clean(s.opts.ConfigDir) {
			s.ensureGeodataSymlink(name)
		}
	}

	s.applyMu.Lock()
	curSettings, _ := s.store.LoadSettings()
	curSettings.Geodata.LastUpdatedAt = time.Now().UTC()
	_ = s.store.SaveSettings(curSettings)
	s.applyMu.Unlock()
	s.invalidateDiagnosticsCache()

	if s.supervisor.Status().Running {
		if err := s.supervisor.Client().ReloadGeodata(ctx); err != nil {
			s.audit.Warn("geodata", "GeoData 已写入磁盘，但热重载内核 Geo 数据库失败（重启后生效）: "+err.Error())
		} else {
			s.audit.Info("geodata", "GeoIP / GeoSite / Country.mmdb 已更新并热重载生效")
			return nil
		}
	}
	s.audit.Info("geodata", "GeoIP / GeoSite / Country.mmdb 已更新")
	return nil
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
		Plugins:          s.plugins.ExportBackup(),
	}, nil
}

// ImportBackup validates and restores both v1 (metadata-only) and v2 (full portable) backups cleanly.
func (s *Service) ImportBackup(ctx context.Context, bundle BackupBundle) error {
	defer memguard.ReleaseOSMemory()
	if err := s.validateBackupBundle(&bundle); err != nil {
		return fmt.Errorf("备份文件校验未通过: %w", err)
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法导入备份")
	}
	if err := s.store.SaveSettings(bundle.Settings); err != nil {
		return err
	}
	if err := s.store.SaveProfiles(bundle.Profiles); err != nil {
		return err
	}
	if err := s.store.SaveOverrides(bundle.Overrides); err != nil {
		return err
	}
	for id, raw := range bundle.ProfileContents {
		if raw != "" {
			if err := s.store.WriteProfileContent(id, []byte(raw)); err != nil {
				return err
			}
		}
	}
	for id, pov := range bundle.ProfileOverrides {
		if err := s.store.SaveProfileOverrides(id, pov); err != nil {
			return err
		}
	}
	if bundle.ProxyIcons != nil {
		if err := s.store.SaveProxyIcons(bundle.ProxyIcons); err != nil {
			return err
		}
	}
	if bundle.Devices != nil {
		if err := s.store.SaveDevices(bundle.Devices); err != nil {
			return err
		}
	}
	if bundle.AutoSwitch != nil {
		if err := s.store.SaveAutoSwitch(*bundle.AutoSwitch); err != nil {
			return err
		}
	}
	if bundle.Plugins != nil && s.plugins != nil {
		if err := s.plugins.RestoreBackup(bundle.Plugins); err != nil {
			return err
		}
	}
	s.ruleBrowser.SetGithubMirror(bundle.Settings.Geodata.GithubMirror)
	s.ruleInspector.SetGithubMirror(bundle.Settings.Geodata.GithubMirror)
	s.syncScheduler()
	s.audit.Info("backup", "已导入控制面完整配置备份")
	if bundle.Profiles.ActiveID != "" {
		if _, err := s.resolveProfileSourceYAML(bundle.Profiles, bundle.Profiles.ActiveID); err == nil {
			return s.compileAndApplyActiveLocked(ctx, "导入备份应用配置", false)
		}
	}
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
	return nil
}
