package compiler

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// CompositeSource represents one source profile participating in a multi-source composite profile.
type CompositeSource struct {
	ID   string
	Name string
	YAML []byte
}

// ValidateCompositeTemplate checks that an optional composite template YAML is empty
// or a valid YAML mapping document (matching MergeCompositeProfiles).
func ValidateCompositeTemplate(templateYAML []byte) error {
	if len(strings.TrimSpace(string(templateYAML))) == 0 {
		return nil
	}
	if _, _, err := parseMappingDoc(templateYAML); err != nil {
		return fmt.Errorf("融合模板 YAML 无效: %w", err)
	}
	return nil
}

// MergeCompositeProfiles combines proxies and proxy-providers from multiple profiles
// into a unified Clash/Mihomo YAML document with collision-free naming and ready-to-use groups.
func MergeCompositeProfiles(sources []CompositeSource, templateYAML []byte) ([]byte, error) {
	if len(sources) == 0 {
		return nil, fmt.Errorf("融合配置至少需要选择一个上游配置源")
	}

	var doc *yaml.Node
	var root *yaml.Node
	var err error

	if len(strings.TrimSpace(string(templateYAML))) > 0 {
		doc, root, err = parseMappingDoc(templateYAML)
		if err != nil {
			return nil, fmt.Errorf("融合模板 YAML 无效: %w", err)
		}
	} else {
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	}

	mergedProxies := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	mergedProviders := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	usedProxyNames := map[string]bool{}
	usedProviderNames := map[string]bool{}

	type sourceGroup struct {
		name      string
		proxies   []string
		providers []string
	}
	perSource := make([]sourceGroup, 0, len(sources))
	allProxyNames := make([]string, 0)
	allProviderNames := make([]string, 0)

	for idx, src := range sources {
		_, srcRoot, err := parseMappingDoc(src.YAML)
		if err != nil {
			return nil, fmt.Errorf("解析融合源「%s」失败: %w", src.Name, err)
		}
		prefix := strings.TrimSpace(src.Name)
		if prefix == "" {
			prefix = fmt.Sprintf("源%d", idx+1)
		}
		sg := sourceGroup{name: prefix}

		if pSeq, _ := findMapValue(srcRoot, "proxies"); pSeq != nil && pSeq.Kind == yaml.SequenceNode {
			for _, item := range pSeq.Content {
				if item.Kind != yaml.MappingNode {
					continue
				}
				cp := cloneNode(item)
				origName := strings.TrimSpace(readStrKey(cp, "name"))
				if origName == "" {
					continue
				}
				finalName := origName
				if usedProxyNames[finalName] {
					finalName = fmt.Sprintf("[%s] %s", prefix, origName)
					for n := 2; usedProxyNames[finalName]; n++ {
						finalName = fmt.Sprintf("[%s] %s #%d", prefix, origName, n)
					}
					_ = setMapScalar(cp, "name", finalName)
				}
				usedProxyNames[finalName] = true
				mergedProxies.Content = append(mergedProxies.Content, cp)
				sg.proxies = append(sg.proxies, finalName)
				allProxyNames = append(allProxyNames, finalName)
			}
		}

		if ppMap, _ := findMapValue(srcRoot, "proxy-providers"); ppMap != nil && ppMap.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(ppMap.Content); i += 2 {
				origKey := strings.TrimSpace(ppMap.Content[i].Value)
				if origKey == "" {
					continue
				}
				finalKey := origKey
				if usedProviderNames[finalKey] {
					finalKey = fmt.Sprintf("%s_%s", sanitizeKey(prefix), origKey)
					for n := 2; usedProviderNames[finalKey]; n++ {
						finalKey = fmt.Sprintf("%s_%s_%d", sanitizeKey(prefix), origKey, n)
					}
				}
				usedProviderNames[finalKey] = true
				setMapValue(mergedProviders, finalKey, cloneNode(ppMap.Content[i+1]))
				sg.providers = append(sg.providers, finalKey)
				allProviderNames = append(allProviderNames, finalKey)
			}
		}

		if len(sg.proxies) > 0 || len(sg.providers) > 0 {
			perSource = append(perSource, sg)
		}
	}

	if len(allProxyNames) == 0 && len(allProviderNames) == 0 {
		return nil, fmt.Errorf("所选配置源中未找到任何节点或 proxy-providers")
	}

	if len(mergedProxies.Content) > 0 {
		setMapValue(root, "proxies", mergedProxies)
	}
	if len(mergedProviders.Content) > 0 {
		setMapValue(root, "proxy-providers", mergedProviders)
	}

	// If template didn't define proxy-groups, synthesize clean multi-source groups.
	if existingGroups, _ := findMapValue(root, "proxy-groups"); existingGroups == nil || existingGroups.Kind != yaml.SequenceNode || len(existingGroups.Content) == 0 {
		groups := make([]map[string]any, 0, len(perSource)+3)

		mainProxies := []string{"♻️ 自动选择", "🛡️ 故障转移"}
		for _, sg := range perSource {
			mainProxies = append(mainProxies, "📦 "+sg.name)
		}
		mainProxies = append(mainProxies, "DIRECT")

		mainGroup := map[string]any{
			"name":    "🚀 节点选择",
			"type":    "select",
			"proxies": mainProxies,
		}
		autoGroup := map[string]any{
			"name":      "♻️ 自动选择",
			"type":      "url-test",
			"url":       "https://www.gstatic.com/generate_204",
			"interval":  300,
			"tolerance": 50,
		}
		fallbackGroup := map[string]any{
			"name":     "🛡️ 故障转移",
			"type":     "fallback",
			"url":      "https://www.gstatic.com/generate_204",
			"interval": 300,
		}
		if len(allProxyNames) > 0 {
			autoGroup["proxies"] = allProxyNames
			fallbackGroup["proxies"] = allProxyNames
		}
		if len(allProviderNames) > 0 {
			autoGroup["use"] = allProviderNames
			fallbackGroup["use"] = allProviderNames
		}

		groups = append(groups, mainGroup, autoGroup, fallbackGroup)
		for _, sg := range perSource {
			g := map[string]any{
				"name": "📦 " + sg.name,
				"type": "select",
			}
			if len(sg.proxies) > 0 {
				g["proxies"] = sg.proxies
			}
			if len(sg.providers) > 0 {
				g["use"] = sg.providers
			}
			groups = append(groups, g)
		}
		if err := setMapScalar(root, "proxy-groups", groups); err != nil {
			return nil, err
		}
	}

	if existingRules, _ := findMapValue(root, "rules"); existingRules == nil || existingRules.Kind != yaml.SequenceNode || len(existingRules.Content) == 0 {
		defaultRules := []string{
			"IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
			"IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
			"GEOIP,LAN,DIRECT,no-resolve",
			"GEOSITE,cn,DIRECT",
			"GEOIP,CN,DIRECT,no-resolve",
			"MATCH,🚀 节点选择",
		}
		if err := setMapScalar(root, "rules", defaultRules); err != nil {
			return nil, err
		}
	}

	return encodeDoc(doc)
}

func sanitizeKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "src"
	}
	return res
}
