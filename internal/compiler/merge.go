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
	return encodeDocWithHint(doc, 0)
}

func encodeDocWithHint(doc *yaml.Node, sizeHint int) ([]byte, error) {
	var buf bytes.Buffer
	if sizeHint > 0 {
		buf.Grow(sizeHint)
	}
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

// ExtractTopLevelYAML scans a YAML document at column 0 and extracts only the requested
// top-level mapping keys and their indented child blocks.
// This avoids parsing megabytes of unrelated `proxies:` / `rules:` AST nodes when only
// reading lightweight metadata or a single section (`rule-providers`, `rules`, etc.).
// Falls back cleanly (returns nil, false) if anchors, merge keys, flow-style roots,
// or multi-document streams are detected.
func ExtractTopLevelYAML(raw []byte, keys ...string) ([]byte, bool) {
	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(cleaned)
	if len(trimmed) == 0 || len(keys) == 0 {
		return nil, false
	}
	// Bail out to full YAML parser on flow-style roots, anchors, or merge keys.
	if trimmed[0] == '{' || trimmed[0] == '[' ||
		bytes.Contains(cleaned, []byte("<<:")) ||
		bytes.Contains(cleaned, []byte(" &")) ||
		bytes.Contains(cleaned, []byte(":&")) {
		return nil, false
	}

	want := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		want[k] = struct{}{}
	}

	var out bytes.Buffer
	capturing := false
	seenDocStart := false
	pos := 0
	n := len(cleaned)

	for pos < n {
		lineStart := pos
		nl := bytes.IndexByte(cleaned[pos:], '\n')
		var line []byte
		if nl < 0 {
			line = cleaned[pos:]
			pos = n
		} else {
			line = cleaned[pos : pos+nl+1]
			pos += nl + 1
		}

		// Strip trailing \r\n for inspection.
		body := bytes.TrimRight(line, "\r\n")
		if len(body) == 0 {
			if capturing {
				out.Write(line)
			}
			continue
		}
		first := body[0]
		if first == '#' {
			continue
		}
		// Indented line belongs to current top-level key block.
		if first == ' ' || first == '\t' {
			if capturing {
				out.Write(line)
			}
			continue
		}
		// Document marker checks.
		if bytes.Equal(bytes.TrimSpace(body), []byte("---")) {
			if seenDocStart {
				return nil, false
			}
			seenDocStart = true
			capturing = false
			continue
		}
		if bytes.Equal(bytes.TrimSpace(body), []byte("...")) {
			break
		}
		// Unindented sequence item (e.g. `rules:\n- DOMAIN,...`) belongs to the open top-level key.
		if first == '-' && (len(body) == 1 || body[1] == ' ' || body[1] == '\t') {
			if capturing {
				out.Write(line)
			}
			continue
		}

		// Column-0 top-level mapping key: parse key up to ':'.
		colon := bytes.IndexByte(body, ':')
		if colon <= 0 {
			return nil, false
		}
		keyBytes := bytes.TrimSpace(body[:colon])
		if len(keyBytes) >= 2 && ((keyBytes[0] == '"' && keyBytes[len(keyBytes)-1] == '"') ||
			(keyBytes[0] == '\'' && keyBytes[len(keyBytes)-1] == '\'')) {
			keyBytes = keyBytes[1 : len(keyBytes)-1]
		}
		_, matched := want[string(keyBytes)]
		capturing = matched
		if capturing {
			out.Write(line)
			if nl < 0 {
				out.WriteByte('\n')
			}
		}
		_ = lineStart
	}
	return out.Bytes(), true
}

func parseSelectedMappingDoc(raw []byte, keys ...string) (*yaml.Node, *yaml.Node, error) {
	if sliced, ok := ExtractTopLevelYAML(raw, keys...); ok {
		if len(sliced) == 0 {
			root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			return &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}, root, nil
		}
		if doc, root, err := parseMappingDoc(sliced); err == nil {
			return doc, root, nil
		}
	}
	return parseMappingDoc(raw)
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
	w := 0
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			continue
		}
		mapping.Content[w] = mapping.Content[i]
		mapping.Content[w+1] = mapping.Content[i+1]
		w += 2
	}
	// Clear trailing references so GC can reclaim deleted subtrees immediately.
	clear(mapping.Content[w:])
	mapping.Content = mapping.Content[:w]
}

func setMapValue(mapping *yaml.Node, key string, val *yaml.Node) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return
	}
	// Fast in-place replacement when key already exists (zero slice reallocation).
	foundIdx := -1
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			if foundIdx < 0 {
				mapping.Content[i+1] = val
				foundIdx = i
			} else {
				// Rare duplicate key: compact remaining entries in place.
				w := i
				for j := i + 2; j+1 < len(mapping.Content); j += 2 {
					if mapping.Content[j].Value == key {
						continue
					}
					mapping.Content[w] = mapping.Content[j]
					mapping.Content[w+1] = mapping.Content[j+1]
					w += 2
				}
				clear(mapping.Content[w:])
				mapping.Content = mapping.Content[:w]
				break
			}
		}
	}
	if foundIdx >= 0 {
		return
	}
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
	_, root, err := parseSelectedMappingDoc(raw, "secret")
	if err != nil {
		return ""
	}
	node, _ := findMapValue(root, "secret")
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	return node.Value
}

// RuntimeMeta aggregates ports, bind-address, summary flags, and first auth credentials in a single YAML parse.
type RuntimeMeta struct {
	HTTPPort    int
	SocksPort   int
	MixedPort   int
	BindAddress string
	Summary     RuntimeSummary
	AuthUser    string
	AuthPass    string
	HasAuth     bool
}

var runtimeMetaKeys = []string{
	"port", "socks-port", "mixed-port", "redir-port", "tproxy-port",
	"bind-address", "allow-lan", "authentication", "dns", "sniffer",
}

// ExtractRuntimeMeta extracts ports, bind-address, summary, and first proxy authentication entry in one lightweight pass.
func ExtractRuntimeMeta(raw []byte) RuntimeMeta {
	_, root, err := parseSelectedMappingDoc(raw, runtimeMetaKeys...)
	if err != nil {
		return RuntimeMeta{}
	}
	return extractRuntimeMetaFromRoot(root)
}

func extractRuntimeMetaFromRoot(root *yaml.Node) RuntimeMeta {
	var meta RuntimeMeta
	meta.HTTPPort = readIntKey(root, "port")
	meta.SocksPort = readIntKey(root, "socks-port")
	meta.MixedPort = readIntKey(root, "mixed-port")
	if ba := strings.TrimSpace(readStrKey(root, "bind-address")); ba != "" {
		meta.BindAddress = ba
	} else if alNode, _ := findMapValue(root, "allow-lan"); alNode != nil && alNode.Kind == yaml.ScalarNode {
		if strings.EqualFold(strings.TrimSpace(alNode.Value), "true") {
			meta.BindAddress = "*"
		} else {
			meta.BindAddress = "127.0.0.1"
		}
	}
	meta.Summary = extractRuntimeSummaryFromRoot(root)
	meta.AuthUser, meta.AuthPass, meta.HasAuth = extractFirstAuthFromRoot(root)
	return meta
}

// ExtractProxyPorts reads HTTP, SOCKS5, and Mixed proxy ports from a YAML config.
func ExtractProxyPorts(raw []byte) (httpPort, socksPort, mixedPort int) {
	_, root, err := parseSelectedMappingDoc(raw, "port", "socks-port", "mixed-port")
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
	_, root, err := parseSelectedMappingDoc(raw, "redir-port", "tproxy-port", "authentication", "dns", "sniffer")
	if err != nil {
		return RuntimeSummary{}
	}
	return extractRuntimeSummaryFromRoot(root)
}

func extractRuntimeSummaryFromRoot(root *yaml.Node) RuntimeSummary {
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
	_, root, err := parseSelectedMappingDoc(raw, "authentication")
	if err != nil {
		return "", "", false
	}
	return extractFirstAuthFromRoot(root)
}

func extractFirstAuthFromRoot(root *yaml.Node) (user, pass string, ok bool) {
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
