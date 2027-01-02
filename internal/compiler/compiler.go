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
	HomeGateway         *config.HomeGatewayConfig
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
	// Optional non-root Android APK sandbox hardening (used by android/go-daemon).
	AndroidSandbox        bool     // Enables Android-safe config sanitization (DNS, routing-mark, interface-name, bind-address, fake-ip-range)
	AndroidSystemDNS      []string // Live underlying Android physical network DNS IPs (replaces broken `system`/`dhcp://`)
	AndroidPrivateDNSHost string   // Active Android Strict Private DNS DoT hostname (exempted from Fake-IP)
}

type CompileResult struct {
	YAML          []byte
	Meta          RuntimeMeta
	ScriptLogs    []string
	ChainStatuses []ChainCompileStatus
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

	rendered, meta, logs, chainStatuses, err := c.renderYAML(ctx, baseYAML, settings, overrides, opts)
	if err != nil {
		return CompileResult{Meta: meta, ScriptLogs: logs, ChainStatuses: chainStatuses}, err
	}

	// AST has already been validated in-memory and gone out of scope before spawning `mihomo -t`,
	// avoiding dual-peak memory pressure between the YAML AST and the validation child process.
	if !opts.SkipMihomoTest {
		if opts.BeforeMihomoTest != nil {
			if err := opts.BeforeMihomoTest(ctx, rendered); err != nil {
				return CompileResult{Meta: meta, ScriptLogs: logs, ChainStatuses: chainStatuses}, err
			}
		}
		if err := validatePrecheckedBytesWithMihomo(ctx, opts.MihomoBin, opts.ConfigDir, rendered, opts.SafePaths); err != nil {
			return CompileResult{Meta: meta, ScriptLogs: logs, ChainStatuses: chainStatuses}, err
		}
	}
	return CompileResult{
		YAML:          rendered,
		Meta:          meta,
		ScriptLogs:    logs,
		ChainStatuses: chainStatuses,
	}, nil
}

func (c *Compiler) renderYAML(
	ctx context.Context,
	baseYAML []byte,
	settings config.Settings,
	overrides config.Overrides,
	opts Options,
) ([]byte, RuntimeMeta, []string, []ChainCompileStatus, error) {
	doc, root, err := parseMappingDoc(baseYAML)
	if err != nil {
		return nil, RuntimeMeta{}, nil, nil, err
	}
	if err := applyCoreLayers(root, settings, overrides, opts); err != nil {
		return nil, RuntimeMeta{}, nil, nil, err
	}
	overrideFlags, err := mergeYAMLOverrides(root, overrides)
	if err != nil {
		return nil, RuntimeMeta{}, nil, nil, err
	}

	var prePluginMembers map[string]struct{}
	if HasGroupOverrides(overrides) {
		prePluginMembers = collectDefinedMemberNames(root)
	}

	doc, root, scriptLogs, ranPluginOrScript, err := runPluginsAndScripts(ctx, doc, root, overrides, opts)
	if err != nil {
		return nil, RuntimeMeta{}, scriptLogs, nil, err
	}
	if ranPluginOrScript {
		// Preserve user UI strategy-group overrides (including custom GLOBAL or edits to plugin-generated
		// groups) when compile plugins such as region-auto-routing regenerate proxy-groups, while pruning
		// member references to proxies/groups that compile plugins (e.g. node-cleaner) intentionally dropped.
		if HasGroupOverrides(overrides) {
			if err := ApplyGroupOverrides(root, overrides); err != nil {
				return nil, RuntimeMeta{}, scriptLogs, nil, err
			}
			postPluginMembers := collectDefinedMemberNames(root)
			if dropped := diffDroppedMemberNames(prePluginMembers, postPluginMembers); len(dropped) > 0 {
				pruneGroupMemberReferences(root, dropped)
			}
		}
		// Re-enforce explicitly managed app settings after plugins / JS scripts (matching Clash Verge Rev's
		// "app settings write-back" semantics) so scripts cannot break container ports,
		// allow-lan, managed DNS/TUN/Sniffer, or Smart defaults.
		if err := applyManagedSettingsWriteback(root, settings, opts.EnsureDefaults, opts.ConfigDir); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, nil, err
		}
	}
	// Apply declarative proxy chains AFTER YAML overrides, compile plugins (e.g. region-auto-routing,
	// node-cleaner), JS override scripts, and post-plugin group overrides so chains can reference
	// dynamically synthesized strategy groups/nodes as entry hops and attach to them cleanly without
	// being wiped or polluted into auto-test groups.
	chainStatuses, err := ApplyProxyChains(root, overrides.Chains, opts.ProfileNodeLoader, opts.StrictChains)
	if err != nil {
		return nil, RuntimeMeta{}, scriptLogs, chainStatuses, err
	}
	if hasActiveChainStatus(chainStatuses) && len(overrides.GroupMemberAdds) > 0 {
		applyIncrementalGroupMembers(root, overrides.GroupMemberAdds, overrides.GroupMemberRemovals)
	}
	// Strip any dangling `rule-set:<name>` selectors in DNS policies/filters whose provider
	// no longer exists in `rule-providers` (e.g. after downstream JS scripts or overrides replace providers).
	pruneDanglingDNSRuleSets(root)
	if opts.EnsureDefaults {
		if err := applyDefaultOptimizations(root, settings, overrides, overrideFlags); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, chainStatuses, err
		}
	}
	if err := applyRuntimeInjections(root, settings, opts); err != nil {
		return nil, RuntimeMeta{}, scriptLogs, chainStatuses, err
	}

	// Validate directly against the in-memory AST before encoding (zero extra YAML parses).
	if !opts.RunHooks || opts.HooksDir == "" {
		if err := validateRootBasic(root); err != nil {
			return nil, RuntimeMeta{}, scriptLogs, chainStatuses, err
		}
	}

	meta := extractRuntimeMetaFromRoot(root)
	rendered, err := encodeDocWithHint(doc, len(baseYAML)+4096)
	if err != nil {
		return nil, RuntimeMeta{}, scriptLogs, chainStatuses, fmt.Errorf("编码 YAML 失败: %w", err)
	}
	doc = nil
	root = nil

	if opts.RunHooks && opts.HooksDir != "" {
		rendered, meta, err = finalizePostHooks(ctx, rendered, settings, opts)
		if err != nil {
			return nil, RuntimeMeta{}, scriptLogs, chainStatuses, err
		}
	}
	return rendered, meta, scriptLogs, chainStatuses, nil
}

func applyCoreLayers(root *yaml.Node, settings config.Settings, overrides config.Overrides, opts Options) error {
	if opts.EnsureDefaults {
		if err := ensureMinimalScaffold(root); err != nil {
			return err
		}
	}
	if err := applyGeneralAndPorts(root, settings, opts.EnsureDefaults); err != nil {
		return err
	}
	if err := applyDNS(root, settings); err != nil {
		return err
	}
	if err := applyTUN(root, settings, opts.ConfigDir); err != nil {
		return err
	}
	if err := applySniffer(root, settings); err != nil {
		return err
	}
	if err := applyIPv6(root, settings.General.IPv6, settings.DNS.Override); err != nil {
		return err
	}
	if err := ApplyProxyAndGroupOverrides(root, overrides); err != nil {
		return err
	}
	if err := applySmartDefaults(root, settings.Smart); err != nil {
		return err
	}
	if err := ApplyRuleSetBindings(root, overrides.RuleSets); err != nil {
		return err
	}
	prependRules(root, formatCustomRules(overrides.PrependRules))
	return nil
}

func mergeYAMLOverrides(root *yaml.Node, overrides config.Overrides) (yamlOverrideFlags, error) {
	yamlParts := make([]string, 0, 1+len(overrides.ExtraYAMLOverrides))
	if strings.TrimSpace(overrides.YAMLOverride) != "" {
		yamlParts = append(yamlParts, overrides.YAMLOverride)
	}
	for _, extra := range overrides.ExtraYAMLOverrides {
		if strings.TrimSpace(extra) != "" {
			yamlParts = append(yamlParts, extra)
		}
	}
	flags := newYAMLOverrideFlags()
	for _, part := range yamlParts {
		_, overrideRoot, err := parseMappingDoc([]byte(part))
		if err != nil {
			return flags, fmt.Errorf("高级 YAML 覆写语法错误: %w", err)
		}
		collectYAMLOverrideFlags(overrideRoot, &flags)
		deepMergeMapping(root, overrideRoot)
	}
	return flags, nil
}

func runPluginsAndScripts(
	ctx context.Context,
	doc, root *yaml.Node,
	overrides config.Overrides,
	opts Options,
) (*yaml.Node, *yaml.Node, []string, bool, error) {
	hasActivePluginHooks := false
	for _, hook := range opts.PluginCompileHooks {
		if hook.Run != nil {
			hasActivePluginHooks = true
			break
		}
	}
	scripts := collectEnabledScripts(overrides)
	if !hasActivePluginHooks && len(scripts) == 0 {
		return doc, root, nil, false, nil
	}

	curJSON, err := yamlMappingNodeToJSON(root)
	if err != nil {
		return nil, nil, nil, false, fmt.Errorf("准备插件/脚本编译输入失败: %w", err)
	}
	// Release the YAML AST before executing plugins / JS VMs to avoid 4-6x peak heap amplification.
	doc = nil
	root = nil

	var scriptLogs []string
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
			return nil, nil, scriptLogs, false, fmt.Errorf("插件「%s」(%s) 编译失败: %w", hook.Name, hook.ID, err)
		}
		curJSON = nextJSON
	}

	if len(scripts) > 0 {
		nextJSON, logs, err := applyOverrideScriptsJSON(ctx, curJSON, scripts, scriptRunOptions{
			ProfileName: opts.ProfileName,
			Timeout:     opts.ScriptTimeout,
		})
		scriptLogs = append(scriptLogs, logs...)
		if err != nil {
			return nil, nil, scriptLogs, false, err
		}
		curJSON = nextJSON
	}

	nextDoc, nextRoot, err := jsonToYAMLMappingDoc(curJSON)
	curJSON = nil
	if err != nil {
		return nil, nil, scriptLogs, false, fmt.Errorf("转换插件/脚本输出为 YAML 失败: %w", err)
	}
	return nextDoc, nextRoot, scriptLogs, true, nil
}

func applyRuntimeInjections(root *yaml.Node, settings config.Settings, opts Options) error {
	if err := applyGatewayConstraints(root, settings, opts); err != nil {
		return err
	}
	if err := applyAndroidConstraints(root, settings, opts); err != nil {
		return err
	}
	if opts.HomeGateway != nil {
		if err := applyHomeGateway(root, opts.HomeGateway, opts); err != nil {
			return fmt.Errorf("注入回家网关配置失败: %w", err)
		}
	}
	if opts.EnableProbeListener {
		if err := applyProbeListener(root, opts.ProbePort); err != nil {
			return fmt.Errorf("注入隔离探测监听器失败: %w", err)
		}
	}
	if opts.InternalCtl != "" {
		_ = setMapScalar(root, "external-controller", opts.InternalCtl)
		_ = setMapScalar(root, "secret", opts.InternalSecret)
	} else if settings.Secret != "" {
		_ = setMapScalar(root, "secret", settings.Secret)
	}
	return nil
}

func finalizePostHooks(ctx context.Context, rendered []byte, settings config.Settings, opts Options) ([]byte, RuntimeMeta, error) {
	rendered, err := runHooksOnBytes(ctx, opts.HooksDir, rendered)
	if err != nil {
		return nil, RuntimeMeta{}, err
	}
	// Re-enforce internal controller & explicit mode after hooks so hooks cannot hijack control channel.
	doc2, root2, err := parseMappingDoc(rendered)
	if err != nil {
		return nil, RuntimeMeta{}, fmt.Errorf("Hook 执行后 YAML 解析失败: %w", err)
	}
	if settings.General.Mode != "" {
		_ = setMapScalar(root2, "mode", settings.General.Mode)
	}
	if opts.InternalCtl != "" {
		_ = setMapScalar(root2, "external-controller", opts.InternalCtl)
		_ = setMapScalar(root2, "secret", opts.InternalSecret)
	}
	if err := validateRootBasic(root2); err != nil {
		return nil, RuntimeMeta{}, err
	}
	meta := extractRuntimeMetaFromRoot(root2)
	rendered, err = encodeDocWithHint(doc2, len(rendered)+1024)
	if err != nil {
		return nil, RuntimeMeta{}, err
	}
	return rendered, meta, nil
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
