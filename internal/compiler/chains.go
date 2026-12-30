package compiler

import (
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/subparser"
	"gopkg.in/yaml.v3"
)

const ChainInternalPrefix = "⛓ "

// ProfileNodeLoader fetches a cloned proxy mapping node from another profile (e.g. a self-built node profile).
type ProfileNodeLoader func(profileID, nodeName string) (*yaml.Node, error)

// ChainCompileStatus captures the resolved runtime status of one ProxyChain after compilation or inspection.
type ChainCompileStatus struct {
	ChainID       string   `json:"chainId"`
	Status        string   `json:"status"` // "active" | "disabled" | "degraded"
	Issue         string   `json:"issue,omitempty"`
	ResolvedEntry string   `json:"resolvedEntry,omitempty"`
	ResolvedRelay string   `json:"resolvedRelay,omitempty"`
	ResolvedExit  string   `json:"resolvedExit,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

var reservedChainNames = map[string]struct{}{
	"DIRECT":          {},
	"REJECT":          {},
	"REJECT-DROP":     {},
	"PASS":            {},
	"COMPATIBLE":      {},
	"GLOBAL":          {},
	ProbeGroupName:    {},
}

var udpDependentTypes = map[string]bool{
	"wireguard": true,
	"hysteria2": true,
	"hysteria":  true,
	"tuic":      true,
}

// ApplyProxyChains compiles declarative ProxyChain entries into Mihomo proxies with reverse
// `dialer-proxy` wiring without mutating original subscription nodes.
// When strict is true (user editing/saving a chain), any invalid or missing hop returns an error;
// when strict is false (background subscription refresh), broken chains degrade gracefully.
func ApplyProxyChains(
	root *yaml.Node,
	chains []config.ProxyChain,
	loader ProfileNodeLoader,
	strict bool,
) ([]ChainCompileStatus, error) {
	if len(chains) == 0 {
		return nil, nil
	}

	proxiesNode, _ := findMapValue(root, "proxies")
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		proxiesNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setMapValue(root, "proxies", proxiesNode)
	}
	proxiesNode.Style = 0

	groupsNode, _ := findMapValue(root, "proxy-groups")

	// Index existing proxies and groups from the base config (plus overrides).
	proxyByName := map[string]*yaml.Node{}
	for _, item := range proxiesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := strings.TrimSpace(readStrKey(item, "name")); name != "" {
			proxyByName[name] = item
		}
	}
	groupByName := map[string]*yaml.Node{}
	if groupsNode != nil && groupsNode.Kind == yaml.SequenceNode {
		for _, item := range groupsNode.Content {
			if item.Kind != yaml.MappingNode {
				continue
			}
			if name := strings.TrimSpace(readStrKey(item, "name")); name != "" {
				groupByName[name] = item
			}
		}
	}

	usedNames := map[string]bool{}
	for n := range proxyByName {
		usedNames[n] = true
	}
	for n := range groupByName {
		usedNames[n] = true
	}

	statuses := make([]ChainCompileStatus, 0, len(chains))
	for _, ch := range chains {
		st := ChainCompileStatus{ChainID: ch.ID}
		if !ch.Enabled {
			st.Status = "disabled"
			statuses = append(statuses, st)
			continue
		}

		name := strings.TrimSpace(ch.Name)
		if err := validateChainName(name, usedNames); err != nil {
			if strict {
				return statuses, err
			}
			st.Status = "degraded"
			st.Issue = err.Error()
			statuses = append(statuses, st)
			continue
		}

		// Stage nodes for this chain so a failure rolls back cleanly without partial mutations.
		staged := make([]*yaml.Node, 0, 3)
		stageUsed := map[string]bool{}
		allocUnique := func(base string) string {
			cand := base
			for seq := 2; usedNames[cand] || stageUsed[cand]; seq++ {
				cand = fmt.Sprintf("%s #%d", base, seq)
			}
			stageUsed[cand] = true
			return cand
		}

		// 1. Entry hop (required; may reference a strategy group OR concrete node).
		entryRef, entryLabel, entryNode, err := resolveChainHop(
			ch.Entry, "入口", true, proxyByName, groupByName, loader,
		)
		if err != nil {
			if strict {
				return statuses, fmt.Errorf("链式代理「%s」%w", name, err)
			}
			st.Status = "degraded"
			st.Issue = err.Error()
			statuses = append(statuses, st)
			continue
		}
		var prevNode *yaml.Node
		if entryNode != nil {
			entryName := allocUnique(ChainInternalPrefix + name + " · 入口")
			_ = setMapScalar(entryNode, "name", entryName)
			deleteMapKey(entryNode, "dialer-proxy")
			staged = append(staged, entryNode)
			entryRef = entryName
			prevNode = entryNode
		} else {
			prevNode = proxyByName[entryRef]
		}
		st.ResolvedEntry = entryLabel

		prevRef := entryRef
		var warnings []string

		// 2. Relay hop (optional; must resolve to a concrete node).
		if ch.Relay.Mode != "" && ch.Relay.Mode != config.ChainHopNone {
			_, relayLabel, relayNode, relayErr := resolveChainHop(
				ch.Relay, "中转", false, proxyByName, groupByName, loader,
			)
			if relayErr != nil {
				if strict {
					return statuses, fmt.Errorf("链式代理「%s」%w", name, relayErr)
				}
				st.Status = "degraded"
				st.Issue = relayErr.Error()
				statuses = append(statuses, st)
				continue
			}
			if w := checkHopUDPWarning("中转", relayNode, prevNode); w != "" {
				warnings = append(warnings, w)
			}
			relayName := allocUnique(ChainInternalPrefix + name + " · 中转")
			_ = setMapScalar(relayNode, "name", relayName)
			_ = setMapScalar(relayNode, "dialer-proxy", prevRef)
			staged = append(staged, relayNode)
			prevRef = relayName
			prevNode = relayNode
			st.ResolvedRelay = relayLabel
		}

		// 3. Exit hop (required; must resolve to a concrete node, named as chain.Name).
		_, exitLabel, exitNode, exitErr := resolveChainHop(
			ch.Exit, "出口", false, proxyByName, groupByName, loader,
		)
		if exitErr != nil {
			if strict {
				return statuses, fmt.Errorf("链式代理「%s」%w", name, exitErr)
			}
			st.Status = "degraded"
			st.Issue = exitErr.Error()
			statuses = append(statuses, st)
			continue
		}
		if w := checkHopUDPWarning("出口", exitNode, prevNode); w != "" {
			warnings = append(warnings, w)
		}
		_ = setMapScalar(exitNode, "name", name)
		_ = setMapScalar(exitNode, "dialer-proxy", prevRef)
		staged = append(staged, exitNode)
		st.ResolvedExit = exitLabel
		st.Warnings = warnings

		// Commit staged nodes into root proxies & indices.
		for _, node := range staged {
			n := strings.TrimSpace(readStrKey(node, "name"))
			proxiesNode.Content = append(proxiesNode.Content, node)
			proxyByName[n] = node
			usedNames[n] = true
		}

		// Attach final exit node to requested strategy groups incrementally.
		if len(ch.AddToGroups) > 0 && groupsNode != nil && groupsNode.Kind == yaml.SequenceNode {
			attachChainToGroups(groupsNode, name, ch.AddToGroups)
		}

		st.Status = "active"
		statuses = append(statuses, st)
	}

	return statuses, nil
}

// BuildSingleProxyNodeYAML converts a ProxyChain hop's residential spec or raw URI into normalized single-node YAML.
func BuildSingleProxyNodeYAML(hop config.ChainHop) (string, error) {
	switch hop.Mode {
	case config.ChainHopResidential:
		node, err := buildResidentialNode(hop.Residential)
		if err != nil {
			return "", err
		}
		raw, err := encodeMappingNode(node)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(raw)), nil
	case config.ChainHopURI:
		p, err := subparser.ParseSingleNode(hop.RawURI)
		if err != nil {
			return "", err
		}
		raw, err := yaml.Marshal(p)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(raw)), nil
	default:
		return "", nil
	}
}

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
	_ = ApplyProxyAndGroupOverrides(root, ov)
	statuses, _ := ApplyProxyChains(root, ov.Chains, loader, false)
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
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("配置源中未包含 proxies 列表")
	}
	for _, item := range proxiesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if strings.TrimSpace(readStrKey(item, "name")) == target {
			return cloneNode(item), nil
		}
	}
	return nil, fmt.Errorf("配置源中未找到节点「%s」", target)
}

func validateChainName(name string, usedNames map[string]bool) error {
	if name == "" {
		return fmt.Errorf("链式代理名称不能为空")
	}
	if strings.HasPrefix(name, ChainInternalPrefix) {
		return fmt.Errorf("链式代理名称不能以保留前缀 %q 开头", ChainInternalPrefix)
	}
	if _, reserved := reservedChainNames[strings.ToUpper(name)]; reserved {
		return fmt.Errorf("链式代理名称「%s」为保留名称，请更换其他名称", name)
	}
	if usedNames[name] {
		return fmt.Errorf("链式代理名称「%s」与现有节点或策略组重名，请更换名称", name)
	}
	return nil
}

func resolveChainHop(
	hop config.ChainHop,
	roleLabel string,
	allowGroupRef bool,
	proxyByName map[string]*yaml.Node,
	groupByName map[string]*yaml.Node,
	loader ProfileNodeLoader,
) (refName string, displayLabel string, clonedNode *yaml.Node, err error) {
	switch hop.Mode {
	case "", config.ChainHopNone:
		return "", "", nil, fmt.Errorf("必须配置%s节点", roleLabel)

	case config.ChainHopExisting:
		target := strings.TrimSpace(hop.Target)
		if target == "" {
			return "", "", nil, fmt.Errorf("请选择%s目标", roleLabel)
		}
		if _, isGroup := groupByName[target]; isGroup {
			if !allowGroupRef {
				return "", "", nil, fmt.Errorf("%s必须选择具体代理节点，策略组「%s」仅可用作入口", roleLabel, target)
			}
			return target, "策略组 · " + target, nil, nil
		}
		pNode, ok := proxyByName[target]
		if !ok {
			return "", "", nil, fmt.Errorf("%s节点「%s」在当前配置中不存在", roleLabel, target)
		}
		if allowGroupRef {
			return target, target, nil, nil
		}
		return "", target, cloneNode(pNode), nil

	case config.ChainHopProfileNode:
		pid := strings.TrimSpace(hop.ProfileID)
		nName := strings.TrimSpace(hop.NodeName)
		if pid == "" || nName == "" {
			return "", "", nil, fmt.Errorf("%s未指定自建订阅或节点", roleLabel)
		}
		if loader == nil {
			return "", "", nil, fmt.Errorf("当前编译上下文不支持跨配置源引用节点")
		}
		node, loadErr := loader(pid, nName)
		if loadErr != nil {
			return "", "", nil, fmt.Errorf("%s引用的自建节点不可用: %w", roleLabel, loadErr)
		}
		if node == nil {
			return "", "", nil, fmt.Errorf("%s引用的自建节点「%s」不存在", roleLabel, nName)
		}
		return "", nName, cloneNode(node), nil

	case config.ChainHopResidential:
		node, buildErr := buildResidentialNode(hop.Residential)
		if buildErr != nil {
			return "", "", nil, fmt.Errorf("%s住宅代理配置无效: %w", roleLabel, buildErr)
		}
		proto := strings.ToUpper(strings.TrimSpace(hop.Residential.Protocol))
		label := fmt.Sprintf("%s · %s:%d", proto, strings.TrimSpace(hop.Residential.Server), hop.Residential.Port)
		return "", label, node, nil

	case config.ChainHopURI:
		var node *yaml.Node
		if strings.TrimSpace(hop.ParsedYAML) != "" {
			_, parsed, parseErr := parseMappingDoc([]byte(hop.ParsedYAML))
			if parseErr == nil {
				node = parsed
			}
		}
		if node == nil {
			pMap, parseErr := subparser.ParseSingleNode(hop.RawURI)
			if parseErr != nil {
				return "", "", nil, fmt.Errorf("%s自定义链接解析失败: %w", roleLabel, parseErr)
			}
			raw, mErr := yaml.Marshal(pMap)
			if mErr != nil {
				return "", "", nil, fmt.Errorf("%s节点序列化失败: %w", roleLabel, mErr)
			}
			_, parsed, pErr := parseMappingDoc(raw)
			if pErr != nil {
				return "", "", nil, fmt.Errorf("%s节点解析失败: %w", roleLabel, pErr)
			}
			node = parsed
		}
		typ := strings.ToUpper(readStrKey(node, "type"))
		srv := readStrKey(node, "server")
		port := readIntKey(node, "port")
		origName := strings.TrimSpace(readStrKey(node, "name"))
		label := origName
		if label == "" {
			label = fmt.Sprintf("%s · %s:%d", typ, srv, port)
		}
		return "", label, node, nil

	default:
		return "", "", nil, fmt.Errorf("%s来源类型「%s」不受支持", roleLabel, hop.Mode)
	}
}

func buildResidentialNode(spec *config.ResidentialProxySpec) (*yaml.Node, error) {
	if spec == nil {
		return nil, fmt.Errorf("缺少住宅代理参数")
	}
	proto := strings.ToLower(strings.TrimSpace(spec.Protocol))
	if proto == "" {
		proto = "socks5"
	}
	if proto != "socks5" && proto != "http" {
		return nil, fmt.Errorf("协议仅支持 socks5 或 http")
	}
	server := strings.TrimSpace(spec.Server)
	if server == "" {
		return nil, fmt.Errorf("主机地址不能为空")
	}
	if spec.Port <= 0 || spec.Port > 65535 {
		return nil, fmt.Errorf("端口必须在 1-65535 之间")
	}
	m := map[string]any{
		"name":   fmt.Sprintf("%s-%s:%d", strings.ToUpper(proto), server, spec.Port),
		"type":   proto,
		"server": server,
		"port":   spec.Port,
	}
	if u := strings.TrimSpace(spec.Username); u != "" {
		m["username"] = u
	}
	if p := spec.Password; p != "" {
		m["password"] = p
	}
	if spec.TLS {
		m["tls"] = true
		if spec.SkipCertVerify {
			m["skip-cert-verify"] = true
		}
	}
	if proto == "socks5" {
		udp := true
		if spec.UDP != nil {
			udp = *spec.UDP
		}
		m["udp"] = udp
	}
	raw, err := yaml.Marshal(m)
	if err != nil {
		return nil, err
	}
	_, node, err := parseMappingDoc(raw)
	if err != nil {
		return nil, err
	}
	return node, nil
}

func checkHopUDPWarning(roleLabel string, curNode, prevNode *yaml.Node) string {
	if curNode == nil {
		return ""
	}
	curType := strings.ToLower(strings.TrimSpace(readStrKey(curNode, "type")))
	if !udpDependentTypes[curType] {
		return ""
	}
	if prevNode == nil {
		return fmt.Sprintf("%s协议为 %s（基于 UDP），请确保前置策略组内的节点支持 UDP 转发", roleLabel, strings.ToUpper(curType))
	}
	prevType := strings.ToLower(strings.TrimSpace(readStrKey(prevNode, "type")))
	if prevType == "http" {
		return fmt.Sprintf("%s协议为 %s（基于 UDP），但前置跳点为 HTTP 代理（不支持 UDP），可能无法连通", roleLabel, strings.ToUpper(curType))
	}
	if udpVal := strings.ToLower(strings.TrimSpace(readStrKey(prevNode, "udp"))); udpVal == "false" {
		return fmt.Sprintf("%s协议为 %s（基于 UDP），但前置跳点已关闭 UDP，建议开启前置节点的 udp: true", roleLabel, strings.ToUpper(curType))
	}
	return ""
}

func attachChainToGroups(groupsNode *yaml.Node, chainName string, targetGroups []string) {
	wanted := make(map[string]struct{}, len(targetGroups))
	for _, g := range targetGroups {
		if s := strings.TrimSpace(g); s != "" {
			wanted[s] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return
	}
	for _, group := range groupsNode.Content {
		if group.Kind != yaml.MappingNode {
			continue
		}
		gName := strings.TrimSpace(readStrKey(group, "name"))
		if _, ok := wanted[gName]; !ok {
			continue
		}
		existing := readStrListKey(group, "proxies")
		exists := false
		for _, m := range existing {
			if m == chainName {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		next := append(existing, chainName)
		_ = setMapScalar(group, "proxies", next)
	}
}
