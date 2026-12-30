package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"

	"github.com/gangz1o/clash4docker/internal/autoswitch"
	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netprobe"
	"github.com/gangz1o/clash4docker/internal/rulesets"
	"github.com/gangz1o/clash4docker/internal/telemetry"
)

var pacHostnameRe = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

func (s *Service) GetAutoSwitchStatus() (autoswitch.StatusSnapshot, error) {
	return s.autoSwitch.Status()
}

func (s *Service) SaveAutoSwitchPolicy(ctx context.Context, policy config.AutoSwitchPolicy) (config.AutoSwitchPolicy, autoswitch.StatusSnapshot, error) {
	saved, probeChanged, err := s.autoSwitch.SavePolicy(policy)
	if err != nil {
		return config.AutoSwitchPolicy{}, autoswitch.StatusSnapshot{}, err
	}
	if probeChanged {
		s.applyMu.Lock()
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID != "" {
			if err := s.compileAndApplyActiveLocked(ctx, "更新智能选路探测通道", false); err != nil {
				s.applyMu.Unlock()
				return saved, autoswitch.StatusSnapshot{}, fmt.Errorf("策略已保存，但重载探测通道失败: %w", err)
			}
		}
		s.applyMu.Unlock()
	}
	s.audit.Info("autoswitch", fmt.Sprintf("智能选路策略「%s」已保存（目标组：%s）", saved.Name, saved.Group))
	s.notifyWebDAVConfigChanged("autoswitch-save")
	st, err := s.autoSwitch.Status()
	return saved, st, err
}

func (s *Service) DeleteAutoSwitchPolicy(ctx context.Context, policyID string) (autoswitch.StatusSnapshot, error) {
	probeChanged, err := s.autoSwitch.DeletePolicy(policyID)
	if err != nil {
		return autoswitch.StatusSnapshot{}, err
	}
	if probeChanged {
		s.applyMu.Lock()
		profiles, _ := s.store.LoadProfiles()
		if profiles.ActiveID != "" {
			_ = s.compileAndApplyActiveLocked(ctx, "移除智能选路探测通道", false)
		}
		s.applyMu.Unlock()
	}
	s.audit.Info("autoswitch", "已删除智能选路策略 "+policyID)
	s.notifyWebDAVConfigChanged("autoswitch-delete")
	return s.autoSwitch.Status()
}

func (s *Service) RunAutoSwitchPolicy(ctx context.Context, policyID string, dryRun bool) (autoswitch.RunResult, error) {
	return s.autoSwitch.RunPolicy(ctx, policyID, dryRun)
}

func (s *Service) ProbeEgress(ctx context.Context, force bool) netprobe.EgressReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbeEgress(ctx, proxyURL, running, force)
}

func (s *Service) ProbeConnectivity(ctx context.Context, force bool) netprobe.ConnectivityReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbeConnectivity(ctx, proxyURL, running, force)
}

func (s *Service) ProbePurity(ctx context.Context, ip string, force bool) netprobe.PurityReport {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.ProbePurity(ctx, ip, proxyURL, running, force)
}

func (s *Service) LookupGeoIP(ctx context.Context, ips []string) netprobe.GeoLookupResponse {
	running := s.supervisor.Status().Running
	proxyURL := ""
	if running {
		proxyURL = s.localHTTPProxyURL()
	}
	return s.prober.LookupGeoBatch(ctx, ips, proxyURL, running)
}

// QueryDNS executes a live DNS lookup through Mihomo's internal /dns/query endpoint.
func (s *Service) QueryDNS(ctx context.Context, name, qtype string) (mihomo.DNSQueryResult, error) {
	if !s.supervisor.Status().Running {
		return mihomo.DNSQueryResult{}, errors.New("Mihomo 内核未运行，无法执行 DNS 查询")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return mihomo.DNSQueryResult{}, errors.New("请输入要查询的域名")
	}
	return s.supervisor.Client().QueryDNS(ctx, name, qtype)
}

// SimulateRuleMatch evaluates which active rule in config.yaml matches a domain/IP/port/source IP,
// including checking cached or inline RULE-SET providers without pagination truncation.
func (s *Service) SimulateRuleMatch(ctx context.Context, input compiler.RuleMatchInput) (compiler.RuleMatchResult, error) {
	raw, err := s.store.ReadRuntimeConfig()
	if err != nil {
		return compiler.RuleMatchResult{}, errors.New("当前尚未生成运行配置")
	}
	proxyURL := ""
	if s.supervisor.Status().Running {
		proxyURL = s.localHTTPProxyURL()
	}
	// Parse `rule-providers` ONCE lazily instead of re-parsing the entire config.yaml on every RULE-SET entry.
	var (
		parsedProviders map[string]rulesets.ProviderSpec
		providersLoaded bool
	)
	return compiler.SimulateRuleMatchWithOptions(raw, input, compiler.RuleMatchOptions{
		ProviderMatcher: func(providerName string, in compiler.RuleMatchInput) (bool, string) {
			if !providersLoaded {
				parsedProviders, _ = rulesets.ParseRuleProviders(raw)
				providersLoaded = true
			}
			ok, entry, matchErr := s.ruleInspector.MatchRuleFromMap(ctx, parsedProviders, providerName, rulesets.RuleMatchInput{
				Host:    in.Host,
				IP:      in.IP,
				Port:    in.Port,
				SrcPort: in.SrcPort,
				SrcIP:   in.SrcIP,
				Process: in.Process,
			}, proxyURL)
			if matchErr != nil || !ok {
				return false, ""
			}
			return true, entry
		},
		ASNLookup: func(ip netip.Addr) (string, string, bool) {
			return compiler.LookupASNInDir(s.opts.ConfigDir, ip)
		},
		GeoIPLookup: func(ip netip.Addr) ([]string, bool) {
			return compiler.LookupGeoIPCodesInDir(s.opts.ConfigDir, ip)
		},
	})
}

// ValidatePACHost validates a host (with optional :port) for safe embedding inside a PAC JS string.
// Accepts IPv4, IPv6 (bracketed or unbracketed), or strict RFC1123 hostnames only.
func ValidatePACHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, "\"'\\;\r\n\t /<>()`") {
		return "", errors.New("PAC host 参数包含非法字符")
	}
	host := s
	if strings.HasPrefix(s, "[") {
		if h, _, err := net.SplitHostPort(s); err == nil {
			host = h
		} else if strings.HasSuffix(s, "]") {
			host = s[1 : len(s)-1]
		} else {
			return "", errors.New("PAC host IPv6 格式无效")
		}
	} else if strings.Count(s, ":") == 1 {
		if h, _, err := net.SplitHostPort(s); err == nil {
			host = h
		} else {
			return "", errors.New("PAC host 端口格式无效")
		}
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		a := addr.Unmap()
		if a.Is6() {
			return "[" + a.String() + "]", nil
		}
		return a.String(), nil
	}
	if len(host) > 253 || !pacHostnameRe.MatchString(host) {
		return "", errors.New("PAC host 必须为合法的 IP 或 RFC1123 域名")
	}
	return host, nil
}

// GeneratePAC builds a ready-to-use PAC (Proxy Auto-Config) script pointing clients at real listening proxy ports.
func (s *Service) GeneratePAC(host string) (string, error) {
	cleanHost, err := ValidatePACHost(host)
	if err != nil {
		return "", err
	}
	if cleanHost == "" {
		cleanHost = "127.0.0.1"
	}

	meta := s.getRuntimeMeta()
	directives := make([]string, 0, 3)
	if !meta.hasConfig {
		// Before any config.yaml is generated, provide the default mixed-port suggestion.
		directives = append(directives, fmt.Sprintf("PROXY %s:7892", cleanHost))
	} else {
		httpPort := meta.ports.Mixed
		if httpPort <= 0 {
			httpPort = meta.ports.HTTP
		}
		if httpPort > 0 {
			directives = append(directives, fmt.Sprintf("PROXY %s:%d", cleanHost, httpPort))
		}
		socksPort := meta.ports.Socks
		if socksPort <= 0 && meta.ports.Mixed > 0 {
			socksPort = meta.ports.Mixed
		}
		if socksPort > 0 {
			directives = append(directives, fmt.Sprintf("SOCKS5 %s:%d", cleanHost, socksPort))
		}
	}
	directives = append(directives, "DIRECT")

	return fmt.Sprintf(`function FindProxyForURL(url, host) {
  if (isPlainHostName(host) ||
      shExpMatch(host, "*.local") ||
      shExpMatch(host, "*.lan") ||
      isInNet(host, "10.0.0.0", "255.0.0.0") ||
      isInNet(host, "172.16.0.0", "255.240.0.0") ||
      isInNet(host, "192.168.0.0", "255.255.0.0") ||
      isInNet(host, "127.0.0.0", "255.0.0.0")) {
    return "DIRECT";
  }
  return "%s";
}
`, strings.Join(directives, "; ")), nil
}

func (s *Service) GetTelemetry() telemetry.Snapshot {
	return s.telemetry.Snapshot()
}

func (s *Service) ResetTelemetry() {
	s.telemetry.Reset()
}

func (s *Service) ListDevices() ([]config.DeviceAlias, error) {
	return s.store.LoadDevices()
}

// UpsertDevice saves a LAN client alias and optionally binds a quick SRC-IP-CIDR prepend rule.
func (s *Service) UpsertDevice(ctx context.Context, dev config.DeviceAlias) ([]config.DeviceAlias, error) {
	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法保存设备备注")
	}
	dev.IP = strings.TrimSpace(dev.IP)
	dev.Name = strings.TrimSpace(dev.Name)
	dev.Note = strings.TrimSpace(dev.Note)
	dev.Target = strings.TrimSpace(dev.Target)
	if _, err := netip.ParseAddr(dev.IP); err != nil {
		return nil, errors.New("设备 IP 格式无效")
	}
	if dev.Name == "" {
		dev.Name = dev.IP
	}

	s.deviceMu.Lock()
	items, err := s.store.LoadDevices()
	if err != nil {
		s.deviceMu.Unlock()
		return nil, err
	}
	updated := false
	for i := range items {
		if items[i].IP == dev.IP {
			items[i] = dev
			updated = true
			break
		}
	}
	if !updated {
		items = append(items, dev)
	}
	if err := s.store.SaveDevices(items); err != nil {
		s.deviceMu.Unlock()
		return nil, err
	}
	s.deviceMu.Unlock()

	if err := s.syncDeviceRouteRule(ctx, dev); err != nil {
		return items, err
	}
	s.notifyWebDAVConfigChanged("device-upsert")
	return items, nil
}

func (s *Service) DeleteDevice(ctx context.Context, ip string) ([]config.DeviceAlias, error) {
	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法删除设备备注")
	}
	ip = strings.TrimSpace(ip)
	s.deviceMu.Lock()
	items, err := s.store.LoadDevices()
	if err != nil {
		s.deviceMu.Unlock()
		return nil, err
	}
	next := make([]config.DeviceAlias, 0, len(items))
	for _, it := range items {
		if it.IP != ip {
			next = append(next, it)
		}
	}
	if err := s.store.SaveDevices(next); err != nil {
		s.deviceMu.Unlock()
		return nil, err
	}
	s.deviceMu.Unlock()

	_ = s.syncDeviceRouteRule(ctx, config.DeviceAlias{IP: ip, Target: ""})
	s.notifyWebDAVConfigChanged("device-delete")
	return next, nil
}

func (s *Service) syncDeviceRouteRule(ctx context.Context, dev config.DeviceAlias) error {
	addr, err := netip.ParseAddr(dev.IP)
	if err != nil {
		return nil
	}
	suffix := "/32"
	if addr.Is6() {
		suffix = "/128"
	}
	cidr := addr.Unmap().String() + suffix
	ruleID := "dev-" + strings.NewReplacer(".", "_", ":", "_").Replace(addr.Unmap().String())

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	scopeID, prev := s.activeOverrideScope()
	next := config.CloneOverrides(prev)
	filtered := make([]config.CustomRule, 0, len(next.PrependRules)+1)
	changed := false
	for _, r := range next.PrependRules {
		if r.ID == ruleID {
			changed = true
			continue
		}
		filtered = append(filtered, r)
	}
	if dev.Target != "" {
		filtered = append([]config.CustomRule{{
			ID:      ruleID,
			Enabled: true,
			Type:    "SRC-IP-CIDR",
			Payload: cidr,
			Target:  dev.Target,
			Comment: "设备快捷分流: " + dev.Name,
		}}, filtered...)
		changed = true
	}
	if !changed {
		return nil
	}
	next.PrependRules = filtered
	return s.commitOverridesLocked(ctx, scopeID, prev, next, "更新设备分流规则: "+dev.Name)
}

func (s *Service) TestNotifyChannel(ctx context.Context, ch config.NotifyChannel) error {
	return s.notifier.TestChannel(ctx, ch)
}
