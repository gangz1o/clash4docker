package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/scheduler"
)

const statusFlushThrottle = 30 * time.Second

// BuildCompileEntries returns ordered compiler plugin hooks for all enabled compile-capable plugins.
// If overridePlugin is non-nil, its candidate config overrides the stored version (dry-run preview).
func (m *Manager) BuildCompileEntries(overridePlugin *InstalledPlugin) []compiler.PluginCompileEntry {
	st, err := m.store.LoadState()
	if err != nil {
		return nil
	}
	entries := make([]compiler.PluginCompileEntry, 0, len(st.Installed))
	for _, inst := range st.Installed {
		if overridePlugin != nil && inst.ID == overridePlugin.ID {
			inst = *overridePlugin
		}
		if !inst.Enabled || !inst.Manifest.HasCapability(CapCompile) {
			continue
		}
		srcBytes, err := m.store.ReadPluginFile(inst.ID, "main.js")
		if err != nil || len(srcBytes) == 0 {
			continue
		}
		pluginCopy := inst
		scriptSrc := string(srcBytes)
		allowAddProxies := pluginCopy.EffectivePermission(PermConfigAddProxies)
		entries = append(entries, compiler.PluginCompileEntry{
			ID:      pluginCopy.ID,
			Name:    pluginCopy.Manifest.Name,
			Version: pluginCopy.Manifest.Version,
			Run: func(ctx context.Context, configJSON []byte, profileName string) ([]byte, []string, error) {
				outJSON, logs, runErr := m.runtime.RunCompile(ctx, pluginCopy, scriptSrc, configJSON, profileName)
				if overridePlugin == nil {
					_ = m.store.AppendLogs(pluginCopy.ID, logs)
				}
				if runErr != nil {
					return nil, formatLogStrings(logs), runErr
				}
				if auditErr := AuditCompileMutation(pluginCopy.ID, pluginCopy.Manifest.Name, configJSON, outJSON, allowAddProxies); auditErr != nil {
					return nil, formatLogStrings(logs), auditErr
				}
				return outJSON, formatLogStrings(logs), nil
			},
		})
	}
	return entries
}

func (m *Manager) HasEnabledProxyHTTP() bool {
	st, err := m.store.LoadState()
	if err != nil {
		return false
	}
	for _, inst := range st.Installed {
		if inst.Enabled && inst.EffectivePermission(PermProxyHTTP) {
			return true
		}
	}
	return false
}

func (m *Manager) HasEnabledNotifyPlugins() bool {
	st, err := m.store.LoadState()
	if err != nil {
		return false
	}
	for _, inst := range st.Installed {
		if inst.Enabled && inst.Manifest.HasCapability(CapNotify) {
			return true
		}
	}
	return false
}

func (m *Manager) ExportCronJobs() []scheduler.CronJob {
	st, err := m.store.LoadState()
	if err != nil {
		return nil
	}
	jobs := make([]scheduler.CronJob, 0)
	for _, inst := range st.Installed {
		if !inst.Enabled || !inst.Manifest.HasCapability(CapCron) {
			continue
		}
		expr := strings.TrimSpace(inst.Cron)
		if expr == "" || scheduler.ValidateCron(expr) != nil {
			continue
		}
		pid := inst.ID
		jobs = append(jobs, scheduler.CronJob{
			Cron: expr,
			Fn: func() {
				defer func() {
					if rec := recover(); rec != nil && m.bridge != nil {
						m.bridge.AuditLog("error", "plugins", fmt.Sprintf("插件 %s 定时任务 panic 已拦截: %v", pid, rec))
					}
				}()
				ctx, cancel := context.WithTimeout(context.Background(), taskTimeout+5*time.Second)
				defer cancel()
				_ = m.RunCronPlugin(ctx, pid)
			},
		})
	}
	return jobs
}

func (m *Manager) RunCronPlugin(ctx context.Context, pluginID string) error {
	inst, src, err := m.loadInstalledAndScript(pluginID)
	if err != nil {
		return err
	}
	if !inst.Enabled || !inst.Manifest.HasCapability(CapCron) {
		return nil
	}
	started := time.Now()
	logs, runErr := m.runtime.RunCron(ctx, inst, src)
	_ = m.store.AppendLogs(pluginID, logs)
	m.recordRunStatus(pluginID, time.Since(started).Milliseconds(), runErr, true)
	if runErr != nil && m.bridge != nil {
		m.bridge.AuditLog("warn", "plugins", fmt.Sprintf("插件「%s」定时任务失败: %v", inst.Manifest.Name, runErr))
	}
	return runErr
}

func (m *Manager) ExecuteAction(ctx context.Context, pluginID, actionID string, payload map[string]any) (ActionResult, error) {
	inst, src, err := m.loadInstalledAndScript(pluginID)
	if err != nil {
		return ActionResult{}, err
	}
	if actionID == "__run_cron__" && inst.Manifest.HasCapability(CapCron) {
		started := time.Now()
		logs, runErr := m.runtime.RunCron(ctx, inst, src)
		_ = m.store.AppendLogs(pluginID, logs)
		m.recordRunStatus(pluginID, time.Since(started).Milliseconds(), runErr, true)
		if runErr != nil {
			return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds(), Logs: formatLogStrings(logs)}, runErr
		}
		return ActionResult{OK: true, Message: "定时任务执行完成", RefreshView: inst.Manifest.HasCapability(CapView), DurationMs: time.Since(started).Milliseconds(), Logs: formatLogStrings(logs)}, nil
	}
	if actionID == "__test_notify__" && inst.Manifest.HasCapability(CapNotify) {
		started := time.Now()
		logs, runErr := m.runtime.RunNotify(ctx, inst, src, NotifyPayload{
			Category:  "test",
			Level:     "info",
			Title:     "glash 插件测试通知",
			Message:   fmt.Sprintf("通知插件「%s」连通性验证成功（%s）。", inst.Manifest.Name, time.Now().Format("2006-01-02 15:04:05")),
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
		_ = m.store.AppendLogs(pluginID, logs)
		m.recordRunStatus(pluginID, time.Since(started).Milliseconds(), runErr, true)
		if runErr != nil {
			return ActionResult{OK: false, DurationMs: time.Since(started).Milliseconds(), Logs: formatLogStrings(logs)}, runErr
		}
		return ActionResult{OK: true, Message: "测试通知发送成功", DurationMs: time.Since(started).Milliseconds(), Logs: formatLogStrings(logs)}, nil
	}

	if !inst.Manifest.HasCapability(CapAction) {
		return ActionResult{}, fmt.Errorf("插件「%s」未声明 action 能力", inst.Manifest.Name)
	}
	res, logs, runErr := m.runtime.RunAction(ctx, inst, src, actionID, payload)
	_ = m.store.AppendLogs(pluginID, logs)
	m.recordRunStatus(pluginID, res.DurationMs, runErr, true)
	return res, runErr
}

func (m *Manager) GetView(ctx context.Context, pluginID string) (ViewSpec, error) {
	inst, src, err := m.loadInstalledAndScript(pluginID)
	if err != nil {
		return ViewSpec{}, err
	}
	if !inst.Manifest.HasCapability(CapView) {
		return ViewSpec{}, fmt.Errorf("插件「%s」未提供状态视图", inst.Manifest.Name)
	}
	spec, logs, err := m.runtime.RunGetView(ctx, inst, src)
	if len(logs) > 0 {
		_ = m.store.AppendLogs(pluginID, logs)
	}
	return spec, err
}

func (m *Manager) BroadcastNotify(ctx context.Context, excludePluginID string, evt NotifyPayload) {
	st, err := m.store.LoadState()
	if err != nil {
		return
	}
	for _, inst := range st.Installed {
		if !inst.Enabled || !inst.Manifest.HasCapability(CapNotify) || inst.ID == excludePluginID {
			continue
		}
		srcBytes, err := m.store.ReadPluginFile(inst.ID, "main.js")
		if err != nil || len(srcBytes) == 0 {
			continue
		}
		pluginCopy := inst
		src := string(srcBytes)
		go func() {
			defer func() {
				if rec := recover(); rec != nil && m.bridge != nil {
					m.bridge.AuditLog("error", "notify", fmt.Sprintf("通知插件「%s」panic 已拦截: %v", pluginCopy.Manifest.Name, rec))
				}
			}()
			nCtx, cancel := context.WithTimeout(ctx, notifyTimeout+5*time.Second)
			defer cancel()
			started := time.Now()
			logs, runErr := m.runtime.RunNotify(nCtx, pluginCopy, src, evt)
			_ = m.store.AppendLogs(pluginCopy.ID, logs)
			m.recordRunStatus(pluginCopy.ID, time.Since(started).Milliseconds(), runErr, false)
			if runErr != nil && m.bridge != nil {
				m.bridge.AuditLog("warn", "notify", fmt.Sprintf("通知插件「%s」发送失败: %v", pluginCopy.Manifest.Name, runErr))
			}
		}()
	}
}

func (m *Manager) GetLogs(pluginID string, limit int) ([]LogEntry, error) {
	return m.store.LoadLogs(pluginID, limit)
}

func (m *Manager) ClearLogs(pluginID string) error {
	return m.store.ClearLogs(pluginID)
}

func (m *Manager) loadInstalledAndScript(pluginID string) (InstalledPlugin, string, error) {
	if err := ValidatePluginID(pluginID); err != nil {
		return InstalledPlugin{}, "", err
	}
	st, err := m.store.LoadState()
	if err != nil {
		return InstalledPlugin{}, "", err
	}
	for _, inst := range st.Installed {
		if inst.ID == pluginID {
			src, err := m.store.ReadPluginFile(pluginID, "main.js")
			if err != nil {
				return InstalledPlugin{}, "", fmt.Errorf("读取插件 %q 脚本失败: %w", pluginID, err)
			}
			return inst, string(src), nil
		}
	}
	return InstalledPlugin{}, "", fmt.Errorf("未找到已安装插件 %q", pluginID)
}

// recordRunStatus updates persisted run metadata while throttling rapid unchanged "ok" writes
// from high-frequency notification events to avoid unnecessary flash wear on routers.
func (m *Manager) recordRunStatus(pluginID string, durationMs int64, runErr error, forceWrite bool) {
	if m.store.IsReadOnly() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if !forceWrite && runErr == nil {
		if last, ok := m.lastStatusWrite[pluginID]; ok && time.Since(last) < statusFlushThrottle {
			return
		}
	}

	st, err := m.store.LoadState()
	if err != nil {
		return
	}
	for i := range st.Installed {
		if st.Installed[i].ID == pluginID {
			st.Installed[i].LastRunAt = time.Now().UTC()
			st.Installed[i].LastRunDurationMs = durationMs
			if runErr != nil {
				st.Installed[i].LastRunStatus = "error"
				st.Installed[i].LastRunError = runErr.Error()
			} else {
				st.Installed[i].LastRunStatus = "ok"
				st.Installed[i].LastRunError = ""
			}
			if m.store.SaveState(st) == nil {
				m.lastStatusWrite[pluginID] = time.Now()
			}
			return
		}
	}
}
