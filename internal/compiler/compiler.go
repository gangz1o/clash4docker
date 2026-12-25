package compiler

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

type Options struct {
	EnsureDefaults      bool
	RunHooks            bool
	HooksDir            string
	InternalCtl         string
	InternalSecret      string
	MihomoBin           string
	ConfigDir           string
	SafePaths           string
	SkipMihomoTest      bool
	EnableProbeListener bool
	ProbePort           int
}

type Compiler struct{}

func New() *Compiler { return &Compiler{} }

// Compile applies Settings, Overrides (custom prepend rules + YAML merge), optional hooks,
// and validates the resulting YAML document.
func (c *Compiler) Compile(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) ([]byte, error) {
	doc, root, err := parseMappingDoc(baseYAML)
	if err != nil {
		return nil, err
	}

	if opts.EnsureDefaults {
		if err := ensureMinimalScaffold(root); err != nil {
			return nil, err
		}
	}

	if err := applyGeneralAndPorts(root, settings, opts.EnsureDefaults); err != nil {
		return nil, err
	}
	if err := applyDNS(root, settings); err != nil {
		return nil, err
	}
	if err := applyTUN(root, settings); err != nil {
		return nil, err
	}
	if err := applySniffer(root, settings); err != nil {
		return nil, err
	}
	if err := applyIPv6(root, settings.General.IPv6, settings.DNS.Override); err != nil {
		return nil, err
	}
	if err := ApplyProxyAndGroupOverrides(root, overrides); err != nil {
		return nil, err
	}
	if err := applySmartDefaults(root, settings.Smart); err != nil {
		return nil, err
	}
	if err := ApplyRuleSetBindings(root, overrides.RuleSets); err != nil {
		return nil, err
	}

	rulesToPrepend := formatCustomRules(overrides.PrependRules)
	prependRules(root, rulesToPrepend)

	yamlParts := make([]string, 0, 1+len(overrides.ExtraYAMLOverrides))
	if strings.TrimSpace(overrides.YAMLOverride) != "" {
		yamlParts = append(yamlParts, overrides.YAMLOverride)
	}
	for _, extra := range overrides.ExtraYAMLOverrides {
		if strings.TrimSpace(extra) != "" {
			yamlParts = append(yamlParts, extra)
		}
	}
	for _, part := range yamlParts {
		_, overrideRoot, err := parseMappingDoc([]byte(part))
		if err != nil {
			return nil, fmt.Errorf("高级 YAML 覆写语法错误: %w", err)
		}
		deepMergeMapping(root, overrideRoot)
	}

	if opts.EnableProbeListener {
		if err := applyProbeListener(root, opts.ProbePort); err != nil {
			return nil, fmt.Errorf("注入隔离探测监听器失败: %w", err)
		}
	}

	if opts.InternalCtl != "" {
		_ = setMapScalar(root, "external-controller", opts.InternalCtl)
		_ = setMapScalar(root, "secret", opts.InternalSecret)
	} else if settings.Secret != "" {
		_ = setMapScalar(root, "secret", settings.Secret)
	}

	rendered, err := encodeDoc(doc)
	if err != nil {
		return nil, fmt.Errorf("编码 YAML 失败: %w", err)
	}

	if opts.RunHooks && opts.HooksDir != "" {
		rendered, err = runHooksOnBytes(ctx, opts.HooksDir, rendered)
		if err != nil {
			return nil, err
		}
		// Re-enforce internal controller & explicit mode after hooks so hooks cannot hijack control channel.
		doc2, root2, err := parseMappingDoc(rendered)
		if err != nil {
			return nil, fmt.Errorf("Hook 执行后 YAML 解析失败: %w", err)
		}
		if settings.General.Mode != "" {
			_ = setMapScalar(root2, "mode", settings.General.Mode)
		}
		if opts.InternalCtl != "" {
			_ = setMapScalar(root2, "external-controller", opts.InternalCtl)
			_ = setMapScalar(root2, "secret", opts.InternalSecret)
		}
		rendered, err = encodeDoc(doc2)
		if err != nil {
			return nil, err
		}
	}

	if err := ValidateBasic(rendered); err != nil {
		return nil, err
	}
	if !opts.SkipMihomoTest {
		if err := ValidateBytesWithMihomo(ctx, opts.MihomoBin, opts.ConfigDir, rendered, opts.SafePaths); err != nil {
			return nil, err
		}
	}
	return rendered, nil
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
		for _, k := range []string{"unified-delay", "tcp-concurrent"} {
			_, idx := findMapValue(root, k)
			if idx < 0 || s.ForceUnifiedDelayAndTCPConcurr {
				if err := setMapScalar(root, k, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func applyDNS(root *yaml.Node, s config.Settings) error {
	if !s.DNS.Override {
		return nil
	}
	return writeDNSBlock(root, s.DNS)
}

func writeDNSBlock(root *yaml.Node, d config.DNSSettings) error {
	dnsMap := map[string]any{
		"enable":                  true,
		"listen":                  d.Listen,
		"prefer-h3":               d.PreferH3,
		"use-hosts":               d.UseHosts,
		"use-system-hosts":        d.UseSystemHosts,
		"respect-rules":           d.RespectRules,
		"ipv6":                    d.IPv6,
		"enhanced-mode":           d.EnhancedMode,
		"fake-ip-range":           d.FakeIPRange,
		"fake-ip-filter":          d.FakeIPFilter,
		"default-nameserver":      d.DefaultNameserver,
		"nameserver":              d.Nameserver,
		"fallback":                d.Fallback,
		"proxy-server-nameserver": d.ProxyServerNameserver,
		"fallback-filter": map[string]any{
			"geoip":      d.FallbackFilterGeoIP,
			"geoip-code": d.FallbackFilterCode,
			"ipcidr":     d.FallbackFilterIPCIDR,
		},
	}
	if len(d.NameserverPolicy) > 0 {
		dnsMap["nameserver-policy"] = d.NameserverPolicy
	}
	return setMapScalar(root, "dns", dnsMap)
}

func hasEnabledDNS(root *yaml.Node) bool {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode {
		return false
	}
	en, _ := findMapValue(dnsNode, "enable")
	return en != nil && strings.EqualFold(strings.TrimSpace(en.Value), "true")
}

func applyTUN(root *yaml.Node, s config.Settings) error {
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

func formatCustomRules(rules []config.CustomRule) []string {
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		typ := strings.TrimSpace(r.Type)
		payload := strings.TrimSpace(r.Payload)
		target := strings.TrimSpace(r.Target)
		if typ == "" || target == "" {
			continue
		}
		if strings.EqualFold(typ, "MATCH") {
			out = append(out, fmt.Sprintf("MATCH,%s", target))
			continue
		}
		if payload == "" {
			continue
		}
		line := fmt.Sprintf("%s,%s,%s", typ, payload, target)
		if r.NoResolve && !strings.HasSuffix(strings.ToLower(target), ",no-resolve") {
			line += ",no-resolve"
		}
		out = append(out, line)
	}
	return out
}

func cleanStringList(items []string) []string {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		s := strings.TrimSpace(item)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func runHooksOnBytes(ctx context.Context, hooksDir string, raw []byte) ([]byte, error) {
	tmp, err := os.CreateTemp(os.TempDir(), "glash-hook-*.yaml")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if _, err := RunHooks(ctx, hooksDir, tmpPath); err != nil {
		return nil, err
	}
	return os.ReadFile(tmpPath)
}
