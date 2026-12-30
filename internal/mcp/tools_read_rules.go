package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/rulesets"
)

func (s *Server) registerReadRuleTools() {
	ro := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	roNet := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: true}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_list_rules",
			Description: "查看当前生效覆写作用域下的全部自定义前置规则（PrependRules）与已挂载的外部规则集（RuleSets）。",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, _ map[string]any) (any, error) {
			return s.buildRulesSummary(), nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_browse_rulesets",
			Description: "检索 Glash 内置开源规则库（curated 精选、metacubex 官方 .mrs、blackmatrix7 应用库、loyalsoldier 经典集），获取真实可用的规则集名称、格式与 URL。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"source": map[string]any{
						"type":        "string",
						"enum":        []string{"curated", "metacubex", "blackmatrix7", "loyalsoldier"},
						"description": "规则源（默认 curated；检索全量库可用 metacubex 或 blackmatrix7）",
					},
					"query": map[string]any{
						"type":        "string",
						"description": "搜索关键词（如 openai、pt、private-tracker、ad、bilibili、emby、netflix、telegram、cn）",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "返回数量上限（默认 25，最大 60）",
					},
					"refresh": map[string]any{
						"type":        "boolean",
						"description": "是否强制刷新远端索引缓存（默认 false）",
					},
				},
			},
			Annotations: roNet,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			source := argString(args, "source")
			if source == "" {
				source = "curated"
			}
			query := argString(args, "query")
			limit := clampInt(argInt(args, "limit", 25), 1, 60)
			refresh := argBool(args, "refresh", false)
			res, err := s.svc.BrowseRuleSets(ctx, source, query, refresh, limit)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"sources": rulesets.Sources(),
				"result":  res,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_preview_ruleset",
			Description: "预览外部规则集 URL 的前若干行明文内容，确认规则条目符合预期后再挂载。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"url"},
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "规则集预览链接（优先传 browse_rulesets 返回的 previewUrl 或 url）"},
				},
			},
			Annotations: roNet,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			rawURL := argString(args, "url")
			if rawURL == "" {
				return nil, errors.New("请提供 url")
			}
			content, totalLines, err := s.svc.PreviewRuleSet(ctx, rawURL)
			if err != nil {
				return nil, err
			}
			lines := strings.Split(content, "\n")
			if len(lines) > 60 {
				content = strings.Join(lines[:60], "\n") + fmt.Sprintf("\n... (已截断，共 %d 行)", totalLines)
			}
			return map[string]any{
				"url":        rawURL,
				"totalLines": totalLines,
				"preview":    content,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_search_rule_providers",
			Description: "穿透搜索当前运行配置中所有已挂载 rule-providers 内的规则条目，检查某个域名或 IP 是否已被现有规则集覆盖。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"query"},
				"properties": map[string]any{
					"query":       map[string]any{"type": "string", "description": "要搜索的域名、关键词或 IP"},
					"max_samples": map[string]any{"type": "integer", "description": "每个规则集最多返回几条样例（默认 5，最大 15）"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			q := argString(args, "query")
			if q == "" {
				return nil, errors.New("请提供搜索关键词 query")
			}
			samples := clampInt(argInt(args, "max_samples", 5), 1, 15)
			return s.svc.SearchRuleProviders(ctx, q, samples)
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_simulate_rule_match",
			Description: "规则命中模拟实验室：输入目标域名/IP/端口/来源设备 IP，精准模拟当前运行配置会命中第几条规则（支持穿透 RULE-SET）以及最终路由目标。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host":     map[string]any{"type": "string", "description": "目标域名，如 claude.ai、m-team.cc"},
					"ip":       map[string]any{"type": "string", "description": "可选：目标 IP"},
					"port":     map[string]any{"type": "integer", "description": "可选：目标端口，如 443"},
					"src_port": map[string]any{"type": "integer", "description": "可选：源端口，如 6881"},
					"src_ip":   map[string]any{"type": "string", "description": "可选：局域网来源设备 IP"},
					"process":  map[string]any{"type": "string", "description": "可选：进程名"},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			in := compiler.RuleMatchInput{
				Host:    argString(args, "host"),
				IP:      argString(args, "ip"),
				Port:    argInt(args, "port", 0),
				SrcPort: argInt(args, "src_port", 0),
				SrcIP:   argString(args, "src_ip"),
				Process: argString(args, "process"),
			}
			if in.Host == "" && in.IP == "" && in.SrcIP == "" && in.Port == 0 && in.SrcPort == 0 && in.Process == "" {
				return nil, errors.New("请至少提供 host、ip、src_ip、port、src_port 或 process 之一")
			}
			return s.svc.SimulateRuleMatch(ctx, in)
		},
	})
}

func (s *Server) buildRulesSummary() map[string]any {
	scopeID, overrideMode, ov := s.svc.ActiveOverrideScopeInfo()
	scope := "global"
	if scopeID != "" {
		scope = "isolated:" + scopeID
	}
	return map[string]any{
		"scope":        scope,
		"overrideMode": overrideMode,
		"prependRules": ov.PrependRules,
		"ruleSets":     ov.RuleSets,
		"hasYamlPatch": strings.TrimSpace(ov.YAMLOverride) != "",
		"scriptActive": ov.ScriptEnabled && strings.TrimSpace(ov.Script) != "",
	}
}
