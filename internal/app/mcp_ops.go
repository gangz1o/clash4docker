package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

// GenerateMCPToken creates a cryptographically random dedicated Bearer token for MCP access.
func GenerateMCPToken() string {
	return "glash_mcp_" + randomToken(24)
}

// RotateMCPToken generates and persists a brand-new MCP token without reloading Mihomo.
func (s *Service) RotateMCPToken(_ context.Context) (config.MCPSettings, error) {
	if s.store.IsReadOnly() {
		return config.MCPSettings{}, errors.New("只读模式下无法轮换 MCP Token")
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	settings, err := s.store.LoadSettings()
	if err != nil {
		return config.MCPSettings{}, err
	}
	settings.MCP.Token = GenerateMCPToken()
	if err := s.store.SaveSettings(settings); err != nil {
		return config.MCPSettings{}, err
	}
	s.audit.Warn("mcp", "MCP 专用访问 Token 已轮换，旧 Token 立即失效")
	return settings.MCP, nil
}

// AuditMCP writes an MCP-originated entry into the persistent control-plane audit log.
func (s *Service) AuditMCP(level, message string) {
	if s.audit == nil {
		return
	}
	switch level {
	case "error":
		s.audit.Error("mcp", message)
	case "warn":
		s.audit.Warn("mcp", message)
	default:
		s.audit.Info("mcp", message)
	}
}

// ActiveOverrideScopeInfo returns the currently effective override scope and overrides.
func (s *Service) ActiveOverrideScopeInfo() (scopeProfileID string, overrideMode string, ov config.Overrides) {
	profiles, _ := s.store.LoadProfiles()
	overrideMode = "global"
	for _, p := range profiles.Items {
		if p.ID == profiles.ActiveID {
			if strings.TrimSpace(p.OverrideMode) != "" {
				overrideMode = p.OverrideMode
			}
			if p.OverrideMode == "isolated" {
				pov, _ := s.store.LoadProfileOverrides(p.ID)
				return p.ID, overrideMode, pov
			}
			break
		}
	}
	gov, _ := s.store.LoadOverrides()
	return "", overrideMode, gov
}

// GetMihomoProxies fetches live proxy and group states from the running Mihomo core.
func (s *Service) GetMihomoProxies(ctx context.Context) (map[string]mihomo.ProxyInfo, error) {
	if !s.supervisor.Status().Running {
		return nil, errors.New("Mihomo 内核未运行")
	}
	return s.supervisor.Client().GetProxies(ctx)
}

// SelectMihomoProxy switches the active proxy of a selector group in the running Mihomo core.
func (s *Service) SelectMihomoProxy(ctx context.Context, group, node string) error {
	if !s.supervisor.Status().Running {
		return errors.New("Mihomo 内核未运行")
	}
	group = strings.TrimSpace(group)
	node = strings.TrimSpace(node)
	if group == "" || node == "" {
		return errors.New("策略组名 group 和节点名 node 不能为空")
	}
	proxies, err := s.supervisor.Client().GetProxies(ctx)
	if err != nil {
		return err
	}
	g, ok := proxies[group]
	if !ok {
		return fmt.Errorf("未找到策略组 %q", group)
	}
	if len(g.All) > 0 {
		found := false
		for _, candidate := range g.All {
			if candidate == node {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("节点 %q 不在策略组 %q 的候选列表中", node, group)
		}
	}
	if err := s.supervisor.Client().SelectProxy(ctx, group, node); err != nil {
		return err
	}
	s.AuditMCP("info", fmt.Sprintf("切换策略组「%s」选中节点为「%s」", group, node))
	return nil
}

// TestMihomoProxyDelay probes the latency of a proxy or group through Mihomo.
func (s *Service) TestMihomoProxyDelay(ctx context.Context, name, testURL string, timeoutMs int) (int, error) {
	if !s.supervisor.Status().Running {
		return 0, errors.New("Mihomo 内核未运行")
	}
	return s.supervisor.Client().TestProxyDelay(ctx, name, testURL, timeoutMs)
}

// GetMihomoConnections fetches current active connections from Mihomo.
func (s *Service) GetMihomoConnections(ctx context.Context) (mihomo.ConnectionsSnapshot, error) {
	if !s.supervisor.Status().Running {
		return mihomo.ConnectionsSnapshot{}, errors.New("Mihomo 内核未运行")
	}
	return s.supervisor.Client().GetConnections(ctx)
}

// SetGeneralMode changes Mihomo's global mode (rule / global / direct) persistently via zero-drop PATCH when possible.
func (s *Service) SetGeneralMode(ctx context.Context, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "rule" && mode != "global" && mode != "direct" {
		return errors.New("运行模式仅支持 rule、global 或 direct")
	}
	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	settings.General.Mode = mode
	if err := s.UpdateSettings(ctx, settings); err != nil {
		return err
	}
	s.AuditMCP("info", fmt.Sprintf("切换全局代理运行模式为 %s", mode))
	return nil
}
