package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/notify"
	"github.com/gangz1o/clash4docker/internal/plugins"
)

type pluginHostBridge struct {
	svc *Service
}

func (b *pluginHostBridge) GithubMirror() string {
	st, err := b.svc.store.LoadSettings()
	if err != nil {
		return ""
	}
	return st.Geodata.GithubMirror
}

func (b *pluginHostBridge) LocalProxyURL() string {
	if b.svc.supervisor == nil || !b.svc.supervisor.Status().Running {
		return ""
	}
	return b.svc.localHTTPProxyURL()
}

func (b *pluginHostBridge) IsMihomoRunning() bool {
	return b.svc.supervisor != nil && b.svc.supervisor.Status().Running
}

func (b *pluginHostBridge) GetMihomoStatus() map[string]any {
	st := b.svc.supervisor.Status()
	return map[string]any{
		"running":      st.Running,
		"pid":          st.PID,
		"version":      st.Version,
		"variant":      st.Variant,
		"restartCount": st.RestartCount,
	}
}

func (b *pluginHostBridge) GetMihomoProxies(ctx context.Context) (map[string]any, error) {
	if !b.IsMihomoRunning() {
		return nil, errors.New("Mihomo 内核未运行")
	}
	proxies, err := b.svc.supervisor.Client().GetProxies(ctx)
	if err != nil {
		return nil, err
	}
	// Round-trip through JSON to produce plain map[string]any for Goja consumption.
	raw, err := json.Marshal(proxies)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (b *pluginHostBridge) TestProxyDelay(ctx context.Context, name, testURL string, timeoutMs int) (int, error) {
	if !b.IsMihomoRunning() {
		return -1, errors.New("Mihomo 内核未运行")
	}
	if strings.TrimSpace(testURL) == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	return b.svc.supervisor.Client().TestProxyDelay(ctx, name, testURL, timeoutMs)
}

func (b *pluginHostBridge) SelectProxy(ctx context.Context, group, node string) error {
	if !b.IsMihomoRunning() {
		return errors.New("Mihomo 内核未运行")
	}
	return b.svc.supervisor.Client().SelectProxy(ctx, group, node)
}

func (b *pluginHostBridge) WithIsolatedNodeProxy(ctx context.Context, nodeName string, fn func(proxyURL string) error) error {
	return b.svc.autoSwitch.WithIsolatedNodeProxy(ctx, nodeName, fn)
}

func (b *pluginHostBridge) SendNotify(_ context.Context, fromPluginID, title, message, level, key string, cooldown time.Duration) error {
	if b.svc.notifier == nil {
		return errors.New("通知服务未初始化")
	}
	if strings.TrimSpace(title) == "" {
		title = "glash 插件通知"
	}
	b.svc.notifier.Emit(notify.Event{
		Key:        key,
		Category:   "plugin",
		Level:      level,
		Title:      title,
		Message:    message,
		Cooldown:   cooldown,
		FromPlugin: fromPluginID,
	})
	return nil
}

func (b *pluginHostBridge) AuditLog(level, category, msg string) {
	if b.svc.audit == nil {
		return
	}
	switch level {
	case "error":
		b.svc.audit.Error(category, msg)
	case "warn":
		b.svc.audit.Warn(category, msg)
	default:
		b.svc.audit.Info(category, msg)
	}
}

func (s *Service) Plugins() *plugins.Manager { return s.plugins }

func (s *Service) BrowsePluginMarket(ctx context.Context, query, label, repoID, sortBy string, refresh bool) (plugins.MarketBrowseResult, error) {
	return s.plugins.BrowseMarket(ctx, query, label, repoID, sortBy, refresh)
}

func (s *Service) GetPluginMarketDetail(ctx context.Context, repoID, pluginID string) (plugins.MarketDetailResult, error) {
	return s.plugins.GetMarketDetail(ctx, repoID, pluginID)
}

func (s *Service) GetPluginAllianceRepos(ctx context.Context, refresh bool) ([]plugins.AllianceRepoEntry, error) {
	return s.plugins.GetAllianceRepos(ctx, refresh)
}

func (s *Service) GetPluginRepos() (plugins.PluginState, error) {
	return s.plugins.GetReposConfig()
}

func (s *Service) UpdatePluginRepos(repos []plugins.RepoConfig, statsURL string, telemetryEnabled *bool) (plugins.PluginState, error) {
	st, err := s.plugins.SaveReposConfig(repos, statsURL, telemetryEnabled)
	if err == nil {
		s.notifyWebDAVConfigChanged("plugin-repos")
	}
	return st, err
}

func (s *Service) ListInstalledPlugins(ctx context.Context, checkUpdates bool) ([]plugins.InstalledPlugin, error) {
	return s.plugins.ListInstalled(ctx, checkUpdates)
}

func (s *Service) InstallPlugin(ctx context.Context, repoID, pluginID string, grantedPermissions []string) (plugins.InstalledPlugin, error) {
	inst, err := s.plugins.Install(ctx, repoID, pluginID, grantedPermissions)
	if err != nil {
		return plugins.InstalledPlugin{}, err
	}
	s.syncScheduler()
	s.notifyWebDAVConfigChanged("plugin-install")
	return inst, nil
}

func (s *Service) UpgradePlugin(ctx context.Context, pluginID string, approvedNewPermissions []string) (plugins.InstalledPlugin, error) {
	inst, needsCompile, err := s.plugins.Upgrade(ctx, pluginID, approvedNewPermissions)
	if err != nil {
		return plugins.InstalledPlugin{}, err
	}
	s.syncScheduler()
	if needsCompile {
		s.applyMu.Lock()
		applyErr := s.compileAndApplyActiveLocked(ctx, fmt.Sprintf("升级插件 %s", inst.Manifest.Name), false)
		s.applyMu.Unlock()
		if applyErr != nil {
			return inst, fmt.Errorf("插件已升级至 v%s，但重新编译配置失败: %w", inst.Manifest.Version, applyErr)
		}
	}
	s.notifyWebDAVConfigChanged("plugin-upgrade")
	return inst, nil
}

func (s *Service) UninstallPlugin(ctx context.Context, pluginID string) error {
	needsCompile, err := s.plugins.Uninstall(pluginID)
	if err != nil {
		return err
	}
	s.syncScheduler()
	if needsCompile {
		s.applyMu.Lock()
		applyErr := s.compileAndApplyActiveLocked(ctx, fmt.Sprintf("卸载插件 %s", pluginID), false)
		s.applyMu.Unlock()
		if applyErr != nil {
			return fmt.Errorf("插件已卸载，但重新编译配置失败: %w", applyErr)
		}
	}
	s.notifyWebDAVConfigChanged("plugin-uninstall")
	return nil
}

// PreviewPluginConfig dry-runs active profile compilation with candidate plugin config without saving.
func (s *Service) PreviewPluginConfig(ctx context.Context, pluginID string, enabled bool, settings map[string]any, grantedPermissions []string) (OverridesPreviewResult, error) {
	installed, err := s.plugins.ListInstalled(ctx, false)
	if err != nil {
		return OverridesPreviewResult{}, err
	}
	var candidate *plugins.InstalledPlugin
	for i := range installed {
		if installed[i].ID == pluginID {
			cp := installed[i]
			cp.Enabled = enabled
			cp.Settings = plugins.EffectiveSettings(cp.Manifest, settings)
			if grantedPermissions != nil {
				cp.GrantedPermissions = grantedPermissions
			}
			candidate = &cp
			break
		}
	}
	if candidate == nil {
		return OverridesPreviewResult{}, fmt.Errorf("未找到已安装插件 %q", pluginID)
	}

	appSettings, _ := s.store.LoadSettings()
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID == "" {
		return OverridesPreviewResult{}, errors.New("当前没有激活的配置源，无法预览编译结果")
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
		return OverridesPreviewResult{}, err
	}
	raw, err := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
	if err != nil {
		return OverridesPreviewResult{}, err
	}

	opts := s.compilerOptions(false, activeProf.Name)
	opts.PluginCompileHooks = s.plugins.BuildCompileEntries(candidate)
	opts.SkipMihomoTest = true
	res, err := s.compiler.CompileDetailed(ctx, raw, appSettings, overrides, opts)
	if err != nil {
		return OverridesPreviewResult{ScriptLogs: res.ScriptLogs}, err
	}
	return OverridesPreviewResult{
		YAML:       string(res.YAML),
		Valid:      true,
		ScriptLogs: res.ScriptLogs,
	}, nil
}

func (s *Service) UpdatePluginConfig(ctx context.Context, pluginID string, enabled bool, settings map[string]any, cronExpr string, grantedPermissions []string) (plugins.InstalledPlugin, error) {
	prevState, _ := s.plugins.Store().LoadState()
	inst, needsCompile, err := s.plugins.UpdateConfig(pluginID, enabled, settings, cronExpr, grantedPermissions)
	if err != nil {
		return plugins.InstalledPlugin{}, err
	}
	if needsCompile {
		s.applyMu.Lock()
		applyErr := s.compileAndApplyActiveLocked(ctx, fmt.Sprintf("更新插件 %s 配置", inst.Manifest.Name), false)
		s.applyMu.Unlock()
		if applyErr != nil {
			// Roll back plugin state so broken plugin config never leaves state out of sync with running config.
			_ = s.plugins.Store().SaveState(prevState)
			return plugins.InstalledPlugin{}, applyErr
		}
	}
	s.syncScheduler()
	s.notifyWebDAVConfigChanged("plugin-config")
	return inst, nil
}

func (s *Service) ReorderPlugins(ctx context.Context, ids []string) error {
	prevState, _ := s.plugins.Store().LoadState()
	needsCompile, err := s.plugins.Reorder(ids)
	if err != nil {
		return err
	}
	if needsCompile {
		s.applyMu.Lock()
		applyErr := s.compileAndApplyActiveLocked(ctx, "调整插件编译顺序", false)
		s.applyMu.Unlock()
		if applyErr != nil {
			_ = s.plugins.Store().SaveState(prevState)
			return applyErr
		}
	}
	s.notifyWebDAVConfigChanged("plugin-reorder")
	return nil
}

func (s *Service) ExecutePluginAction(ctx context.Context, pluginID, actionID string, payload map[string]any) (plugins.ActionResult, error) {
	return s.plugins.ExecuteAction(ctx, pluginID, actionID, payload)
}

func (s *Service) GetPluginView(ctx context.Context, pluginID string) (plugins.ViewSpec, error) {
	return s.plugins.GetView(ctx, pluginID)
}

func (s *Service) GetPluginLogs(pluginID string, limit int) ([]plugins.LogEntry, error) {
	return s.plugins.GetLogs(pluginID, limit)
}

func (s *Service) ClearPluginLogs(pluginID string) error {
	return s.plugins.ClearLogs(pluginID)
}

func (s *Service) GetInstalledPluginDetail(pluginID string) (string, string, error) {
	return s.plugins.GetInstalledReadmeAndSource(pluginID)
}

func (s *Service) ServePluginIcon(ctx context.Context, pluginID, repoURL, branch, iconPath string) ([]byte, string, error) {
	return s.plugins.ServeIcon(ctx, pluginID, repoURL, branch, iconPath)
}
