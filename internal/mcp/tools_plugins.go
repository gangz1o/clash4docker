package mcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/plugins"
)

func (s *Server) registerPluginTools() {
	ro := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_plugins",
			Description: "列出 Glash 已安装的插件（名称、启用状态、能力、声明的可执行动作列表及最近运行状态），便于调用插件能力（如流媒体解锁检测、去广告等）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		pluginBridge: true,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			list, err := s.svc.ListInstalledPlugins(ctx, false)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(list))
			for _, p := range list {
				items = append(items, map[string]any{
					"id":            p.ID,
					"name":          p.Manifest.Name,
					"description":   p.Manifest.Description,
					"version":       p.Manifest.Version,
					"enabled":       p.Enabled,
					"capabilities":  p.Manifest.Capabilities,
					"actions":       p.Manifest.Actions,
					"lastRunStatus": p.LastRunStatus,
					"lastRunError":  p.LastRunError,
				})
			}
			return map[string]any{"count": len(items), "plugins": items}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_get_plugin_view",
			Description: "读取指定已启用插件的声明式状态面板 JSON（例如流媒体解锁检测报告、订阅到期汇总等，严格只读）。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"plugin_id"},
				"properties": map[string]any{
					"plugin_id": map[string]any{"type": "string", "description": "已安装插件 ID（来自 glash_list_plugins）"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		pluginBridge: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			pid := argString(args, "plugin_id")
			if pid == "" {
				return nil, errors.New("请提供 plugin_id")
			}
			inst, err := s.findEnabledPlugin(ctx, pid)
			if err != nil {
				return nil, err
			}
			if !inst.Manifest.HasCapability(plugins.CapView) {
				return nil, fmt.Errorf("插件「%s」未声明状态面板（view）能力", inst.Manifest.Name)
			}
			return s.svc.GetPluginView(ctx, pid)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_run_plugin_action",
			Description: "触发指定已启用插件声明的动作（如立即执行流媒体解锁检测）；仍在 Glash 原有 Goja 安全沙箱和已授权权限内执行。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"plugin_id", "action_id"},
				"properties": map[string]any{
					"plugin_id": map[string]any{"type": "string", "description": "已安装插件 ID"},
					"action_id": map[string]any{"type": "string", "description": "插件声明的 action id（来自 glash_list_plugins），或支持 cron 的插件可传 __run_cron__"},
					"payload":   map[string]any{"type": "object", "description": "可选动作参数对象"},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true},
		},
		requiredTier: config.MCPAccessStandard,
		pluginBridge: true,
		timeout:      longToolTimeout,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			pid := argString(args, "plugin_id")
			actionID := argString(args, "action_id")
			if pid == "" || actionID == "" {
				return nil, errors.New("请提供 plugin_id 和 action_id")
			}
			inst, err := s.findEnabledPlugin(ctx, pid)
			if err != nil {
				return nil, err
			}
			allowed := false
			if actionID == "__run_cron__" && inst.Manifest.HasCapability(plugins.CapCron) {
				allowed = true
			} else if actionID == "__test_notify__" && inst.Manifest.HasCapability(plugins.CapNotify) {
				allowed = true
			} else if inst.Manifest.HasCapability(plugins.CapAction) {
				for _, act := range inst.Manifest.Actions {
					if act.ID == actionID {
						allowed = true
						break
					}
				}
			}
			if !allowed {
				return nil, fmt.Errorf("插件「%s」未声明动作 %q", inst.Manifest.Name, actionID)
			}
			var payload map[string]any
			if raw, ok := args["payload"].(map[string]any); ok {
				payload = raw
			}
			res, err := s.svc.ExecutePluginAction(ctx, pid, actionID, payload)
			if err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("执行插件「%s」动作 %s", inst.Manifest.Name, actionID))
			return res, nil
		},
	})
}

func (s *Server) findEnabledPlugin(ctx context.Context, pluginID string) (plugins.InstalledPlugin, error) {
	list, err := s.svc.ListInstalledPlugins(ctx, false)
	if err != nil {
		return plugins.InstalledPlugin{}, err
	}
	for _, p := range list {
		if p.ID == pluginID {
			if !p.Enabled {
				return plugins.InstalledPlugin{}, fmt.Errorf("插件「%s」(%s) 当前未启用", p.Manifest.Name, pluginID)
			}
			return p, nil
		}
	}
	return plugins.InstalledPlugin{}, fmt.Errorf("未找到已安装插件 %q", pluginID)
}
