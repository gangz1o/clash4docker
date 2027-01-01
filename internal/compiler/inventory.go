package compiler

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

type ProxyItemSummary struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Server     string `json:"server"`
	Port       int    `json:"port"`
	YAML       string `json:"yaml"`
	Customized bool   `json:"customized"`
	ChainID    string `json:"chainId,omitempty"`
	ChainRole  string `json:"chainRole,omitempty"` // "exit" | "internal"
}

type GroupItemSummary struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Proxies    []string `json:"proxies"`
	Use        []string `json:"use"`
	URL        string   `json:"url,omitempty"`
	Interval   int      `json:"interval,omitempty"`
	Tolerance  int      `json:"tolerance,omitempty"`
	YAML       string   `json:"yaml"`
	Customized bool     `json:"customized"`
}

type Inventory struct {
	Proxies        []ProxyItemSummary `json:"proxies"`
	Groups         []GroupItemSummary `json:"groups"`
	DeletedProxies []string           `json:"deletedProxies"`
	DeletedGroups  []string           `json:"deletedGroups"`
}

// ApplyProxyAndGroupOverrides merges persistent node/group edits and deletions
// into the YAML AST before validation.
func ApplyProxyAndGroupOverrides(root *yaml.Node, ov config.Overrides) error {
	if err := applyNamedSequenceOverrides(root, "proxies", ov.ProxyPatches, ov.DeletedProxies); err != nil {
		return fmt.Errorf("应用节点覆写失败: %w", err)
	}
	return ApplyGroupOverrides(root, ov)
}

// HasGroupOverrides reports whether ov contains any user-authored strategy group edits or deletions.
func HasGroupOverrides(ov config.Overrides) bool {
	return len(ov.GroupPatches) > 0 ||
		len(ov.DeletedGroups) > 0 ||
		len(ov.GroupMemberAdds) > 0 ||
		len(ov.GroupMemberRemovals) > 0
}

// ApplyGroupOverrides merges persistent strategy-group patches, deletions, and incremental
// member additions/removals into the YAML AST. Idempotent when re-applied after compile plugins.
func ApplyGroupOverrides(root *yaml.Node, ov config.Overrides) error {
	if err := applyNamedSequenceOverrides(root, "proxy-groups", ov.GroupPatches, ov.DeletedGroups); err != nil {
		return fmt.Errorf("应用策略组覆写失败: %w", err)
	}

	// Clean references to deleted proxies/groups from all remaining groups so mihomo -t won't fail.
	removed := make(map[string]struct{}, len(ov.DeletedProxies)+len(ov.DeletedGroups))
	for _, n := range ov.DeletedProxies {
		removed[n] = struct{}{}
	}
	for _, n := range ov.DeletedGroups {
		removed[n] = struct{}{}
	}
	if len(removed) > 0 {
		pruneGroupMemberReferences(root, removed)
	}

	if len(ov.GroupMemberAdds) > 0 || len(ov.GroupMemberRemovals) > 0 {
		applyIncrementalGroupMembers(root, ov.GroupMemberAdds, ov.GroupMemberRemovals)
	}
	return nil
}

// collectDefinedMemberNames returns the set of all proxy and proxy-group names currently defined in root.
func collectDefinedMemberNames(root *yaml.Node) map[string]struct{} {
	names := make(map[string]struct{})
	for _, p := range extractProxyNames(root) {
		names[p] = struct{}{}
	}
	if groupsNode, _ := findMapValue(root, "proxy-groups"); groupsNode != nil && groupsNode.Kind == yaml.SequenceNode {
		for _, g := range groupsNode.Content {
			if g.Kind == yaml.MappingNode {
				if gn := strings.TrimSpace(readStrKey(g, "name")); gn != "" {
					names[gn] = struct{}{}
				}
			}
		}
	}
	return names
}

// diffDroppedMemberNames returns member names that existed before plugins/scripts ran but were removed by them.
func diffDroppedMemberNames(before, after map[string]struct{}) map[string]struct{} {
	if len(before) == 0 {
		return nil
	}
	var dropped map[string]struct{}
	for name := range before {
		if _, stillPresent := after[name]; !stillPresent {
			if dropped == nil {
				dropped = make(map[string]struct{})
			}
			dropped[name] = struct{}{}
		}
	}
	return dropped
}

// ExtractInventory parses ordered proxies and proxy-groups from the compiled YAML.
// Uses top-level YAML slicing to skip unrelated sections (e.g. tens of thousands of rules)
// and reuses a single encoding buffer without cloning AST nodes.
func ExtractInventory(compiledYAML []byte, ov config.Overrides) (Inventory, error) {
	inv := Inventory{
		Proxies:        []ProxyItemSummary{},
		Groups:         []GroupItemSummary{},
		DeletedProxies: append([]string{}, ov.DeletedProxies...),
		DeletedGroups:  append([]string{}, ov.DeletedGroups...),
	}
	if len(compiledYAML) == 0 {
		return inv, nil
	}
	_, root, err := parseSelectedMappingDoc(compiledYAML, "proxies", "proxy-groups")
	if err != nil {
		return inv, err
	}

	var encBuf bytes.Buffer
	encBuf.Grow(1024)

	chainExitByName := make(map[string]string, len(ov.Chains))
	chainInternalPrefixes := make([]struct {
		prefix string
		id     string
	}, 0, len(ov.Chains))
	for _, ch := range ov.Chains {
		if !ch.Enabled {
			continue
		}
		cn := strings.TrimSpace(ch.Name)
		if cn == "" {
			continue
		}
		chainExitByName[cn] = ch.ID
		chainInternalPrefixes = append(chainInternalPrefixes, struct {
			prefix string
			id     string
		}{prefix: ChainInternalPrefix + cn + " · ", id: ch.ID})
	}

	if proxiesNode, _ := findMapValue(root, "proxies"); proxiesNode != nil {
		if proxiesNode.Kind == yaml.AliasNode && proxiesNode.Alias != nil {
			proxiesNode = proxiesNode.Alias
		}
		if proxiesNode.Kind == yaml.SequenceNode {
			inv.Proxies = make([]ProxyItemSummary, 0, len(proxiesNode.Content))
			for _, item := range proxiesNode.Content {
				if item.Kind == yaml.AliasNode && item.Alias != nil {
					item = item.Alias
				}
				if item.Kind != yaml.MappingNode {
					continue
				}
				name := readStrKey(item, "name")
				if name == "" {
					continue
				}
				rawItem, _ := encodeMappingNodeToBuf(&encBuf, item)
				_, isCustom := ov.ProxyPatches[name]
				chainID := ""
				chainRole := ""
				if cid, ok := chainExitByName[name]; ok {
					chainID = cid
					chainRole = "exit"
				} else if strings.HasPrefix(name, ChainInternalPrefix) {
					chainRole = "internal"
					for _, p := range chainInternalPrefixes {
						if strings.HasPrefix(name, p.prefix) {
							chainID = p.id
							break
						}
					}
				}
				inv.Proxies = append(inv.Proxies, ProxyItemSummary{
					Name:       name,
					Type:       readStrKey(item, "type"),
					Server:     readStrKey(item, "server"),
					Port:       readIntKey(item, "port"),
					YAML:       rawItem,
					Customized: isCustom,
					ChainID:    chainID,
					ChainRole:  chainRole,
				})
			}
		}
	}

	if groupsNode, _ := findMapValue(root, "proxy-groups"); groupsNode != nil {
		if groupsNode.Kind == yaml.AliasNode && groupsNode.Alias != nil {
			groupsNode = groupsNode.Alias
		}
		if groupsNode.Kind == yaml.SequenceNode {
			inv.Groups = make([]GroupItemSummary, 0, len(groupsNode.Content))
			for _, item := range groupsNode.Content {
				if item.Kind == yaml.AliasNode && item.Alias != nil {
					item = item.Alias
				}
				if item.Kind != yaml.MappingNode {
					continue
				}
				name := readStrKey(item, "name")
				if name == "" || name == ProbeGroupName {
					continue
				}
				rawItem, _ := encodeMappingNodeToBuf(&encBuf, item)
				_, isPatched := ov.GroupPatches[name]
				isCustom := isPatched || len(ov.GroupMemberAdds[name]) > 0 || len(ov.GroupMemberRemovals[name]) > 0
				inv.Groups = append(inv.Groups, GroupItemSummary{
					Name:       name,
					Type:       readStrKey(item, "type"),
					Proxies:    readStrListKey(item, "proxies"),
					Use:        readStrListKey(item, "use"),
					URL:        readStrKey(item, "url"),
					Interval:   readRawIntKey(item, "interval"),
					Tolerance:  readRawIntKey(item, "tolerance"),
					YAML:       rawItem,
					Customized: isCustom,
				})
			}
		}
	}
	return inv, nil
}

// ParseSingleItemYAML parses a single proxy or proxy-group YAML mapping and returns its name and normalized YAML.
func ParseSingleItemYAML(raw string) (string, string, error) {
	_, node, err := parseMappingDoc([]byte(raw))
	if err != nil {
		return "", "", err
	}
	name := strings.TrimSpace(readStrKey(node, "name"))
	if name == "" {
		return "", "", fmt.Errorf("YAML 必须包含非空的 name 字段")
	}
	typ := strings.TrimSpace(readStrKey(node, "type"))
	if typ == "" {
		return "", "", fmt.Errorf("YAML 必须包含非空的 type 字段")
	}
	encoded, err := encodeMappingNode(node)
	if err != nil {
		return "", "", err
	}
	return name, strings.TrimSpace(string(encoded)), nil
}

// AddMemberToGroupYAML ensures memberName is present in a group YAML mapping's `proxies` list.
func AddMemberToGroupYAML(groupYAML, memberName string) (string, error) {
	_, node, err := parseMappingDoc([]byte(groupYAML))
	if err != nil {
		return "", err
	}
	existing := readStrListKey(node, "proxies")
	for _, m := range existing {
		if m == memberName {
			encoded, _ := encodeMappingNode(node)
			return strings.TrimSpace(string(encoded)), nil
		}
	}
	existing = append(existing, memberName)
	if err := setMapScalar(node, "proxies", existing); err != nil {
		return "", err
	}
	encoded, err := encodeMappingNode(node)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(encoded)), nil
}

func applyNamedSequenceOverrides(root *yaml.Node, seqKey string, patches map[string]string, deleted []string) error {
	if len(patches) == 0 && len(deleted) == 0 {
		return nil
	}
	deletedSet := make(map[string]struct{}, len(deleted))
	for _, d := range deleted {
		deletedSet[d] = struct{}{}
	}

	seqNode, _ := findMapValue(root, seqKey)
	if seqNode == nil || seqNode.Kind != yaml.SequenceNode {
		seqNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setMapValue(root, seqKey, seqNode)
	}
	seqNode.Style = 0

	applied := make(map[string]bool, len(patches))
	nextContent := make([]*yaml.Node, 0, len(seqNode.Content)+len(patches))

	for _, item := range seqNode.Content {
		if item.Kind != yaml.MappingNode {
			nextContent = append(nextContent, item)
			continue
		}
		name := readStrKey(item, "name")
		if _, isDel := deletedSet[name]; isDel {
			continue
		}
		if patchYAML, ok := patches[name]; ok {
			_, patchNode, err := parseMappingDoc([]byte(patchYAML))
			if err != nil {
				return fmt.Errorf("%s 覆写语法错误: %w", name, err)
			}
			nextContent = append(nextContent, patchNode)
			applied[name] = true
			continue
		}
		nextContent = append(nextContent, item)
	}

	// Append newly created items in deterministic name order.
	newNames := make([]string, 0)
	for name := range patches {
		if applied[name] {
			continue
		}
		if _, isDel := deletedSet[name]; isDel {
			continue
		}
		newNames = append(newNames, name)
	}
	sort.Strings(newNames)
	for _, name := range newNames {
		_, patchNode, err := parseMappingDoc([]byte(patches[name]))
		if err != nil {
			return fmt.Errorf("新增项 %s 语法错误: %w", name, err)
		}
		nextContent = append(nextContent, patchNode)
	}

	seqNode.Content = nextContent
	return nil
}

func pruneGroupMemberReferences(root *yaml.Node, removed map[string]struct{}) {
	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
		return
	}
	for _, group := range groupsNode.Content {
		if group.Kind != yaml.MappingNode {
			continue
		}
		membersNode, _ := findMapValue(group, "proxies")
		if membersNode == nil || membersNode.Kind != yaml.SequenceNode {
			continue
		}
		kept := make([]*yaml.Node, 0, len(membersNode.Content))
		for _, m := range membersNode.Content {
			if _, drop := removed[m.Value]; drop {
				continue
			}
			kept = append(kept, m)
		}
		if len(kept) == 0 {
			useNode, _ := findMapValue(group, "use")
			hasDynamicMembers := (useNode != nil && len(useNode.Content) > 0) ||
				strings.EqualFold(readStrKey(group, "include-all"), "true") ||
				strings.EqualFold(readStrKey(group, "include-all-proxies"), "true") ||
				strings.EqualFold(readStrKey(group, "include-all-providers"), "true")
			if !hasDynamicMembers {
				kept = append(kept, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "DIRECT"})
			}
		}
		membersNode.Content = kept
	}
}

func applyIncrementalGroupMembers(root *yaml.Node, adds, removals map[string][]string) {
	groupsNode, _ := findMapValue(root, "proxy-groups")
	if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
		return
	}

	// Build set of valid target names (built-ins + all current proxies + all current groups).
	validMembers := map[string]struct{}{
		"DIRECT":      {},
		"REJECT":      {},
		"REJECT-DROP": {},
		"PASS":        {},
		"COMPATIBLE":  {},
	}
	for _, name := range extractProxyNames(root) {
		validMembers[name] = struct{}{}
	}
	for _, g := range groupsNode.Content {
		if g.Kind == yaml.MappingNode {
			if gn := strings.TrimSpace(readStrKey(g, "name")); gn != "" {
				validMembers[gn] = struct{}{}
			}
		}
	}

	for _, group := range groupsNode.Content {
		if group.Kind != yaml.MappingNode {
			continue
		}
		gName := strings.TrimSpace(readStrKey(group, "name"))
		if gName == "" {
			continue
		}
		toAdd := adds[gName]
		toRemove := removals[gName]
		if len(toAdd) == 0 && len(toRemove) == 0 {
			continue
		}

		removeSet := make(map[string]struct{}, len(toRemove))
		for _, m := range toRemove {
			removeSet[m] = struct{}{}
		}

		existing := readStrListKey(group, "proxies")
		seen := make(map[string]struct{}, len(existing)+len(toAdd))
		next := make([]string, 0, len(existing)+len(toAdd))
		for _, m := range existing {
			if _, drop := removeSet[m]; drop {
				continue
			}
			if _, dup := seen[m]; dup {
				continue
			}
			seen[m] = struct{}{}
			next = append(next, m)
		}
		for _, m := range toAdd {
			m = strings.TrimSpace(m)
			if m == "" || m == gName {
				continue
			}
			if _, drop := removeSet[m]; drop {
				continue
			}
			if _, ok := validMembers[m]; !ok {
				// Skip stale/non-existent member names safely so mihomo -t won't fail.
				continue
			}
			if _, dup := seen[m]; dup {
				continue
			}
			seen[m] = struct{}{}
			next = append(next, m)
		}
		if len(next) == 0 {
			useNode, _ := findMapValue(group, "use")
			if useNode == nil || len(useNode.Content) == 0 {
				next = []string{"DIRECT"}
			}
		}
		if len(next) > 0 {
			_ = setMapScalar(group, "proxies", next)
		} else {
			deleteMapKey(group, "proxies")
		}
	}
}

// ReplaceMemberInGroupYAML renames oldName to newName in a group YAML mapping's `proxies` list.
func ReplaceMemberInGroupYAML(groupYAML, oldName, newName string) (string, bool, error) {
	_, node, err := parseMappingDoc([]byte(groupYAML))
	if err != nil {
		return "", false, err
	}
	existing := readStrListKey(node, "proxies")
	changed := false
	seen := make(map[string]struct{}, len(existing))
	next := make([]string, 0, len(existing))
	for _, m := range existing {
		if m == oldName {
			m = newName
			changed = true
		}
		if _, dup := seen[m]; dup {
			continue
		}
		seen[m] = struct{}{}
		next = append(next, m)
	}
	if !changed {
		return groupYAML, false, nil
	}
	if err := setMapScalar(node, "proxies", next); err != nil {
		return "", false, err
	}
	encoded, err := encodeMappingNode(node)
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(encoded)), true, nil
}

func encodeMappingNode(node *yaml.Node) ([]byte, error) {
	// yaml.Encoder.Encode is read-only; no cloneNode deep copy is needed.
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{node}}
	return encodeDoc(doc)
}

func encodeMappingNodeToBuf(buf *bytes.Buffer, node *yaml.Node) (string, error) {
	buf.Reset()
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{node}}
	enc := yaml.NewEncoder(buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		_ = enc.Close()
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return strings.TrimSpace(buf.String()), nil
}

func readStrKey(mapping *yaml.Node, key string) string {
	v, _ := findMapValue(mapping, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return v.Value
}

func readStrListKey(mapping *yaml.Node, key string) []string {
	v, _ := findMapValue(mapping, key)
	if v != nil && v.Kind == yaml.AliasNode && v.Alias != nil {
		v = v.Alias
	}
	if v == nil || v.Kind != yaml.SequenceNode {
		return []string{}
	}
	out := make([]string, 0, len(v.Content))
	for _, item := range v.Content {
		if item.Kind == yaml.ScalarNode && item.Value != "" {
			out = append(out, item.Value)
		}
	}
	return out
}

func readRawIntKey(mapping *yaml.Node, key string) int {
	v, _ := findMapValue(mapping, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v.Value))
	if err != nil {
		return 0
	}
	return n
}
