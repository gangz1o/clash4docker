package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (s *Server) registerResourcesAndPrompts() {
	s.resources = []ResourceDef{
		{
			URI:         "glash://overview",
			Name:        "Glash 运行总览",
			Description: "当前 Mihomo 运行状态、端口、脱敏订阅摘要与系统自检报告",
			MimeType:    "application/json",
		},
		{
			URI:         "glash://groups",
			Name:        "策略组概览",
			Description: "当前全部策略组名称、类型、当前选中节点与成员预览",
			MimeType:    "application/json",
		},
		{
			URI:         "glash://rules",
			Name:        "自定义规则与规则集",
			Description: "当前生效覆写作用域下的全部自定义前置规则和外部规则集绑定",
			MimeType:    "application/json",
		},
		{
			URI:         "glash://snapshots",
			Name:        "可回滚配置快照",
			Description: "最近保存的运行配置与控制面状态快照列表",
			MimeType:    "application/json",
		},
	}

	s.prompts = []PromptDef{
		{
			Name:        "diagnose_network",
			Description: "全链路网络排障医生：按标准流程排查断网、慢速、DNS/Fake-IP 异常、规则未命中或 AI 站点 403 问题",
			Arguments: []PromptArgument{
				{Name: "target", Description: "可选：出问题的域名或服务名（如 claude.ai、github.com）", Required: false},
				{Name: "symptom", Description: "可选：故障现象描述（如打不开、403、慢、走错地区）", Required: false},
			},
		},
		{
			Name:        "setup_beginner_rules",
			Description: "小白一键分流规则向导：基于当前策略组生成国内直连、去广告、AI 服务、流媒体等低内存高准确度规则集方案",
			Arguments: []PromptArgument{
				{Name: "needs", Description: "可选：你的日常使用需求（如 去广告、ChatGPT/Claude、流媒体、PT直连、Steam）", Required: false},
			},
		},
		{
			Name:        "route_pt_sites",
			Description: "PT 站点分流专项配置：安全分流 PT 站点与 Tracker（直连或指定低倍率/家宽节点），防止耗尽机场流量或因 IP 飘移触发风控",
			Arguments: []PromptArgument{
				{Name: "domains", Description: "PT 站点域名列表（逗号或空格分隔）", Required: true},
				{Name: "policy", Description: "期望走向（如 DIRECT 直连，或指定策略组/低倍率节点关键词）", Required: false},
			},
		},
		{
			Name:        "optimize_ai_routing",
			Description: "AI 平台防降智与出口纯净度排查：检测出口 IP 纯净度/风控分，确认 OpenAI/Claude/Gemini 规则命中与节点质量",
			Arguments: []PromptArgument{
				{Name: "service", Description: "可选：目标 AI 服务（OpenAI / Claude / Gemini）", Required: false},
			},
		},
	}
}

func (s *Server) handleResourcesRead(ctx context.Context, req rpcRequest) *rpcResponse {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, "resources/read requires uri")
		return &r
	}

	var data any
	var err error
	switch params.URI {
	case "glash://overview":
		data = s.buildRedactedOverview()
	case "glash://groups":
		data, err = s.buildGroupsSummary(ctx, 20)
	case "glash://rules":
		data = s.buildRulesSummary()
	case "glash://snapshots":
		items, sErr := s.svc.Store().ListSnapshots()
		if sErr != nil {
			err = sErr
		} else {
			data = map[string]any{"items": items}
		}
	default:
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, fmt.Sprintf("unknown resource uri: %s", params.URI))
		return &r
	}
	if err != nil {
		r := rpcErrorResponse(req.ID, errCodeInternalError, err.Error())
		return &r
	}
	raw, _ := json.MarshalIndent(data, "", "  ")
	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"contents": []ResourceContent{
				{
					URI:      params.URI,
					MimeType: "application/json",
					Text:     string(raw),
				},
			},
		},
	}
}

func (s *Server) handlePromptsGet(req rpcRequest) *rpcResponse {
	var params struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, "prompts/get requires name")
		return &r
	}

	args := params.Arguments
	var desc string
	var body string

	switch params.Name {
	case "diagnose_network":
		target := strings.TrimSpace(args["target"])
		symptom := strings.TrimSpace(args["symptom"])
		desc = "Glash 全链路网络排障流程"
		var sb strings.Builder
		sb.WriteString("请作为 Glash 网络诊断医生，严格按以下步骤实测排查，不要猜测：\n")
		sb.WriteString("1. 调用 `glash_get_overview` 检查 Mihomo 是否运行、运行模式、端口及系统自检提示；\n")
		sb.WriteString("2. 调用 `glash_probe_network`（checks: [\"connectivity\", \"egress\"]，如涉及 AI 服务 403/降智再包含 \"purity\"）核验国内外连通性与出口 IP；\n")
		if target != "" {
			sb.WriteString(fmt.Sprintf("3. 针对目标 `%s`，依次调用 `glash_query_dns`（查 DNS/Fake-IP 解析）、`glash_simulate_rule_match`（查命中哪条规则与目标策略组）、`glash_list_connections`（按 host 过滤看当前实际链路）；\n", target))
		} else {
			sb.WriteString("3. 如用户指定了具体域名或设备，调用 `glash_query_dns`、`glash_simulate_rule_match` 与 `glash_list_connections` 追踪实际路由；\n")
		}
		sb.WriteString("4. 调用 `glash_list_events` 查看近期错误/崩溃/切换记录；\n")
		sb.WriteString("5. 汇总「根因定位 + 关键证据 + 建议修复动作」，征得用户同意后再执行变更（变更前可先 dry_run）。")
		if symptom != "" {
			sb.WriteString("\n\n用户反馈现象：" + symptom)
		}
		body = sb.String()

	case "setup_beginner_rules":
		needs := strings.TrimSpace(args["needs"])
		desc = "小白一键分流规则方案生成"
		var sb strings.Builder
		sb.WriteString("请帮我为当前 Glash 实例规划并配置一套适合小白、低内存且维护省心的分流规则：\n")
		sb.WriteString("1. 先调用 `glash_list_groups` 和 `glash_list_rules`，了解我当前真实的策略组名称与已有规则，避免重复或写错目标组；\n")
		sb.WriteString("2. 调用 `glash_browse_rulesets`（优先 curated 和 metacubex 的 `.mrs` 二进制规则集）为所需分类查找真实可用的规则集；\n")
		sb.WriteString("3. 先向我展示清晰的规则方案清单（每个规则集名称、作用、走哪个策略组/DIRECT/REJECT），等我确认后再调用 `glash_bind_ruleset` / `glash_add_custom_rules` 落地；\n")
		sb.WriteString("4. 落地后挑选 2-3 个代表域名调用 `glash_simulate_rule_match` 验证生效结果。")
		if needs != "" {
			sb.WriteString("\n\n我的具体需求：" + needs)
		}
		body = sb.String()

	case "route_pt_sites":
		domains := strings.TrimSpace(args["domains"])
		policy := strings.TrimSpace(args["policy"])
		if policy == "" {
			policy = "DIRECT（直连）"
		}
		desc = "PT 站点分流专项配置"
		var sb strings.Builder
		sb.WriteString("请帮我安全配置以下 PT 站点的分流规则：\n")
		sb.WriteString(fmt.Sprintf("- 目标 PT 站点域名：%s\n", domains))
		sb.WriteString(fmt.Sprintf("- 期望策略：%s\n\n", policy))
		sb.WriteString("执行要求：\n")
		sb.WriteString("1. 先调用 `glash_list_groups` 和 `glash_list_rules` 核实目标策略组及是否已有相关规则；\n")
		sb.WriteString("2. 提醒我注意：PT 下载/做种数据流量强烈建议走 `DIRECT`（或独立低倍率固定出口），避免走随机/自动测速代理导致流量耗尽或汇报 IP 频繁变动触发站点风控；\n")
		sb.WriteString("3. 如需整库覆盖，先用 `glash_browse_rulesets` 查是否有现成 PT/PrivateTracker 规则集；针对明确域名使用 `glash_add_custom_rules` 批量添加 `DOMAIN-SUFFIX` 置顶规则（带中文备注 `PT分流`）；\n")
		sb.WriteString("4. 添加完成后用 `glash_simulate_rule_match` 抽查验证域名确实命中新规则。")
		body = sb.String()

	case "optimize_ai_routing":
		service := strings.TrimSpace(args["service"])
		if service == "" {
			service = "OpenAI / Claude / Gemini"
		}
		desc = "AI 服务防降智与纯净度优化"
		body = fmt.Sprintf(`请帮我检查并优化 %s 的分流与出口纯净度：
1. 调用 glash_list_groups 查看当前是否有专门的 AI 策略组及选中节点；
2. 对核心 AI 域名（如 api.openai.com、claude.ai、generativelanguage.googleapis.com）执行 glash_simulate_rule_match 与 glash_query_dns 确认没有误走直连或被污染；
3. 调用 glash_probe_network（checks: ["egress", "purity"]）评估当前代理出口 IP 的地区、ASN 与风控评分；
4. 如果配置了智能选路策略，调用 glash_autoswitch_status 查看风控选路状态；如已安装流媒体/AI 解锁插件，可调用 glash_list_plugins / glash_get_plugin_view 查看解锁报告；
5. 给出清晰的优化建议（如绑定 MetaCubeX AI 规则集、切换到高纯净度地区节点或固定单出口避免 IP 跳动）。`, service)

	default:
		r := rpcErrorResponse(req.ID, errCodeInvalidParams, fmt.Sprintf("unknown prompt: %s", params.Name))
		return &r
	}

	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"description": desc,
			"messages": []PromptMessage{
				{
					Role:    "user",
					Content: ContentBlock{Type: "text", Text: body},
				},
			},
		},
	}
}
