package compiler

import (
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

// InspectProxyChains evaluates the effective status of all chains against the raw source profile YAML
// using fast top-level YAML slicing (skipping unrelated rules sections).
func InspectProxyChains(
	baseYAML []byte,
	ov config.Overrides,
	loader ProfileNodeLoader,
) []ChainCompileStatus {
	if len(ov.Chains) == 0 {
		return []ChainCompileStatus{}
	}
	var root *yaml.Node
	if len(baseYAML) > 0 {
		if _, r, err := parseSelectedMappingDoc(baseYAML, "proxies", "proxy-groups"); err == nil && r != nil {
			root = r
		}
	}
	if root == nil {
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	_ = ensureMinimalScaffold(root)
	_ = ApplyProxyAndGroupOverrides(root, ov)
	_, _ = mergeYAMLOverrides(root, ov)
	statuses, _ := ApplyProxyChains(root, ov.Chains, loader, false)
	return statuses
}

// InspectProxyChainsFromRuntime evaluates chain statuses against the compiled runtime YAML
// (which already reflects scaffold groups, YAML overrides, compile plugins such as region-auto-routing,
// and JS override scripts) after stripping previously generated chain proxies.
func InspectProxyChainsFromRuntime(
	runtimeYAML []byte,
	chains []config.ProxyChain,
	loader ProfileNodeLoader,
) []ChainCompileStatus {
	if len(chains) == 0 {
		return []ChainCompileStatus{}
	}
	var root *yaml.Node
	if len(runtimeYAML) > 0 {
		if _, r, err := parseSelectedMappingDoc(runtimeYAML, "proxies", "proxy-groups"); err == nil && r != nil {
			root = r
		}
	}
	if root == nil {
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	stripCompiledChainArtifacts(root, chains)
	statuses, _ := ApplyProxyChains(root, chains, loader, false)
	return statuses
}

// ExtractNamedProxyFromYAML locates a specific proxy mapping node by name from a Clash YAML document.
func ExtractNamedProxyFromYAML(clashYAML []byte, nodeName string) (*yaml.Node, error) {
	target := strings.TrimSpace(nodeName)
	if target == "" {
		return nil, fmt.Errorf("未指定节点名称")
	}
	_, root, err := parseSelectedMappingDoc(clashYAML, "proxies")
	if err != nil {
		return nil, err
	}
	proxiesNode, _ := findMapValue(root, "proxies")
	proxiesNode = derefNode(proxiesNode)
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("配置源中未包含 proxies 列表")
	}
	for _, item := range proxiesNode.Content {
		node := derefNode(item)
		if node == nil || node.Kind != yaml.MappingNode {
			continue
		}
		if strings.TrimSpace(readStrKey(node, "name")) == target {
			return cloneNodeWithoutAnchors(node), nil
		}
	}
	return nil, fmt.Errorf("配置源中未找到节点「%s」", target)
}

func stripCompiledChainArtifacts(root *yaml.Node, chains []config.ProxyChain) {
	enabledByName := make(map[string]config.ProxyChain, len(chains))
	for _, ch := range chains {
		if !ch.Enabled {
			continue
		}
		if cn := strings.TrimSpace(ch.Name); cn != "" {
			enabledByName[cn] = ch
		}
	}

	if proxiesNode, _ := findMapValue(root, "proxies"); proxiesNode != nil {
		if proxiesNode.Kind == yaml.AliasNode && proxiesNode.Alias != nil {
			proxiesNode = cloneNodeWithoutAnchors(proxiesNode.Alias)
			setMapValue(root, "proxies", proxiesNode)
		}
		if proxiesNode.Kind == yaml.SequenceNode {
			kept := make([]*yaml.Node, 0, len(proxiesNode.Content))
			for _, item := range proxiesNode.Content {
				node := derefNode(item)
				if node == nil || node.Kind != yaml.MappingNode {
					kept = append(kept, item)
					continue
				}
				trimmedName := strings.TrimSpace(readStrKey(node, "name"))
				if strings.HasPrefix(trimmedName, ChainInternalPrefix) {
					continue
				}
				if ch, ok := enabledByName[trimmedName]; ok && isGeneratedChainExitProxy(node, ch) {
					continue
				}
				kept = append(kept, item)
			}
			proxiesNode.Content = kept
		}
	}

	if groupsNode, _ := findMapValue(root, "proxy-groups"); groupsNode != nil {
		if groupsNode.Kind == yaml.AliasNode && groupsNode.Alias != nil {
			groupsNode = cloneNodeWithoutAnchors(groupsNode.Alias)
			setMapValue(root, "proxy-groups", groupsNode)
		}
		if groupsNode.Kind == yaml.SequenceNode {
			kept := make([]*yaml.Node, 0, len(groupsNode.Content))
			for _, item := range groupsNode.Content {
				node := derefNode(item)
				if node != nil && node.Kind == yaml.MappingNode && strings.TrimSpace(readStrKey(node, "name")) == ProbeGroupName {
					continue
				}
				kept = append(kept, item)
			}
			groupsNode.Content = kept
		}
	}
}

func isGeneratedChainExitProxy(node *yaml.Node, ch config.ProxyChain) bool {
	dp := strings.TrimSpace(readStrKey(node, "dialer-proxy"))
	if dp == "" {
		return false
	}
	if (ch.Relay.Mode != "" && ch.Relay.Mode != config.ChainHopNone) || ch.Entry.Mode != config.ChainHopExisting {
		return strings.HasPrefix(dp, ChainInternalPrefix+strings.TrimSpace(ch.Name)+" · ")
	}
	return dp == strings.TrimSpace(ch.Entry.Target)
}

func hasActiveChainStatus(statuses []ChainCompileStatus) bool {
	for _, st := range statuses {
		if st.Status == "active" {
			return true
		}
	}
	return false
}

func derefNode(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode && n.Alias != nil && depth < 16; depth++ {
		n = n.Alias
	}
	return n
}

func cloneNodeWithoutAnchors(n *yaml.Node) *yaml.Node {
	cp := cloneNode(n)
	clearNodeAnchors(cp)
	return cp
}

func clearNodeAnchors(n *yaml.Node) {
	if n == nil {
		return
	}
	n.Anchor = ""
	for _, c := range n.Content {
		clearNodeAnchors(c)
	}
}
