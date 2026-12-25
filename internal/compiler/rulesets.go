package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

// ApplyRuleSetBindings injects persistent external rule-providers and prepends
// matching RULE-SET entries into top-level `rules`.
func ApplyRuleSetBindings(root *yaml.Node, bindings []config.RuleSetBinding) error {
	if len(bindings) == 0 {
		return nil
	}

	providersNode, _ := findMapValue(root, "rule-providers")
	if providersNode == nil || providersNode.Kind != yaml.MappingNode {
		providersNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		setMapValue(root, "rule-providers", providersNode)
	}

	ruleLines := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if !b.Enabled {
			continue
		}
		name := sanitizeProviderName(b.Name)
		target := strings.TrimSpace(b.Target)
		rawURL := strings.TrimSpace(b.URL)
		if name == "" || target == "" || rawURL == "" {
			continue
		}

		behavior := strings.TrimSpace(b.Behavior)
		if behavior == "" {
			behavior = "classical"
		}
		format := strings.TrimSpace(b.Format)
		if format == "" {
			format = inferFormatFromURL(rawURL)
		}
		interval := b.Interval
		if interval <= 0 {
			interval = 86400
		}

		ext := "yaml"
		switch format {
		case "mrs":
			ext = "mrs"
		case "text":
			ext = "list"
		}

		providerDef := map[string]any{
			"type":     "http",
			"behavior": behavior,
			"format":   format,
			"url":      rawURL,
			"path":     filepath.ToSlash(filepath.Join("./glash/rule-sets", name+"."+ext)),
			"interval": interval,
		}
		if err := setMapScalar(providersNode, name, providerDef); err != nil {
			return fmt.Errorf("写入 rule-provider %s 失败: %w", name, err)
		}

		if b.NoResolve && behavior != "domain" {
			ruleLines = append(ruleLines, fmt.Sprintf("RULE-SET,%s,%s,no-resolve", name, target))
		} else {
			ruleLines = append(ruleLines, fmt.Sprintf("RULE-SET,%s,%s", name, target))
		}
	}

	prependRules(root, ruleLines)
	return nil
}

func sanitizeProviderName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var sb strings.Builder
	modified := false
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
			modified = true
		}
	}
	cleaned := strings.Trim(sb.String(), "_")
	if !modified && cleaned != "" {
		return cleaned
	}
	sum := sha256.Sum256([]byte(raw))
	suffix := hex.EncodeToString(sum[:3])
	if cleaned == "" {
		return "rs_" + suffix
	}
	return cleaned + "_" + suffix
}

func inferFormatFromURL(u string) string {
	lower := strings.ToLower(u)
	switch {
	case strings.HasSuffix(lower, ".mrs"):
		return "mrs"
	case strings.HasSuffix(lower, ".list"):
		return "text"
	default:
		return "yaml"
	}
}
