package rulesets

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderInspectorFormatsSearchAndAnchors(t *testing.T) {
	cfgDir := t.TempDir()

	// 1. YAML provider with explicit relative path.
	if err := os.MkdirAll(filepath.Join(cfgDir, "ruleset"), 0o755); err != nil {
		t.Fatal(err)
	}
	yamlBody := "# comment\npayload:\n  - '+.openai.com'\n  - '+.chatgpt.com' # ai\n  - \"+.anthropic.com\"\n  - claude.ai\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "ruleset", "ai_cat.yaml"), []byte(yamlBody), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. HTTP text provider without explicit path -> Mihomo stores at <cfgDir>/rules/<md5(url)>.
	textURL := "https://example.com/rules/github.list"
	sum := md5.Sum([]byte(textURL))
	if err := os.MkdirAll(filepath.Join(cfgDir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	textBody := "# GitHub domains\ngithub.com\n+.githubusercontent.com\n+.openai.com\n"
	if err := os.WriteFile(filepath.Join(cfgDir, "rules", hex.EncodeToString(sum[:])), []byte(textBody), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. MRS provider decoded via stub mihomo convert-ruleset binary.
	stubBin := filepath.Join(cfgDir, "mihomo-stub.sh")
	stubScript := `#!/bin/sh
if [ "$1" = "convert-ruleset" ] && [ "$2" = "domain" ] && [ "$3" = "mrs" ]; then
  printf "+.google.com\n+.youtube.com\n+.googleapis.com\n" > "$5"
  exit 0
fi
exit 1
`
	if err := os.WriteFile(stubBin, []byte(stubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	mrsBytes := append(append([]byte{}, zstdMagic...), []byte("fake-mrs-payload")...)
	if err := os.WriteFile(filepath.Join(cfgDir, "ruleset", "google.mrs"), mrsBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Runtime config using YAML merge anchor `<<: *domain_base`.
	runtimeYAML := []byte(`
rule-anchor:
  domain_base: &domain_base
    type: http
    behavior: domain
    interval: 86400

rule-providers:
  ai_cat:
    <<: *domain_base
    format: yaml
    path: ./ruleset/ai_cat.yaml
    url: https://example.com/ai_cat.yaml
  github:
    <<: *domain_base
    format: text
    url: https://example.com/rules/github.list
  google:
    <<: *domain_base
    format: mrs
    path: ./ruleset/google.mrs
    url: https://example.com/google.mrs
  inline_ads:
    type: inline
    behavior: domain
    payload:
      - '+.doubleclick.net'
      - 'ad.example.com'
  unsafe_escape:
    type: file
    behavior: domain
    path: ../../etc/passwd
`)

	inspector := NewProviderInspector(cfgDir, stubBin, nil)
	ctx := context.Background()

	// Inspect YAML provider with query & pagination.
	res, err := inspector.Inspect(ctx, runtimeYAML, "ai_cat", "claude", 0, 50, "")
	if err != nil {
		t.Fatalf("Inspect ai_cat failed: %v", err)
	}
	if res.Total != 4 || res.Matched != 1 || len(res.Items) != 1 || res.Items[0].Value != "claude.ai" || res.Items[0].Line != 4 {
		t.Fatalf("unexpected ai_cat inspect result: %+v", res)
	}

	// Inspect HTTP provider cached via MD5 path.
	ghRes, err := inspector.Inspect(ctx, runtimeYAML, "github", "", 1, 1, "")
	if err != nil {
		t.Fatalf("Inspect github failed: %v", err)
	}
	if ghRes.Total != 3 || len(ghRes.Items) != 1 || ghRes.Items[0].Value != "+.githubusercontent.com" || ghRes.Source != "cache" {
		t.Fatalf("unexpected github inspect result: %+v", ghRes)
	}

	// Inspect MRS provider via convert-ruleset stub.
	mrsRes, err := inspector.Inspect(ctx, runtimeYAML, "google", "youtube", 0, 50, "")
	if err != nil {
		t.Fatalf("Inspect google mrs failed: %v", err)
	}
	if mrsRes.Total != 3 || mrsRes.Matched != 1 || mrsRes.Items[0].Value != "+.youtube.com" {
		t.Fatalf("unexpected google mrs inspect result: %+v", mrsRes)
	}

	// Inspect inline provider.
	inRes, err := inspector.Inspect(ctx, runtimeYAML, "inline_ads", "", 0, 50, "")
	if err != nil {
		t.Fatalf("Inspect inline_ads failed: %v", err)
	}
	if inRes.Total != 2 || inRes.Source != "inline" {
		t.Fatalf("unexpected inline_ads result: %+v", inRes)
	}

	// Unsafe path traversal must be rejected.
	if _, err := inspector.Inspect(ctx, runtimeYAML, "unsafe_escape", "", 0, 50, ""); err == nil {
		t.Fatal("expected path traversal error for unsafe_escape")
	}

	// Cross-provider content search.
	searchRes, err := inspector.SearchAll(ctx, runtimeYAML, "openai", 5)
	if err != nil {
		t.Fatalf("SearchAll failed: %v", err)
	}
	if searchRes.Scanned != 4 || searchRes.Skipped != 1 || searchRes.TotalMatches != 2 || len(searchRes.Results) != 2 {
		t.Fatalf("unexpected SearchAll result: %+v", searchRes)
	}

	// Fresh inspector streaming SearchAll must NOT pollute the decoded-slice cache.
	freshInspector := NewProviderInspector(cfgDir, stubBin, nil)
	if res2, err := freshInspector.SearchAll(ctx, runtimeYAML, "openai", 5); err != nil || res2.TotalMatches != 2 {
		t.Fatalf("fresh streaming SearchAll failed: %+v err=%v", res2, err)
	}
	freshInspector.mu.Lock()
	cachedCount := len(freshInspector.cache)
	cachedBytes := freshInspector.cacheBytes
	freshInspector.mu.Unlock()
	if cachedCount != 0 || cachedBytes != 0 {
		t.Fatalf("expected streaming SearchAll to keep cache empty, got count=%d bytes=%d", cachedCount, cachedBytes)
	}
}

func TestMatchRuleBeyond500LimitAndPreviewSSRF(t *testing.T) {
	cfgDir := t.TempDir()
	rulesDir := filepath.Join(cfgDir, "rules")
	if err := os.MkdirAll(rulesDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Write 650 rules to verify MatchRule finds entry #620 (past UI 500-item Inspect cap).
	var sb strings.Builder
	for i := 1; i <= 650; i++ {
		if i == 620 {
			sb.WriteString("+.deep-target.example\n")
		} else {
			sb.WriteString("+.filler" + string(rune('a'+(i%26))) + ".invalid\n")
		}
	}
	if err := os.WriteFile(filepath.Join(rulesDir, "large.list"), []byte(sb.String()), 0o644); err != nil {
		t.Fatalf("write large.list: %v", err)
	}

	runtimeYAML := []byte(`
rule-providers:
  large_set:
    type: file
    behavior: domain
    format: text
    path: ./rules/large.list
`)
	inspector := NewProviderInspector(cfgDir, "", nil)
	matched, entry, err := inspector.MatchRule(context.Background(), runtimeYAML, "large_set", RuleMatchInput{
		Host: "api.deep-target.example",
	}, "")
	if err != nil || !matched || entry != "+.deep-target.example" {
		t.Fatalf("expected MatchRule to hit entry #620 past 500 limit: matched=%v entry=%q err=%v", matched, entry, err)
	}

	// Verify Browser.Preview blocks SSRF to loopback and private IPs.
	browser := NewBrowser(cfgDir)
	for _, badURL := range []string{
		"http://127.0.0.1:19090/configs",
		"http://192.168.1.1/admin",
		"http://localhost/secret",
		"http://169.254.169.254/latest/meta-data/",
	} {
		if _, _, err := browser.Preview(context.Background(), badURL, ""); err == nil {
			t.Fatalf("expected SSRF block for %s, got nil", badURL)
		}
	}
}
