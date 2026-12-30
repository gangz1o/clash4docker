package compiler

import (
	"strings"

	"github.com/gangz1o/clash4docker/internal/memguard"
	"gopkg.in/yaml.v3"
)

// ensureMinimalScaffold fills in missing runtime essentials (ports, mode,
// default proxy-groups, and split rules) when a subscription only provides
// a raw `proxies:` list (e.g. Sub-Store collections or Clash proxy-providers).
func ensureMinimalScaffold(root *yaml.Node) error {
	if !hasAnyProxyPort(root) {
		if err := setMapScalar(root, "mixed-port", 7892); err != nil {
			return err
		}
	}
	if _, idx := findMapValue(root, "allow-lan"); idx < 0 {
		if err := setMapScalar(root, "allow-lan", true); err != nil {
			return err
		}
	}
	if _, idx := findMapValue(root, "mode"); idx < 0 {
		if err := setMapScalar(root, "mode", "rule"); err != nil {
			return err
		}
	}
	if err := ensureDefaultProfilePersistence(root); err != nil {
		return err
	}

	proxyNames := extractProxyNames(root)
	_, hasGroupsIdx := findMapValue(root, "proxy-groups")
	if hasGroupsIdx < 0 && len(proxyNames) > 0 {
		selectList := append([]string{"♻️ 自动选择", "DIRECT"}, proxyNames...)
		groups := []map[string]any{
			{
				"name":    "🚀 节点选择",
				"type":    "select",
				"proxies": selectList,
			},
			{
				"name":      "♻️ 自动选择",
				"type":      "url-test",
				"url":       "https://www.gstatic.com/generate_204",
				"interval":  300,
				"tolerance": 50,
				"lazy":      true,
				"proxies":   proxyNames,
			},
			{
				"name":    "🎯 全球直连",
				"type":    "select",
				"proxies": []string{"DIRECT", "🚀 节点选择"},
			},
			{
				"name":    "🐟 漏网之鱼",
				"type":    "select",
				"proxies": []string{"🚀 节点选择", "🎯 全球直连", "♻️ 自动选择"},
			},
		}
		if err := setMapScalar(root, "proxy-groups", groups); err != nil {
			return err
		}

		if _, hasRulesIdx := findMapValue(root, "rules"); hasRulesIdx < 0 {
			defaultRules := []string{
				"GEOIP,LAN,🎯 全球直连,no-resolve",
				"GEOSITE,cn,🎯 全球直连",
				"GEOIP,CN,🎯 全球直连,no-resolve",
				"MATCH,🐟 漏网之鱼",
			}
			if err := setMapScalar(root, "rules", defaultRules); err != nil {
				return err
			}
		}
	}
	return nil
}

func hasAnyProxyPort(root *yaml.Node) bool {
	for _, k := range []string{"port", "socks-port", "mixed-port", "redir-port", "tproxy-port"} {
		if v, _ := findMapValue(root, k); v != nil && strings.TrimSpace(v.Value) != "" {
			return true
		}
	}
	return false
}

func extractProxyNames(root *yaml.Node) []string {
	proxiesNode, _ := findMapValue(root, "proxies")
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		return nil
	}
	names := make([]string, 0, len(proxiesNode.Content))
	seen := make(map[string]struct{}, len(proxiesNode.Content))
	for _, item := range proxiesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		nameNode, _ := findMapValue(item, "name")
		if nameNode == nil || nameNode.Kind != yaml.ScalarNode {
			continue
		}
		name := strings.TrimSpace(nameNode.Value)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func ensureDefaultProfilePersistence(root *yaml.Node) error {
	// Persisting fake-ip entries into BoltDB (cache.db) grows an mmap-backed file counted in cgroup RAM.
	// Disable store-fake-ip by default in tight-memory/mobile environments or when DNS is redir-host.
	tight := memguard.IsTightMemory() || memguard.IsMobile()
	defaultStoreFakeIP := !tight
	if dnsNode, _ := findMapValue(root, "dns"); dnsNode != nil && dnsNode.Kind == yaml.MappingNode {
		if em, _ := findMapValue(dnsNode, "enhanced-mode"); em != nil && strings.EqualFold(strings.TrimSpace(em.Value), "redir-host") {
			defaultStoreFakeIP = false
		}
	}

	profileNode, _ := findMapValue(root, "profile")
	if profileNode == nil {
		return setMapScalar(root, "profile", map[string]any{
			"store-selected": true,
			"store-fake-ip":  defaultStoreFakeIP,
		})
	}
	if profileNode.Kind == yaml.AliasNode && profileNode.Alias != nil {
		profileNode = cloneNode(profileNode.Alias)
		setMapValue(root, "profile", profileNode)
	}
	if profileNode.Kind != yaml.MappingNode {
		return nil
	}
	if _, idx := findMapValue(profileNode, "store-selected"); idx < 0 {
		if err := setMapScalar(profileNode, "store-selected", true); err != nil {
			return err
		}
	}
	if _, idx := findMapValue(profileNode, "store-fake-ip"); idx < 0 || tight {
		if err := setMapScalar(profileNode, "store-fake-ip", defaultStoreFakeIP); err != nil {
			return err
		}
	}
	return nil
}
