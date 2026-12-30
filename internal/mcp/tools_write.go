package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) registerWriteTools() {
	stdWrite := &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false}
	stdIdem := &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	fullDestructive := &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: true, IdempotentHint: false, OpenWorldHint: true}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_add_custom_rules",
			Description: "原子批量添加自定义前置规则（不会覆盖已有规则）。自动校验规则语法与目标策略组、去重、mihomo -t 预检、保存回滚快照并热重载生效。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"rules"},
				"properties": map[string]any{
					"rules": map[string]any{
						"type":        "array",
						"description": "要添加的规则数组",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"type", "target"},
							"properties": map[string]any{
								"type":       map[string]any{"type": "string", "description": "规则类型：DOMAIN-SUFFIX / DOMAIN / DOMAIN-KEYWORD / IP-CIDR / IP-CIDR6 / SRC-IP-CIDR / GEOSITE / GEOIP / DST-PORT / PROCESS-NAME"},
								"payload":    map[string]any{"type": "string", "description": "匹配值，例如 m-team.cc、192.168.1.50/32、openai"},
								"target":     map[string]any{"type": "string", "description": "目标策略组或内置动作（DIRECT / REJECT / REJECT-DROP 或真实策略组名）"},
								"no_resolve": map[string]any{"type": "boolean", "description": "IP 类规则是否附加 no-resolve（默认 false）"},
								"comment":    map[string]any{"type": "string", "description": "可选中文备注，例如 PT站点直连"},
							},
						},
					},
					"position": map[string]any{
						"type":        "string",
						"enum":        []string{"top", "bottom"},
						"description": "插入到前置规则列表顶部（top，优先级最高，默认）还是底部（bottom）",
					},
					"overwrite_existing": map[string]any{
						"type":        "boolean",
						"description": "遇到相同 type+payload 的既有规则时是否覆盖更新目标（默认 true）",
					},
					"dry_run": map[string]any{
						"type":        "boolean",
						"description": "为 true 时仅编译并执行 mihomo -t 预检，不写入磁盘",
					},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			rawRules, ok := args["rules"].([]any)
			if !ok || len(rawRules) == 0 {
				return nil, errors.New("rules 必须是非空数组")
			}
			rules := make([]config.CustomRule, 0, len(rawRules))
			for idx, item := range rawRules {
				m, ok := item.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("rules[%d] 必须是对象", idx)
				}
				rules = append(rules, config.CustomRule{
					Type:      argString(m, "type"),
					Payload:   argString(m, "payload"),
					Target:    argString(m, "target"),
					NoResolve: argBool(m, "no_resolve", false),
					Comment:   argString(m, "comment"),
				})
			}
			pos := argString(args, "position")
			overwrite := argBool(args, "overwrite_existing", true)
			dryRun := argBool(args, "dry_run", false)
			return s.svc.AddCustomRules(ctx, rules, pos, overwrite, dryRun)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_manage_custom_rules",
			Description: "按规则 id 或 payload 精准删除、启用或停用指定自定义前置规则，不影响其他规则。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ids":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "规则 ID 列表（来自 glash_list_rules）"},
					"payloads": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "按 payload 匹配规则（不区分大小写）"},
					"action":   map[string]any{"type": "string", "enum": []string{"remove", "enable", "disable"}, "description": "操作类型：remove（删除，默认）/ enable（启用）/ disable（停用）"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			return s.svc.MutateCustomRules(ctx, argStringSlice(args, "ids"), argStringSlice(args, "payloads"), argString(args, "action"))
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_bind_ruleset",
			Description: "原子挂载（或更新）一条外部规则集（自动生成 rule-provider 并置顶 RULE-SET）。挂载前请优先用 glash_browse_rulesets 查到真实 URL。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name", "url", "target"},
				"properties": map[string]any{
					"name":       map[string]any{"type": "string", "description": "规则集唯一英文标识名，如 mcx_openai、bm7_PT"},
					"url":        map[string]any{"type": "string", "description": "规则集 http/https 下载链接（优先 .mrs 格式）"},
					"target":     map[string]any{"type": "string", "description": "命中后的目标策略组或 DIRECT / REJECT / REJECT-DROP"},
					"behavior":   map[string]any{"type": "string", "enum": []string{"domain", "ipcidr", "classical"}, "description": "规则集行为类型（默认 classical；MetaCubeX geosite 为 domain、geoip 为 ipcidr）"},
					"format":     map[string]any{"type": "string", "enum": []string{"mrs", "yaml", "text"}, "description": "格式（留空时按后缀自动推断）"},
					"source":     map[string]any{"type": "string", "description": "来源标识（metacubex / blackmatrix7 / loyalsoldier / custom）"},
					"no_resolve": map[string]any{"type": "boolean", "description": "IP 类规则集是否启用 no-resolve"},
					"interval":   map[string]any{"type": "integer", "description": "自动更新秒数（默认 86400）"},
					"comment":    map[string]any{"type": "string", "description": "可选中文备注"},
					"dry_run":    map[string]any{"type": "boolean", "description": "为 true 时仅编译并执行 mihomo -t 预检，不落盘"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			binding := config.RuleSetBinding{
				Name:      argString(args, "name"),
				URL:       argString(args, "url"),
				Target:    argString(args, "target"),
				Behavior:  argString(args, "behavior"),
				Format:    argString(args, "format"),
				Source:    argString(args, "source"),
				NoResolve: argBool(args, "no_resolve", false),
				Interval:  argInt(args, "interval", 86400),
				Comment:   argString(args, "comment"),
			}
			dryRun := argBool(args, "dry_run", false)
			return s.svc.BindRuleSet(ctx, binding, dryRun)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_manage_ruleset",
			Description: "按 ID 或名称删除、启用或停用已挂载的外部规则集绑定。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id_or_name"},
				"properties": map[string]any{
					"id_or_name": map[string]any{"type": "string", "description": "规则集的 id 或 name"},
					"action":     map[string]any{"type": "string", "enum": []string{"remove", "enable", "disable"}, "description": "remove（删除，默认）/ enable / disable"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			return s.svc.MutateRuleSet(ctx, argString(args, "id_or_name"), argString(args, "action"))
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_select_proxy",
			Description: "立即切换指定策略组当前选中的代理节点。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"group", "node"},
				"properties": map[string]any{
					"group": map[string]any{"type": "string", "description": "策略组名"},
					"node":  map[string]any{"type": "string", "description": "候选节点名（需在该策略组候选列表中）"},
				},
			},
			Annotations: stdIdem,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: false, // runtime switch in Mihomo works even if config dir is readonly
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			group := argString(args, "group")
			node := argString(args, "node")
			if err := s.svc.SelectMihomoProxy(ctx, group, node); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "group": group, "selected": node}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_set_device_routing",
			Description: "为指定局域网设备 IP 设置备注并一键绑定专属出口策略组（将 target 留空可取消该设备专属分流）。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"ip"},
				"properties": map[string]any{
					"ip":     map[string]any{"type": "string", "description": "局域网设备 IP，例如 192.168.1.50"},
					"name":   map[string]any{"type": "string", "description": "设备名称，例如 客厅AppleTV、NAS"},
					"note":   map[string]any{"type": "string", "description": "可选备注"},
					"target": map[string]any{"type": "string", "description": "绑定的出口策略组或 DIRECT；留空表示取消设备专属分流"},
				},
			},
			Annotations: stdIdem,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			dev := config.DeviceAlias{
				IP:     argString(args, "ip"),
				Name:   argString(args, "name"),
				Note:   argString(args, "note"),
				Target: argString(args, "target"),
			}
			items, err := s.svc.UpsertDevice(ctx, dev)
			if err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("更新设备分流 %s (%s) -> %q", dev.IP, dev.Name, dev.Target))
			return map[string]any{"ok": true, "device": dev, "totalDevices": len(items)}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_refresh_profile",
			Description: "立即刷新当前激活订阅或指定 ID 的订阅配置，并自动编译校验热重载。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"profile_id": map[string]any{"type": "string", "description": "可选：配置源 ID，留空则刷新当前激活配置"},
					"strategy":   map[string]any{"type": "string", "enum": []string{"auto", "direct", "local", "external"}, "description": "可选：拉取策略，默认沿用配置源自身设置"},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true},
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		timeout:       longToolTimeout,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			pid := argString(args, "profile_id")
			if pid == "" {
				st, err := s.svc.Store().LoadProfiles()
				if err != nil {
					return nil, err
				}
				if st.ActiveID == "" {
					return nil, errors.New("当前没有激活的配置源")
				}
				pid = st.ActiveID
			}
			strategy := config.ProxyStrategy(argString(args, "strategy"))
			if err := s.svc.RefreshProfile(ctx, pid, strategy); err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("刷新订阅配置源 %s 成功", pid))
			return map[string]any{"ok": true, "profileId": pid}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_rollback_snapshot",
			Description: "一键回滚运行配置与控制面规则/设置到指定快照 ID（可先调用 glash_list_snapshots 获取 ID）。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"snapshot_id"},
				"properties": map[string]any{
					"snapshot_id": map[string]any{"type": "string", "description": "快照 ID"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			sid := argString(args, "snapshot_id")
			if sid == "" {
				return nil, errors.New("请提供 snapshot_id")
			}
			if err := s.svc.RollbackSnapshot(ctx, sid); err != nil {
				return nil, err
			}
			s.svc.AuditMCP("warn", fmt.Sprintf("通过 MCP 回滚快照 %s", sid))
			return map[string]any{"ok": true, "rolledBackTo": sid}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_run_autoswitch",
			Description: "执行指定智能选路策略（延迟+IP风控评分）。默认 dry_run=true 仅试跑评估不切换，传 dry_run=false 时按策略评分切换最优节点。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"policy_id"},
				"properties": map[string]any{
					"policy_id": map[string]any{"type": "string", "description": "智能选路策略 ID（来自 glash_autoswitch_status）"},
					"dry_run":   map[string]any{"type": "boolean", "description": "默认 true（仅评分预览不切换）；传 false 时真正执行切换"},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true},
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: false,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			pid := argString(args, "policy_id")
			if pid == "" {
				return nil, errors.New("请提供 policy_id")
			}
			dryRun := argBool(args, "dry_run", true)
			res, err := s.svc.RunAutoSwitchPolicy(ctx, pid, dryRun)
			if err != nil {
				return nil, err
			}
			if !dryRun {
				s.svc.AuditMCP("info", fmt.Sprintf("触发智能选路策略 %s", pid))
			}
			return res, nil
		},
	})

	// Full-tier high-privilege maintenance tools
	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_set_proxy_mode",
			Description: "[完全控制] 切换 Mihomo 全局代理模式（rule 规则分流 / global 全局代理 / direct 全局直连），持久化并通过零断流 PATCH 生效。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"mode"},
				"properties": map[string]any{
					"mode": map[string]any{"type": "string", "enum": []string{"rule", "global", "direct"}, "description": "目标代理模式"},
				},
			},
			Annotations: &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: true, IdempotentHint: true, OpenWorldHint: false},
		},
		requiredTier:  config.MCPAccessFull,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			mode := strings.ToLower(argString(args, "mode"))
			if err := s.svc.SetGeneralMode(ctx, mode); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "mode": mode}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_restart_core",
			Description: "[完全控制] 重启本机 Mihomo 内核进程（会短暂中断当前活跃连接）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: fullDestructive,
		},
		requiredTier:  config.MCPAccessFull,
		requiresWrite: false,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			if err := s.svc.RestartMihomo(ctx); err != nil {
				return nil, err
			}
			s.svc.AuditMCP("warn", "通过 MCP 重启 Mihomo 内核")
			return map[string]any{"ok": true, "mihomo": s.svc.Supervisor().Status()}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_update_geodata",
			Description: "[完全控制] 在线拉取更新 GeoIP / GeoSite / Country.mmdb 地理规则库并热重载。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: fullDestructive,
		},
		requiredTier:  config.MCPAccessFull,
		requiresWrite: true,
		timeout:       longToolTimeout,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			if err := s.svc.UpdateGeodata(ctx); err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", "通过 MCP 更新 GeoData 规则库完成")
			return map[string]any{"ok": true}, nil
		},
	})
}
