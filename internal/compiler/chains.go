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
	if proxiesNode != nil && proxiesNode.Kind == yaml.AliasNode && proxiesNode.Alias != nil {
		proxiesNode = cloneNodeWithoutAnchors(proxiesNode.Alias)
		setMapValue(root, "proxies", proxiesNode)
	}
	if proxiesNode == nil || proxiesNode.Kind != yaml.SequenceNode {
		proxiesNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setMapValue(root, "proxies", proxiesNode)
	}
	proxiesNode.Style = 0

	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode != nil && groupsNode.Kind == yaml.AliasNode && groupsNode.Alias != nil {
		groupsNode = cloneNodeWithoutAnchors(groupsNode.Alias)
		setMapValue(root, "proxy-groups", groupsNode)
	}

	idx := indexChainTargets(proxiesNode, groupsNode)

	statuses := make([]ChainCompileStatus, 0, len(chains))
	for _, ch := range chains {
		st := ChainCompileStatus{ChainID: ch.ID}
		if !ch.Enabled {
			st.Status = "disabled"
			statuses = append(statuses, st)
			continue
		}

		name := strings.TrimSpace(ch.Name)
		if err := validateChainName(name, idx.usedNames); err != nil {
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
			for seq := 2; idx.usedNames[cand] || stageUsed[cand]; seq++ {
				cand = fmt.Sprintf("%s #%d", base, seq)
			}
			stageUsed[cand] = true
			return cand
		}

		// 1. Entry hop (required; may reference a strategy group OR concrete node).
		entryRef, entryLabel, entryNode, err := resolveChainHop(ch.Entry, "入口", true, idx, loader)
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
		entryIsGroup := false
		if entryNode != nil {
			entryName := allocUnique(ChainInternalPrefix + name + " · 入口")
			_ = setMapScalar(entryNode, "name", entryName)
			deleteMapKey(entryNode, "dialer-proxy")
			staged = append(staged, entryNode)
			entryRef = entryName
			prevNode = entryNode
		} else {
			prevNode = idx.proxyByName[entryRef]
			_, entryIsGroup = idx.groupByName[entryRef]
		}
		st.ResolvedEntry = entryLabel

		prevRef := entryRef
		var warnings []string
		if entryIsGroup {
			if w := checkEntryGroupLoopWarning(entryRef, name, ch.AddToGroups); w != "" {
				warnings = append(warnings, w)
			}
		}

		// 2. Relay hop (optional; must resolve to a concrete node).
		if ch.Relay.Mode != "" && ch.Relay.Mode != config.ChainHopNone {
			_, relayLabel, relayNode, relayErr := resolveChainHop(ch.Relay, "中转", false, idx, loader)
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
		_, exitLabel, exitNode, exitErr := resolveChainHop(ch.Exit, "出口", false, idx, loader)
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
			proxiesNode.Content = append(proxiesNode.Content, node)
			idx.registerProxy(node)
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

type chainTargetIndex struct {
	proxyByName  map[string]*yaml.Node
	proxyTrimmed map[string]string
	groupByName  map[string]*yaml.Node
	groupTrimmed map[string]string
	usedNames    map[string]bool
}

func indexChainTargets(proxiesNode, groupsNode *yaml.Node) *chainTargetIndex {
	idx := &chainTargetIndex{
		proxyByName:  map[string]*yaml.Node{},
		proxyTrimmed: map[string]string{},
		groupByName:  map[string]*yaml.Node{},
		groupTrimmed: map[string]string{},
		usedNames:    map[string]bool{},
	}
	if proxiesNode != nil && proxiesNode.Kind == yaml.SequenceNode {
		for _, item := range proxiesNode.Content {
			node := derefNode(item)
			if node != nil && node.Kind == yaml.MappingNode {
				idx.registerProxy(node)
			}
		}
	}
	if groupsNode != nil && groupsNode.Kind == yaml.SequenceNode {
		for _, item := range groupsNode.Content {
			node := derefNode(item)
			if node == nil || node.Kind != yaml.MappingNode {
				continue
			}
			rawName := readStrKey(node, "name")
			trimmed := strings.TrimSpace(rawName)
			if trimmed == "" {
				continue
			}
			idx.groupByName[rawName] = node
			if _, exists := idx.groupTrimmed[trimmed]; !exists {
				idx.groupTrimmed[trimmed] = rawName
			}
			idx.usedNames[rawName] = true
			idx.usedNames[trimmed] = true
		}
	}
	return idx
}

func (idx *chainTargetIndex) registerProxy(node *yaml.Node) {
	rawName := readStrKey(node, "name")
	trimmed := strings.TrimSpace(rawName)
	if trimmed == "" {
		return
	}
	idx.proxyByName[rawName] = node
	if _, exists := idx.proxyTrimmed[trimmed]; !exists {
		idx.proxyTrimmed[trimmed] = rawName
	}
	idx.usedNames[rawName] = true
	idx.usedNames[trimmed] = true
}

func checkEntryGroupLoopWarning(entryGroup, chainName string, addToGroups []string) string {
	entryTrimmed := strings.TrimSpace(entryGroup)
	for _, g := range addToGroups {
		if strings.TrimSpace(g) == entryTrimmed {
			return fmt.Sprintf(
				"入口策略组「%s」同时在“加入策略组”中，请勿在该组内直接选中「%s」（会造成循环依赖）；建议将入口改为其他地区/自动测速组，或仅加入独立分流组",
				entryTrimmed, chainName,
			)
		}
	}
	return ""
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
	idx *chainTargetIndex,
	loader ProfileNodeLoader,
) (refName string, displayLabel string, clonedNode *yaml.Node, err error) {
	switch hop.Mode {
	case "", config.ChainHopNone:
		return "", "", nil, fmt.Errorf("必须配置%s节点", roleLabel)

	case config.ChainHopExisting:
		rawTarget := hop.Target
		target := strings.TrimSpace(rawTarget)
		if target == "" {
			return "", "", nil, fmt.Errorf("请选择%s目标", roleLabel)
		}
		exactGroup := ""
		if _, isGroup := idx.groupByName[rawTarget]; isGroup {
			exactGroup = rawTarget
		} else if matched, isGroup := idx.groupTrimmed[target]; isGroup {
			exactGroup = matched
		}
		if exactGroup != "" {
			if !allowGroupRef {
				return "", "", nil, fmt.Errorf("%s必须选择具体代理节点，策略组「%s」仅可用作入口", roleLabel, strings.TrimSpace(exactGroup))
			}
			return exactGroup, "策略组 · " + strings.TrimSpace(exactGroup), nil, nil
		}
		exactProxy := ""
		var pNode *yaml.Node
		if n, ok := idx.proxyByName[rawTarget]; ok {
			exactProxy = rawTarget
			pNode = n
		} else if matched, ok := idx.proxyTrimmed[target]; ok {
			exactProxy = matched
			pNode = idx.proxyByName[matched]
		}
		if pNode == nil {
			if allowGroupRef {
				return "", "", nil, fmt.Errorf("%s节点或策略组「%s」在当前配置中不存在", roleLabel, target)
			}
			return "", "", nil, fmt.Errorf("%s节点「%s」在当前配置中不存在", roleLabel, target)
		}
		if allowGroupRef {
			return exactProxy, strings.TrimSpace(exactProxy), nil, nil
		}
		return "", strings.TrimSpace(exactProxy), cloneNodeWithoutAnchors(pNode), nil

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
	for i, group := range groupsNode.Content {
		if group.Kind == yaml.AliasNode && group.Alias != nil {
			group = cloneNodeWithoutAnchors(group.Alias)
			groupsNode.Content[i] = group
		}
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
