package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) registerReadCoreTools() {
	ro := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	roNet := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_get_overview",
			Description: "获取 Glash 运行总览：版本、模式、Mihomo 内核状态与变体、监听端口、当前激活订阅摘要（URL 已脱敏）以及 TUN/GeoData/网关自检报告。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			return s.buildRedactedOverview(), nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_groups",
			Description: "列出当前全部策略组（类型、当前选中节点、成员总数与前 N 个候选成员预览），添加规则或切节点前应先调用本工具确认准确组名。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"member_preview_limit": map[string]any{
						"type":        "integer",
						"description": "每个策略组最多展示多少个候选成员预览（默认 12，最大 50）",
					},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			previewLimit := clampInt(argInt(args, "member_preview_limit", 12), 0, 50)
			return s.buildGroupsSummary(ctx, previewLimit)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_proxies",
			Description: "按策略组或关键词过滤查询代理节点（精简返回避免上下文膨胀），返回节点名、协议类型、存活状态。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"group": map[string]any{"type": "string", "description": "可选：只查看指定策略组内的成员节点"},
					"query": map[string]any{"type": "string", "description": "可选：按节点名称关键词（不区分大小写）过滤，如 香港、日本、家宽、0.2x"},
					"limit": map[string]any{"type": "integer", "description": "返回条数上限（默认 50，最大 150）"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			group := argString(args, "group")
			query := strings.ToLower(argString(args, "query"))
			limit := clampInt(argInt(args, "limit", 50), 1, 150)

			type proxyRow struct {
				Name  string `json:"name"`
				Type  string `json:"type"`
				Alive *bool  `json:"alive,omitempty"`
				Now   string `json:"now,omitempty"`
			}

			live, liveErr := s.svc.GetMihomoProxies(ctx)
			rows := make([]proxyRow, 0)
			if liveErr == nil && len(live) > 0 {
				var names []string
				if group != "" {
					g, ok := live[group]
					if !ok {
						return nil, fmt.Errorf("未找到策略组 %q", group)
					}
					names = append([]string(nil), g.All...)
				} else {
					for name, info := range live {
						if len(info.All) > 0 || name == "GLOBAL" || name == "DIRECT" || name == "REJECT" || name == "REJECT-DROP" || name == "PASS" || name == "COMPATIBLE" {
							continue
						}
						names = append(names, name)
					}
					sort.Strings(names)
				}
				for _, name := range names {
					if query != "" && !strings.Contains(strings.ToLower(name), query) {
						continue
					}
					info, ok := live[name]
					if !ok {
						rows = append(rows, proxyRow{Name: name, Type: "unknown"})
						continue
					}
					alive := info.Alive
					rows = append(rows, proxyRow{
						Name:  info.Name,
						Type:  info.Type,
						Alive: &alive,
						Now:   info.Now,
					})
				}
			} else {
				inv, err := s.svc.GetInventory()
				if err != nil {
					return nil, err
				}
				allowed := map[string]bool{}
				if group != "" {
					found := false
					for _, g := range inv.Groups {
						if g.Name == group {
							found = true
							for _, m := range g.Proxies {
								allowed[m] = true
							}
							break
						}
					}
					if !found {
						return nil, fmt.Errorf("未找到策略组 %q", group)
					}
				}
				for _, p := range inv.Proxies {
					if group != "" && !allowed[p.Name] {
						continue
					}
					if query != "" && !strings.Contains(strings.ToLower(p.Name), query) {
						continue
					}
					rows = append(rows, proxyRow{Name: p.Name, Type: p.Type})
				}
			}

			total := len(rows)
			truncated := false
			if len(rows) > limit {
				rows = rows[:limit]
				truncated = true
			}
			return map[string]any{
				"group":     group,
				"query":     query,
				"total":     total,
				"returned":  len(rows),
				"truncated": truncated,
				"items":     rows,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_test_proxy_delay",
			Description: "对单个节点或指定策略组内的候选节点执行实时延迟测速并按延迟从低到高排序（保护路由器，批量最多测 15 个节点）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":       map[string]any{"type": "string", "description": "待测速的单个节点或策略组名（与 group 二选一）"},
					"group":      map[string]any{"type": "string", "description": "批量测速指定策略组内的候选节点（可配合 query 筛选）"},
					"query":      map[string]any{"type": "string", "description": "配合 group 使用，仅测名称包含该关键词的节点"},
					"limit":      map[string]any{"type": "integer", "description": "批量测速节点上限（默认 10，最大 15）"},
					"test_url":   map[string]any{"type": "string", "description": "可选测速 URL，默认 https://www.gstatic.com/generate_204"},
					"timeout_ms": map[string]any{"type": "integer", "description": "超时毫秒数（默认 5000，范围 1000-15000）"},
				},
			},
			Annotations: roNet,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			name := argString(args, "name")
			group := argString(args, "group")
			query := strings.ToLower(argString(args, "query"))
			testURL := argString(args, "test_url")
			timeoutMs := clampInt(argInt(args, "timeout_ms", 5000), 1000, 15000)
			limit := clampInt(argInt(args, "limit", 10), 1, 15)

			if name == "" && group == "" {
				return nil, errors.New("请提供 name（单节点）或 group（策略组批量测速）")
			}

			if name != "" && group == "" {
				delay, err := s.svc.TestMihomoProxyDelay(ctx, name, testURL, timeoutMs)
				if err != nil {
					return map[string]any{"name": name, "reachable": false, "error": err.Error()}, nil
				}
				return map[string]any{"name": name, "reachable": true, "delayMs": delay}, nil
			}

			live, err := s.svc.GetMihomoProxies(ctx)
			if err != nil {
				return nil, err
			}
			g, ok := live[group]
			if !ok {
				return nil, fmt.Errorf("未找到策略组 %q", group)
			}
			targets := make([]string, 0, limit)
			for _, member := range g.All {
				if member == "DIRECT" || member == "REJECT" || member == "REJECT-DROP" || member == "PASS" {
					continue
				}
				if query != "" && !strings.Contains(strings.ToLower(member), query) {
					continue
				}
				targets = append(targets, member)
				if len(targets) >= limit {
					break
				}
			}
			if len(targets) == 0 {
				return map[string]any{"group": group, "results": []any{}, "note": "策略组内未匹配到可测速节点"}, nil
			}

			type delayItem struct {
				Name      string `json:"name"`
				Reachable bool   `json:"reachable"`
				DelayMs   int    `json:"delayMs,omitempty"`
				Error     string `json:"error,omitempty"`
			}
			results := make([]delayItem, len(targets))
			sem := make(chan struct{}, 5)
			var wg sync.WaitGroup
			for i, tName := range targets {
				wg.Add(1)
				go func(idx int, node string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					d, dErr := s.svc.TestMihomoProxyDelay(ctx, node, testURL, timeoutMs)
					if dErr != nil {
						results[idx] = delayItem{Name: node, Reachable: false, Error: dErr.Error()}
					} else {
						results[idx] = delayItem{Name: node, Reachable: true, DelayMs: d}
					}
				}(i, tName)
			}
			wg.Wait()

			sort.Slice(results, func(i, j int) bool {
				if results[i].Reachable != results[j].Reachable {
					return results[i].Reachable
				}
				if results[i].Reachable {
					return results[i].DelayMs < results[j].DelayMs
				}
				return results[i].Name < results[j].Name
			})
			return map[string]any{
				"group":        group,
				"current":      g.Now,
				"testedCount":  len(results),
				"totalMembers": len(g.All),
				"results":      results,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_profiles",
			Description: "列出所有订阅/本地/多源融合配置源的元信息（订阅链接已脱敏，含流量余量、到期时间、覆写模式和最近同步状态）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			st, err := s.svc.Store().LoadProfiles()
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(st.Items))
			for _, p := range st.Items {
				items = append(items, redactProfileSummary(p, p.ID == st.ActiveID))
			}
			return map[string]any{"activeId": st.ActiveID, "items": items}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_snapshots",
			Description: "列出可一键回滚的配置快照（包含运行配置与控制面规则/设置状态，按时间倒序）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			items, err := s.svc.Store().ListSnapshots()
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_devices",
			Description: "查看已备注的局域网设备列表（含单设备快捷分流目标）以及近期流量 Top 设备统计。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			devices, err := s.svc.ListDevices()
			if err != nil {
				return nil, err
			}
			tel := s.svc.GetTelemetry()
			topClients := tel.TopClients
			if len(topClients) > 20 {
				topClients = topClients[:20]
			}
			return map[string]any{
				"devices":       devices,
				"topClients":    topClients,
				"totalUpload":   tel.TotalUpload,
				"totalDownload": tel.TotalDownload,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_events",
			Description: "查看 Glash 近期系统事件与审计日志（支持按 category 过滤，如 mcp、overrides、bootstrap、autoswitch、plugins），便于排障与追溯变更。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"category": map[string]any{"type": "string", "description": "可选：按事件分类过滤"},
					"limit":    map[string]any{"type": "integer", "description": "返回条数上限（默认 30，最大 100）"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			cat := strings.ToLower(argString(args, "category"))
			limit := clampInt(argInt(args, "limit", 30), 1, 100)
			all := s.svc.Audit().List(200)
			items := make([]any, 0, limit)
			for _, evt := range all {
				if cat != "" && strings.ToLower(evt.Category) != cat {
					continue
				}
				items = append(items, evt)
				if len(items) >= limit {
					break
				}
			}
			return map[string]any{"items": items}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_autoswitch_status",
			Description: "查看延迟+IP风控智能选路（AutoSwitch）的所有策略配置、当前状态与最近一次评分结果。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			return s.svc.GetAutoSwitchStatus()
		},
	})
}

func (s *Server) buildRedactedOverview() map[string]any {
	ov := s.svc.GetOverview()
	var activeSummary map[string]any
	if ov.ActiveProfile != nil {
		activeSummary = redactProfileSummary(*ov.ActiveProfile, true)
	}
	return map[string]any{
		"version":       ov.Version,
		"mode":          ov.Mode,
		"readOnly":      ov.ReadOnly,
		"initialized":   ov.Initialized,
		"activeProfile": activeSummary,
		"mihomo":        ov.Mihomo,
		"ports":         ov.Ports,
		"runtime":       ov.Runtime,
		"diagnostics":   ov.Diagnostics,
	}
}

func (s *Server) buildGroupsSummary(ctx context.Context, previewLimit int) (map[string]any, error) {
	type groupRow struct {
		Name          string   `json:"name"`
		Type          string   `json:"type"`
		Now           string   `json:"now,omitempty"`
		MemberCount   int      `json:"memberCount"`
		MemberPreview []string `json:"memberPreview,omitempty"`
	}

	live, liveErr := s.svc.GetMihomoProxies(ctx)
	inv, invErr := s.svc.GetInventory()

	rows := make([]groupRow, 0)
	seen := map[string]bool{}
	if invErr == nil {
		for _, g := range inv.Groups {
			members := g.Proxies
			now := ""
			if liveErr == nil {
				if lp, ok := live[g.Name]; ok {
					now = lp.Now
					if len(lp.All) > 0 {
						members = lp.All
					}
				}
			}
			preview := members
			if len(preview) > previewLimit {
				preview = preview[:previewLimit]
			}
			rows = append(rows, groupRow{
				Name:          g.Name,
				Type:          g.Type,
				Now:           now,
				MemberCount:   len(members),
				MemberPreview: preview,
			})
			seen[g.Name] = true
		}
	}
	if liveErr == nil {
		for _, name := range sortedMapKeys(live) {
			if seen[name] || name == "GLOBAL" {
				continue
			}
			info := live[name]
			if len(info.All) == 0 {
				continue
			}
			preview := info.All
			if len(preview) > previewLimit {
				preview = preview[:previewLimit]
			}
			rows = append(rows, groupRow{
				Name:          info.Name,
				Type:          info.Type,
				Now:           info.Now,
				MemberCount:   len(info.All),
				MemberPreview: preview,
			})
		}
	}
	return map[string]any{
		"builtinTargets": []string{"DIRECT", "REJECT", "REJECT-DROP"},
		"groupCount":     len(rows),
		"groups":         rows,
	}, nil
}

func redactProfileSummary(p config.Profile, active bool) map[string]any {
	m := map[string]any{
		"id":           p.ID,
		"name":         p.Name,
		"type":         p.Type,
		"active":       active,
		"nodeCount":    p.NodeCount,
		"overrideMode": p.OverrideMode,
		"lastStatus":   p.LastStatus,
		"lastError":    p.LastError,
		"sizeBytes":    p.SizeBytes,
	}
	if p.URL != "" {
		m["url"] = redactURL(p.URL)
	}
	if !p.UpdatedAt.IsZero() {
		m["updatedAt"] = p.UpdatedAt
	}
	if p.UserInfo != nil {
		m["userInfo"] = p.UserInfo
	}
	if p.Cron != "" {
		m["cron"] = p.Cron
	}
	return m
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
