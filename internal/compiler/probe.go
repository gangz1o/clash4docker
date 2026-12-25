package compiler

import (
	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

const (
	ProbeGroupName    = "__glash_probe__"
	ProbeListenerName = "__glash_probe_in__"
)

// applyProbeListener injects an isolated loopback HTTP listener bound to a hidden selector
// group so glashd can probe per-node egress IP / risk without disturbing business traffic.
func applyProbeListener(root *yaml.Node, probePort int) error {
	if probePort < 1024 || probePort > 65535 {
		probePort = config.DefaultAutoSwitchProbePort
	}

	if err := upsertNamedMapping(root, "proxy-groups", ProbeGroupName, map[string]any{
		"name":        ProbeGroupName,
		"type":        "select",
		"hidden":      true,
		"include-all": true,
		"proxies":     []string{"DIRECT"},
	}); err != nil {
		return err
	}

	return upsertNamedMapping(root, "listeners", ProbeListenerName, map[string]any{
		"name":   ProbeListenerName,
		"type":   "http",
		"listen": "127.0.0.1",
		"port":   probePort,
		"proxy":  ProbeGroupName,
	})
}

func upsertNamedMapping(root *yaml.Node, seqKey, itemName string, payload map[string]any) error {
	seqNode, _ := findMapValue(root, seqKey)
	if seqNode == nil || seqNode.Kind != yaml.SequenceNode {
		seqNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setMapValue(root, seqKey, seqNode)
	}
	seqNode.Style = 0

	var newNode yaml.Node
	if err := newNode.Encode(payload); err != nil {
		return err
	}

	kept := make([]*yaml.Node, 0, len(seqNode.Content)+1)
	for _, item := range seqNode.Content {
		if item.Kind == yaml.MappingNode && readStrKey(item, "name") == itemName {
			continue
		}
		kept = append(kept, item)
	}
	kept = append(kept, &newNode)
	seqNode.Content = kept
	return nil
}
