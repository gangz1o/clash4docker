package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"runtime"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/scheduler"
	"github.com/gangz1o/clash4docker/internal/webdav"
)

// WebDAVSyncStatusState classifies the three-way sync relationship between local and WebDAV cloud.
type WebDAVSyncStatusState string

const (
	WebDAVSyncUnconfigured WebDAVSyncStatusState = "unconfigured"
	WebDAVSyncRemoteEmpty  WebDAVSyncStatusState = "remote_empty"
	WebDAVSyncInSync       WebDAVSyncStatusState = "in_sync"
	WebDAVSyncLocalAhead   WebDAVSyncStatusState = "local_ahead"
	WebDAVSyncRemoteAhead  WebDAVSyncStatusState = "remote_ahead"
	WebDAVSyncConflict     WebDAVSyncStatusState = "conflict"
	WebDAVSyncError        WebDAVSyncStatusState = "error"
)

// WebDAVStatusReport is returned to the UI Settings → 云端同步 tab.
type WebDAVStatusReport struct {
	Config        config.WebDAVConfig       `json:"config"`
	SyncStatus    WebDAVSyncStatusState     `json:"syncStatus"`
	StatusMessage string                    `json:"statusMessage,omitempty"`
	LocalHash     string                    `json:"localHash"`
	LocalSummary  webdav.BundleSummary      `json:"localSummary"`
	Remote        *webdav.SyncManifest      `json:"remote,omitempty"`
	Backups       []webdav.RemoteBackupItem `json:"backups"`
	ProbeError    string                    `json:"probeError,omitempty"`
	Platform      string                    `json:"platform"`
	ReadOnly      bool                      `json:"readOnly"`
}

func (r WebDAVStatusReport) MarshalJSON() ([]byte, error) {
	type alias WebDAVStatusReport
	out := alias(r)
	if out.Backups == nil {
		out.Backups = []webdav.RemoteBackupItem{}
	}
	return json.Marshal(out)
}

// WebDAVSyncResult summarizes the outcome of a manual or scheduled sync operation.
type WebDAVSyncResult struct {
	Action  string             `json:"action"` // push | pull | noop | conflict
	Message string             `json:"message"`
	Status  WebDAVStatusReport `json:"status"`
}

func (s *Service) newWebDAVClient(cfg config.WebDAVConfig) (*webdav.Client, error) {
	proxyURL := ""
	if s.supervisor != nil && s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}
	return webdav.NewClient(webdav.ClientOptions{
		BaseURL:            cfg.URL,
		Username:           cfg.Username,
		Password:           cfg.Password,
		RemoteDir:          cfg.RemoteDir,
		ProxyMode:          cfg.ProxyMode,
		LocalProxyURL:      proxyURL,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		Timeout:            45 * time.Second,
	})
}

// exportPortableMetadata loads lightweight control-plane state plus ONLY local/node profile contents,
// skipping multi-megabyte remote subscription caches so status polls and debounce pre-checks stay O(KB).
func (s *Service) exportPortableMetadata() (BackupBundle, error) {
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

	localContents := map[string]string{}
	profOverrides := map[string]config.Overrides{}
	for _, p := range profiles.Items {
		if p.Type != config.ProfileTypeSubscription || strings.TrimSpace(p.URL) == "" {
			if raw, rErr := s.store.ReadProfileContent(p.ID); rErr == nil && len(raw) > 0 {
				localContents[p.ID] = string(raw)
			}
		}
		if p.OverrideMode == "isolated" || p.OverrideMode == "merged" {
			if pov, oErr := s.store.LoadProfileOverrides(p.ID); oErr == nil {
				profOverrides[p.ID] = pov
			}
		}
	}

	return BackupBundle{
		SchemaVersion:    2,
		Settings:         settings,
		Profiles:         profiles,
		Overrides:        overrides,
		ProfileContents:  localContents,
		ProfileOverrides: profOverrides,
		ProxyIcons:       icons,
		Devices:          devices,
		AutoSwitch:       &asCfg,
		Home:             &homeCfg,
		Plugins:          s.plugins.ExportBackup(),
	}, nil
}

// updateWebDAVState safely updates ONLY cfg.State on the latest persisted WebDAVConfig when target matches,
// preventing a finishing background sync from clobbering concurrent user edits to credentials or toggles.
func (s *Service) updateWebDAVState(expectedURL, expectedDir string, mutate func(st *config.WebDAVSyncState)) {
	if s.store.IsReadOnly() {
		return
	}
	s.webdavMu.Lock()
	defer s.webdavMu.Unlock()
	cur, err := s.store.LoadWebDAV()
	if err != nil {
		return
	}
	if expectedURL != "" && (cur.URL != expectedURL || cur.RemoteDir != expectedDir) {
		return
	}
	mutate(&cur.State)
	_ = s.store.SaveWebDAV(cur)
}

// GetWebDAVStatus returns the saved WebDAV config, local digest/summary, and optionally probes the cloud.
func (s *Service) GetWebDAVStatus(ctx context.Context, probeRemote bool) (WebDAVStatusReport, error) {
	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return WebDAVStatusReport{}, err
	}
	localMeta, err := s.exportPortableMetadata()
	if err != nil {
		return WebDAVStatusReport{}, err
	}

	localHash := ComputePortableHash(localMeta, cfg.Scope)
	report := WebDAVStatusReport{
		Config:       cfg,
		LocalHash:    localHash,
		LocalSummary: BuildBundleSummary(localMeta),
		Backups:      []webdav.RemoteBackupItem{},
		Platform:     runtime.GOOS + "/" + runtime.GOARCH,
		ReadOnly:     s.store.IsReadOnly(),
	}

	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		report.SyncStatus = WebDAVSyncUnconfigured
		report.StatusMessage = "尚未启用或配置 WebDAV 服务"
		return report, nil
	}

	if !probeRemote {
		report.SyncStatus, report.StatusMessage = classifyOfflineStatus(cfg, localHash)
		return report, nil
	}

	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		report.SyncStatus = WebDAVSyncError
		report.ProbeError = err.Error()
		report.StatusMessage = err.Error()
		return report, nil
	}
	defer client.Close()

	manifest, mErr := fetchSyncManifest(ctx, client)
	if mErr != nil && !errors.Is(mErr, webdav.ErrNotFound) {
		report.SyncStatus = WebDAVSyncError
		report.ProbeError = mErr.Error()
		report.StatusMessage = mErr.Error()
		return report, nil
	}
	report.Remote = manifest
	report.SyncStatus, report.StatusMessage = classifySyncStatus(cfg, localHash, manifest, len(localMeta.Profiles.Items) > 0)

	if backups, bErr := listRemoteBackups(ctx, client); bErr == nil && backups != nil {
		report.Backups = backups
	}
	return report, nil
}

func classifyOfflineStatus(cfg config.WebDAVConfig, localHash string) (WebDAVSyncStatusState, string) {
	if cfg.State.LastSyncDirection == "conflict" {
		return WebDAVSyncConflict, "检测到本机与云端均有修改，请选择保留版本"
	}
	if cfg.State.LastSyncedHash == "" {
		return WebDAVSyncRemoteEmpty, "尚未与云端完成首次同步"
	}
	if localHash == cfg.State.LastSyncedHash {
		return WebDAVSyncInSync, "本机与上次同步版本一致"
	}
	return WebDAVSyncLocalAhead, "本机有未推送的新变更"
}

func classifySyncStatus(cfg config.WebDAVConfig, localHash string, remote *webdav.SyncManifest, localHasProfiles bool) (WebDAVSyncStatusState, string) {
	if remote == nil {
		return WebDAVSyncRemoteEmpty, "云端尚无同步配置，点击「推送至云端」完成首次初始化"
	}
	if localHash == remote.ContentHash {
		return WebDAVSyncInSync, fmt.Sprintf("已与云端保持一致（v%d · %s）", remote.Revision, remote.SourceDevice)
	}
	baseHash := cfg.State.LastSyncedHash
	baseRev := cfg.State.LastSyncedRevision
	if baseHash == "" {
		if !localHasProfiles {
			return WebDAVSyncRemoteAhead, fmt.Sprintf("云端已有配置（v%d · %s），可直接拉取", remote.Revision, remote.SourceDevice)
		}
		return WebDAVSyncConflict, fmt.Sprintf("本机与云端（v%d · %s）均已有配置，请确认首次同步方向", remote.Revision, remote.SourceDevice)
	}

	localChanged := localHash != baseHash
	remoteChanged := remote.ContentHash != baseHash || (baseRev > 0 && remote.Revision != baseRev)
	switch {
	case !localChanged && !remoteChanged:
		return WebDAVSyncInSync, fmt.Sprintf("已与云端保持一致（v%d）", remote.Revision)
	case localChanged && !remoteChanged:
		return WebDAVSyncLocalAhead, "本机配置有更新，可安全推送到云端"
	case !localChanged && remoteChanged:
		return WebDAVSyncRemoteAhead, fmt.Sprintf("云端有来自「%s」的新版本（v%d），可拉取更新", remote.SourceDevice, remote.Revision)
	default:
		return WebDAVSyncConflict, fmt.Sprintf("双向冲突：本机与云端「%s」（v%d）均有未合并更改", remote.SourceDevice, remote.Revision)
	}
}

// SaveWebDAVConfig validates and persists glash/webdav.yaml without reloading Mihomo.
func (s *Service) SaveWebDAVConfig(ctx context.Context, next config.WebDAVConfig) (WebDAVStatusReport, error) {
	if s.store.IsReadOnly() {
		return WebDAVStatusReport{}, errors.New("只读模式下无法修改 WebDAV 配置")
	}
	config.NormalizeWebDAVConfig(&next)

	if err := config.ValidateWebDAVConfig(next, false); err != nil {
		return WebDAVStatusReport{}, err
	}
	if err := scheduler.ValidateCron(next.AutoSyncCron); err != nil {
		return WebDAVStatusReport{}, fmt.Errorf("自动同步 Cron 无效: %w", err)
	}
	if err := scheduler.ValidateCron(next.AutoBackupCron); err != nil {
		return WebDAVStatusReport{}, fmt.Errorf("定时备份 Cron 无效: %w", err)
	}
	if next.Enabled && !next.Scope.Any() {
		return WebDAVStatusReport{}, errors.New("请至少勾选一项需要同步的配置模块")
	}

	s.webdavMu.Lock()
	prev, _ := s.store.LoadWebDAV()
	sameTarget := prev.URL == next.URL && prev.RemoteDir == next.RemoteDir && prev.Scope == next.Scope
	if sameTarget {
		next.State = prev.State
	} else {
		next.State = config.WebDAVSyncState{}
	}
	saveErr := s.store.SaveWebDAV(next)
	s.webdavMu.Unlock()
	if saveErr != nil {
		return WebDAVStatusReport{}, saveErr
	}

	s.syncScheduler()
	if !next.Enabled || !next.AutoPushOnChange {
		s.cancelWebDAVDebounce()
	}
	s.audit.Info("webdav", fmt.Sprintf("已更新 WebDAV 同步配置（enabled=%v, dir=%s, e2ee=%v）", next.Enabled, next.RemoteDir, next.EncryptionEnabled))
	return s.GetWebDAVStatus(ctx, false)
}

// TestWebDAVConnection validates and probes the supplied config without saving it.
func (s *Service) TestWebDAVConnection(ctx context.Context, cfg config.WebDAVConfig) error {
	config.NormalizeWebDAVConfig(&cfg)
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return err
	}
	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	return client.TestConnection(ctx)
}

// SyncWebDAV executes an action: "auto" | "push" | "pull" | "force_push" | "force_pull".
func (s *Service) SyncWebDAV(ctx context.Context, action string) (WebDAVSyncResult, error) {
	if s.store.IsReadOnly() {
		return WebDAVSyncResult{}, errors.New("只读模式下无法执行 WebDAV 同步")
	}
	s.webdavSyncMu.Lock()
	defer s.webdavSyncMu.Unlock()
	defer memguard.ReleaseOSMemory()

	cfg, err := s.store.LoadWebDAV()
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	if err := config.ValidateWebDAVConfig(cfg, true); err != nil {
		return WebDAVSyncResult{}, err
	}
	if !cfg.Scope.Any() {
		return WebDAVSyncResult{}, errors.New("请至少勾选一项同步模块")
	}

	action = strings.ToLower(strings.TrimSpace(action))
	if action == "" {
		action = "auto"
	}

	client, err := s.newWebDAVClient(cfg)
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	defer client.Close()

	localMeta, err := s.exportPortableMetadata()
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	localHash := ComputePortableHash(localMeta, cfg.Scope)
	localHasProfiles := len(localMeta.Profiles.Items) > 0

	manifest, mErr := fetchSyncManifest(ctx, client)
	if mErr != nil && !errors.Is(mErr, webdav.ErrNotFound) {
		s.recordWebDAVSyncError(cfg, mErr)
		return WebDAVSyncResult{}, mErr
	}
	status, msg := classifySyncStatus(cfg, localHash, manifest, localHasProfiles)

	switch action {
	case "auto":
		switch status {
		case WebDAVSyncInSync:
			now := time.Now().UTC()
			s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
				st.LastSyncAt = now
				st.LastSyncDirection = "noop"
				st.LastSyncError = ""
				st.LastSyncedHash = localHash
				if manifest != nil {
					st.LastSyncedRevision = manifest.Revision
					st.LastRemoteDevice = manifest.SourceDevice
					st.LastRemoteUpdatedAt = manifest.UpdatedAt
				}
			})
			rep, _ := s.GetWebDAVStatus(ctx, false)
			rep.Remote = manifest
			rep.SyncStatus = WebDAVSyncInSync
			rep.StatusMessage = msg
			return WebDAVSyncResult{Action: "noop", Message: "本机与云端已是最新版本，无需同步", Status: rep}, nil
		case WebDAVSyncRemoteEmpty, WebDAVSyncLocalAhead:
			return s.pushWebDAVLocked(ctx, client, cfg, localHash, manifest)
		case WebDAVSyncRemoteAhead:
			return s.pullWebDAVLocked(ctx, client, cfg, manifest)
		case WebDAVSyncConflict:
			now := time.Now().UTC()
			s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
				st.LastSyncAt = now
				st.LastSyncDirection = "conflict"
				st.LastSyncError = msg
				if manifest != nil {
					st.LastRemoteDevice = manifest.SourceDevice
					st.LastRemoteUpdatedAt = manifest.UpdatedAt
				}
			})
			s.audit.Warn("webdav", "WebDAV 智能同步检测到双向冲突: "+msg)
			s.emitWebDAVFailure("WebDAV 同步检测到双向冲突", msg)
			rep, _ := s.GetWebDAVStatus(ctx, false)
			rep.Remote = manifest
			rep.SyncStatus = WebDAVSyncConflict
			rep.StatusMessage = msg
			return WebDAVSyncResult{Action: "conflict", Message: msg, Status: rep}, nil
		}

	case "push":
		if status == WebDAVSyncConflict || status == WebDAVSyncRemoteAhead {
			s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
				st.LastSyncDirection = "conflict"
				st.LastSyncError = msg
			})
			rep, _ := s.GetWebDAVStatus(ctx, false)
			rep.Remote = manifest
			rep.SyncStatus = status
			rep.StatusMessage = msg
			return WebDAVSyncResult{Action: "conflict", Message: "云端已有更新版本，请先拉取或选择强制覆盖推送", Status: rep}, nil
		}
		return s.pushWebDAVLocked(ctx, client, cfg, localHash, manifest)

	case "force_push":
		return s.pushWebDAVLocked(ctx, client, cfg, localHash, manifest)

	case "pull":
		if manifest == nil {
			return WebDAVSyncResult{}, errors.New("云端尚无同步档可供拉取")
		}
		if status == WebDAVSyncConflict || status == WebDAVSyncLocalAhead {
			s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
				st.LastSyncDirection = "conflict"
				st.LastSyncError = msg
			})
			rep, _ := s.GetWebDAVStatus(ctx, false)
			rep.Remote = manifest
			rep.SyncStatus = status
			rep.StatusMessage = msg
			return WebDAVSyncResult{Action: "conflict", Message: "本机存在未推送更改，请先推送或选择强制拉取覆盖", Status: rep}, nil
		}
		return s.pullWebDAVLocked(ctx, client, cfg, manifest)

	case "force_pull":
		if manifest == nil {
			return WebDAVSyncResult{}, errors.New("云端尚无同步档可供拉取")
		}
		return s.pullWebDAVLocked(ctx, client, cfg, manifest)

	default:
		return WebDAVSyncResult{}, fmt.Errorf("不支持的同步动作: %s", action)
	}

	return WebDAVSyncResult{}, errors.New("未知的同步状态")
}

func (s *Service) pushWebDAVLocked(
	ctx context.Context,
	client *webdav.Client,
	cfg config.WebDAVConfig,
	localHash string,
	prevManifest *webdav.SyncManifest,
) (WebDAVSyncResult, error) {
	// Load full bundle (including cached subscription YAML for offline recovery) ONLY when pushing.
	localBundle, err := s.ExportBackup()
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	portable := FilterBundleByScope(localBundle, cfg.Scope)
	plain, err := json.Marshal(portable)
	if err != nil {
		return WebDAVSyncResult{}, err
	}

	passphrase := ""
	if cfg.EncryptionEnabled {
		passphrase = cfg.EncryptionPass
	}
	sealed, encrypted, err := webdav.Seal(plain, passphrase)
	if err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}

	payloadFile := webdav.SyncPlainFileName
	contentType := "application/gzip"
	stalePayload := webdav.SyncCryptoFileName
	if encrypted {
		payloadFile = webdav.SyncCryptoFileName
		contentType = "application/octet-stream"
		stalePayload = webdav.SyncPlainFileName
	}

	if err := client.Put(ctx, path.Join(webdav.SyncDirName, payloadFile), sealed, contentType); err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}

	nextRev := int64(1)
	if prevManifest != nil && prevManifest.Revision >= 1 {
		nextRev = prevManifest.Revision + 1
	}
	now := time.Now().UTC()
	nextManifest := webdav.SyncManifest{
		SchemaVersion: 2,
		Revision:      nextRev,
		ContentHash:   localHash,
		PayloadFile:   payloadFile,
		Encrypted:     encrypted,
		UpdatedAt:     now,
		SourceDevice:  cfg.DeviceName,
		SourceOS:      runtime.GOOS + "/" + runtime.GOARCH,
		AppVersion:    s.version,
		Scope:         cfg.Scope,
		Summary:       BuildBundleSummary(portable),
	}
	manifestBytes, err := json.MarshalIndent(nextManifest, "", "  ")
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	if err := client.Put(ctx, path.Join(webdav.SyncDirName, webdav.ManifestFileName), manifestBytes, "application/json; charset=utf-8"); err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}
	if prevManifest != nil && prevManifest.PayloadFile != "" && prevManifest.PayloadFile != payloadFile {
		_ = client.Delete(ctx, path.Join(webdav.SyncDirName, stalePayload))
	}

	s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
		st.LastSyncAt = now
		st.LastSyncDirection = "push"
		st.LastSyncError = ""
		st.LastSyncedHash = localHash
		st.LastSyncedRevision = nextRev
		st.LastRemoteDevice = cfg.DeviceName
		st.LastRemoteUpdatedAt = now
	})

	s.audit.Info("webdav", fmt.Sprintf("已推送配置至 WebDAV 云端（v%d · %d 订阅 · %s）", nextRev, nextManifest.Summary.ProfileCount, formatEncLabel(encrypted)))
	rep, _ := s.GetWebDAVStatus(ctx, false)
	rep.Remote = &nextManifest
	rep.SyncStatus = WebDAVSyncInSync
	rep.StatusMessage = fmt.Sprintf("已推送到云端（v%d）", nextRev)
	return WebDAVSyncResult{
		Action:  "push",
		Message: fmt.Sprintf("已成功推送至云端（v%d）", nextRev),
		Status:  rep,
	}, nil
}

func (s *Service) pullWebDAVLocked(
	ctx context.Context,
	client *webdav.Client,
	cfg config.WebDAVConfig,
	manifest *webdav.SyncManifest,
) (WebDAVSyncResult, error) {
	payloadFile := strings.TrimSpace(manifest.PayloadFile)
	if payloadFile == "" {
		if manifest.Encrypted {
			payloadFile = webdav.SyncCryptoFileName
		} else {
			payloadFile = webdav.SyncPlainFileName
		}
	}
	raw, err := client.Get(ctx, path.Join(webdav.SyncDirName, path.Base(payloadFile)))
	if err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}
	plain, _, err := webdav.Open(raw, cfg.EncryptionPass)
	if err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}

	var incoming BackupBundle
	if err := json.Unmarshal(plain, &incoming); err != nil {
		err = fmt.Errorf("解析云端同步配置失败: %w", err)
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}

	localBundle, err := s.ExportBackup()
	if err != nil {
		return WebDAVSyncResult{}, err
	}
	effectiveScope := intersectScopes(cfg.Scope, manifest.Scope)
	merged := MergeBundleByScope(localBundle, incoming, effectiveScope)

	reloadMihomo := effectiveScope.AffectsMihomoRuntime()
	if err := s.importBackupWithOptions(ctx, merged, false, reloadMihomo, true, reloadMihomo); err != nil {
		s.recordWebDAVSyncError(cfg, err)
		return WebDAVSyncResult{}, err
	}

	updatedMeta, _ := s.exportPortableMetadata()
	newHash := ComputePortableHash(updatedMeta, cfg.Scope)
	now := time.Now().UTC()
	s.updateWebDAVState(cfg.URL, cfg.RemoteDir, func(st *config.WebDAVSyncState) {
		st.LastSyncAt = now
		st.LastSyncDirection = "pull"
		st.LastSyncError = ""
		st.LastSyncedHash = newHash
		st.LastSyncedRevision = manifest.Revision
		st.LastRemoteDevice = manifest.SourceDevice
		st.LastRemoteUpdatedAt = manifest.UpdatedAt
	})

	s.audit.Info("webdav", fmt.Sprintf("已从 WebDAV 拉取并应用「%s」的配置（v%d）", manifest.SourceDevice, manifest.Revision))
	rep, _ := s.GetWebDAVStatus(ctx, false)
	rep.Remote = manifest
	rep.SyncStatus = WebDAVSyncInSync
	rep.StatusMessage = fmt.Sprintf("已拉取云端版本 v%d（来自 %s）", manifest.Revision, manifest.SourceDevice)
	return WebDAVSyncResult{
		Action:  "pull",
		Message: fmt.Sprintf("已拉取并应用云端配置（v%d · %s）", manifest.Revision, manifest.SourceDevice),
		Status:  rep,
	}, nil
}

func intersectScopes(local, remote config.WebDAVSyncScope) config.WebDAVSyncScope {
	if !remote.Any() {
		return local
	}
	return config.WebDAVSyncScope{
		Profiles:        local.Profiles && remote.Profiles,
		Overrides:       local.Overrides && remote.Overrides,
		AutoSwitch:      local.AutoSwitch && remote.AutoSwitch,
		ProxyIcons:      local.ProxyIcons && remote.ProxyIcons,
		Plugins:         local.Plugins && remote.Plugins,
		DNSAndSniffer:   local.DNSAndSniffer && remote.DNSAndSniffer,
		Notify:          local.Notify && remote.Notify,
		GeneralAndPorts: local.GeneralAndPorts && remote.GeneralAndPorts,
		TUNAndHome:      local.TUNAndHome && remote.TUNAndHome,
		SecurityAndMCP:  local.SecurityAndMCP && remote.SecurityAndMCP,
	}
}
