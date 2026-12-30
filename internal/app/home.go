package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/home"
	"github.com/gangz1o/clash4docker/internal/relay"
)

type HomeGatewayStatus struct {
	Config             config.HomeGatewayConfig `json:"config"`
	Tailscale          home.TailscaleStatus     `json:"tailscale"`
	Relay              relay.ClientStatus       `json:"relay"`
	DetectedLANSubnets []string                 `json:"detectedLanSubnets"`
	DetectedPublicIPv4 string                   `json:"detectedPublicIpv4,omitempty"`
	DetectedPublicIPv6 string                   `json:"detectedPublicIpv6,omitempty"`
	HostLANIPs         []string                 `json:"hostLanIps"`
	NetworkMode        string                   `json:"networkMode"`
	TailscaleCommands  map[string]string        `json:"tailscaleCommands"`
	RelayCommands      map[string]string        `json:"relayCommands"`
}

func (s *Service) GetHomeGatewayStatus(ctx context.Context, refreshProbe bool) (HomeGatewayStatus, error) {
	cfg, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	return s.buildHomeStatus(ctx, cfg, refreshProbe), nil
}

func (s *Service) buildHomeStatus(ctx context.Context, cfg config.HomeGatewayConfig, refreshProbe bool) HomeGatewayStatus {
	tsStatus := home.ProbeTailscale(ctx, cfg.Tailscale.SocketPath)
	lanSubnets := home.DetectLocalLANSubnets()
	if lanSubnets == nil {
		lanSubnets = []string{}
	}
	pid := 0
	if s.supervisor != nil {
		pid = s.supervisor.Status().PID
	}
	diag := s.getDiagnostics(pid)
	hostIPs := diag.Network.HostIPs
	if hostIPs == nil {
		hostIPs = []string{}
	}

	var pubV4, pubV6 string
	if s.prober != nil && refreshProbe {
		proxyURL := ""
		running := s.supervisor != nil && s.supervisor.Status().Running
		if running {
			proxyURL = s.localHTTPProxyURL()
		}
		eg := s.prober.ProbeEgress(ctx, proxyURL, running, true)
		if eg.Direct.IPv4 != nil {
			pubV4 = strings.TrimSpace(eg.Direct.IPv4.IP)
		}
		if eg.Direct.IPv6 != nil {
			pubV6 = strings.TrimSpace(eg.Direct.IPv6.IP)
		}
	}

	relaySt := relay.ClientStatus{State: "disabled"}
	if s.relayMgr != nil {
		relaySt = s.relayMgr.Status()
	}

	return HomeGatewayStatus{
		Config:             cfg,
		Tailscale:          tsStatus,
		Relay:              relaySt,
		DetectedLANSubnets: lanSubnets,
		DetectedPublicIPv4: pubV4,
		DetectedPublicIPv6: pubV6,
		HostLANIPs:         hostIPs,
		NetworkMode:        diag.Network.NetworkMode,
		TailscaleCommands:  home.BuildTailscaleCommands(cfg.Tailscale, lanSubnets),
		RelayCommands:      home.BuildRelayDeployCommands(cfg.Relay),
	}
}

func (s *Service) SaveHomeGatewayConfig(ctx context.Context, next config.HomeGatewayConfig) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法修改回家网关配置")
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	normalized, err := config.NormalizeAndValidateHomeConfig(next, &prev)
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.validateHomePortsLocked(normalized); err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.commitHomeConfigLocked(ctx, prev, normalized, "更新回家网关配置"); err != nil {
		return HomeGatewayStatus{}, err
	}
	s.audit.Info("home", fmt.Sprintf("回家网关配置已保存（入口 %d 个，Tailscale 防冲突=%v，中继=%v）",
		len(normalized.Endpoints), normalized.Tailscale.CoexistGuard, normalized.Relay.Enabled))
	return s.buildHomeStatus(ctx, normalized, false), nil
}

func (s *Service) UpsertHomeEndpoint(ctx context.Context, ep config.HomeEndpoint) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法修改回家入口")
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	next := config.CloneHomeGatewayConfig(prev)
	idx := -1
	for i, item := range next.Endpoints {
		if ep.ID != "" && item.ID == ep.ID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		next.Endpoints[idx] = ep
	} else {
		next.Endpoints = append(next.Endpoints, ep)
	}
	normalized, err := config.NormalizeAndValidateHomeConfig(next, &prev)
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.validateHomePortsLocked(normalized); err != nil {
		return HomeGatewayStatus{}, err
	}
	action := "新增回家入口"
	if idx >= 0 {
		action = "更新回家入口"
	}
	if err := s.commitHomeConfigLocked(ctx, prev, normalized, action+" "+ep.Name); err != nil {
		return HomeGatewayStatus{}, err
	}
	s.audit.Info("home", fmt.Sprintf("%s「%s」(%s:%d)", action, ep.Name, ep.Protocol, ep.Port))
	return s.buildHomeStatus(ctx, normalized, false), nil
}

func (s *Service) DeleteHomeEndpoint(ctx context.Context, id string) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法删除回家入口")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return HomeGatewayStatus{}, errors.New("入口 ID 不能为空")
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	next := config.CloneHomeGatewayConfig(prev)
	foundName := ""
	kept := make([]config.HomeEndpoint, 0, len(next.Endpoints))
	for _, ep := range next.Endpoints {
		if ep.ID == id {
			foundName = ep.Name
			continue
		}
		kept = append(kept, ep)
	}
	if foundName == "" {
		return HomeGatewayStatus{}, fmt.Errorf("未找到回家入口 %q", id)
	}
	next.Endpoints = kept
	// Drop any relay mapping targeting the deleted endpoint.
	keptMaps := make([]config.HomeRelayMapping, 0, len(next.Relay.Mappings))
	for _, m := range next.Relay.Mappings {
		if m.EndpointID != id {
			keptMaps = append(keptMaps, m)
		}
	}
	next.Relay.Mappings = keptMaps

	normalized, err := config.NormalizeAndValidateHomeConfig(next, &prev)
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.commitHomeConfigLocked(ctx, prev, normalized, "删除回家入口 "+foundName); err != nil {
		return HomeGatewayStatus{}, err
	}
	// Clean up generated Hy2 cert files for the deleted endpoint.
	_ = os.Remove(filepath.Join(s.store.HomeCertsDir(), id+".crt"))
	_ = os.Remove(filepath.Join(s.store.HomeCertsDir(), id+".key"))

	s.audit.Info("home", fmt.Sprintf("已删除回家入口「%s」", foundName))
	return s.buildHomeStatus(ctx, normalized, false), nil
}

func (s *Service) ToggleHomeEndpoint(ctx context.Context, id string, enabled bool) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法切换回家入口")
	}
	id = strings.TrimSpace(id)
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	next := config.CloneHomeGatewayConfig(prev)
	idx := -1
	for i := range next.Endpoints {
		if next.Endpoints[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return HomeGatewayStatus{}, fmt.Errorf("未找到回家入口 %q", id)
	}
	next.Endpoints[idx].Enabled = enabled
	normalized, err := config.NormalizeAndValidateHomeConfig(next, &prev)
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.validateHomePortsLocked(normalized); err != nil {
		return HomeGatewayStatus{}, err
	}
	stateWord := "停用"
	if enabled {
		stateWord = "启用"
	}
	if err := s.commitHomeConfigLocked(ctx, prev, normalized, stateWord+"回家入口 "+normalized.Endpoints[idx].Name); err != nil {
		return HomeGatewayStatus{}, err
	}
	s.audit.Info("home", fmt.Sprintf("已%s回家入口「%s」", stateWord, normalized.Endpoints[idx].Name))
	return s.buildHomeStatus(ctx, normalized, false), nil
}

func (s *Service) RotateHomeEndpointCredentials(ctx context.Context, id string) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法轮换回家入口密钥")
	}
	id = strings.TrimSpace(id)
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	next := config.CloneHomeGatewayConfig(prev)
	idx := -1
	for i := range next.Endpoints {
		if next.Endpoints[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return HomeGatewayStatus{}, fmt.Errorf("未找到回家入口 %q", id)
	}
	if err := config.RotateHomeEndpointCredentials(&next.Endpoints[idx]); err != nil {
		return HomeGatewayStatus{}, err
	}
	normalized, err := config.NormalizeAndValidateHomeConfig(next, &prev)
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	if err := s.commitHomeConfigLocked(ctx, prev, normalized, "轮换回家入口密钥 "+normalized.Endpoints[idx].Name); err != nil {
		return HomeGatewayStatus{}, err
	}
	s.audit.Warn("home", fmt.Sprintf("已轮换回家入口「%s」的凭证与密钥", normalized.Endpoints[idx].Name))
	return s.buildHomeStatus(ctx, normalized, false), nil
}

func (s *Service) RotateHomeRelayToken(ctx context.Context) (HomeGatewayStatus, error) {
	if s.store.IsReadOnly() {
		return HomeGatewayStatus{}, errors.New("只读模式下无法轮换中继令牌")
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	prev, err := s.store.LoadHomeGateway()
	if err != nil {
		return HomeGatewayStatus{}, err
	}
	next := config.CloneHomeGatewayConfig(prev)
	next.Relay.Token = "glr_" + config.GenerateHomeSecret(24)
	if err := s.store.SaveHomeGateway(next); err != nil {
		return HomeGatewayStatus{}, err
	}
	s.syncRelayManagerWithConfig(next)
	s.notifyWebDAVConfigChanged("home-relay-token")
	s.audit.Warn("home", "回家中继认证令牌已轮换，请同步更新 VPS 中继服务端的 --token")
	return s.buildHomeStatus(ctx, next, false), nil
}

func (s *Service) ExportHomeEndpoint(ctx context.Context, id, channel, hostOverride string, portOverride int) (home.ExportBundle, error) {
	cfg, err := s.store.LoadHomeGateway()
	if err != nil {
		return home.ExportBundle{}, err
	}
	ep, ok := cfg.FindEndpoint(strings.TrimSpace(id))
	if !ok {
		return home.ExportBundle{}, fmt.Errorf("未找到回家入口 %q", id)
	}

	channel = strings.ToLower(strings.TrimSpace(channel))
	host := strings.TrimSpace(hostOverride)
	port := portOverride

	// Resolve relay mapping if any
	relayPort := 0
	for _, m := range cfg.Relay.Mappings {
		if m.EndpointID == ep.ID {
			relayPort = m.RemotePort
			break
		}
	}
	relayHost := strings.TrimSpace(cfg.Relay.PublicHost)
	if relayHost == "" && cfg.Relay.ServerAddr != "" {
		if h, _, splitErr := net.SplitHostPort(cfg.Relay.ServerAddr); splitErr == nil {
			relayHost = h
		}
	}

	tsStatus := home.ProbeTailscale(ctx, cfg.Tailscale.SocketPath)
	lanSubnets := home.DetectLocalLANSubnets()
	pid := 0
	if s.supervisor != nil {
		pid = s.supervisor.Status().PID
	}
	diag := s.getDiagnostics(pid)

	if channel == "" || channel == "auto" {
		switch {
		case cfg.Relay.Enabled && relayPort > 0 && relayHost != "":
			channel = "relay"
		case cfg.PublicHost != "":
			channel = "ddns"
		case cfg.PublicIPv6Host != "":
			channel = "direct_v6"
		case tsStatus.Available && (tsStatus.TailscaleIPv4 != "" || tsStatus.DNSName != ""):
			channel = "tailscale"
		default:
			channel = "lan"
		}
	}

	if host == "" {
		switch channel {
		case "relay":
			host = relayHost
			if port <= 0 && relayPort > 0 {
				port = relayPort
			}
		case "ddns":
			host = cfg.PublicHost
		case "direct_v6":
			host = cfg.PublicIPv6Host
		case "tailscale":
			if tsStatus.TailscaleIPv4 != "" {
				host = tsStatus.TailscaleIPv4
			} else if tsStatus.DNSName != "" {
				host = tsStatus.DNSName
			}
		case "lan":
			if len(diag.Network.HostIPs) > 0 {
				host = diag.Network.HostIPs[0]
			}
		}
	}
	if port <= 0 {
		if channel == "relay" && relayPort > 0 {
			port = relayPort
		} else {
			port = ep.Port
		}
	}

	return home.BuildEndpointExport(ep, channel, host, port, lanSubnets), nil
}

func (s *Service) commitHomeConfigLocked(ctx context.Context, prev, next config.HomeGatewayConfig, reason string) error {
	needsCompile := homeConfigAffectsMihomo(prev, next)
	if needsCompile {
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID != "" {
			// Compile & apply with `next` BEFORE saving home.yaml so the pre-change snapshot
			// captured inside applyCompiledConfigWithMetaLocked records `prev` accurately.
			if err := s.compileAndApplyActiveCustomLocked(ctx, reason, false, false, &next); err != nil {
				return err
			}
		}
	}
	if err := s.store.SaveHomeGateway(next); err != nil {
		return err
	}
	s.syncRelayManagerWithConfig(next)
	s.notifyWebDAVConfigChanged("home-gateway")
	return nil
}

func homeConfigAffectsMihomo(a, b config.HomeGatewayConfig) bool {
	enabledOf := func(eps []config.HomeEndpoint) []config.HomeEndpoint {
		out := make([]config.HomeEndpoint, 0, len(eps))
		for _, ep := range eps {
			if ep.Enabled {
				out = append(out, ep)
			}
		}
		return out
	}
	if !reflect.DeepEqual(enabledOf(a.Endpoints), enabledOf(b.Endpoints)) {
		return true
	}
	if a.Tailscale.CoexistGuard != b.Tailscale.CoexistGuard {
		return true
	}
	if (a.Tailscale.CoexistGuard || b.Tailscale.CoexistGuard) &&
		(a.Tailscale.DirectRules != b.Tailscale.DirectRules || a.Tailscale.ControlURL != b.Tailscale.ControlURL) {
		return true
	}
	return false
}

func (s *Service) validateHomePortsLocked(cfg config.HomeGatewayConfig) error {
	settings, _ := s.store.LoadSettings()
	extra := map[int]string{}
	if asCfg, err := s.store.LoadAutoSwitch(); err == nil {
		extra[asCfg.EffectiveProbePort()] = "内部隔离探测端口"
	}
	if _, pStr, err := net.SplitHostPort(s.internalCtl); err == nil {
		if p, pErr := strconv.Atoi(pStr); pErr == nil && p > 0 {
			extra[p] = "Mihomo 内部控制端口"
		}
	}
	// Also guard against effective runtime ports inherited from the active subscription YAML.
	s.metaMu.RLock()
	rtPorts := s.rtMeta.ports
	valid := s.rtMeta.valid
	s.metaMu.RUnlock()
	if valid {
		if rtPorts.HTTP > 0 {
			extra[rtPorts.HTTP] = "当前运行 HTTP 端口"
		}
		if rtPorts.Socks > 0 {
			extra[rtPorts.Socks] = "当前运行 SOCKS5 端口"
		}
		if rtPorts.Mixed > 0 {
			extra[rtPorts.Mixed] = "当前运行 Mixed 端口"
		}
		if rtPorts.Redir > 0 {
			extra[rtPorts.Redir] = "当前运行 Redir 端口"
		}
		if rtPorts.TProxy > 0 {
			extra[rtPorts.TProxy] = "当前运行 TProxy 端口"
		}
	}
	return config.ValidateHomePortConflicts(cfg, settings, extra)
}

func (s *Service) syncRelayManager() {
	if s.relayMgr == nil {
		return
	}
	cfg, err := s.store.LoadHomeGateway()
	if err != nil {
		return
	}
	s.syncRelayManagerWithConfig(cfg)
}

func (s *Service) syncRelayManagerWithConfig(cfg config.HomeGatewayConfig) {
	if s.relayMgr == nil {
		return
	}
	if !cfg.Relay.Enabled || strings.TrimSpace(cfg.Relay.ServerAddr) == "" {
		s.relayMgr.Apply(relay.ClientConfig{Enabled: false})
		return
	}
	epByID := make(map[string]config.HomeEndpoint, len(cfg.Endpoints))
	for _, ep := range cfg.Endpoints {
		epByID[ep.ID] = ep
	}
	tunnels := make([]relay.LocalTunnelTarget, 0, len(cfg.Relay.Mappings))
	for _, m := range cfg.Relay.Mappings {
		ep, ok := epByID[m.EndpointID]
		if !ok || !ep.Enabled {
			continue
		}
		localHost := "127.0.0.1"
		if ep.EffectiveListen() == "::1" {
			localHost = "::1"
		}
		tunnels = append(tunnels, relay.LocalTunnelTarget{
			ID:         ep.ID,
			EndpointID: ep.ID,
			LocalAddr:  net.JoinHostPort(localHost, strconv.Itoa(ep.Port)),
			RemotePort: m.RemotePort,
			Transport:  ep.RelayTransport(),
		})
	}
	s.relayMgr.Apply(relay.ClientConfig{
		Enabled:            cfg.Relay.Enabled && len(tunnels) > 0,
		ServerAddr:         cfg.Relay.ServerAddr,
		Token:              cfg.Relay.Token,
		CertFingerprint:    cfg.Relay.CertFingerprint,
		ServerName:         cfg.Relay.ServerName,
		InsecureSkipVerify: cfg.Relay.InsecureSkipVerify,
		Tunnels:            tunnels,
	})
}
