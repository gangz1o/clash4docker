package compiler

import (
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"gopkg.in/yaml.v3"
)

type yamlOverrideFlags struct {
	findProcessMode bool
	geodataLoader   bool
	tcpConcurrent   bool
	storeFakeIP     bool
	keepAlive       bool
	externalUI      bool
	externalUIURL   bool
	geoAutoUpdate   bool
	dnsPreferH3     bool
	ruleProviders   map[string]bool
}

func newYAMLOverrideFlags() yamlOverrideFlags {
	return yamlOverrideFlags{ruleProviders: map[string]bool{}}
}

func collectYAMLOverrideFlags(overrideRoot *yaml.Node, flags *yamlOverrideFlags) {
	if _, idx := findMapValue(overrideRoot, "find-process-mode"); idx >= 0 {
		flags.findProcessMode = true
	}
	if _, idx := findMapValue(overrideRoot, "geodata-loader"); idx >= 0 {
		flags.geodataLoader = true
	}
	if _, idx := findMapValue(overrideRoot, "tcp-concurrent"); idx >= 0 {
		flags.tcpConcurrent = true
	}
	for _, kaKey := range []string{"disable-keep-alive", "keep-alive-idle", "keep-alive-interval"} {
		if _, idx := findMapValue(overrideRoot, kaKey); idx >= 0 {
			flags.keepAlive = true
			break
		}
	}
	if _, idx := findMapValue(overrideRoot, "external-ui"); idx >= 0 {
		flags.externalUI = true
	}
	if _, idx := findMapValue(overrideRoot, "external-ui-url"); idx >= 0 {
		flags.externalUIURL = true
	}
	if _, idx := findMapValue(overrideRoot, "geo-auto-update"); idx >= 0 {
		flags.geoAutoUpdate = true
	}
	if profNode, _ := findMapValue(overrideRoot, "profile"); profNode != nil && profNode.Kind == yaml.MappingNode {
		if _, idx := findMapValue(profNode, "store-fake-ip"); idx >= 0 {
			flags.storeFakeIP = true
		}
	}
	if dnsNode, _ := findMapValue(overrideRoot, "dns"); dnsNode != nil && dnsNode.Kind == yaml.MappingNode {
		if _, idx := findMapValue(dnsNode, "prefer-h3"); idx >= 0 {
			flags.dnsPreferH3 = true
		}
	}
	if rpNode, _ := findMapValue(overrideRoot, "rule-providers"); rpNode != nil && rpNode.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(rpNode.Content); i += 2 {
			flags.ruleProviders[strings.TrimSpace(rpNode.Content[i].Value)] = true
		}
	}
}

func applyDefaultOptimizations(
	root *yaml.Node,
	settings config.Settings,
	overrides config.Overrides,
	flags yamlOverrideFlags,
) error {
	tightMem := memguard.IsTightMemory()
	mobileTarget := memguard.IsMobile()
	desktopTarget := memguard.IsDesktop()

	// 1) geodata-loader: memconservative cuts GeoSite resident RAM by ~30-50MB.
	//    Under tight memory / mobile, force memconservative even over subscription `standard`
	//    unless explicitly overridden in user YAML overrides.
	if _, idx := findMapValue(root, "geodata-loader"); idx < 0 || ((tightMem || mobileTarget) && !flags.geodataLoader) {
		if err := setMapScalar(root, "geodata-loader", "memconservative"); err != nil {
			return err
		}
	}

	// 2) find-process-mode: off eliminates per-connection /proc scanning unless PROCESS-* or UID rules exist.
	if err := applyFindProcessModeDefault(root, overrides, flags.findProcessMode); err != nil {
		return err
	}

	// 3) TCP keep-alive tuning per target power profile.
	if err := applyKeepAliveProfile(root, mobileTarget, desktopTarget, flags.keepAlive); err != nil {
		return err
	}

	// 4) Tight-memory & mobile hardening over third-party subscription defaults.
	if tightMem || mobileTarget {
		if err := applyTightMemoryHardening(root, settings, flags); err != nil {
			return err
		}
	}

	// 5) dns.cache-algorithm: arc (and dns.prefer-h3: false on tight-memory / mobile).
	return applyDNSDefaultTuning(root, settings, tightMem || mobileTarget, flags.dnsPreferH3)
}

func applyFindProcessModeDefault(root *yaml.Node, overrides config.Overrides, yamlSetFindProcessMode bool) error {
	if fpmNode, idx := findMapValue(root, "find-process-mode"); idx < 0 && !hasProcessBasedRules(root) {
		return setMapScalar(root, "find-process-mode", "off")
	} else if idx >= 0 && fpmNode != nil && strings.EqualFold(strings.TrimSpace(fpmNode.Value), "off") &&
		!yamlSetFindProcessMode && hasCustomProcessBasedRules(overrides.PrependRules) {
		return setMapScalar(root, "find-process-mode", "strict")
	}
	return nil
}

// applyKeepAliveProfile selects battery-safe Mihomo TCP keepalive settings per platform:
// - Android / mobile: emit `disable-keep-alive: true` so idle sockets never prevent cellular RRC_IDLE.
// - Desktop (macOS/Windows): relaxed 300s idle / 60s interval for laptop battery longevity.
// - AC-powered Linux router/server gateways: 15s idle / 15s interval to reap half-open sockets quickly.
func applyKeepAliveProfile(root *yaml.Node, mobileTarget, desktopTarget, yamlSetKeepAlive bool) error {
	switch {
	case mobileTarget:
		if !yamlSetKeepAlive {
			deleteMapKey(root, "keep-alive-idle")
			deleteMapKey(root, "keep-alive-interval")
			return setMapScalar(root, "disable-keep-alive", true)
		}
	case desktopTarget:
		if _, idx := findMapValue(root, "keep-alive-idle"); idx < 0 {
			if err := setMapScalar(root, "keep-alive-idle", 300); err != nil {
				return err
			}
		}
		if _, idx := findMapValue(root, "keep-alive-interval"); idx < 0 {
			return setMapScalar(root, "keep-alive-interval", 60)
		}
	default:
		if _, idx := findMapValue(root, "keep-alive-idle"); idx < 0 {
			if err := setMapScalar(root, "keep-alive-idle", 15); err != nil {
				return err
			}
		}
		if _, idx := findMapValue(root, "keep-alive-interval"); idx < 0 {
			return setMapScalar(root, "keep-alive-interval", 15)
		}
	}
	return nil
}

func applyTightMemoryHardening(root *yaml.Node, settings config.Settings, flags yamlOverrideFlags) error {
	if !settings.ForceUnifiedDelayAndTCPConcurr && !flags.tcpConcurrent {
		if err := setMapScalar(root, "tcp-concurrent", false); err != nil {
			return err
		}
	}
	if !flags.storeFakeIP {
		if err := enforceProfileStoreFakeIPFalse(root); err != nil {
			return err
		}
	}
	if !flags.externalUI {
		deleteMapKey(root, "external-ui")
	}
	if !flags.externalUIURL {
		deleteMapKey(root, "external-ui-url")
	}
	if !flags.geoAutoUpdate {
		deleteMapKey(root, "geo-auto-update")
	}
	clampSubscriptionRuleProviderIntervals(root, 3600, flags.ruleProviders)
	ensureLazyProxyGroups(root)
	return nil
}

func applyDNSDefaultTuning(root *yaml.Node, settings config.Settings, tightOrMobile, yamlSetDNSPreferH3 bool) error {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil {
		return nil
	}
	if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
		dnsNode = cloneNode(dnsNode.Alias)
		setMapValue(root, "dns", dnsNode)
	}
	if dnsNode.Kind != yaml.MappingNode {
		return nil
	}
	if _, idx := findMapValue(dnsNode, "cache-algorithm"); idx < 0 {
		if err := setMapScalar(dnsNode, "cache-algorithm", "arc"); err != nil {
			return err
		}
	}
	if tightOrMobile && !yamlSetDNSPreferH3 && !settings.DNS.Override {
		return setMapScalar(dnsNode, "prefer-h3", false)
	}
	return nil
}

func enforceProfileStoreFakeIPFalse(root *yaml.Node) error {
	profileNode, _ := findMapValue(root, "profile")
	if profileNode == nil {
		return setMapScalar(root, "profile", map[string]any{
			"store-selected": true,
			"store-fake-ip":  false,
		})
	}
	if profileNode.Kind == yaml.AliasNode && profileNode.Alias != nil {
		profileNode = cloneNode(profileNode.Alias)
		setMapValue(root, "profile", profileNode)
	}
	if profileNode.Kind != yaml.MappingNode {
		return nil
	}
	return setMapScalar(profileNode, "store-fake-ip", false)
}

func clampSubscriptionRuleProviderIntervals(root *yaml.Node, minInterval int, userOverridden map[string]bool) {
	rpNode, _ := findMapValue(root, "rule-providers")
	if rpNode == nil {
		return
	}
	if rpNode.Kind == yaml.AliasNode && rpNode.Alias != nil {
		rpNode = cloneNode(rpNode.Alias)
		setMapValue(root, "rule-providers", rpNode)
	}
	if rpNode.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(rpNode.Content); i += 2 {
		name := strings.TrimSpace(rpNode.Content[i].Value)
		if userOverridden[name] {
			continue
		}
		spec := rpNode.Content[i+1]
		if spec.Kind == yaml.AliasNode && spec.Alias != nil {
			spec = cloneNode(spec.Alias)
			rpNode.Content[i+1] = spec
		}
		if spec.Kind != yaml.MappingNode {
			continue
		}
		ivNode, idx := findMapValue(spec, "interval")
		if idx < 0 || ivNode == nil || ivNode.Kind != yaml.ScalarNode {
			continue
		}
		if iv, err := strconv.Atoi(strings.TrimSpace(ivNode.Value)); err == nil && iv > 0 && iv < minInterval {
			_ = setMapScalar(spec, "interval", minInterval)
		}
	}
}

func ensureLazyProxyGroups(root *yaml.Node) {
	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
		return
	}
	for i, item := range groupsNode.Content {
		if item.Kind == yaml.AliasNode && item.Alias != nil {
			item = cloneNode(item.Alias)
			groupsNode.Content[i] = item
		}
		if item.Kind != yaml.MappingNode {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(readStrKey(item, "type")))
		if typ != "url-test" && typ != "fallback" {
			continue
		}
		if _, idx := findMapValue(item, "lazy"); idx < 0 {
			_ = setMapScalar(item, "lazy", true)
		}
	}
}
