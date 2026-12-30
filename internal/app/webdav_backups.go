package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/webdav"
)

// WebDAVRemoteCatalog lists available sync and backup targets on a WebDAV server.
type WebDAVRemoteCatalog struct {
	SyncManifest *webdav.SyncManifest      `json:"syncManifest,omitempty"`
	Backups      []webdav.RemoteBackupItem `json:"backups"`
}

func (c WebDAVRemoteCatalog) MarshalJSON() ([]byte, error) {
	type alias WebDAVRemoteCatalog
	out := alias(c)
	if out.Backups == nil {
		out.Backups = []webdav.RemoteBackupItem{}
	}
	return json.Marshal(out)
}

// SetupWebDAVRequest carries temporary WebDAV credentials during initial setup restore.
type SetupWebDAVRequest struct {
	URL                string                 `json:"url"`
	Username           string                 `json:"username"`
	Password           string                 `json:"password"`
	RemoteDir          string                 `json:"remoteDir"`
	ProxyMode          config.WebDAVProxyMode `json:"proxyMode,omitempty"`
	InsecureSkipVerify bool                   `json:"insecureSkipVerify,omitempty"`
	EncryptionPass     string                 `json:"encryptionPass,omitempty"`
	Target             string                 `json:"target,omitempty"` // "sync" or "backups/<filename>"
	Mode               string                 `json:"mode,omitempty"`   // "scoped" | "full"
	SaveConfig         bool                   `json:"saveConfig,omitempty"`
	DeviceName         string                 `json:"deviceName,omitempty"`
}

var unsafeDeviceCharsRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// ListWebDAVBackups lists remote backup snapshots and current sync manifest.
func (s *Service) ListWebDAVBackups(ctx context.Context) (WebDAVRemoteCatalog, error) {
	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return WebDAVRemoteCatalog{}, err
	}
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return WebDAVRemoteCatalog{}, err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return WebDAVRemoteCatalog{}, err
	}
	defer client.Close()
	return fetchRemoteCatalog(ctx, client)
}

// CreateWebDAVBackup uploads a full timestamped v2 backup snapshot and prunes older snapshots beyond MaxBackups.
func (s *Service) CreateWebDAVBackup(ctx context.Context) (webdav.RemoteBackupItem, error) {
	s.webdavSyncMu.Lock()
	defer s.webdavSyncMu.Unlock()
	defer memguard.ReleaseOSMemory()

	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return webdav.RemoteBackupItem{}, err
	}
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return webdav.RemoteBackupItem{}, err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return webdav.RemoteBackupItem{}, err
	}
	defer client.Close()

	bundle, err := s.ExportBackup()
	if err != nil {
		return webdav.RemoteBackupItem{}, err
	}
	plain, err := json.Marshal(bundle)
	if err != nil {
		return webdav.RemoteBackupItem{}, err
	}

	passphrase := ""
	if cfg.EncryptionEnabled {
		passphrase = cfg.EncryptionPass
	}
	sealed, encrypted, err := webdav.Seal(plain, passphrase)
	if err != nil {
		s.recordWebDAVBackupError(cfg, err)
		return webdav.RemoteBackupItem{}, err
	}

	now := time.Now().UTC()
	safeDev := sanitizeDeviceForFilename(cfg.DeviceName)
	ext := ".glash.gz"
	ct := "application/gzip"
	if encrypted {
		ext = ".glash.enc"
		ct = "application/octet-stream"
	}
	fileName := fmt.Sprintf("%s%s-%s%s", webdav.BackupFilePrefix, safeDev, now.Format("20060102-150405"), ext)
	relPath := path.Join(webdav.BackupsDirName, fileName)

	if err := client.Put(ctx, relPath, sealed, ct); err != nil {
		s.recordWebDAVBackupError(cfg, err)
		return webdav.RemoteBackupItem{}, err
	}

	if cfg.MaxBackups > 0 {
		if items, lErr := listRemoteBackups(ctx, client); lErr == nil && len(items) > cfg.MaxBackups {
			prunable := make([]webdav.RemoteBackupItem, 0, len(items))
			for _, it := range items {
				if strings.HasPrefix(it.Name, webdav.BackupFilePrefix) {
					prunable = append(prunable, it)
				}
			}
			if len(prunable) > cfg.MaxBackups {
				for _, stale := range prunable[cfg.MaxBackups:] {
					_ = client.Delete(ctx, stale.Path)
				}
			}
		}
	}

	s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
		st.LastBackupAt = now
		st.LastBackupFile = fileName
		st.LastBackupError = ""
	})
	s.audit.Info("webdav", fmt.Sprintf("已上传完整备份至 WebDAV：%s (%d bytes · %s)", fileName, len(sealed), formatEncLabel(encrypted)))

	return webdav.RemoteBackupItem{
		Name:         fileName,
		Path:         relPath,
		Size:         int64(len(sealed)),
		LastModified: now,
		Encrypted:    encrypted,
		DeviceName:   cfg.DeviceName,
	}, nil
}

// RestoreWebDAVBackup downloads and restores a specified remote backup (or sync/latest) in "full" or "scoped" mode.
func (s *Service) RestoreWebDAVBackup(ctx context.Context, relPath, mode, overridePassphrase string) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法从 WebDAV 恢复配置")
	}
	s.webdavSyncMu.Lock()
	defer s.webdavSyncMu.Unlock()
	defer memguard.ReleaseOSMemory()

	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return err
	}
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return err
	}
	defer client.Close()

	passphrase := cfg.EncryptionPass
	if strings.TrimSpace(overridePassphrase) != "" {
		passphrase = overridePassphrase
	}

	incoming, err := downloadAndDecodeTarget(ctx, client, relPath, passphrase)
	if err != nil {
		return err
	}

	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "scoped"
	}

	var targetBundle BackupBundle
	reloadMihomo := true
	switch mode {
	case "full":
		targetBundle = incoming
	case "scoped":
		localBundle, err := s.ExportBackup()
		if err != nil {
			return err
		}
		targetBundle = MergeBundleByScope(localBundle, incoming, cfg.Scope)
		reloadMihomo = cfg.Scope.AffectsMihomoRuntime()
	default:
		return fmt.Errorf("不支持的恢复模式: %s", mode)
	}

	if err := s.importBackupWithOptions(ctx, targetBundle, false, reloadMihomo, true, reloadMihomo); err != nil {
		return err
	}
	s.audit.Info("webdav", fmt.Sprintf("已从 WebDAV 备份「%s」完成%s恢复", relPath, restoreModeLabel(mode)))
	return nil
}

// DeleteWebDAVBackup deletes a remote backup file inside backups/.
func (s *Service) DeleteWebDAVBackup(ctx context.Context, relPath string) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除云端备份")
	}
	clean, err := webdav.ValidateRelPath(relPath)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(clean, webdav.BackupsDirName+"/") {
		return errors.New("仅允许删除 backups/ 目录下的历史备份文件")
	}

	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return err
	}
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return err
	}
	defer client.Close()

	if err := client.Delete(ctx, clean); err != nil {
		return err
	}
	s.audit.Info("webdav", "已删除远端 WebDAV 备份: "+clean)
	return nil
}

// ListSetupWebDAVCatalog probes a WebDAV server during initial setup wizard (before initialization).
func (s *Service) ListSetupWebDAVCatalog(ctx context.Context, req SetupWebDAVRequest) (WebDAVRemoteCatalog, error) {
	cfg := config.DefaultWebDAVConfig()
	cfg.URL = req.URL
	cfg.Username = req.Username
	cfg.Password = req.Password
	cfg.RemoteDir = req.RemoteDir
	cfg.ProxyMode = req.ProxyMode
	cfg.InsecureSkipVerify = req.InsecureSkipVerify
	config.NormalizeWebDAVConfig(&cfg)

	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return WebDAVRemoteCatalog{}, err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return WebDAVRemoteCatalog{}, err
	}
	defer client.Close()
	return fetchRemoteCatalog(ctx, client)
}

// RestoreSetupWebDAV restores a backup or sync archive from WebDAV during initial setup.
func (s *Service) RestoreSetupWebDAV(ctx context.Context, req SetupWebDAVRequest, requireUninitialized bool) error {
	if s.store.IsReadOnly() {
		return errors.New("配置目录为只读，无法从 WebDAV 恢复")
	}
	if requireUninitialized {
		if initFlag, err := s.store.LoadSettingsInitialized(); err == nil && initFlag {
			return ErrAlreadyInitialized
		}
	}

	cfg := config.DefaultWebDAVConfig()
	cfg.Enabled = req.SaveConfig
	cfg.URL = req.URL
	cfg.Username = req.Username
	cfg.Password = req.Password
	cfg.RemoteDir = req.RemoteDir
	cfg.ProxyMode = req.ProxyMode
	cfg.InsecureSkipVerify = req.InsecureSkipVerify
	if strings.TrimSpace(req.DeviceName) != "" {
		cfg.DeviceName = strings.TrimSpace(req.DeviceName)
	}
	if strings.TrimSpace(req.EncryptionPass) != "" {
		cfg.EncryptionEnabled = true
		cfg.EncryptionPass = req.EncryptionPass
	}
	config.NormalizeWebDAVConfig(&cfg)

	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return err
	}
	defer client.Close()

	target := strings.TrimSpace(req.Target)
	if target == "" {
		target = "sync"
	}

	var syncManifest *webdav.SyncManifest
	if target == "sync" {
		m, mErr := fetchSyncManifest(ctx, client)
		if mErr != nil {
			if errors.Is(mErr, webdav.ErrNotFound) {
				return errors.New("云端尚未找到同步档，请选择一份历史备份恢复")
			}
			return mErr
		}
		syncManifest = m
	}

	incoming, err := downloadAndDecodeTarget(ctx, client, target, req.EncryptionPass)
	if err != nil {
		return err
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "scoped"
	}

	var toImport BackupBundle
	if mode == "full" {
		toImport = incoming
	} else {
		localFresh, err := s.exportPortableMetadata()
		if err != nil {
			return err
		}
		scope := config.DefaultWebDAVSyncScope()
		if syncManifest != nil && syncManifest.Scope.Any() {
			scope = intersectScopes(scope, syncManifest.Scope)
		}
		toImport = MergeBundleByScope(localFresh, incoming, scope)
	}

	if err := s.importBackupWithOptions(ctx, toImport, requireUninitialized, false, true, true); err != nil {
		return err
	}

	if req.SaveConfig {
		now := time.Now().UTC()
		if updated, err := s.exportPortableMetadata(); err == nil {
			cfg.State.LastSyncedHash = ComputePortableHash(updated, cfg.Scope)
		}
		if syncManifest != nil {
			cfg.State.LastSyncedRevision = syncManifest.Revision
			cfg.State.LastRemoteDevice = syncManifest.SourceDevice
			cfg.State.LastRemoteUpdatedAt = syncManifest.UpdatedAt
		}
		cfg.State.LastSyncAt = now
		cfg.State.LastSyncDirection = "pull"
		_ = s.store.SaveWebDAV(cfg)
		s.syncScheduler()
	}

	s.audit.Info("webdav", fmt.Sprintf("初始化向导已从 WebDAV 恢复配置（目标: %s · %s）", target, restoreModeLabel(mode)))
	return nil
}

func fetchSyncManifest(ctx context.Context, client *webdav.Client) (*webdav.SyncManifest, error) {
	raw, err := client.Get(ctx, path.Join(webdav.SyncDirName, webdav.ManifestFileName))
	if err != nil {
		return nil, err
	}
	var m webdav.SyncManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("解析云端 manifest.json 失败: %w", err)
	}
	return &m, nil
}

func listRemoteBackups(ctx context.Context, client *webdav.Client) ([]webdav.RemoteBackupItem, error) {
	entries, err := client.List(ctx, webdav.BackupsDirName)
	if err != nil {
		return nil, err
	}
	items := make([]webdav.RemoteBackupItem, 0, len(entries))
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		lower := strings.ToLower(e.Name)
		if !strings.HasSuffix(lower, ".glash.gz") && !strings.HasSuffix(lower, ".glash.enc") && !strings.HasSuffix(lower, ".json") {
			continue
		}
		items = append(items, webdav.RemoteBackupItem{
			Name:         e.Name,
			Path:         e.Path,
			Size:         e.Size,
			LastModified: e.LastModified,
			Encrypted:    strings.HasSuffix(lower, ".glash.enc"),
			DeviceName:   extractDeviceFromBackupName(e.Name),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].LastModified.Equal(items[j].LastModified) {
			return items[i].LastModified.After(items[j].LastModified)
		}
		return items[i].Name > items[j].Name
	})
	return items, nil
}

func fetchRemoteCatalog(ctx context.Context, client *webdav.Client) (WebDAVRemoteCatalog, error) {
	var cat WebDAVRemoteCatalog
	manifest, mErr := fetchSyncManifest(ctx, client)
	if mErr != nil && !errors.Is(mErr, webdav.ErrNotFound) {
		return cat, mErr
	}
	cat.SyncManifest = manifest

	backups, bErr := listRemoteBackups(ctx, client)
	if bErr != nil {
		return cat, bErr
	}
	if backups == nil {
		backups = []webdav.RemoteBackupItem{}
	}
	cat.Backups = backups
	return cat, nil
}

func downloadAndDecodeTarget(ctx context.Context, client *webdav.Client, target, passphrase string) (BackupBundle, error) {
	var relPath string
	if target == "sync" {
		m, err := fetchSyncManifest(ctx, client)
		if err != nil {
			return BackupBundle{}, err
		}
		fileName := strings.TrimSpace(m.PayloadFile)
		if fileName == "" {
			if m.Encrypted {
				fileName = webdav.SyncCryptoFileName
			} else {
				fileName = webdav.SyncPlainFileName
			}
		}
		relPath = path.Join(webdav.SyncDirName, path.Base(fileName))
	} else {
		clean, err := webdav.ValidateRelPath(target)
		if err != nil {
			return BackupBundle{}, err
		}
		if !strings.HasPrefix(clean, webdav.BackupsDirName+"/") && !strings.HasPrefix(clean, webdav.SyncDirName+"/") {
			return BackupBundle{}, errors.New("仅允许从 sync/ 或 backups/ 目录恢复文件")
		}
		relPath = clean
	}

	raw, err := client.Get(ctx, relPath)
	if err != nil {
		return BackupBundle{}, err
	}
	plain, _, err := webdav.Open(raw, passphrase)
	if err != nil {
		return BackupBundle{}, err
	}
	var bundle BackupBundle
	if err := json.Unmarshal(plain, &bundle); err != nil {
		return BackupBundle{}, fmt.Errorf("解析备份 JSON 失败: %w", err)
	}
	return bundle, nil
}

func sanitizeDeviceForFilename(name string) string {
	cleaned := strings.Trim(unsafeDeviceCharsRe.ReplaceAllString(strings.TrimSpace(name), "-"), "-.")
	if cleaned == "" {
		return "glash"
	}
	if len(cleaned) > 32 {
		cleaned = cleaned[:32]
	}
	return cleaned
}

func extractDeviceFromBackupName(fileName string) string {
	if !strings.HasPrefix(fileName, webdav.BackupFilePrefix) {
		return ""
	}
	rest := strings.TrimPrefix(fileName, webdav.BackupFilePrefix)
	for _, ext := range []string{".glash.enc", ".glash.gz", ".json"} {
		rest = strings.TrimSuffix(rest, ext)
	}
	if len(rest) > 16 {
		tail := rest[len(rest)-16:]
		if tail[0] == '-' && tail[9] == '-' {
			return rest[:len(rest)-16]
		}
	}
	return rest
}

func formatEncLabel(encrypted bool) string {
	if encrypted {
		return "AES-256-GCM 加密"
	}
	return "gzip 压缩"
}

func restoreModeLabel(mode string) string {
	if mode == "full" {
		return "完整"
	}
	return "跨平台"
}
