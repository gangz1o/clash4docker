package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Server) registerHomeTools() {
	ro := &ToolAnnotations{ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false}
	stdWrite := &ToolAnnotations{ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false}

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_get_home_gateway",
			Description: "查看 Glash 回家网关（类 Ponte）完整状态：已配置的回家入站列表（敏感密钥已脱敏）、Tailscale 探测与防冲突状态、轻量反向中继状态与检测到的局域网网段。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"refresh_public_ip": map[string]any{
						"type":        "boolean",
						"description": "是否主动探测当前公网 IPv4 / IPv6（默认 false）",
					},
				},
			},
			Annotations: ro,
		},
		requiredTier: config.MCPAccessReadOnly,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			refresh := argBool(args, "refresh_public_ip", false)
			st, err := s.svc.GetHomeGatewayStatus(ctx, refresh)
			if err != nil {
				return nil, err
			}
			// Redact sensitive credentials in MCP output so secrets do not leak into third-party LLM logs.
			redactedEndpoints := make([]map[string]any, 0, len(st.Config.Endpoints))
			for _, ep := range st.Config.Endpoints {
				redactedEndpoints = append(redactedEndpoints, map[string]any{
					"id":          ep.ID,
					"name":        ep.Name,
					"enabled":     ep.Enabled,
					"protocol":    ep.Protocol,
					"listen":      ep.EffectiveListen(),
					"port":        ep.Port,
					"routeMode":   ep.RouteMode,
					"targetGroup": ep.TargetGroup,
					"allowedLans": ep.AllowedLANs,
					"udp":         ep.UDP,
				})
			}
			return map[string]any{
				"publicHost":         st.Config.PublicHost,
				"publicIpv6Host":     st.Config.PublicIPv6Host,
				"endpoints":          redactedEndpoints,
				"tailscaleConfig":    st.Config.Tailscale,
				"tailscaleStatus":    st.Tailscale,
				"relayEnabled":       st.Config.Relay.Enabled,
				"relayServerAddr":    st.Config.Relay.ServerAddr,
				"relayMappings":      st.Config.Relay.Mappings,
				"relayStatus":        st.Relay,
				"detectedLanSubnets": st.DetectedLANSubnets,
				"detectedPublicIpv4": st.DetectedPublicIPv4,
				"detectedPublicIpv6": st.DetectedPublicIPv6,
				"networkMode":        st.NetworkMode,
				"note":               "出于安全考虑，入站密钥与中继令牌已脱敏，请在 Web 控制台「设置 → 回家网关」查看二维码或导出节点配置。",
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_upsert_home_endpoint",
			Description: "新增或更新一个 Glash 回家入站（支持 snell / shadowsocks / vless / hysteria2），自动生成高强度密钥/X25519/证书并经 mihomo -t 预检热重载生效。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"protocol", "port"},
				"properties": map[string]any{
					"id":           map[string]any{"type": "string", "description": "可选：更新已有入口时填写其 ID，留空表示新建"},
					"name":         map[string]any{"type": "string", "description": "入口名称，如 Home-Snell"},
					"enabled":      map[string]any{"type": "boolean", "description": "是否启用（默认 true）"},
					"protocol":     map[string]any{"type": "string", "enum": []string{"snell", "shadowsocks", "vless", "hysteria2"}, "description": "入站协议"},
					"listen":       map[string]any{"type": "string", "description": "监听地址：0.0.0.0（默认）/ ::（双栈IPv6）/ 127.0.0.1（仅中继）"},
					"port":         map[string]any{"type": "integer", "description": "监听端口（1~65535，不可与核心代理端口冲突）"},
					"route_mode":   map[string]any{"type": "string", "enum": []string{"lan_only", "home_direct", "full_rules", "custom_group"}, "description": "路由策略：lan_only（仅内网，默认）/ home_direct（家宽直出）/ full_rules（复用全屋规则）/ custom_group"},
					"target_group": map[string]any{"type": "string", "description": "当 route_mode 为 custom_group 时填写目标策略组名"},
					"allowed_lans": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "可选：仅内网模式允许访问的 CIDR 列表（留空默认全部常见私网）"},
					"cipher":       map[string]any{"type": "string", "description": "可选（仅 shadowsocks）：aes-256-gcm / chacha20-ietf-poly1305 / 2022-blake3-aes-128-gcm"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			ep := config.HomeEndpoint{
				ID:          argString(args, "id"),
				Name:        argString(args, "name"),
				Enabled:     argBool(args, "enabled", true),
				Protocol:    config.HomeProtocol(argString(args, "protocol")),
				Listen:      argString(args, "listen"),
				Port:        argInt(args, "port", 0),
				RouteMode:   config.HomeRouteMode(argString(args, "route_mode")),
				TargetGroup: argString(args, "target_group"),
				Cipher:      argString(args, "cipher"),
				UDP:         true,
			}
			if rawLANs, ok := args["allowed_lans"].([]any); ok {
				for _, item := range rawLANs {
					if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
						ep.AllowedLANs = append(ep.AllowedLANs, strings.TrimSpace(s))
					}
				}
			}
			st, err := s.svc.UpsertHomeEndpoint(ctx, ep)
			if err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("配置回家入口「%s」(%s:%d)", ep.Name, ep.Protocol, ep.Port))
			return map[string]any{
				"ok":            true,
				"endpointCount": len(st.Config.Endpoints),
				"note":          "回家入口已生效，请在 Web 控制台「设置 → 回家网关」扫码或复制客户端配置。",
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_configure_home_tailscale",
			Description: "配置 Tailscale / Headscale 与 Mihomo 共存防冲突（自动注入 Fake-IP 过滤、TUN 网段/网卡排除与 Tailnet 直连规则）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"coexist_guard": map[string]any{"type": "boolean", "description": "是否启用 Tailscale 防冲突保护"},
					"direct_rules":  map[string]any{"type": "boolean", "description": "是否自动前置 100.64.0.0/10 与 *.ts.net 直连规则"},
					"control_url":   map[string]any{"type": "string", "description": "可选：自建 Headscale 地址（如 https://hs.example.com），将一并排除 Fake-IP"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			cur, err := s.svc.Store().LoadHomeGateway()
			if err != nil {
				return nil, err
			}
			if _, ok := args["coexist_guard"]; ok {
				cur.Tailscale.CoexistGuard = argBool(args, "coexist_guard", cur.Tailscale.CoexistGuard)
			}
			if _, ok := args["direct_rules"]; ok {
				cur.Tailscale.DirectRules = argBool(args, "direct_rules", cur.Tailscale.DirectRules)
			}
			if _, ok := args["control_url"]; ok {
				cur.Tailscale.ControlURL = argString(args, "control_url")
			}
			st, err := s.svc.SaveHomeGatewayConfig(ctx, cur)
			if err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("更新 Tailscale 防冲突配置（coexist=%v, directRules=%v）", st.Config.Tailscale.CoexistGuard, st.Config.Tailscale.DirectRules))
			return map[string]any{
				"ok":              true,
				"tailscaleConfig": st.Config.Tailscale,
				"tailscaleStatus": st.Tailscale,
			}, nil
		},
	})

	s.registerTool(registeredTool{
		def: ToolDef{
			Name:        "glash_toggle_home_endpoint",
			Description: "按入口 ID 启用或停用指定回家入站。",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"id", "enabled"},
				"properties": map[string]any{
					"id":      map[string]any{"type": "string", "description": "回家入口 ID（来自 glash_get_home_gateway）"},
					"enabled": map[string]any{"type": "boolean", "description": "true 启用 / false 停用"},
				},
			},
			Annotations: stdWrite,
		},
		requiredTier:  config.MCPAccessStandard,
		requiresWrite: true,
		handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argString(args, "id")
			if id == "" {
				return nil, errors.New("id 不能为空")
			}
			enabled := argBool(args, "enabled", true)
			st, err := s.svc.ToggleHomeEndpoint(ctx, id, enabled)
			if err != nil {
				return nil, err
			}
			s.svc.AuditMCP("info", fmt.Sprintf("切换回家入口 %s 状态为 %v", id, enabled))
			return map[string]any{"ok": true, "endpointCount": len(st.Config.Endpoints)}, nil
		},
	})
}
