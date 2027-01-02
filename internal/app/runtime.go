package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/scheduler"
	"github.com/gangz1o/clash4docker/internal/subparser"
	"github.com/gangz1o/clash4docker/internal/subscription"
)

// ErrAlreadyInitialized is returned when an unauthenticated initial setup or setup-restore
// call races with another request that already completed initialization.
var ErrAlreadyInitialized = errors.New("系统已完成初始化，请先登录后再修改配置")

func (s *Service) CompleteSetup(ctx context.Context, req SetupRequest) error {
	return s.completeSetup(ctx, req, false)
}

// CompleteInitialSetup enforces that settings.Initialized is still false inside applyMu
// so concurrent unauthenticated setup requests cannot overwrite an already-initialized instance.
func (s *Service) CompleteInitialSetup(ctx context.Context, req SetupRequest) error {
	return s.completeSetup(ctx, req, true)
}

func (s *Service) completeSetup(ctx context.Context, req SetupRequest, requireUninitialized bool) error {
	if s.store.IsReadOnly() {
		return errors.New("配置目录为只读，无法执行初始化")
	}

	if req.Skip {
		s.applyMu.Lock()
		defer s.applyMu.Unlock()

		settings, err := s.store.LoadSettings()
		if err != nil {
			return fmt.Errorf("读取系统设置失败: %w", err)
		}
		if requireUninitialized && settings.Initialized {
			return ErrAlreadyInitialized
		}
		if secret := strings.TrimSpace(req.Secret); secret != "" {
			settings.Secret = secret
		}
		if req.AllowLAN != nil {
			settings.General.AllowLAN = config.BoolPtr(*req.AllowLAN)
		}
		if req.HTTPPort > 0 {
			settings.Ports.HTTPPort = req.HTTPPort
		}
		if req.SocksPort > 0 {
			settings.Ports.SocksPort = req.SocksPort
		}
		if req.MixedPort > 0 {
			settings.Ports.MixedPort = req.MixedPort
		}
		settings.Initialized = true
		if err := s.store.SaveSettings(settings); err != nil {
			return err
		}
		s.setAppMode(config.AppModeManaged)
		s.syncScheduler()
		s.audit.Info("setup", "已跳过初始化向导，进入控制台待机模式")
		return nil
	}

	if requireUninitialized {
		if initialized, err := s.store.LoadSettingsInitialized(); err == nil && initialized {
			return ErrAlreadyInitialized
		}
	}

	if err := scheduler.ValidateCron(req.SubCron); err != nil {
		return err
	}

	pType := config.ProfileType(req.ProfileType)
	if pType != config.ProfileTypeLocal {
		pType = config.ProfileTypeSubscription
	}
	name := strings.TrimSpace(req.ProfileName)
	if name == "" {
		if pType == config.ProfileTypeSubscription {
			name = "默认订阅"
		} else {
			name = "本地配置"
		}
	}

	profile := config.Profile{
		ID:            config.NewID("prof"),
		Name:          name,
		Type:          pType,
		URL:           strings.TrimSpace(req.SubURL),
		Cron:          strings.TrimSpace(req.SubCron),
		UserAgent:     strings.TrimSpace(req.UserAgent),
		ProxyStrategy: config.ProxyStrategyAuto,
		ExternalProxy: strings.TrimSpace(req.ExternalProxy),
	}

	// Fetch/parse outside applyMu so network latency never stalls other control-plane reads.
	var rawYAML []byte
	if pType == config.ProfileTypeSubscription {
		res, err := subscription.Fetch(ctx, subscription.FetchOptions{
			URL:       profile.URL,
			UserAgent: profile.UserAgent,
			ProxyURL:  profile.ExternalProxy,
		})
		if err != nil {
			return err
		}
		rawYAML = res.Body
		profile.UserInfo = res.UserInfo
	} else {
		rawYAML = []byte(req.RawYAML)
		if err := compiler.ValidateSource(rawYAML); err != nil {
			if converted, ok, _, parseErr := subparser.ParseToClashYAML(rawYAML); parseErr == nil && ok {
				rawYAML = converted
			} else {
				return err
			}
		}
	}

	if err := s.ensureGeodataForYAMLOutsideLock(ctx, rawYAML); err != nil {
		return err
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	hadRuntimeConfig := s.store.HasRuntimeConfig()
	settings, err := s.store.LoadSettings()
	if err != nil {
		return fmt.Errorf("读取系统设置失败: %w", err)
	}
	if requireUninitialized && settings.Initialized {
		return ErrAlreadyInitialized
	}
	prevProfiles, err := s.store.LoadProfiles()
	if err != nil {
		return fmt.Errorf("读取配置源列表失败: %w", err)
	}
	overrides, err := s.store.LoadOverrides()
	if err != nil {
		return fmt.Errorf("读取覆写配置失败: %w", err)
	}

	settings.Secret = strings.TrimSpace(req.Secret)
	if req.AllowLAN != nil {
		settings.General.AllowLAN = config.BoolPtr(*req.AllowLAN)
	}
	if req.HTTPPort > 0 {
		settings.Ports.HTTPPort = req.HTTPPort
	}
	if req.SocksPort > 0 {
		settings.Ports.SocksPort = req.SocksPort
	}
	if req.MixedPort > 0 {
		settings.Ports.MixedPort = req.MixedPort
	}

	compiled, meta, err := s.compileBytesWithMeta(ctx, rawYAML, settings, overrides, pType == config.ProfileTypeSubscription, profile.Name)
	if err != nil {
		return err
	}

	cleanupRuntime := func() {
		if !hadRuntimeConfig {
			_ = os.Remove(s.store.ConfigFile())
			s.invalidateRuntimeMeta()
		}
	}

	// Apply and start Mihomo BEFORE persisting Initialized=true / Secret so a failed first start
	// never leaves the instance half-initialized or locks the user out of retrying setup.
	if err := s.applyCompiledConfigWithMetaLocked(ctx, compiled, &meta, "初始化向导配置"); err != nil {
		cleanupRuntime()
		return err
	}

	profile.UpdatedAt = time.Now().UTC()
	profile.LastStatus = "ok"
	profile.SizeBytes = int64(len(rawYAML))
	settings.Initialized = true

	if err := s.store.WriteProfileContent(profile.ID, rawYAML); err != nil {
		cleanupRuntime()
		return err
	}
	if err := s.store.SaveProfiles(config.ProfilesState{
		ActiveID: profile.ID,
		Items:    []config.Profile{profile},
	}); err != nil {
		_ = s.store.DeleteProfileContent(profile.ID)
		cleanupRuntime()
		return err
	}
	// Persist settings (Initialized=true) last as the final atomic commit point.
	if err := s.store.SaveSettings(settings); err != nil {
		_ = s.store.SaveProfiles(prevProfiles)
		_ = s.store.DeleteProfileContent(profile.ID)
		cleanupRuntime()
		return err
	}

	s.setAppMode(config.AppModeManaged)
	s.syncScheduler()
	s.audit.Info("setup", fmt.Sprintf("初始化完成，已激活配置「%s」", profile.Name))
	return nil
}

func (s *Service) UpdateSettings(ctx context.Context, next config.Settings) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法修改设置")
	}
	if err := scheduler.ValidateCron(next.Geodata.AutoUpdateCron); err != nil {
		return err
	}
	if err := scheduler.ValidateCron(next.AutoUpdate.Cron); err != nil {
		return fmt.Errorf("自动更新 Cron 无效: %w", err)
	}
	next.AutoUpdate.Cron = strings.TrimSpace(next.AutoUpdate.Cron)
	if (next.AutoUpdate.AutoUpdateApp || next.AutoUpdate.AutoUpdateCore) && next.AutoUpdate.Cron == "" {
		next.AutoUpdate.Cron = "0 4 * * *"
	}
	if wt := strings.TrimSpace(next.AutoUpdate.WatchtowerURL); wt != "" {
		u, err := url.Parse(wt)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("Watchtower 地址仅支持有效的 http:// 或 https:// URL")
		}
		next.AutoUpdate.WatchtowerURL = strings.TrimRight(u.String(), "/")
	} else {
		next.AutoUpdate.WatchtowerURL = ""
	}
	next.AutoUpdate.WatchtowerToken = strings.TrimSpace(next.AutoUpdate.WatchtowerToken)
	if next.General.Mode != "" && next.General.Mode != "rule" && next.General.Mode != "global" && next.General.Mode != "direct" {
		return errors.New("运行模式仅支持 rule、global 或 direct")
	}
	for _, entry := range next.Authentication {
		colon := strings.IndexByte(entry, ':')
		if colon <= 0 || colon == len(entry)-1 {
			return errors.New("代理认证格式必须为 username:password")
		}
	}
	for i := range next.RemoteBackends {
		b := &next.RemoteBackends[i]
		if b.ID == "" {
			b.ID = config.NewID("node")
		}
		u, err := url.Parse(strings.TrimSpace(b.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("远端后端 %q 地址无效", b.Name)
		}
		b.URL = strings.TrimRight(u.String(), "/")
	}
	for i := range next.Notify.Channels {
		ch := &next.Notify.Channels[i]
		if ch.ID == "" {
			ch.ID = config.NewID("ntf")
		}
		ch.Name = strings.TrimSpace(ch.Name)
		if ch.Name == "" {
			ch.Name = strings.ToUpper(ch.Type) + " 通道"
		}
	}
	if m := strings.TrimSpace(next.Geodata.GithubMirror); m != "" {
		u, err := url.Parse(m)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("GitHub 镜像地址仅支持有效的 http:// 或 https:// URL")
		}
		next.Geodata.GithubMirror = strings.TrimRight(u.String(), "/")
	}
	next.MCP.Token = strings.TrimSpace(next.MCP.Token)
	switch next.MCP.AccessMode {
	case "", config.MCPAccessStandard:
		next.MCP.AccessMode = config.MCPAccessStandard
	case config.MCPAccessReadOnly, config.MCPAccessFull:
	default:
		return errors.New("MCP 权限档位仅支持 readonly、standard 或 full")
	}
	if next.MCP.Enabled && next.MCP.Token == "" {
		next.MCP.Token = GenerateMCPToken()
	}

	s.applyMu.Lock()

	prev, _ := s.store.LoadSettings()
	next.Initialized = prev.Initialized
	next.LegacyEnvImported = prev.LegacyEnvImported
	next.Geodata.LastUpdatedAt = prev.Geodata.LastUpdatedAt
	if next.General.CloseConnectionsOnModeSwitch == nil {
		next.General.CloseConnectionsOnModeSwitch = prev.General.CloseConnectionsOnModeSwitch
	}
	if err := s.store.SaveSettings(next); err != nil {
		s.applyMu.Unlock()
		return err
	}
	// Reload normalized Settings so lightweightRuntimePatch compares canonical slices/defaults.
	if normalized, loadErr := s.store.LoadSettings(); loadErr == nil {
		next = normalized
	}

	profiles, _ := s.store.LoadProfiles()
	patchedInPlace := false
	controlPlaneOnly := false
	running := s.supervisor != nil && s.supervisor.Status().Running
	if profiles.ActiveID != "" {
		if patch, ok := lightweightRuntimePatch(prev, next); ok {
			if len(patch) == 0 {
				controlPlaneOnly = true
				patchedInPlace = true
			} else if running {
				if err := s.compileWriteAndPatchActiveLocked(ctx, patch, "更新轻量运行设置"); err == nil {
					patchedInPlace = true
				} else {
					s.audit.Warn("settings", "PATCH /configs 轻量更新失败，降级为完整热重载: "+err.Error())
				}
			}
		}
		if !patchedInPlace {
			if err := s.compileAndApplyActiveLocked(ctx, "更新全局设置", false); err != nil {
				_ = s.store.SaveSettings(prev)
				s.applyMu.Unlock()
				return err
			}
		}
	}

	shouldCloseConns := next.General.Mode != prev.General.Mode &&
		next.General.ShouldCloseConnectionsOnModeSwitch() &&
		s.supervisor != nil && s.supervisor.Status().Running

	s.ruleBrowser.SetGithubMirror(next.Geodata.GithubMirror)
	s.ruleInspector.SetGithubMirror(next.Geodata.GithubMirror)
	s.syncScheduler()
	s.notifyWebDAVConfigChanged("settings")
	if controlPlaneOnly {
		s.audit.Info("settings", "控制面设置已保存（无需重载内核）")
	} else if patchedInPlace {
		s.audit.Info("settings", "全局设置已保存并通过零断流 PATCH 生效")
	} else {
		s.audit.Info("settings", "全局设置已保存并热重载生效")
	}
	s.applyMu.Unlock()

	if shouldCloseConns {
		s.closeConnectionsBestEffort(ctx, "settings")
	}
	return nil
}

func lightweightRuntimePatch(prev, next config.Settings) (map[string]any, bool) {
	pCopy := prev
	nCopy := next
	// Zero out non-runtime-config fields (UI/control-plane only) and the lightweight patchable fields.
	pCopy.General.Mode, nCopy.General.Mode = "", ""
	pCopy.General.LogLevel, nCopy.General.LogLevel = "", ""
	pCopy.General.AllowLAN, nCopy.General.AllowLAN = nil, nil
	pCopy.General.CloseConnectionsOnModeSwitch, nCopy.General.CloseConnectionsOnModeSwitch = nil, nil
	pCopy.Geodata, nCopy.Geodata = config.GeodataSettings{}, config.GeodataSettings{}
	pCopy.AutoUpdate, nCopy.AutoUpdate = config.AutoUpdateSettings{}, config.AutoUpdateSettings{}
	pCopy.Notify, nCopy.Notify = config.NotifySettings{}, config.NotifySettings{}
	pCopy.MCP, nCopy.MCP = config.MCPSettings{}, config.MCPSettings{}
	pCopy.RemoteBackends, nCopy.RemoteBackends = nil, nil
	pCopy.Secret, nCopy.Secret = "", ""
	pCopy.Initialized, nCopy.Initialized = false, false
	pCopy.LegacyEnvImported, nCopy.LegacyEnvImported = false, false

	if !reflect.DeepEqual(pCopy, nCopy) {
		return nil, false
	}
	// Reverting an explicit override back to "inherit profile default" requires a full recompile
	// so config.yaml and the running kernel restore the source profile's original value.
	if (prev.General.Mode != "" && next.General.Mode == "") ||
		(prev.General.LogLevel != "" && next.General.LogLevel == "") ||
		(prev.General.AllowLAN != nil && next.General.AllowLAN == nil) {
		return nil, false
	}
	patch := map[string]any{}
	if next.General.Mode != prev.General.Mode && next.General.Mode != "" {
		patch["mode"] = next.General.Mode
	}
	if next.General.LogLevel != prev.General.LogLevel && next.General.LogLevel != "" {
		patch["log-level"] = next.General.LogLevel
	}
	if next.General.AllowLAN != nil && (prev.General.AllowLAN == nil || *next.General.AllowLAN != *prev.General.AllowLAN) {
		patch["allow-lan"] = *next.General.AllowLAN
	}
	if len(patch) == 0 {
		// Only control-plane metadata (e.g. notify / remoteBackends / geodata mirror / secret) changed — no Mihomo reload needed!
		return patch, true
	}
	return patch, true
}

func (s *Service) compileWriteAndPatchActiveLocked(ctx context.Context, patch map[string]any, reason string) error {
	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	if profiles.ActiveID == "" {
		return nil
	}
	var activeProf config.Profile
	for _, item := range profiles.Items {
		if item.ID == profiles.ActiveID {
			activeProf = item
			break
		}
	}
	overrides, err := s.effectiveOverridesForProfile(activeProf)
	if err != nil {
		return err
	}
	raw, err := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
	if err != nil {
		return err
	}
	opts := s.compilerOptions(s.hasExecutableHooks(), activeProf.Name)
	// Lightweight scalar patches (mode / log-level / allow-lan) are validated by ValidateBasic
	// and live Mihomo PATCH /configs; skip spawning a second `mihomo -t` process for instant switching.
	opts.SkipMihomoTest = true
	res, err := s.compiler.CompileDetailed(ctx, raw, settings, overrides, opts)
	if err != nil {
		return err
	}
	if len(patch) > 0 {
		if err := s.supervisor.Client().PatchConfig(ctx, patch); err != nil {
			return err
		}
	}
	if err := s.store.WriteRuntimeConfig(res.YAML); err != nil {
		return err
	}
	s.refreshRuntimeMetaFromParsed(res.Meta)
	s.setCachedChainStatuses(res.ChainStatuses)
	memguard.ReleaseOSMemory()
	return nil
}

// GetOverrides returns either global overrides (profileID == "") or profile-specific overrides.
func (s *Service) GetOverrides(profileID string) (config.Overrides, error) {
	if strings.TrimSpace(profileID) == "" {
		return s.store.LoadOverrides()
	}
	return s.store.LoadProfileOverrides(profileID)
}

func (s *Service) UpdateOverrides(ctx context.Context, next config.Overrides) error {
	return s.UpdateScopedOverrides(ctx, "", next)
}

// UpdateScopedOverrides updates global overrides (profileID == "") or per-profile isolated overrides.
func (s *Service) UpdateScopedOverrides(ctx context.Context, profileID string, next config.Overrides) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法修改覆写规则")
	}
	// Pre-fetch any missing GeoData (e.g. ASN.mmdb / geosite.dat) completely outside applyMu.
	if err := s.ensureGeodataForOverridesOutsideLock(ctx, next); err != nil {
		return err
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法修改覆写规则")
	}
	for i := range next.PrependRules {
		if next.PrependRules[i].ID == "" {
			next.PrependRules[i].ID = config.NewID("rule")
		}
	}
	for i := range next.RuleSets {
		if next.RuleSets[i].ID == "" {
			next.RuleSets[i].ID = config.NewID("rs")
		}
	}

	scoped := strings.TrimSpace(profileID) != ""
	var prev config.Overrides
	if scoped {
		prev, _ = s.store.LoadProfileOverrides(profileID)
	} else {
		prev, _ = s.store.LoadOverrides()
	}

	// Preserve proxy/group overrides managed by inventory endpoints when rules UI omits them.
	if next.ProxyPatches == nil {
		next.ProxyPatches = prev.ProxyPatches
	}
	if next.DeletedProxies == nil {
		next.DeletedProxies = prev.DeletedProxies
	}
	if next.GroupPatches == nil {
		next.GroupPatches = prev.GroupPatches
	}
	if next.DeletedGroups == nil {
		next.DeletedGroups = prev.DeletedGroups
	}
	if next.GroupMemberAdds == nil {
		next.GroupMemberAdds = prev.GroupMemberAdds
	}
	if next.GroupMemberRemovals == nil {
		next.GroupMemberRemovals = prev.GroupMemberRemovals
	}
	if next.Chains == nil {
		next.Chains = prev.Chains
	}

	if scoped {
		if err := s.store.SaveProfileOverrides(profileID, next); err != nil {
			return err
		}
	} else {
		if err := s.store.SaveOverrides(next); err != nil {
			return err
		}
	}

	profiles, _ := s.store.LoadProfiles()
	shouldReload := profiles.ActiveID != "" && (!scoped || profiles.ActiveID == profileID)
	if shouldReload {
		if err := s.compileAndApplyActiveLocked(ctx, "更新规则与覆写", false); err != nil {
			if scoped {
				_ = s.store.SaveProfileOverrides(profileID, prev)
			} else {
				_ = s.store.SaveOverrides(prev)
			}
			return err
		}
	}
	s.audit.Info("overrides", "规则与覆写配置已保存并热重载生效")
	s.notifyWebDAVConfigChanged("overrides")
	return nil
}

type OverridesPreviewResult struct {
	YAML       string   `json:"yaml"`
	Valid      bool     `json:"valid"`
	ScriptLogs []string `json:"scriptLogs,omitempty"`
}

func (s *Service) PreviewOverrides(ctx context.Context, candidate config.Overrides, dryRunValidate bool) ([]byte, error) {
	res, err := s.PreviewOverridesDetailed(ctx, "", candidate, dryRunValidate)
	if err != nil {
		return nil, err
	}
	return []byte(res.YAML), nil
}

func (s *Service) PreviewOverridesDetailed(ctx context.Context, profileID string, candidate config.Overrides, dryRunValidate bool) (OverridesPreviewResult, error) {
	settings, _ := s.store.LoadSettings()
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID == "" {
		return OverridesPreviewResult{}, errors.New("当前没有激活的配置源")
	}
	var activeProf config.Profile
	for _, item := range profiles.Items {
		if item.ID == profiles.ActiveID {
			activeProf = item
			break
		}
	}
	raw, err := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
	if err != nil {
		return OverridesPreviewResult{}, err
	}

	scoped := strings.TrimSpace(profileID) != ""
	var savedScope config.Overrides
	if scoped {
		savedScope, _ = s.store.LoadProfileOverrides(profileID)
	} else {
		savedScope, _ = s.store.LoadOverrides()
	}
	if candidate.ProxyPatches == nil {
		candidate.ProxyPatches = savedScope.ProxyPatches
	}
	if candidate.DeletedProxies == nil {
		candidate.DeletedProxies = savedScope.DeletedProxies
	}
	if candidate.GroupPatches == nil {
		candidate.GroupPatches = savedScope.GroupPatches
	}
	if candidate.DeletedGroups == nil {
		candidate.DeletedGroups = savedScope.DeletedGroups
	}
	if candidate.GroupMemberAdds == nil {
		candidate.GroupMemberAdds = savedScope.GroupMemberAdds
	}
	if candidate.GroupMemberRemovals == nil {
		candidate.GroupMemberRemovals = savedScope.GroupMemberRemovals
	}
	if candidate.Chains == nil {
		candidate.Chains = savedScope.Chains
	}

	effective := candidate
	if strings.EqualFold(strings.TrimSpace(activeProf.OverrideMode), "merged") {
		if scoped && profileID == activeProf.ID {
			if globalOv, gErr := s.store.LoadOverrides(); gErr == nil {
				effective = mergeOverrides(globalOv, candidate)
			}
		} else if !scoped {
			if profOv, pErr := s.store.LoadProfileOverrides(activeProf.ID); pErr == nil {
				effective = mergeOverrides(candidate, profOv)
			}
		}
	}

	opts := s.compilerOptions(false, activeProf.Name)
	opts.SkipMihomoTest = !dryRunValidate
	if dryRunValidate && s.hasExecutableMihomo() {
		// PreviewOverridesDetailed does not hold applyMu, so on-demand GeoData pre-fetch is safe here.
		opts.BeforeMihomoTest = s.EnsureRequiredGeodataForYAML
	}
	res, err := s.compiler.CompileDetailed(ctx, raw, settings, effective, opts)
	if err != nil {
		return OverridesPreviewResult{
			Valid:      false,
			ScriptLogs: res.ScriptLogs,
		}, err
	}
	return OverridesPreviewResult{
		YAML:       string(res.YAML),
		Valid:      true,
		ScriptLogs: res.ScriptLogs,
	}, nil
}

func (s *Service) RollbackSnapshot(ctx context.Context, snapshotID string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法回滚")
	}
	content, err := s.store.ReadSnapshot(snapshotID)
	if err != nil {
		return fmt.Errorf("读取快照失败: %w", err)
	}
	if err := compiler.ValidateBasic(content); err != nil {
		return err
	}
	snapState, _ := s.store.ReadSnapshotState(snapshotID)
	if snapState != nil && snapState.Home != nil {
		_ = compiler.MaterializeHomeCerts(s.opts.ConfigDir, *snapState.Home)
	}
	if !s.shouldSkipConcurrentMihomoTest() {
		if err := compiler.ValidateBytesWithMihomo(ctx, s.activeMihomoBin(), s.opts.ConfigDir, content, s.legacyEnv.SafePaths); err != nil {
			return err
		}
	}
	if err := s.applyCompiledConfigLocked(ctx, content, "回滚快照 "+snapshotID); err != nil {
		return err
	}

	// Restore paired control-plane state when present so future refreshes don't silently overwrite rollback.
	if snapState != nil {
		if snapState.Settings != nil {
			_ = s.store.SaveSettings(*snapState.Settings)
			s.ruleBrowser.SetGithubMirror(snapState.Settings.Geodata.GithubMirror)
			s.ruleInspector.SetGithubMirror(snapState.Settings.Geodata.GithubMirror)
		}
		if snapState.Overrides != nil {
			_ = s.store.SaveOverrides(*snapState.Overrides)
		}
		for pid, pov := range snapState.ProfileOverrides {
			_ = s.store.SaveProfileOverrides(pid, pov)
		}
		if snapState.ActiveID != "" {
			if profiles, pErr := s.store.LoadProfiles(); pErr == nil {
				if findProfileIdx(profiles.Items, snapState.ActiveID) >= 0 && profiles.ActiveID != snapState.ActiveID {
					profiles.ActiveID = snapState.ActiveID
					_ = s.store.SaveProfiles(profiles)
				}
			}
		}
		if snapState.Home != nil {
			_ = s.store.SaveHomeGateway(*snapState.Home)
			s.syncRelayManagerWithConfig(*snapState.Home)
		}
		s.syncScheduler()
		s.notifyWebDAVConfigChanged("snapshot-rollback")
		s.audit.Warn("snapshot", "已回滚配置及控制面状态到快照 "+snapshotID)
		return nil
	}

	s.audit.Warn("snapshot", "已回滚运行配置到快照 "+snapshotID+"（旧版快照不含控制面状态，下次重编将以当前设置覆盖）")
	return nil
}

func (s *Service) StartMihomo(ctx context.Context) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.supervisor.Status().Running {
		return nil
	}
	if !s.store.HasRuntimeConfig() {
		if s.store.IsReadOnly() {
			return errors.New("只读模式下未找到可启动的 config.yaml")
		}
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID == "" {
			return errors.New("尚未激活配置源，请先在订阅页启用配置")
		}
		if err := s.compileAndApplyActiveLocked(ctx, "启动代理服务", false); err != nil {
			return err
		}
		s.audit.Info("mihomo", "已手动开启代理服务")
		return nil
	}
	if err := s.supervisor.Start(ctx); err != nil {
		return err
	}
	s.audit.Info("mihomo", "已手动开启代理服务")
	return nil
}

func (s *Service) StopMihomo() error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if !s.supervisor.Status().Running {
		return nil
	}
	if err := s.supervisor.Stop(); err != nil {
		return err
	}
	s.runLifecycleHook("down")
	s.invalidateDiagnosticsCache()
	s.prober.InvalidateCache()
	s.audit.Info("mihomo", "已手动关闭代理服务")
	return nil
}

func (s *Service) RestartMihomo(ctx context.Context) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if err := s.supervisor.Restart(ctx); err != nil {
		return err
	}
	s.audit.Info("mihomo", "已重启 Mihomo 内核")
	return nil
}

func (s *Service) effectiveOverridesForProfile(p config.Profile) (config.Overrides, error) {
	globalOv, err := s.store.LoadOverrides()
	if err != nil {
		return config.DefaultOverrides(), err
	}
	switch strings.ToLower(strings.TrimSpace(p.OverrideMode)) {
	case "isolated":
		return s.store.LoadProfileOverrides(p.ID)
	case "merged":
		profOv, err := s.store.LoadProfileOverrides(p.ID)
		if err != nil {
			return globalOv, nil
		}
		return mergeOverrides(globalOv, profOv), nil
	default:
		return globalOv, nil
	}
}

func mergeOverrides(base, extra config.Overrides) config.Overrides {
	out := config.CloneOverrides(base)
	out.PrependRules = append(append([]config.CustomRule{}, extra.PrependRules...), out.PrependRules...)
	out.RuleSets = append(out.RuleSets, extra.RuleSets...)
	for k, v := range extra.ProxyPatches {
		out.ProxyPatches[k] = v
	}
	for _, d := range extra.DeletedProxies {
		out.DeletedProxies = addUniqueString(out.DeletedProxies, d)
	}
	for k, v := range extra.GroupPatches {
		out.GroupPatches[k] = v
	}
	for _, d := range extra.DeletedGroups {
		out.DeletedGroups = addUniqueString(out.DeletedGroups, d)
	}
	for g, members := range extra.GroupMemberAdds {
		for _, m := range members {
			out.GroupMemberAdds[g] = addUniqueString(out.GroupMemberAdds[g], m)
			out.GroupMemberRemovals[g] = removeString(out.GroupMemberRemovals[g], m)
		}
	}
	for g, members := range extra.GroupMemberRemovals {
		for _, m := range members {
			out.GroupMemberRemovals[g] = addUniqueString(out.GroupMemberRemovals[g], m)
			out.GroupMemberAdds[g] = removeString(out.GroupMemberAdds[g], m)
		}
	}
	if len(extra.Chains) > 0 {
		byID := make(map[string]int, len(out.Chains))
		for i, ch := range out.Chains {
			if ch.ID != "" {
				byID[ch.ID] = i
			}
		}
		for _, ch := range config.CloneProxyChains(extra.Chains) {
			if idx, ok := byID[ch.ID]; ok && ch.ID != "" {
				out.Chains[idx] = ch
			} else {
				byID[ch.ID] = len(out.Chains)
				out.Chains = append(out.Chains, ch)
			}
		}
	}
	// Keep separate YAML override fragments so Compiler parses and deep-merges each independently
	// instead of string-concatenating duplicate top-level YAML keys.
	if strings.TrimSpace(extra.YAMLOverride) != "" {
		if strings.TrimSpace(out.YAMLOverride) == "" {
			out.YAMLOverride = extra.YAMLOverride
		} else {
			out.ExtraYAMLOverrides = append(out.ExtraYAMLOverrides, extra.YAMLOverride)
		}
	}
	// Chain enabled JS override scripts in order: global script first, then profile-specific script.
	if extra.ScriptEnabled && strings.TrimSpace(extra.Script) != "" {
		if out.ScriptEnabled && strings.TrimSpace(out.Script) != "" {
			out.ExtraScripts = append(out.ExtraScripts, extra.Script)
		} else {
			out.ScriptEnabled = true
			out.Script = extra.Script
		}
	}
	return out
}

func (s *Service) hasExecutableHooks() bool {
	if strings.TrimSpace(s.opts.HooksDir) == "" {
		return false
	}
	entries, err := os.ReadDir(s.opts.HooksDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

func (s *Service) compileAndApplyActiveLocked(ctx context.Context, reason string, runHooks bool) error {
	return s.compileAndApplyActiveWithOptsLocked(ctx, reason, runHooks, false)
}

func (s *Service) compileAndApplyActiveWithOptsLocked(ctx context.Context, reason string, runHooks bool, strictChains bool) error {
	return s.compileAndApplyActiveCustomLocked(ctx, reason, runHooks, strictChains, nil)
}

func (s *Service) compileAndApplyActiveCustomLocked(
	ctx context.Context,
	reason string,
	runHooks bool,
	strictChains bool,
	homeOverride *config.HomeGatewayConfig,
) error {
	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	if profiles.ActiveID == "" {
		return errors.New("没有可编译的激活配置源")
	}
	var activeProf config.Profile
	for _, item := range profiles.Items {
		if item.ID == profiles.ActiveID {
			activeProf = item
			break
		}
	}
	overrides, err := s.effectiveOverridesForProfile(activeProf)
	if err != nil {
		return err
	}
	raw, err := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
	if err != nil {
		return fmt.Errorf("读取配置源内容失败: %w", err)
	}
	effectiveRunHooks := runHooks || s.hasExecutableHooks()
	opts := s.compilerOptions(effectiveRunHooks, activeProf.Name)
	opts.StrictChains = strictChains
	if homeOverride != nil {
		if homeOverride.HasAnyEnabledEndpoint() || homeOverride.Tailscale.CoexistGuard {
			cp := config.CloneHomeGatewayConfig(*homeOverride)
			opts.HomeGateway = &cp
		} else {
			opts.HomeGateway = nil
		}
	}
	if s.shouldSkipConcurrentMihomoTest() {
		opts.SkipMihomoTest = true
	}
	res, err := s.compiler.CompileDetailed(ctx, raw, settings, overrides, opts)
	if err != nil {
		return err
	}
	if err := s.applyCompiledConfigWithMetaLocked(ctx, res.YAML, &res.Meta, reason); err != nil {
		return err
	}
	s.setCachedChainStatuses(res.ChainStatuses)
	return nil
}

func (s *Service) compileBytes(ctx context.Context, raw []byte, settings config.Settings, overrides config.Overrides, runHooks bool, profileName string) ([]byte, error) {
	return s.compiler.Compile(ctx, raw, settings, overrides, s.compilerOptions(runHooks, profileName))
}

func (s *Service) compileBytesWithMeta(ctx context.Context, raw []byte, settings config.Settings, overrides config.Overrides, runHooks bool, profileName string) ([]byte, compiler.RuntimeMeta, error) {
	opts := s.compilerOptions(runHooks, profileName)
	if s.shouldSkipConcurrentMihomoTest() {
		opts.SkipMihomoTest = true
	}
	return s.compiler.CompileWithMeta(ctx, raw, settings, overrides, opts)
}

// shouldSkipConcurrentMihomoTest prevents spawning a second Mihomo process (`mihomo -t`)
// while Mihomo is already running inside tight-RAM containers (<= 256MiB or GLASH_LOW_MEMORY=true).
// In that case, in-memory ValidateBasic + Mihomo's atomic PUT /configs?force=true validation
// with automatic snapshot rollback guarantees safety without doubling peak RSS.
func (s *Service) shouldSkipConcurrentMihomoTest() bool {
	return memguard.IsTightMemory() && s.supervisor != nil && s.supervisor.IsRunning()
}

func (s *Service) compilerOptions(runHooks bool, profileName string) compiler.Options {
	enableProbe := false
	probePort := config.DefaultAutoSwitchProbePort
	var pluginHooks []compiler.PluginCompileEntry
	var homeCfg *config.HomeGatewayConfig
	if !s.store.IsReadOnly() {
		if asCfg, err := s.store.LoadAutoSwitch(); err == nil {
			enableProbe = asCfg.HasEnabledRiskPolicy()
			probePort = asCfg.EffectiveProbePort()
		}
		if hCfg, err := s.store.LoadHomeGateway(); err == nil {
			if hCfg.HasAnyEnabledEndpoint() || hCfg.Tailscale.CoexistGuard {
				homeCfg = &hCfg
			}
		}
		if s.plugins != nil {
			if s.plugins.HasEnabledProxyHTTP() {
				enableProbe = true
			}
			pluginHooks = s.plugins.BuildCompileEntries(nil)
		}
	}
	androidSysDNS, androidPrivDNS := s.androidNetworkSnapshot()
	return compiler.Options{
		EnsureDefaults:         true,
		RunHooks:               runHooks,
		HooksDir:               s.opts.HooksDir,
		InternalCtl:            s.internalCtl,
		InternalSecret:         s.internalSecret,
		MihomoBin:              s.activeMihomoBin(),
		ConfigDir:              s.opts.ConfigDir,
		SafePaths:              s.legacyEnv.SafePaths,
		EnableProbeListener:    enableProbe,
		ProbePort:              probePort,
		HomeGateway:            homeCfg,
		ProfileName:            profileName,
		PluginCompileHooks:     pluginHooks,
		ProfileNodeLoader:      s.loadProfileNodeYAML,
		ProxyMode:              s.opts.OpenWrtProxyMode,
		RoutingMark:            s.opts.RoutingMark,
		ForceRedirPort:         s.opts.ForceRedirPort,
		ForceTProxyPort:        s.opts.ForceTProxyPort,
		ForceTUNDevice:         s.opts.ForceTUNDevice,
		DisableTUNAutoRedirect: s.opts.DisableTUNAutoRedirect,
		TUNRouteExcludeCIDRs:   s.opts.TUNRouteExcludeCIDRs,
		EnsureDNSListen:        s.opts.EnsureDNSListen,
		AndroidSandbox:         s.opts.AndroidSandbox,
		AndroidSystemDNS:       androidSysDNS,
		AndroidPrivateDNSHost:  androidPrivDNS,
	}
}

func (s *Service) captureSnapshotStateLocked() *config.SnapshotState {
	st := &config.SnapshotState{}
	if settings, err := s.store.LoadSettings(); err == nil {
		st.Settings = &settings
	}
	if ov, err := s.store.LoadOverrides(); err == nil {
		st.Overrides = &ov
	}
	if hCfg, err := s.store.LoadHomeGateway(); err == nil {
		st.Home = &hCfg
	}
	if profiles, err := s.store.LoadProfiles(); err == nil {
		st.ActiveID = profiles.ActiveID
		for _, p := range profiles.Items {
			if p.OverrideMode == "isolated" || p.OverrideMode == "merged" {
				if pov, pErr := s.store.LoadProfileOverrides(p.ID); pErr == nil {
					if st.ProfileOverrides == nil {
						st.ProfileOverrides = map[string]config.Overrides{}
					}
					st.ProfileOverrides[p.ID] = pov
				}
			}
		}
	}
	return st
}

func (s *Service) applyCompiledConfigLocked(ctx context.Context, compiled []byte, reason string) error {
	return s.applyCompiledConfigWithMetaLocked(ctx, compiled, nil, reason)
}

func (s *Service) applyCompiledConfigWithMetaLocked(ctx context.Context, compiled []byte, parsedMeta *compiler.RuntimeMeta, reason string) error {
	defer memguard.ReleaseOSMemory()

	// Stream existing config.yaml directly to a snapshot file on disk instead of holding
	// both `prev` and `compiled` in Go heap simultaneously.
	var backupSnapID string
	if s.store.HasRuntimeConfig() {
		if snap, err := s.store.SaveSnapshotFromFileWithState(reason, s.store.ConfigFile(), s.captureSnapshotStateLocked()); err == nil {
			backupSnapID = snap.ID
		}
	}

	if err := s.store.WriteRuntimeConfig(compiled); err != nil {
		return err
	}
	if parsedMeta != nil {
		s.refreshRuntimeMetaFromParsed(*parsedMeta)
	} else {
		s.refreshRuntimeMeta(compiled)
	}

	restoreFromBackup := func() {
		if backupSnapID == "" {
			return
		}
		if err := s.store.RestoreRuntimeConfigFromSnapshot(backupSnapID); err == nil {
			s.invalidateRuntimeMeta()
		}
	}

	if !s.supervisor.Status().Running {
		if err := s.supervisor.Start(ctx); err != nil {
			restoreFromBackup()
			return err
		}
		return nil
	}

	if err := s.supervisor.Reload(ctx); err != nil {
		s.audit.Error("reload", fmt.Sprintf("热重载失败，正在自动回滚旧配置: %v", err))
		if backupSnapID != "" {
			restoreFromBackup()
			rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer rbCancel()
			if rbErr := s.supervisor.Reload(rbCtx); rbErr != nil {
				s.audit.Error("reload", fmt.Sprintf("旧配置补偿热重载失败: %v", rbErr))
			}
		}
		return fmt.Errorf("Mihomo 热重载失败（已恢复旧配置）: %w", err)
	}
	return nil
}
