package compiler

import (
	"sort"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

type orderedPolicyEntry struct {
	Key string
	Val any
}

func applyDNS(root *yaml.Node, s config.Settings) error {
	if !s.DNS.Override {
		return nil
	}
	return writeDNSBlock(root, s.DNS)
}

// applyDNSWriteback re-enforces managed DNS settings after plugins/scripts while preserving
// safe plugin-injected nameserver-policy rules (built-in rcode:// blocks and whitelist entries
// pointing strictly to the user's own configured upstream nameservers) in their original order.
func applyDNSWriteback(root *yaml.Node, s config.Settings) error {
	if !s.DNS.Override {
		return nil
	}
	preserved := extractSafePluginNameserverPolicies(root, s.DNS)
	return writeDNSBlockWithPolicies(root, s.DNS, preserved)
}

func extractSafePluginNameserverPolicies(root *yaml.Node, d config.DNSSettings) []orderedPolicyEntry {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode {
		return nil
	}
	polNode, _ := findMapValue(dnsNode, "nameserver-policy")
	if polNode == nil || polNode.Kind != yaml.MappingNode {
		return nil
	}
	allowedServers := map[string]bool{
		"system":             true,
		"rcode://success":    true,
		"rcode://name_error": true,
		"rcode://refused":    true,
	}
	for _, ns := range d.Nameserver {
		allowedServers[strings.TrimSpace(ns)] = true
	}
	for _, ns := range d.DefaultNameserver {
		allowedServers[strings.TrimSpace(ns)] = true
	}
	validProviders := collectRuleProviderNames(root)
	var safe []orderedPolicyEntry
	for i := 0; i+1 < len(polNode.Content); i += 2 {
		k := strings.TrimSpace(polNode.Content[i].Value)
		if k == "" {
			continue
		}
		prunedKey, ok := filterRuleSetSelectorKey(k, validProviders)
		if !ok {
			continue
		}
		var v any
		if err := polNode.Content[i+1].Decode(&v); err != nil {
			continue
		}
		if isAllowedPolicyTarget(v, allowedServers) {
			safe = append(safe, orderedPolicyEntry{Key: prunedKey, Val: v})
		}
	}
	return safe
}

func collectRuleProviderNames(root *yaml.Node) map[string]bool {
	out := map[string]bool{}
	rpNode, _ := findMapValue(root, "rule-providers")
	if rpNode == nil {
		return out
	}
	if rpNode.Kind == yaml.AliasNode && rpNode.Alias != nil {
		rpNode = rpNode.Alias
	}
	if rpNode.Kind != yaml.MappingNode {
		return out
	}
	for i := 0; i+1 < len(rpNode.Content); i += 2 {
		name := strings.TrimSpace(rpNode.Content[i].Value)
		if name != "" {
			out[name] = true
		}
	}
	return out
}

// filterRuleSetSelectorKey validates any "rule-set:a,b,c" key against defined rule-providers.
// Non-rule-set selectors pass through unchanged; rule-set keys keep only existing providers.
func filterRuleSetSelectorKey(key string, validProviders map[string]bool) (string, bool) {
	trimmed := strings.TrimSpace(key)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "rule-set:") {
		return trimmed, true
	}
	rest := trimmed[len("rule-set:"):]
	parts := strings.Split(rest, ",")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		name := strings.TrimSpace(p)
		if name != "" && validProviders[name] {
			kept = append(kept, name)
		}
	}
	if len(kept) == 0 {
		return "", false
	}
	return "rule-set:" + strings.Join(kept, ","), true
}

// pruneDanglingDNSRuleSets removes any `rule-set:<name>` references from DNS selectors
// (`nameserver-policy`, `proxy-server-nameserver-policy`, `fake-ip-filter`) whose provider
// does not exist in top-level `rule-providers`, preventing Mihomo startup/validation errors.
func pruneDanglingDNSRuleSets(root *yaml.Node) {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil {
		return
	}
	if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
		dnsNode = cloneNode(dnsNode.Alias)
		setMapValue(root, "dns", dnsNode)
	}
	if dnsNode.Kind != yaml.MappingNode {
		return
	}
	validProviders := collectRuleProviderNames(root)

	for _, mapKey := range []string{"nameserver-policy", "proxy-server-nameserver-policy"} {
		polNode, _ := findMapValue(dnsNode, mapKey)
		if polNode == nil {
			continue
		}
		if polNode.Kind == yaml.AliasNode && polNode.Alias != nil {
			polNode = cloneNode(polNode.Alias)
			setMapValue(dnsNode, mapKey, polNode)
		}
		if polNode.Kind != yaml.MappingNode {
			continue
		}
		nextContent := make([]*yaml.Node, 0, len(polNode.Content))
		for i := 0; i+1 < len(polNode.Content); i += 2 {
			kNode := polNode.Content[i]
			vNode := polNode.Content[i+1]
			newKey, ok := filterRuleSetSelectorKey(kNode.Value, validProviders)
			if !ok {
				continue
			}
			if newKey != kNode.Value {
				kCopy := *kNode
				kCopy.Value = newKey
				kNode = &kCopy
			}
			nextContent = append(nextContent, kNode, vNode)
		}
		polNode.Content = nextContent
		if len(nextContent) == 0 {
			deleteMapKey(dnsNode, mapKey)
		}
	}

	if filterNode, _ := findMapValue(dnsNode, "fake-ip-filter"); filterNode != nil {
		if filterNode.Kind == yaml.AliasNode && filterNode.Alias != nil {
			filterNode = cloneNode(filterNode.Alias)
			setMapValue(dnsNode, "fake-ip-filter", filterNode)
		}
		if filterNode.Kind == yaml.SequenceNode {
			nextItems := make([]*yaml.Node, 0, len(filterNode.Content))
			for _, item := range filterNode.Content {
				if item.Kind != yaml.ScalarNode {
					nextItems = append(nextItems, item)
					continue
				}
				newVal, ok := filterRuleSetSelectorKey(item.Value, validProviders)
				if !ok {
					continue
				}
				if newVal != item.Value {
					cp := *item
					cp.Value = newVal
					item = &cp
				}
				nextItems = append(nextItems, item)
			}
			filterNode.Content = nextItems
		}
	}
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

func writeDNSBlockWithPolicies(root *yaml.Node, d config.DNSSettings, preservedPolicies []orderedPolicyEntry) error {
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
	if err := setMapScalar(root, "dns", dnsMap); err != nil {
		return err
	}
	if len(preservedPolicies) == 0 && len(d.NameserverPolicy) == 0 {
		return nil
	}
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode {
		return nil
	}
	polNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	seen := make(map[string]bool, len(preservedPolicies)+len(d.NameserverPolicy))
	// Emit preserved plugin rules (whitelists & rcode:// blocks) first so they take precedence
	// over broad geosite:cn / geosite:gfw entries in Mihomo's OrderedMap evaluation.
	for _, entry := range preservedPolicies {
		if _, userOverrides := d.NameserverPolicy[entry.Key]; userOverrides {
			continue
		}
		if seen[entry.Key] {
			continue
		}
		var valNode yaml.Node
		if err := valNode.Encode(entry.Val); err != nil {
			return err
		}
		polNode.Content = append(polNode.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: entry.Key},
			&valNode,
		)
		seen[entry.Key] = true
	}
	userKeys := make([]string, 0, len(d.NameserverPolicy))
	for k := range d.NameserverPolicy {
		userKeys = append(userKeys, k)
	}
	sort.Strings(userKeys)
	for _, k := range userKeys {
		var valNode yaml.Node
		if err := valNode.Encode(d.NameserverPolicy[k]); err != nil {
			return err
		}
		polNode.Content = append(polNode.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k},
			&valNode,
		)
	}
	if len(polNode.Content) > 0 {
		setMapValue(dnsNode, "nameserver-policy", polNode)
	}
	return nil
}

func hasEnabledDNS(root *yaml.Node) bool {
	dnsNode, _ := findMapValue(root, "dns")
	if dnsNode == nil || dnsNode.Kind != yaml.MappingNode {
		return false
	}
	en, _ := findMapValue(dnsNode, "enable")
	return en != nil && strings.EqualFold(strings.TrimSpace(en.Value), "true")
}
