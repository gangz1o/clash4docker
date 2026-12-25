package compiler

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func parseMappingDoc(raw []byte) (*yaml.Node, *yaml.Node, error) {
	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var doc yaml.Node
	if err := yaml.Unmarshal(cleaned, &doc); err != nil {
		return nil, nil, fmt.Errorf("YAML 解析失败: %w", err)
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		return &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}, root, nil
	}
	root := doc.Content[0]
	if root.Kind == yaml.AliasNode && root.Alias != nil {
		root = root.Alias
	}
	if root.Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("配置根节点必须是 YAML Mapping")
	}
	return &doc, root, nil
}

func encodeDoc(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func findMapValue(mapping *yaml.Node, key string) (*yaml.Node, int) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil, -1
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1], i
		}
	}
	return nil, -1
}

func deleteMapKey(mapping *yaml.Node, key string) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return
	}
	out := make([]*yaml.Node, 0, len(mapping.Content))
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			continue
		}
		out = append(out, mapping.Content[i], mapping.Content[i+1])
	}
	mapping.Content = out
}

func setMapValue(mapping *yaml.Node, key string, val *yaml.Node) {
	deleteMapKey(mapping, key)
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	mapping.Content = append(mapping.Content, keyNode, val)
}

func setMapScalar(mapping *yaml.Node, key string, value any) error {
	var valNode yaml.Node
	if err := valNode.Encode(value); err != nil {
		return err
	}
	setMapValue(mapping, key, &valNode)
	return nil
}

// deepMergeMapping merges src mapping into dst mapping.
// Supports Clash-style incremental sequence merge syntax:
//   - "+<key>: [...]" prepends items to dst[<key>] (deduplicating scalar values)
//   - "<key>+: [...]" appends items to dst[<key>] (deduplicating scalar values)
//   - regular "<key>" merges recursively for mappings or replaces for scalars/sequences.
func deepMergeMapping(dst, src *yaml.Node) {
	if dst == nil || src == nil || dst.Kind != yaml.MappingNode || src.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(src.Content); i += 2 {
		k := src.Content[i].Value
		srcVal := src.Content[i+1]

		if len(k) > 1 && strings.HasPrefix(k, "+") && srcVal.Kind == yaml.SequenceNode {
			targetKey := k[1:]
			mergeSequenceIntoKey(dst, targetKey, srcVal, true)
			continue
		}
		if len(k) > 1 && strings.HasSuffix(k, "+") && srcVal.Kind == yaml.SequenceNode {
			targetKey := k[:len(k)-1]
			mergeSequenceIntoKey(dst, targetKey, srcVal, false)
			continue
		}

		dstVal, _ := findMapValue(dst, k)
		if dstVal != nil && dstVal.Kind == yaml.MappingNode && srcVal.Kind == yaml.MappingNode {
			deepMergeMapping(dstVal, srcVal)
			continue
		}
		setMapValue(dst, k, cloneNode(srcVal))
	}
}

func mergeSequenceIntoKey(dst *yaml.Node, key string, srcSeq *yaml.Node, prepend bool) {
	dstVal, _ := findMapValue(dst, key)
	if dstVal == nil || dstVal.Kind != yaml.SequenceNode {
		setMapValue(dst, key, cloneNode(srcSeq))
		return
	}
	dstVal.Style = 0
	existingScalars := map[string]bool{}
	existingNames := map[string]bool{}
	for _, item := range dstVal.Content {
		if item.Kind == yaml.ScalarNode {
			existingScalars[item.Value] = true
		} else if item.Kind == yaml.MappingNode {
			if name := strings.TrimSpace(readStrKey(item, "name")); name != "" {
				existingNames[name] = true
			}
		}
	}
	additions := make([]*yaml.Node, 0, len(srcSeq.Content))
	for _, item := range srcSeq.Content {
		if item.Kind == yaml.ScalarNode {
			if existingScalars[item.Value] {
				continue
			}
			existingScalars[item.Value] = true
		} else if item.Kind == yaml.MappingNode {
			if name := strings.TrimSpace(readStrKey(item, "name")); name != "" {
				if existingNames[name] {
					continue
				}
				existingNames[name] = true
			}
		}
		additions = append(additions, cloneNode(item))
	}
	if len(additions) == 0 {
		return
	}
	if prepend {
		dstVal.Content = append(additions, dstVal.Content...)
	} else {
		dstVal.Content = append(dstVal.Content, additions...)
	}
}

func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	cp := *n
	if len(n.Content) > 0 {
		cp.Content = make([]*yaml.Node, len(n.Content))
		for i, c := range n.Content {
			cp.Content[i] = cloneNode(c)
		}
	}
	return &cp
}

func prependRules(root *yaml.Node, rules []string) {
	if len(rules) == 0 {
		return
	}
	newNodes := make([]*yaml.Node, 0, len(rules))
	for _, r := range rules {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		newNodes = append(newNodes, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: r,
		})
	}
	if len(newNodes) == 0 {
		return
	}

	existing, _ := findMapValue(root, "rules")
	if existing != nil && existing.Kind == yaml.SequenceNode {
		existing.Style = 0
		existing.Content = append(newNodes, existing.Content...)
		return
	}
	seq := &yaml.Node{
		Kind:    yaml.SequenceNode,
		Tag:     "!!seq",
		Content: newNodes,
	}
	setMapValue(root, "rules", seq)
}

// ExtractSecret reads top-level `secret` from a YAML config without mutating it.
func ExtractSecret(raw []byte) string {
	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return ""
	}
	node, _ := findMapValue(root, "secret")
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	return node.Value
}

// ExtractProxyPorts reads HTTP, SOCKS5, and Mixed proxy ports from a YAML config.
func ExtractProxyPorts(raw []byte) (httpPort, socksPort, mixedPort int) {
	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return 0, 0, 0
	}
	return readIntKey(root, "port"), readIntKey(root, "socks-port"), readIntKey(root, "mixed-port")
}

// RuntimeSummary captures lightweight runtime flags from a compiled Mihomo YAML config.
type RuntimeSummary struct {
	DNSEnabled      bool   `json:"dnsEnabled"`
	DNSEnhancedMode string `json:"dnsEnhancedMode,omitempty"`
	ProxyAuth       bool   `json:"proxyAuth"`
	SnifferEnabled  bool   `json:"snifferEnabled"`
	RedirPort       int    `json:"redirPort,omitempty"`
	TProxyPort      int    `json:"tproxyPort,omitempty"`
}

// ExtractRuntimeSummary reads DNS mode, sniffer, proxy-auth, and transparent proxy ports from runtime YAML.
func ExtractRuntimeSummary(raw []byte) RuntimeSummary {
	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return RuntimeSummary{}
	}
	var out RuntimeSummary
	out.RedirPort = readIntKey(root, "redir-port")
	out.TProxyPort = readIntKey(root, "tproxy-port")
	if authNode, _ := findMapValue(root, "authentication"); authNode != nil && authNode.Kind == yaml.SequenceNode {
		for _, item := range authNode.Content {
			if strings.TrimSpace(item.Value) != "" {
				out.ProxyAuth = true
				break
			}
		}
	}
	if dnsNode, _ := findMapValue(root, "dns"); dnsNode != nil {
		if dnsNode.Kind == yaml.AliasNode && dnsNode.Alias != nil {
			dnsNode = dnsNode.Alias
		}
		if dnsNode.Kind == yaml.MappingNode {
			if en, _ := findMapValue(dnsNode, "enable"); en != nil && strings.EqualFold(strings.TrimSpace(en.Value), "true") {
				out.DNSEnabled = true
			}
			if mode, _ := findMapValue(dnsNode, "enhanced-mode"); mode != nil {
				out.DNSEnhancedMode = strings.TrimSpace(mode.Value)
			}
		}
	}
	if snifferNode, _ := findMapValue(root, "sniffer"); snifferNode != nil {
		if snifferNode.Kind == yaml.AliasNode && snifferNode.Alias != nil {
			snifferNode = snifferNode.Alias
		}
		if snifferNode.Kind == yaml.MappingNode {
			if en, _ := findMapValue(snifferNode, "enable"); en != nil && strings.EqualFold(strings.TrimSpace(en.Value), "true") {
				out.SnifferEnabled = true
			}
		}
	}
	return out
}

// ExtractFirstAuth returns the first valid "user:pass" entry from top-level `authentication`.
func ExtractFirstAuth(raw []byte) (user, pass string, ok bool) {
	_, root, err := parseMappingDoc(raw)
	if err != nil {
		return "", "", false
	}
	authNode, _ := findMapValue(root, "authentication")
	if authNode == nil || authNode.Kind != yaml.SequenceNode {
		return "", "", false
	}
	for _, item := range authNode.Content {
		entry := strings.TrimSpace(item.Value)
		colon := strings.IndexByte(entry, ':')
		if colon > 0 && colon < len(entry)-1 {
			return entry[:colon], entry[colon+1:], true
		}
	}
	return "", "", false
}

func readIntKey(root *yaml.Node, key string) int {
	node, _ := findMapValue(root, key)
	if node == nil || node.Kind != yaml.ScalarNode {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(node.Value))
	if err != nil || v < 1 || v > 65535 {
		return 0
	}
	return v
}
