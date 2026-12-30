package plugins

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/scheduler"
)

func (m *Manager) acquireInstallLock(pluginID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.installing[pluginID] {
		return false
	}
	m.installing[pluginID] = true
	return true
}

func (m *Manager) releaseInstallLock(pluginID string) {
	m.mu.Lock()
	delete(m.installing, pluginID)
	m.mu.Unlock()
}

func (m *Manager) Install(ctx context.Context, repoID, pluginID string, grantedPermissions []string) (InstalledPlugin, error) {
	if m.store.IsReadOnly() {
		return InstalledPlugin{}, errors.New("只读模式下无法安装插件")
	}
	if err := ValidatePluginID(pluginID); err != nil {
		return InstalledPlugin{}, err
	}
	if !m.acquireInstallLock(pluginID) {
		return InstalledPlugin{}, fmt.Errorf("插件 %q 正在安装或升级中，请稍候", pluginID)
	}
	defer m.releaseInstallLock(pluginID)

	st, err := m.store.LoadState()
	if err != nil {
		return InstalledPlugin{}, err
	}
	var repo *RepoConfig
	for i := range st.Repos {
		if st.Repos[i].ID == repoID {
			cp := st.Repos[i]
			repo = &cp
			break
		}
	}
	if repo == nil {
		return InstalledPlugin{}, fmt.Errorf("未找到插件仓库源: %s", repoID)
	}
	for _, existing := range st.Installed {
		if existing.ID == pluginID {
			return InstalledPlugin{}, fmt.Errorf("插件 %q 已安装，如需更新请使用升级功能", pluginID)
		}
	}

	entry, err := m.findRegistryEntry(ctx, *repo, pluginID)
	if err != nil {
		return InstalledPlugin{}, err
	}
	manifest, files, sha, err := m.market.FetchPluginBundle(ctx, *repo, entry)
	if err != nil {
		return InstalledPlugin{}, err
	}

	granted := normalizeGrantedPermissions(manifest.Permissions, grantedPermissions)
	if missing := missingPermissions(manifest.Permissions, granted); len(missing) > 0 {
		return InstalledPlugin{}, fmt.Errorf("安装插件 %q 需要先确认授权权限: %s", manifest.Name, strings.Join(missing, ", "))
	}
	if err := m.store.WritePluginBundle(pluginID, files); err != nil {
		return InstalledPlugin{}, err
	}

	now := time.Now().UTC()
	inst := InstalledPlugin{
		ID:                 pluginID,
		RepoID:             repo.ID,
		RepoName:           repo.Name,
		RepoURL:            repo.URL,
		RepoBranch:         repo.Branch,
		RepoTrust:          repo.Trust,
		Enabled:            false,
		Manifest:           manifest,
		Settings:           EffectiveSettings(manifest, nil),
		Cron:               strings.TrimSpace(manifest.DefaultCron),
		GrantedPermissions: granted,
		SHA256:             sha,
		InstalledAt:        now,
		UpdatedAt:          now,
		HasLocalIcon:       m.findLocalIconFile(pluginID) != "",
	}

	m.mu.Lock()
	st, err = m.store.LoadState()
	if err != nil {
		m.mu.Unlock()
		return InstalledPlugin{}, err
	}
	for _, existing := range st.Installed {
		if existing.ID == pluginID {
			m.mu.Unlock()
			return InstalledPlugin{}, fmt.Errorf("插件 %q 已安装", pluginID)
		}
	}
	inst.Order = len(st.Installed)
	st.Installed = append(st.Installed, inst)
	if err := m.store.SaveState(st); err != nil {
		m.mu.Unlock()
		return InstalledPlugin{}, err
	}
	m.mu.Unlock()

	if st.IsTelemetryEnabled() && st.StatsURL != "" {
		m.market.ReportInstallAsync(st.StatsURL, repo.URL, pluginID, manifest.Version)
	}
	if m.bridge != nil {
		m.bridge.AuditLog("info", "plugins", fmt.Sprintf("已安装插件「%s」v%s（来自 %s）", manifest.Name, manifest.Version, repo.Name))
	}
	return inst, nil
}

func (m *Manager) findRegistryEntry(ctx context.Context, repo RepoConfig, pluginID string) (RegistryEntry, error) {
	for _, force := range []bool{false, true} {
		doc, _, err := m.market.FetchRegistry(ctx, repo, force)
		if err != nil {
			return RegistryEntry{}, err
		}
		for _, item := range doc.Plugins {
			if item.ID == pluginID {
				return item, nil
			}
		}
	}
	return RegistryEntry{}, fmt.Errorf("仓库 %q 中未找到插件 %q", repo.Name, pluginID)
}

func (m *Manager) Upgrade(ctx context.Context, pluginID string, approvedNewPermissions []string) (InstalledPlugin, bool, error) {
	if m.store.IsReadOnly() {
		return InstalledPlugin{}, false, errors.New("只读模式下无法升级插件")
	}
	if err := ValidatePluginID(pluginID); err != nil {
		return InstalledPlugin{}, false, err
	}
	if !m.acquireInstallLock(pluginID) {
		return InstalledPlugin{}, false, fmt.Errorf("插件 %q 正在操作中，请稍候", pluginID)
	}
	defer m.releaseInstallLock(pluginID)

	st, err := m.store.LoadState()
	if err != nil {
		return InstalledPlugin{}, false, err
	}
	var current *InstalledPlugin
	for i := range st.Installed {
		if st.Installed[i].ID == pluginID {
			cp := st.Installed[i]
			current = &cp
			break
		}
	}
	if current == nil {
		return InstalledPlugin{}, false, fmt.Errorf("未找到已安装插件 %q", pluginID)
	}

	repo := RepoConfig{
		ID: current.RepoID, Name: current.RepoName, URL: current.RepoURL, Branch: current.RepoBranch, Trust: current.RepoTrust,
	}
	for _, r := range st.Repos {
		if r.ID == current.RepoID {
			repo = r
			break
		}
	}

	doc, _, err := m.market.FetchRegistry(ctx, repo, true)
	if err != nil {
		return InstalledPlugin{}, false, err
	}
	var entry *RegistryEntry
	for i := range doc.Plugins {
		if doc.Plugins[i].ID == pluginID {
			cp := doc.Plugins[i]
			entry = &cp
			break
		}
	}
	if entry == nil {
		return InstalledPlugin{}, false, fmt.Errorf("源仓库 %q 中已找不到插件 %q", repo.Name, pluginID)
	}

	manifest, files, sha, err := m.market.FetchPluginBundle(ctx, repo, *entry)
	if err != nil {
		return InstalledPlugin{}, false, err
	}

	combined := append(append([]string(nil), current.GrantedPermissions...), approvedNewPermissions...)
	granted := normalizeGrantedPermissions(manifest.Permissions, combined)
	if missing := missingPermissions(manifest.Permissions, granted); len(missing) > 0 {
		return InstalledPlugin{}, false, &PermissionUpgradeError{
			PluginID:       pluginID,
			NewVersion:     manifest.Version,
			NewPermissions: missing,
		}
	}
	if err := m.store.WritePluginBundle(pluginID, files); err != nil {
		return InstalledPlugin{}, false, err
	}

	m.mu.Lock()
	st, err = m.store.LoadState()
	if err != nil {
		m.mu.Unlock()
		return InstalledPlugin{}, false, err
	}
	var updated InstalledPlugin
	needsCompile := false
	for i := range st.Installed {
		if st.Installed[i].ID == pluginID {
			needsCompile = st.Installed[i].Enabled && (st.Installed[i].Manifest.HasCapability(CapCompile) || manifest.HasCapability(CapCompile))
			st.Installed[i].Manifest = manifest
			st.Installed[i].Settings = EffectiveSettings(manifest, st.Installed[i].Settings)
			st.Installed[i].GrantedPermissions = granted
			st.Installed[i].SHA256 = sha
			st.Installed[i].UpdatedAt = time.Now().UTC()
			if st.Installed[i].Cron == "" && manifest.DefaultCron != "" {
				st.Installed[i].Cron = manifest.DefaultCron
			}
			updated = st.Installed[i]
			break
		}
	}
	if err := m.store.SaveState(st); err != nil {
		m.mu.Unlock()
		return InstalledPlugin{}, false, err
	}
	m.mu.Unlock()

	if m.bridge != nil {
		m.bridge.AuditLog("info", "plugins", fmt.Sprintf("已将插件「%s」升级至 v%s", manifest.Name, manifest.Version))
	}
	return updated, needsCompile, nil
}

func (m *Manager) Uninstall(pluginID string) (bool, error) {
	if m.store.IsReadOnly() {
		return false, errors.New("只读模式下无法卸载插件")
	}
	if err := ValidatePluginID(pluginID); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.store.LoadState()
	if err != nil {
		return false, err
	}
	next := make([]InstalledPlugin, 0, len(st.Installed))
	var removed *InstalledPlugin
	for _, inst := range st.Installed {
		if inst.ID == pluginID {
			cp := inst
			removed = &cp
			continue
		}
		next = append(next, inst)
	}
	if removed == nil {
		return false, fmt.Errorf("未找到已安装插件 %q", pluginID)
	}
	st.Installed = next
	if err := m.store.SaveState(st); err != nil {
		return false, err
	}
	delete(m.lastStatusWrite, pluginID)
	m.runtime.DeletePluginLock(pluginID)
	_ = m.store.DeletePluginData(pluginID)

	if m.bridge != nil {
		m.bridge.AuditLog("info", "plugins", fmt.Sprintf("已卸载插件「%s」", removed.Manifest.Name))
	}
	needsCompile := removed.Enabled && (removed.Manifest.HasCapability(CapCompile) || removed.EffectivePermission(PermProxyHTTP))
	return needsCompile, nil
}

func (m *Manager) UpdateConfig(pluginID string, enabled bool, settings map[string]any, cronExpr string, grantedPermissions []string) (InstalledPlugin, bool, error) {
	if m.store.IsReadOnly() {
		return InstalledPlugin{}, false, errors.New("只读模式下无法修改插件配置")
	}
	if err := ValidatePluginID(pluginID); err != nil {
		return InstalledPlugin{}, false, err
	}
	cronExpr = strings.TrimSpace(cronExpr)
	if cronExpr != "" {
		if err := scheduler.ValidateCron(cronExpr); err != nil {
			return InstalledPlugin{}, false, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.store.LoadState()
	if err != nil {
		return InstalledPlugin{}, false, err
	}
	idx := -1
	for i := range st.Installed {
		if st.Installed[i].ID == pluginID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return InstalledPlugin{}, false, fmt.Errorf("未找到已安装插件 %q", pluginID)
	}

	inst := st.Installed[idx]
	wasEnabled := inst.Enabled
	wasProxyHTTP := inst.Enabled && inst.EffectivePermission(PermProxyHTTP)

	mergedSettings := EffectiveSettings(inst.Manifest, settings)
	if enabled {
		for _, field := range inst.Manifest.ConfigSchema {
			if !field.Required {
				continue
			}
			val, ok := mergedSettings[field.Key]
			if !ok || val == nil || strings.TrimSpace(fmt.Sprint(val)) == "" {
				return InstalledPlugin{}, false, fmt.Errorf("启用插件前请先填写必填项「%s」", field.Label)
			}
		}
	}

	if grantedPermissions != nil {
		inst.GrantedPermissions = normalizeGrantedPermissions(inst.Manifest.Permissions, grantedPermissions)
	}
	inst.Enabled = enabled
	inst.Settings = mergedSettings
	inst.Cron = cronExpr
	inst.UpdatedAt = time.Now().UTC()
	if inst.LastRunStatus == "error" {
		inst.LastRunStatus = ""
		inst.LastRunError = ""
	}
	st.Installed[idx] = inst

	if err := m.store.SaveState(st); err != nil {
		return InstalledPlugin{}, false, err
	}

	nowProxyHTTP := inst.Enabled && inst.EffectivePermission(PermProxyHTTP)
	needsCompile := (inst.Manifest.HasCapability(CapCompile) && (wasEnabled || inst.Enabled)) || (wasProxyHTTP != nowProxyHTTP)
	return inst, needsCompile, nil
}

func (m *Manager) Reorder(ids []string) (bool, error) {
	if m.store.IsReadOnly() {
		return false, errors.New("只读模式下无法调整插件顺序")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	st, err := m.store.LoadState()
	if err != nil {
		return false, err
	}
	rank := make(map[string]int, len(ids))
	for i, id := range ids {
		rank[id] = i
	}
	sort.SliceStable(st.Installed, func(i, j int) bool {
		ri, oki := rank[st.Installed[i].ID]
		rj, okj := rank[st.Installed[j].ID]
		if !oki {
			ri = len(ids) + i
		}
		if !okj {
			rj = len(ids) + j
		}
		return ri < rj
	})
	hasEnabledCompile := false
	for i := range st.Installed {
		st.Installed[i].Order = i
		if st.Installed[i].Enabled && st.Installed[i].Manifest.HasCapability(CapCompile) {
			hasEnabledCompile = true
		}
	}
	if err := m.store.SaveState(st); err != nil {
		return false, err
	}
	return hasEnabledCompile, nil
}

func (m *Manager) ExportBackup() *BackupState {
	st, err := m.store.LoadState()
	if err != nil {
		return nil
	}
	items := make([]BackupInstalledItem, 0, len(st.Installed))
	for _, inst := range st.Installed {
		items = append(items, BackupInstalledItem{
			ID:                 inst.ID,
			RepoID:             inst.RepoID,
			RepoURL:            inst.RepoURL,
			RepoBranch:         inst.RepoBranch,
			Enabled:            inst.Enabled,
			Order:              inst.Order,
			Settings:           inst.Settings,
			Cron:               inst.Cron,
			GrantedPermissions: inst.GrantedPermissions,
		})
	}
	return &BackupState{
		Repos:            st.Repos,
		StatsURL:         st.StatsURL,
		TelemetryEnabled: st.TelemetryEnabled,
		Installed:        items,
	}
}

func (m *Manager) RestoreBackup(b *BackupState) error {
	if b == nil || m.store.IsReadOnly() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, err := m.store.LoadState()
	if err != nil {
		return err
	}
	if len(b.Repos) > 0 {
		st.Repos = b.Repos
	}
	if b.StatsURL != "" {
		st.StatsURL = b.StatsURL
	}
	if b.TelemetryEnabled != nil {
		st.TelemetryEnabled = b.TelemetryEnabled
	}
	byID := map[string]BackupInstalledItem{}
	for _, item := range b.Installed {
		byID[item.ID] = item
	}
	for i := range st.Installed {
		if restored, ok := byID[st.Installed[i].ID]; ok {
			st.Installed[i].Enabled = restored.Enabled
			st.Installed[i].Order = restored.Order
			st.Installed[i].Settings = EffectiveSettings(st.Installed[i].Manifest, restored.Settings)
			st.Installed[i].Cron = restored.Cron
			if len(restored.GrantedPermissions) > 0 {
				st.Installed[i].GrantedPermissions = normalizeGrantedPermissions(st.Installed[i].Manifest.Permissions, restored.GrantedPermissions)
			}
		}
	}
	return m.store.SaveState(st)
}

func normalizeGrantedPermissions(required, granted []string) []string {
	reqSet := map[string]bool{}
	for _, p := range required {
		reqSet[p] = true
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(required))
	for _, p := range granted {
		if reqSet[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func missingPermissions(required, granted []string) []string {
	gSet := map[string]bool{}
	for _, p := range granted {
		gSet[p] = true
	}
	var missing []string
	for _, p := range required {
		if !gSet[p] {
			missing = append(missing, p)
		}
	}
	return missing
}

func trustRank(trust string) int {
	switch trust {
	case TrustOfficial:
		return 0
	case TrustAlliance:
		return 1
	default:
		return 2
	}
}
