package mcp

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

func (s *Server) registerReadNetTools() {
	ro := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	roNet := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_query_dns",
			Description: "通过 Mihomo 内部 /dns/query 执行实时 DNS 解析，排查 Fake-IP、DNS 污染、解析失败或分流 DNS 策略问题。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name": map[string]any{"type": "string", "description": "要查询的域名，如 api.openai.com"},
					"type": map[string]any{"type": "string", "description": "记录类型（A / AAAA / CNAME / TXT / HTTPS，默认 A）"},
				},
			},
			Annotations: roNet,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			name := argString(args, "name")
			qtype := argString(args, "type")
			if qtype == "" {
				qtype = "A"
			}
			return s.svc.QueryDNS(ctx, name, qtype)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_probe_network",
			Description: "执行综合网络体检：支持连通性探测（connectivity）、直连与代理出口 IP 对比（egress）、以及出口 IP 纯净度/风控评分（purity，专治 AI 403/降智）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"checks": map[string]any{
						"type":        "array",
						"items":       map[string]any{"type": "string", "enum": []string{"connectivity", "egress", "purity"}},
						"description": "要执行的探测项列表，默认 [\"connectivity\", \"egress\"]；查 AI 账号风控可加入 \"purity\"",
					},
					"ip":    map[string]any{"type": "string", "description": "可选：purity 探测指定 IP（留空则测当前代理出口 IP）"},
					"force": map[string]any{"type": "boolean", "description": "是否绕过缓存强制重新探测（默认 false）"},
				},
			},
			Annotations: roNet,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			checks := argStringSlice(args, "checks")
			if len(checks) == 0 {
				checks = []string{"connectivity", "egress"}
			}
			force := argBool(args, "force", false)
			ip := argString(args, "ip")

			// Deduplicate checks so duplicate input cannot fan out extra goroutines.
			seen := make(map[string]bool, 3)
			out := map[string]any{}
			var mu sync.Mutex
			var wg sync.WaitGroup
			for _, rawChk := range checks {
				chk := strings.ToLower(strings.TrimSpace(rawChk))
				if seen[chk] {
					continue
				}
				switch chk {
				case "connectivity":
					seen[chk] = true
					wg.Add(1)
					go func() {
						defer wg.Done()
						rep := s.svc.ProbeConnectivity(ctx, force)
						mu.Lock()
						out["connectivity"] = rep
						mu.Unlock()
					}()
				case "egress":
					seen[chk] = true
					wg.Add(1)
					go func() {
						defer wg.Done()
						rep := s.svc.ProbeEgress(ctx, force)
						mu.Lock()
						out["egress"] = rep
						mu.Unlock()
					}()
				case "purity":
					seen[chk] = true
					wg.Add(1)
					go func() {
						defer wg.Done()
						rep := s.svc.ProbePurity(ctx, ip, force)
						mu.Lock()
						out["purity"] = rep
						mu.Unlock()
					}()
				}
			}
			wg.Wait()
			return out, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_connections",
			Description: "查看 Mihomo 当前实时活跃连接，支持按域名、来源设备 IP、命中规则或出口链路过滤，按流量排序返回精简列表。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host":      map[string]any{"type": "string", "description": "按目标域名或目标 IP 关键词过滤"},
					"source_ip": map[string]any{"type": "string", "description": "按局域网来源设备 IP 过滤"},
					"rule":      map[string]any{"type": "string", "description": "按命中规则或规则负载关键词过滤"},
					"chain":     map[string]any{"type": "string", "description": "按出口链路/策略组/节点名关键词过滤"},
					"limit":     map[string]any{"type": "integer", "description": "返回条数上限（默认 30，最大 100）"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			snap, err := s.svc.GetMihomoConnections(ctx)
			if err != nil {
				return nil, err
			}
			hostQ := strings.ToLower(argString(args, "host"))
			srcQ := strings.ToLower(argString(args, "source_ip"))
			ruleQ := strings.ToLower(argString(args, "rule"))
			chainQ := strings.ToLower(argString(args, "chain"))
			limit := clampInt(argInt(args, "limit", 30), 1, 100)

			filtered := make([]mihomo.ConnectionItem, 0, len(snap.Connections))
			for _, c := range snap.Connections {
				if hostQ != "" && !strings.Contains(strings.ToLower(c.Metadata.Host), hostQ) && !strings.Contains(strings.ToLower(c.Metadata.DestinationIP), hostQ) {
					continue
				}
				if srcQ != "" && !strings.Contains(strings.ToLower(c.Metadata.SourceIP), srcQ) {
					continue
				}
				if ruleQ != "" && !strings.Contains(strings.ToLower(c.Rule+" "+c.RulePayload), ruleQ) {
					continue
				}
				if chainQ != "" && !strings.Contains(strings.ToLower(strings.Join(c.Chains, " -> ")), chainQ) {
					continue
				}
				filtered = append(filtered, c)
			}
			sort.Slice(filtered, func(i, j int) bool {
				return (filtered[i].Download + filtered[i].Upload) > (filtered[j].Download + filtered[j].Upload)
			})
			totalMatched := len(filtered)
			if len(filtered) > limit {
				filtered = filtered[:limit]
			}
			type connRow struct {
				Host        string   `json:"host,omitempty"`
				DestIP      string   `json:"destIp,omitempty"`
				DestPort    string   `json:"destPort,omitempty"`
				Network     string   `json:"network,omitempty"`
				SourceIP    string   `json:"sourceIp,omitempty"`
				Rule        string   `json:"rule"`
				RulePayload string   `json:"rulePayload,omitempty"`
				Chains      []string `json:"chains"`
				Upload      int64    `json:"uploadBytes"`
				Download    int64    `json:"downloadBytes"`
			}
			rows := make([]connRow, 0, len(filtered))
			for _, c := range filtered {
				rows = append(rows, connRow{
					Host:        c.Metadata.Host,
					DestIP:      c.Metadata.DestinationIP,
					DestPort:    c.Metadata.DestinationPort,
					Network:     c.Metadata.Network,
					SourceIP:    c.Metadata.SourceIP,
					Rule:        c.Rule,
					RulePayload: c.RulePayload,
					Chains:      c.Chains,
					Upload:      c.Upload,
					Download:    c.Download,
				})
			}
			return map[string]any{
				"totalActive":   len(snap.Connections),
				"totalMatched":  totalMatched,
				"returned":      len(rows),
				"uploadTotal":   snap.UploadTotal,
				"downloadTotal": snap.DownloadTotal,
				"connections":   rows,
			}, nil
		},
	})
}
