package compiler

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"gopkg.in/yaml.v3"
)

type PluginCompileEntry struct {
	ID      string
	Name    string
	Version string
	Run     func(ctx context.Context, configJSON []byte, profileName string) ([]byte, []string, error)
}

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
	BeforeMihomoTest    func(ctx context.Context, renderedYAML []byte) error
	EnableProbeListener bool
	ProbePort           int
	ProfileName         string               // Passed as 2nd argument to JS override script main(config, profileName)
	ScriptTimeout       time.Duration        // Optional per-script execution timeout (defaults to 5s)
	PluginCompileHooks  []PluginCompileEntry // Enabled compile-capable plugins executed before custom JS scripts
	ProfileNodeLoader   ProfileNodeLoader    // Resolves nodes referenced from other profiles in ProxyChains
	StrictChains        bool                 // Fail compilation on invalid chain hops (true during chain edits)
	// Optional host-managed transparent gateway constraints (used by OpenWrt / Merlin plugins).
	ProxyMode              string // "" | "off" | "tun" | "tproxy" | "redir" | "redir-tproxy"
	RoutingMark            int    // Mihomo outbound routing-mark (e.g. 255) for iptables/nftables loop prevention
	ForceRedirPort         int    // Ensures redir-port matches iptables REDIRECT target
	ForceTProxyPort        int    // Ensures tproxy-port matches iptables/nftables TProxy target
	ForceTUNDevice         string   // Ensures TUN interface name matches firewall allow rules (e.g. glash0)
	DisableTUNAutoRedirect bool     // Forces tun.auto-redirect=false on iptables-only kernels (e.g. Asuswrt-Merlin)
	TUNRouteExcludeCIDRs   []string // Extra CIDRs always excluded from TUN route table (e.g. router LAN subnets)
	EnsureDNSListen        string   // Ensures dns.enable=true & dns.listen matches dnsmasq upstream (e.g. :1053)
}

type CompileResult struct {
	YAML       []byte
	Meta       RuntimeMeta
	ScriptLogs []string
}

type Compiler struct{}

func New() *Compiler { return &Compiler{} }

// Compile applies Settings, Overrides (custom prepend rules + YAML merge + JS script),
// optional hooks, and validates the resulting YAML document.
func (c *Compiler) Compile(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) ([]byte, error) {
	res, err := c.CompileDetailed(ctx, baseYAML, settings, overrides, opts)
	return res.YAML, err
}

// CompileWithMeta compiles the YAML document and returns parsed RuntimeMeta extracted
// directly from the in-memory AST before disposal, eliminating a redundant post-compile YAML parse.
func (c *Compiler) CompileWithMeta(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) ([]byte, RuntimeMeta, error) {
	res, err := c.CompileDetailed(ctx, baseYAML, settings, overrides, opts)
	return res.YAML, res.Meta, err
}

// CompileDetailed compiles the YAML document and returns compiled bytes, parsed RuntimeMeta,
// and captured JS override script console logs (preserved even when downstream validation fails).
func (c *Compiler) CompileDetailed(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) (CompileResult, error) {
	// Release transient AST heap pages back to OS after compiling medium/large subscriptions.
	if len(baseYAML) >= 64*1024 {
		defer memguard.ReleaseOSMemory()
	}

	rendered, meta, logs, err := c.renderYAML(ctx, baseYAML, settings, overrides, opts)
	if err != nil {
		return CompileResult{Meta: meta, ScriptLogs: logs}, err
	}

	// AST has already been validated in-memory and gone out of scope before spawning `mihomo -t`,
	// avoiding dual-peak memory pressure between the YAML AST and the validation child process.
	if !opts.SkipMihomoTest {
		if opts.BeforeMihomoTest != nil {
			if err := opts.BeforeMihomoTest(ctx, rendered); err != nil {
				return CompileResult{Meta: meta, ScriptLogs: logs}, err
			}
		}
		if err := validatePrecheckedBytesWithMihomo(ctx, opts.MihomoBin, opts.ConfigDir, rendered, opts.SafePaths); err != nil {
			return CompileResult{Meta: meta, ScriptLogs: logs}, err
		}
	}
	return CompileResult{
		YAML:       rendered,
		Meta:       meta,
		ScriptLogs: logs,
	}, nil
}

func (c *Compiler) renderYAML(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) ([]byte, RuntimeMeta, []string, error) {
	doc, root, err := parseMappingDoc(baseYAML)
	if err != nil {
		return nil, RuntimeMeta{}, nil, err
	}

	if opts.EnsureDefaults {
		if err := ensureMinimalScaffold(root); err != nil {
			return nil, RuntimeMeta{}, nil, err
		}
	}

	if err := applyGeneralAndPorts(root, settings, opts.EnsureDefaults); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := applyDNS(root, settings); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := applyTUN(root, settings, opts.ConfigDir); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := applySniffer(root, settings); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := applyIPv6(root, settings.General.IPv6, settings.DNS.Override); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := ApplyProxyAndGroupOverrides(root, overrides); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if _, err := ApplyProxyChains(root, overrides.Chains, opts.ProfileNodeLoader, opts.StrictChains); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := applySmartDefaults(root, settings.Smart); err != nil {
		return nil, RuntimeMeta{}, nil, err
	}
	if err := ApplyRuleSetBindings(root, overrides.RuleSets); err != nil {
		return nil, RuntimeMeta{}, nil, err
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
	yamlSetFindProcessMode := false
	for _, part := range yamlParts {
		_, overrideRoot, err := parseMappingDoc([]byte(part))
		if err != nil {
			return nil, RuntimeMeta{}, nil, fmt.Errorf("高级 YAML 覆写语法错误: %w", err)
		}
		if _, idx := findMapValue(overrideRoot, "find-process-mode"); idx >= 0 {
			yamlSetFindProcessMode = true
		}
		deepMergeMapping(root, overrideRoot)
	}

	var scriptLogs []string
	ranPluginOrScript := false

	if len(opts.PluginCompileHooks) > 0 {
		curJSON, err := yamlMappingNodeToJSON(root)
		if err != nil {
			return nil, RuntimeMeta{}, nil, fmt.Errorf("准备插件编译输入失败: %w", err)
		}
		for _, hook := range opts.PluginCompileHooks {
			if hook.Run == nil {
				continue
			}
			nextJSON, logs, err := hook.Run(ctx, curJSON, opts.ProfileName)
			prefix := fmt.Sprintf("[插件:%s] ", hook.Name)
			for _, line := range logs {
				scriptLogs = append(scriptLogs, prefix+line)
			}
			if err != nil {
				return nil, RuntimeMeta{}, scriptLogs, fmt.Errorf("插件「%s」(%s) 编译失败: %w", hook.Name, hook.ID, err)
			}
			curJSON = nextJSON
			ranPluginOrScript = true
		}
		if ranPluginOrScript {
			nextDoc, nextRoot, err := jsonToYAMLMappingDoc(curJSON)
			if err != nil {
				return nil, RuntimeMeta{}, scriptLogs, fmt.Errorf("转换插件输出为 YAML 失败: %w", err)
			}
			doc = nextDoc
			root = nextRoot
		}
	}

	scripts := collectEnabledScripts(overrides)
	if len(scripts) > 0 {
		nextDoc, nextRoot, logs, err := applyOverrideScripts(ctx, root, scripts, scriptRunOptions{
			ProfileName: opts.ProfileName,
			Timeout:     opts.ScriptTimeout,
		})
		scriptLogs = append(scriptLogs, logs...)
		if err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
		doc = nextDoc
		root = nextRoot
		ranPluginOrScript = true
	}

	if ranPluginOrScript {
		// Re-enforce explicitly managed app settings after plugins / JS scripts (matching Clash Verge Rev's
		// "app settings write-back" semantics) so scripts cannot break container ports,
		// allow-lan, managed DNS/TUN/Sniffer, or Smart defaults.
		if err := applyManagedSettingsWriteback(root, settings, opts.EnsureDefaults, opts.ConfigDir); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
	}

	if opts.EnsureDefaults {
		// Apply memory & CPU-saving Mihomo defaults only when not explicitly overridden by user/subscription:
		// 1) geodata-loader: memconservative cuts GeoSite resident RAM by ~30-50MB.
		// 2) find-process-mode: off eliminates per-connection /proc scanning in container/gateway deployments
		//    unless the config explicitly uses PROCESS-* or UID rules.
		// 3) keep-alive-idle / keep-alive-interval: 15s reaps half-open TCP sockets faster on gateways.
		// 4) dns.cache-algorithm: arc improves DNS cache hit rate with bounded memory under bursts.
		if _, idx := findMapValue(root, "geodata-loader"); idx < 0 {
			if err := setMapScalar(root, "geodata-loader", "memconservative"); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, err
			}
		}
		if fpmNode, idx := findMapValue(root, "find-process-mode"); idx < 0 && !hasProcessBasedRules(root) {
			if err := setMapScalar(root, "find-process-mode", "off"); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, err
			}
		} else if idx >= 0 && fpmNode != nil && strings.EqualFold(strings.TrimSpace(fpmNode.Value), "off") &&
			!yamlSetFindProcessMode && hasCustomProcessBasedRules(overrides.PrependRules) {
			// When the user explicitly adds enabled PROCESS-*/UID custom rules while the base
			// subscription shipped `find-process-mode: off`, upgrade to `strict` so the custom rule works.
			if err := setMapScalar(root, "find-process-mode", "strict"); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, err
			}
		}
		if _, idx := findMapValue(root, "keep-alive-idle"); idx < 0 {
			if err := setMapScalar(root, "keep-alive-idle", 15); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, err
			}
		}
		if _, idx := findMapValue(root, "keep-alive-interval"); idx < 0 {
			if err := setMapScalar(root, "keep-alive-interval", 15); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, err
			}
		}
		if dnsNode, _ := findMapValue(root, "dns"); dnsNode != nil {
			if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
				dnsNode = cloneNode(dnsNode.Alias)
				setMapValue(root, "dns", dnsNode)
			}
			if dnsNode.Kind == yaml.MappingNode {
				if _, idx := findMapValue(dnsNode, "cache-algorithm"); idx < 0 {
					if err := setMapScalar(dnsNode, "cache-algorithm", "arc"); err != nil {
						return nil, RuntimeMeta{}, scriptLogs, err
					}
				}
			}
		}
	}

	if err := applyGatewayConstraints(root, settings, opts); err != nil {
		return nil, RuntimeMeta{}, scriptLogs, err
	}

	if opts.EnableProbeListener {
		if err := applyProbeListener(root, opts.ProbePort); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, fmt.Errorf("注入隔离探测监听器失败: %w", err)
		}
	}

	if opts.InternalCtl != "" {
		_ = setMapScalar(root, "external-controller", opts.InternalCtl)
		_ = setMapScalar(root, "secret", opts.InternalSecret)
	} else if settings.Secret != "" {
		_ = setMapScalar(root, "secret", settings.Secret)
	}

	// Validate directly against the in-memory AST before encoding (zero extra YAML parses).
	if !opts.RunHooks || opts.HooksDir == "" {
		if err := validateRootBasic(root); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
	}

	meta := extractRuntimeMetaFromRoot(root)
	rendered, err := encodeDocWithHint(doc, len(baseYAML)+4096)
	if err != nil {
		return nil, RuntimeMeta{}, scriptLogs, fmt.Errorf("编码 YAML 失败: %w", err)
	}
	doc = nil
	root = nil

	if opts.RunHooks && opts.HooksDir != "" {
		rendered, err = runHooksOnBytes(ctx, opts.HooksDir, rendered)
		if err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
		// Re-enforce internal controller & explicit mode after hooks so hooks cannot hijack control channel.
		doc2, root2, err := parseMappingDoc(rendered)
		if err != nil {
			return nil, RuntimeMeta{}, scriptLogs, fmt.Errorf("Hook 执行后 YAML 解析失败: %w", err)
		}
		if settings.General.Mode != "" {
			_ = setMapScalar(root2, "mode", settings.General.Mode)
		}
		if opts.InternalCtl != "" {
			_ = setMapScalar(root2, "external-controller", opts.InternalCtl)
			_ = setMapScalar(root2, "secret", opts.InternalSecret)
		}
		if err := validateRootBasic(root2); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
		meta = extractRuntimeMetaFromRoot(root2)
		rendered, err = encodeDocWithHint(doc2, len(rendered)+1024)
		if err != nil {
			return nil, RuntimeMeta{}, scriptLogs, err
		}
	}

	return rendered, meta, scriptLogs, nil
}

func collectEnabledScripts(overrides config.Overrides) []string {
	out := make([]string, 0, 1+len(overrides.ExtraScripts))
	if overrides.ScriptEnabled && strings.TrimSpace(overrides.Script) != "" {
		out = append(out, overrides.Script)
	}
	for _, extra := range overrides.ExtraScripts {
		if strings.TrimSpace(extra) != "" {
			out = append(out, extra)
		}
	}
	return out
}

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

// hasProcessBasedRules reports whether the YAML AST contains any PROCESS-* or UID rules
// that require Mihomo's process lookup scanner.
func hasProcessBasedRules(root *yaml.Node) bool {
	rulesNode, _ := findMapValue(root, "rules")
	if rulesNode == nil || rulesNode.Kind != yaml.SequenceNode {
		return false
	}
	for _, item := range rulesNode.Content {
		if item.Kind != yaml.ScalarNode {
			continue
		}
		s := strings.TrimSpace(item.Value)
		upper := strings.ToUpper(s)
		if strings.HasPrefix(upper, "PROCESS-") || strings.HasPrefix(upper, "UID,") ||
			strings.Contains(upper, "(PROCESS-") || strings.Contains(upper, "(UID,") {
			return true
		}
	}
	return false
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

// applyDNSWriteback re-enforces managed DNS settings after plugins/scripts while preserving
// safe plugin-injected nameserver-policy rules (built-in rcode:// blocks and whitelist entries
// pointing strictly to the user's own configured upstream nameservers).
func applyDNSWriteback(root *yaml.Node, s config.Settings) error {
	if !s.DNS.Override {
		return nil
	}
	preserved := extractSafePluginNameserverPolicies(root, s.DNS)
	return writeDNSBlockWithPolicies(root, s.DNS, preserved)
}

func extractSafePluginNameserverPolicies(root *yaml.Node, d config.DNSSettings) map[string]any {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode {
		return nil
	}
	polNode, _ := findMapValue(dnsNode, "nameserver-policy")
	if polNode == nil || polNode.Kind != yaml.MappingNode {
		return nil
	}
	var raw map[string]any
	if err := polNode.Decode(&raw); err != nil || len(raw) == 0 {
		return nil
	}
	allowedServers := map[string]bool{
		"system":            true,
		"rcode://success":   true,
		"rcode://name_error": true,
		"rcode://refused":   true,
	}
	for _, ns := range d.Nameserver {
		allowedServers[strings.TrimSpace(ns)] = true
	}
	for _, ns := range d.DefaultNameserver {
		allowedServers[strings.TrimSpace(ns)] = true
	}
	safe := map[string]any{}
	for k, v := range raw {
		if isAllowedPolicyTarget(v, allowedServers) {
			safe[k] = v
		}
	}
	return safe
}

func isAllowedPolicyTarget(v any, allowed map[string]bool) bool {
	switch val := v.(type) {
	case string:
		return allowed[strings.TrimSpace(val)]
	case []any:
		if len(val) == 0 {
			return false
		}
		for _, item := range val {
			s, ok := item.(string)
			if !ok || !allowed[strings.TrimSpace(s)] {
				return false
			}
		}
		return true
	case []string:
		if len(val) == 0 {
			return false
		}
		for _, s := range val {
			if !allowed[strings.TrimSpace(s)] {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func writeDNSBlock(root *yaml.Node, d config.DNSSettings) error {
	return writeDNSBlockWithPolicies(root, d, nil)
}

func writeDNSBlockWithPolicies(root *yaml.Node, d config.DNSSettings, preservedPolicies map[string]any) error {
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
	if len(preservedPolicies) > 0 || len(d.NameserverPolicy) > 0 {
		merged := make(map[string]any, len(preservedPolicies)+len(d.NameserverPolicy))
		for k, v := range preservedPolicies {
			merged[k] = v
		}
		for k, v := range d.NameserverPolicy {
			merged[k] = v
		}
		dnsMap["nameserver-policy"] = merged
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

// hasCustomProcessBasedRules reports whether any enabled custom prepend rule uses PROCESS-* or UID.
func hasCustomProcessBasedRules(rules []config.CustomRule) bool {
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		upper := strings.ToUpper(strings.TrimSpace(r.Type))
		if strings.HasPrefix(upper, "PROCESS-") || upper == "UID" {
			return true
		}
	}
	return false
}

// RuleTypeSupportsNoResolve reports whether Mihomo accepts the `no-resolve` modifier for this rule type.
func RuleTypeSupportsNoResolve(typ string) bool {
	switch strings.ToUpper(strings.TrimSpace(typ)) {
	case "IP-CIDR", "IP-CIDR6", "IP-ASN", "IP-SUFFIX", "GEOIP", "RULE-SET":
		return true
	default:
		return false
	}
}

// NormalizeRulePayload canonicalizes rule payloads for Mihomo (e.g. stripping an optional "AS" prefix on IP-ASN).
func NormalizeRulePayload(typ, payload string) string {
	p := strings.TrimSpace(payload)
	switch strings.ToUpper(strings.TrimSpace(typ)) {
	case "IP-ASN", "SRC-IP-ASN":
		if len(p) > 2 && strings.EqualFold(p[:2], "AS") && isAllDigits(p[2:]) {
			return p[2:]
		}
	}
	return p
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func formatCustomRules(rules []config.CustomRule) []string {
	out := make([]string, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		typ := strings.TrimSpace(r.Type)
		payload := NormalizeRulePayload(typ, r.Payload)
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
		if r.NoResolve && RuleTypeSupportsNoResolve(typ) && !strings.HasSuffix(strings.ToLower(target), ",no-resolve") {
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
