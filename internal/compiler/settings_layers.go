package compiler

import (
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"gopkg.in/yaml.v3"
)

func applyManagedSettingsWriteback(root *yaml.Node, settings config.Settings, ensureDefaults bool, configDir string) error {
	if err := applyGeneralAndPorts(root, settings, ensureDefaults); err != nil {
		return err
	}
	if err := applyDNSWriteback(root, settings); err != nil {
		return err
	}
	if err := applyTUN(root, settings, configDir); err != nil {
		return err
	}
	if err := applySniffer(root, settings); err != nil {
		return err
	}
	if err := applyIPv6(root, settings.General.IPv6, settings.DNS.Override); err != nil {
		return err
	}
	return applySmartDefaults(root, settings.Smart)
}

func applyGeneralAndPorts(root *yaml.Node, s config.Settings, ensureDefaults bool) error {
	if s.Ports.HTTPPort > 0 {
		if err := setMapScalar(root, "port", s.Ports.HTTPPort); err != nil {
			return err
		}
	}
	if s.Ports.SocksPort > 0 {
		if err := setMapScalar(root, "socks-port", s.Ports.SocksPort); err != nil {
			return err
		}
	}
	if s.Ports.MixedPort > 0 {
		if err := setMapScalar(root, "mixed-port", s.Ports.MixedPort); err != nil {
			return err
		}
	}
	if s.Ports.RedirPort > 0 {
		if err := setMapScalar(root, "redir-port", s.Ports.RedirPort); err != nil {
			return err
		}
	}
	if s.Ports.TProxyPort > 0 {
		if err := setMapScalar(root, "tproxy-port", s.Ports.TProxyPort); err != nil {
			return err
		}
	}
	if s.General.AllowLAN != nil {
		if err := setMapScalar(root, "allow-lan", *s.General.AllowLAN); err != nil {
			return err
		}
	}
	if s.General.Mode != "" {
		if err := setMapScalar(root, "mode", s.General.Mode); err != nil {
			return err
		}
	}
	if s.General.LogLevel != "" {
		if err := setMapScalar(root, "log-level", s.General.LogLevel); err != nil {
			return err
		}
	}
	if len(s.Authentication) > 0 {
		if err := setMapScalar(root, "authentication", s.Authentication); err != nil {
			return err
		}
	}
	if ensureDefaults {
		if _, idx := findMapValue(root, "unified-delay"); idx < 0 || s.ForceUnifiedDelayAndTCPConcurr {
			if err := setMapScalar(root, "unified-delay", true); err != nil {
				return err
			}
		}
		_, tcpIdx := findMapValue(root, "tcp-concurrent")
		if s.ForceUnifiedDelayAndTCPConcurr {
			if err := setMapScalar(root, "tcp-concurrent", true); err != nil {
				return err
			}
		} else if tcpIdx < 0 {
			defaultTCPConcurrent := !memguard.IsTightMemory() && !memguard.IsMobile()
			if err := setMapScalar(root, "tcp-concurrent", defaultTCPConcurrent); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyTUN(root *yaml.Node, s config.Settings, configDir string) error {
	tun := s.TUN
	if !tun.Managed {
		return nil
	}
	if !tun.Enable {
		return setMapScalar(root, "tun", map[string]any{"enable": false})
	}
	// Mihomo TUN mode requires dns.enable: true; synthesize defaults if the profile lacks one.
	if !hasEnabledDNS(root) {
		dnsCfg := s.DNS
		if len(dnsCfg.Nameserver) == 0 {
			dnsCfg = config.DefaultDNSSettings()
		}
		dnsCfg = sanitizeSynthesizedDNS(dnsCfg, configDir)
		if err := writeDNSBlock(root, dnsCfg); err != nil {
			return err
		}
	}
	stack := tun.Stack
	if stack == "" {
		stack = "mixed"
	}
	m := map[string]any{
		"enable":                true,
		"stack":                 stack,
		"auto-route":            tun.AutoRoute,
		"auto-redirect":         tun.AutoRedirect,
		"auto-detect-interface": tun.AutoDetectInterface,
		"dns-hijack":            []string{"any:53", "tcp://any:53"},
	}
	if dev := strings.TrimSpace(tun.Device); dev != "" {
		m["device"] = dev
	}
	if tun.StrictRoute {
		m["strict-route"] = true
	}
	if tun.MTU > 0 {
		m["mtu"] = tun.MTU
	}
	if cleaned := cleanStringList(tun.RouteExcludeAddress); len(cleaned) > 0 {
		m["route-exclude-address"] = cleaned
	}
	if cleaned := cleanStringList(tun.ExcludeInterface); len(cleaned) > 0 {
		m["exclude-interface"] = cleaned
	}
	return setMapScalar(root, "tun", m)
}

func applySniffer(root *yaml.Node, s config.Settings) error {
	sn := s.Sniffer
	if !sn.Override {
		return nil
	}
	if !sn.Enable {
		return setMapScalar(root, "sniffer", map[string]any{"enable": false})
	}
	sniffMap := map[string]any{}
	if sn.SniffHTTP {
		sniffMap["HTTP"] = map[string]any{
			"ports":                []any{80, "8080-8880"},
			"override-destination": sn.OverrideDestination,
		}
	}
	if sn.SniffTLS {
		sniffMap["TLS"] = map[string]any{
			"ports": []any{443, 8443},
		}
	}
	if sn.SniffQUIC {
		sniffMap["QUIC"] = map[string]any{
			"ports": []any{443, 8443},
		}
	}
	payload := map[string]any{
		"enable":               true,
		"force-dns-mapping":    sn.ForceDNSMapping,
		"parse-pure-ip":        sn.ParsePureIP,
		"override-destination": sn.OverrideDestination,
		"sniff":                sniffMap,
	}
	if skip := cleanStringList(sn.SkipDomain); len(skip) > 0 {
		payload["skip-domain"] = skip
	}
	return setMapScalar(root, "sniffer", payload)
}

func applySmartDefaults(root *yaml.Node, smart config.SmartSettings) error {
	if !smart.Override {
		return nil
	}
	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
		return nil
	}
	for _, item := range groupsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if !strings.EqualFold(readStrKey(item, "type"), "smart") {
			continue
		}
		if err := setMapScalar(item, "uselightgbm", smart.UseLightGBM); err != nil {
			return err
		}
		if err := setMapScalar(item, "collectdata", smart.CollectData); err != nil {
			return err
		}
		if st := strings.TrimSpace(smart.Strategy); st == "sticky-sessions" || st == "round-robin" {
			if err := setMapScalar(item, "strategy", st); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyIPv6(root *yaml.Node, ipv6 *bool, preserveDNSIPv6 bool) error {
	if ipv6 == nil {
		return nil
	}
	if err := setMapScalar(root, "ipv6", *ipv6); err != nil {
		return err
	}
	if preserveDNSIPv6 {
		return nil
	}
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil {
		return setMapScalar(root, "dns", map[string]any{"ipv6": *ipv6})
	}
	if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
		dnsNode = cloneNode(dnsNode.Alias)
		setMapValue(root, "dns", dnsNode)
	}
	if dnsNode.Kind != yaml.MappingNode {
		return setMapScalar(root, "dns", map[string]any{"ipv6": *ipv6})
	}
	return setMapScalar(dnsNode, "ipv6", *ipv6)
}
