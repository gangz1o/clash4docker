package compiler

import (
	"context"
	"testing"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

func TestRuleSetBindingsCompilation(t *testing.T) {
	baseYAML := `
mixed-port: 7892
proxies: []
rules:
  - MATCH,DIRECT
`
	ov := config.DefaultOverrides()
	ov.RuleSets = []config.RuleSetBinding{
		{
			ID:        "rs1",
			Name:      "mcx_openai",
			Source:    "metacubex",
			Behavior:  "domain",
			Format:    "mrs",
			URL:       "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/openai.mrs",
			Target:    "AI",
			Interval:  86400,
			Enabled:   true,
		},
		{
			ID:        "rs2",
			Name:      "mcx_ip_cn",
			Source:    "metacubex",
			Behavior:  "ipcidr",
			Format:    "mrs",
			URL:       "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/cn.mrs",
			Target:    "DIRECT",
			NoResolve: true,
			Interval:  86400,
			Enabled:   true,
		},
	}

	c := New()
	out, err := c.Compile(context.Background(), []byte(baseYAML), config.DefaultSettings(), ov, Options{
		EnsureDefaults: true,
		SkipMihomoTest: true,
	})
	if err != nil {
		t.Fatalf("Compile with rule-sets failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	providers := parsed["rule-providers"].(map[string]any)
	if _, ok := providers["mcx_openai"]; !ok {
		t.Fatalf("expected rule-provider mcx_openai, got %+v", providers)
	}
	rules := parsed["rules"].([]any)
	if len(rules) != 3 || rules[0] != "RULE-SET,mcx_openai,AI" || rules[1] != "RULE-SET,mcx_ip_cn,DIRECT,no-resolve" {
		t.Fatalf("unexpected compiled rules: %+v", rules)
	}
}
