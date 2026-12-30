package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
)

var allowedCustomRuleTypes = map[string]bool{
	"DOMAIN":             true,
	"DOMAIN-SUFFIX":      true,
	"DOMAIN-KEYWORD":     true,
	"DOMAIN-REGEX":       true,
	"DOMAIN-WILDCARD":    true,
	"GEOSITE":            true,
	"GEOIP":              true,
	"IP-CIDR":            true,
	"IP-CIDR6":           true,
	"IP-SUFFIX":          true,
	"IP-ASN":             true,
	"SRC-IP-CIDR":        true,
	"SRC-PORT":           true,
	"DST-PORT":           true,
	"IN-PORT":            true,
	"IN-TYPE":            true,
	"IN-USER":            true,
	"IN-NAME":            true,
	"PROCESS-NAME":       true,
	"PROCESS-PATH":       true,
	"PROCESS-NAME-REGEX": true,
	"PROCESS-PATH-REGEX": true,
	"NETWORK":            true,
	"DSCP":               true,
	"UID":                true,
	"MATCH":              true,
}

var builtinRuleTargets = map[string]bool{
	"DIRECT":      true,
	"REJECT":      true,
	"REJECT-DROP": true,
	"PASS":        true,
	"COMPATIBLE":  true,
}

type AddCustomRulesResult struct {
	Applied     bool                `json:"applied"`
	DryRun      bool                `json:"dryRun"`
	Scope       string              `json:"scope"`
	Added       []config.CustomRule `json:"added"`
	Updated     []config.CustomRule `json:"updated"`
	Skipped     []string            `json:"skipped,omitempty"`
	TotalRules  int                 `json:"totalRules"`
	ValidatedBy string              `json:"validatedBy,omitempty"`
}

// AddCustomRules atomically prepends or appends custom rules into the active override scope.
func (s *Service) AddCustomRules(
	ctx context.Context,
	incoming []config.CustomRule,
	position string,
	overwriteExisting bool,
	dryRun bool,
) (AddCustomRulesResult, error) {
	if s.store.IsReadOnly() && !dryRun {
		return AddCustomRulesResult{}, errors.New("只读模式下无法修改规则")
	}
	if len(incoming) == 0 {
		return AddCustomRulesResult{}, errors.New("请至少提供一条规则")
	}
	if len(incoming) > 200 {
		return AddCustomRulesResult{}, errors.New("单次最多添加 200 条规则")
	}

	validTargets, groupNames := s.collectKnownTargets(ctx)
	normalized := make([]config.CustomRule, 0, len(incoming))
	for i, r := range incoming {
		typ := strings.ToUpper(strings.TrimSpace(r.Type))
		payload := compiler.NormalizeRulePayload(typ, r.Payload)
		target := strings.TrimSpace(r.Target)
		comment := strings.TrimSpace(r.Comment)

		if !allowedCustomRuleTypes[typ] {
			return AddCustomRulesResult{}, fmt.Errorf("第 %d 条规则类型 %q 不受支持（常见类型：DOMAIN-SUFFIX、DOMAIN、DOMAIN-KEYWORD、DOMAIN-REGEX、IP-CIDR、IP-CIDR6、IP-ASN、GEOSITE、GEOIP、SRC-IP-CIDR、DST-PORT、SRC-PORT、PROCESS-NAME）", i+1, r.Type)
		}
		allowCommaInPayload := typ == "DOMAIN-REGEX" || typ == "PROCESS-NAME-REGEX" || typ == "PROCESS-PATH-REGEX"
		if strings.ContainsAny(payload, "\r\n") || (!allowCommaInPayload && strings.ContainsRune(payload, ',')) || strings.ContainsAny(target, ",\r\n") {
			return AddCustomRulesResult{}, fmt.Errorf("第 %d 条规则的 payload 或 target 包含非法逗号或换行符", i+1)
		}
		if typ != "MATCH" && payload == "" {
			return AddCustomRulesResult{}, fmt.Errorf("第 %d 条规则（%s）缺少 payload", i+1, typ)
		}
		if typ == "IP-ASN" || typ == "SRC-IP-ASN" {
			validASN := len(payload) > 0
			for j := 0; j < len(payload); j++ {
				if payload[j] < '0' || payload[j] > '9' {
					validASN = false
					break
				}
			}
			if !validASN {
				return AddCustomRulesResult{}, fmt.Errorf("第 %d 条 %s 规则的 ASN %q 无效（请输入纯数字 ASN，例如 13335）", i+1, typ, r.Payload)
			}
		}
		if target == "" {
			return AddCustomRulesResult{}, fmt.Errorf("第 %d 条规则缺少 target 目标策略组", i+1)
		}
		if len(validTargets) > 0 && !validTargets[target] {
			return AddCustomRulesResult{}, fmt.Errorf("第 %d 条规则的目标 %q 不存在；可用内置目标：DIRECT, REJECT, REJECT-DROP；可用策略组：%s", i+1, target, formatTargetHint(groupNames))
		}
		if r.ID == "" {
			r.ID = config.NewID("rule")
		}
		normalized = append(normalized, config.CustomRule{
			ID:        r.ID,
			Enabled:   true,
			Type:      typ,
			Payload:   payload,
			Target:    target,
			NoResolve: r.NoResolve && compiler.RuleTypeSupportsNoResolve(typ),
			Comment:   comment,
		})
	}

	pos := strings.ToLower(strings.TrimSpace(position))
	if pos == "" {
		pos = "top"
	}
	if pos != "top" && pos != "bottom" {
		return AddCustomRulesResult{}, errors.New("position 仅支持 top 或 bottom")
	}

	// Pre-fetch any missing GeoData (e.g. ASN.mmdb / geosite.dat) completely outside applyMu.
	if err := s.ensureGeodataForOverridesOutsideLock(ctx, config.Overrides{PrependRules: normalized}); err != nil {
		return AddCustomRulesResult{}, err
	}

	s.applyMu.Lock()
	scopeID, _, prevOv := s.ActiveOverrideScopeInfo()
	nextOv := config.CloneOverrides(prevOv)

	existingIdx := make(map[string]int, len(nextOv.PrependRules))
	for i, r := range nextOv.PrependRules {
		existingIdx[ruleDedupeKey(r.Type, r.Payload)] = i
	}

	added := make([]config.CustomRule, 0, len(normalized))
	updated := make([]config.CustomRule, 0)
	skipped := make([]string, 0)
	toInsert := make([]config.CustomRule, 0, len(normalized))
	seenNew := map[string]bool{}

	for _, r := range normalized {
		key := ruleDedupeKey(r.Type, r.Payload)
		if seenNew[key] {
			skipped = append(skipped, fmt.Sprintf("%s,%s（同批重复）", r.Type, r.Payload))
			continue
		}
		seenNew[key] = true

		if idx, exists := existingIdx[key]; exists {
			if overwriteExisting {
				r.ID = nextOv.PrependRules[idx].ID
				nextOv.PrependRules[idx] = r
				updated = append(updated, r)
			} else {
				skipped = append(skipped, fmt.Sprintf("%s,%s -> %s（已存在）", r.Type, r.Payload, nextOv.PrependRules[idx].Target))
			}
			continue
		}
		toInsert = append(toInsert, r)
		added = append(added, r)
	}

	if len(toInsert) > 0 {
		if pos == "top" {
			nextOv.PrependRules = append(toInsert, nextOv.PrependRules...)
		} else {
			nextOv.PrependRules = append(nextOv.PrependRules, toInsert...)
		}
	}

	scopeLabel := "global"
	if scopeID != "" {
		scopeLabel = "isolated:" + scopeID
	}

	if dryRun {
		s.applyMu.Unlock()
		if _, err := s.PreviewOverridesDetailed(ctx, scopeID, nextOv, true); err != nil {
			return AddCustomRulesResult{}, fmt.Errorf("预检未通过: %w", err)
		}
		return AddCustomRulesResult{
			Applied:     false,
			DryRun:      true,
			Scope:       scopeLabel,
			Added:       added,
			Updated:     updated,
			Skipped:     skipped,
			TotalRules:  len(nextOv.PrependRules),
			ValidatedBy: "compiler+mihomo",
		}, nil
	}

	if len(added) == 0 && len(updated) == 0 {
		s.applyMu.Unlock()
		return AddCustomRulesResult{
			Applied:    false,
			DryRun:     false,
			Scope:      scopeLabel,
			Added:      []config.CustomRule{},
			Updated:    []config.CustomRule{},
			Skipped:    skipped,
			TotalRules: len(nextOv.PrependRules),
		}, nil
	}

	reason := fmt.Sprintf("MCP 添加/更新 %d 条自定义规则", len(added)+len(updated))
	err := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, reason)
	s.applyMu.Unlock()
	if err != nil {
		return AddCustomRulesResult{}, err
	}
	s.AuditMCP("info", fmt.Sprintf("新增 %d 条、更新 %d 条自定义规则（作用域: %s）", len(added), len(updated), scopeLabel))
	return AddCustomRulesResult{
		Applied:    true,
		DryRun:     false,
		Scope:      scopeLabel,
		Added:      added,
		Updated:    updated,
		Skipped:    skipped,
		TotalRules: len(nextOv.PrependRules),
	}, nil
}

type MutateCustomRulesResult struct {
	Action     string   `json:"action"`
	Affected   int      `json:"affected"`
	MatchedIDs []string `json:"matchedIds"`
	TotalRules int      `json:"totalRules"`
}

// MutateCustomRules removes, enables, or disables custom prepend rules by ID or payload.
func (s *Service) MutateCustomRules(ctx context.Context, ids []string, payloads []string, action string) (MutateCustomRulesResult, error) {
	if s.store.IsReadOnly() {
		return MutateCustomRulesResult{}, errors.New("只读模式下无法修改规则")
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		act = "remove"
	}
	if act != "remove" && act != "enable" && act != "disable" {
		return MutateCustomRulesResult{}, errors.New("action 仅支持 remove、enable 或 disable")
	}
	idSet := make(map[string]bool, len(ids))
	for _, id := range ids {
		if t := strings.TrimSpace(id); t != "" {
			idSet[t] = true
		}
	}
	payloadSet := make(map[string]bool, len(payloads))
	for _, p := range payloads {
		if t := strings.ToLower(strings.TrimSpace(p)); t != "" {
			payloadSet[t] = true
		}
	}
	if len(idSet) == 0 && len(payloadSet) == 0 {
		return MutateCustomRulesResult{}, errors.New("请提供至少一个规则 id 或 payload")
	}

	s.applyMu.Lock()
	scopeID, _, prevOv := s.ActiveOverrideScopeInfo()
	nextOv := config.CloneOverrides(prevOv)

	kept := make([]config.CustomRule, 0, len(nextOv.PrependRules))
	matchedIDs := make([]string, 0)
	for _, r := range nextOv.PrependRules {
		match := idSet[r.ID] || payloadSet[strings.ToLower(strings.TrimSpace(r.Payload))]
		if !match {
			kept = append(kept, r)
			continue
		}
		matchedIDs = append(matchedIDs, r.ID)
		switch act {
		case "remove":
			// drop
		case "enable":
			r.Enabled = true
			kept = append(kept, r)
		case "disable":
			r.Enabled = false
			kept = append(kept, r)
		}
	}
	if len(matchedIDs) == 0 {
		s.applyMu.Unlock()
		return MutateCustomRulesResult{
			Action:     act,
			Affected:   0,
			MatchedIDs: []string{},
			TotalRules: len(prevOv.PrependRules),
		}, nil
	}

	nextOv.PrependRules = kept
	reason := fmt.Sprintf("MCP %s %d 条自定义规则", act, len(matchedIDs))
	err := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, reason)
	s.applyMu.Unlock()
	if err != nil {
		return MutateCustomRulesResult{}, err
	}
	s.AuditMCP("info", fmt.Sprintf("对 %d 条自定义规则执行 %s", len(matchedIDs), act))
	return MutateCustomRulesResult{
		Action:     act,
		Affected:   len(matchedIDs),
		MatchedIDs: matchedIDs,
		TotalRules: len(nextOv.PrependRules),
	}, nil
}

type BindRuleSetResult struct {
	Applied       bool                  `json:"applied"`
	DryRun        bool                  `json:"dryRun"`
	Updated       bool                  `json:"updated"`
	Scope         string                `json:"scope"`
	Binding       config.RuleSetBinding `json:"binding"`
	TotalRuleSets int                   `json:"totalRuleSets"`
}

// BindRuleSet atomically adds or updates an external rule-provider binding in the active override scope.
func (s *Service) BindRuleSet(ctx context.Context, b config.RuleSetBinding, dryRun bool) (BindRuleSetResult, error) {
	if s.store.IsReadOnly() && !dryRun {
		return BindRuleSetResult{}, errors.New("只读模式下无法挂载规则集")
	}
	b.Name = strings.TrimSpace(b.Name)
	b.URL = strings.TrimSpace(b.URL)
	b.Target = strings.TrimSpace(b.Target)
	b.Source = strings.TrimSpace(b.Source)
	b.Behavior = strings.ToLower(strings.TrimSpace(b.Behavior))
	b.Format = strings.ToLower(strings.TrimSpace(b.Format))
	b.Comment = strings.TrimSpace(b.Comment)

	if b.Name == "" {
		return BindRuleSetResult{}, errors.New("规则集名称 name 不能为空")
	}
	if b.URL == "" {
		return BindRuleSetResult{}, errors.New("规则集链接 url 不能为空")
	}
	u, err := url.Parse(b.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return BindRuleSetResult{}, errors.New("规则集 url 必须为有效的 http:// 或 https:// 地址")
	}
	if b.Target == "" {
		return BindRuleSetResult{}, errors.New("目标策略组 target 不能为空")
	}
	if strings.ContainsAny(b.Target, ",\r\n") {
		return BindRuleSetResult{}, errors.New("目标策略组 target 不能包含逗号或换行符")
	}
	validTargets, groupNames := s.collectKnownTargets(ctx)
	if len(validTargets) > 0 && !validTargets[b.Target] {
		return BindRuleSetResult{}, fmt.Errorf("目标 %q 不存在；可用内置目标：DIRECT, REJECT, REJECT-DROP；可用策略组：%s", b.Target, formatTargetHint(groupNames))
	}

	switch b.Behavior {
	case "":
		b.Behavior = "classical"
	case "domain", "ipcidr", "classical":
	default:
		return BindRuleSetResult{}, errors.New("behavior 仅支持 domain、ipcidr 或 classical")
	}
	switch b.Format {
	case "":
		lower := strings.ToLower(b.URL)
		switch {
		case strings.HasSuffix(lower, ".mrs"):
			b.Format = "mrs"
		case strings.HasSuffix(lower, ".list"):
			b.Format = "text"
		default:
			b.Format = "yaml"
		}
	case "mrs", "yaml", "text":
	default:
		return BindRuleSetResult{}, errors.New("format 仅支持 mrs、yaml 或 text")
	}
	if b.Source == "" {
		b.Source = "custom"
	}
	if b.Interval <= 0 {
		b.Interval = 86400
	} else if b.Interval < 300 {
		b.Interval = 300
	} else if b.Interval > 604800 {
		b.Interval = 604800
	}
	b.Enabled = true

	s.applyMu.Lock()
	scopeID, _, prevOv := s.ActiveOverrideScopeInfo()
	nextOv := config.CloneOverrides(prevOv)

	updated := false
	for i := range nextOv.RuleSets {
		cur := nextOv.RuleSets[i]
		if strings.EqualFold(cur.Name, b.Name) || cur.URL == b.URL {
			b.ID = cur.ID
			nextOv.RuleSets[i] = b
			updated = true
			break
		}
	}
	if !updated {
		if b.ID == "" {
			b.ID = config.NewID("rs")
		}
		nextOv.RuleSets = append([]config.RuleSetBinding{b}, nextOv.RuleSets...)
	}

	scopeLabel := "global"
	if scopeID != "" {
		scopeLabel = "isolated:" + scopeID
	}

	if dryRun {
		s.applyMu.Unlock()
		if _, err := s.PreviewOverridesDetailed(ctx, scopeID, nextOv, true); err != nil {
			return BindRuleSetResult{}, fmt.Errorf("预检未通过: %w", err)
		}
		return BindRuleSetResult{
			Applied:       false,
			DryRun:        true,
			Updated:       updated,
			Scope:         scopeLabel,
			Binding:       b,
			TotalRuleSets: len(nextOv.RuleSets),
		}, nil
	}

	reason := fmt.Sprintf("MCP 挂载规则集「%s」-> %s", b.Name, b.Target)
	commitErr := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, reason)
	s.applyMu.Unlock()
	if commitErr != nil {
		return BindRuleSetResult{}, commitErr
	}
	s.AuditMCP("info", fmt.Sprintf("挂载规则集「%s」(%s/%s) -> %s", b.Name, b.Behavior, b.Format, b.Target))
	return BindRuleSetResult{
		Applied:       true,
		DryRun:        false,
		Updated:       updated,
		Scope:         scopeLabel,
		Binding:       b,
		TotalRuleSets: len(nextOv.RuleSets),
	}, nil
}

type MutateRuleSetResult struct {
	Action        string `json:"action"`
	Matched       bool   `json:"matched"`
	Name          string `json:"name,omitempty"`
	TotalRuleSets int    `json:"totalRuleSets"`
}

// MutateRuleSet removes, enables, or disables a bound rule set by ID or name.
func (s *Service) MutateRuleSet(ctx context.Context, idOrName, action string) (MutateRuleSetResult, error) {
	if s.store.IsReadOnly() {
		return MutateRuleSetResult{}, errors.New("只读模式下无法修改规则集")
	}
	key := strings.TrimSpace(idOrName)
	if key == "" {
		return MutateRuleSetResult{}, errors.New("请提供规则集的 id 或 name")
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if act == "" {
		act = "remove"
	}
	if act != "remove" && act != "enable" && act != "disable" {
		return MutateRuleSetResult{}, errors.New("action 仅支持 remove、enable 或 disable")
	}

	s.applyMu.Lock()
	scopeID, _, prevOv := s.ActiveOverrideScopeInfo()
	nextOv := config.CloneOverrides(prevOv)

	kept := make([]config.RuleSetBinding, 0, len(nextOv.RuleSets))
	matchedName := ""
	for _, rs := range nextOv.RuleSets {
		if rs.ID == key || strings.EqualFold(rs.Name, key) {
			matchedName = rs.Name
			switch act {
			case "remove":
				continue
			case "enable":
				rs.Enabled = true
			case "disable":
				rs.Enabled = false
			}
		}
		kept = append(kept, rs)
	}
	if matchedName == "" {
		s.applyMu.Unlock()
		return MutateRuleSetResult{
			Action:        act,
			Matched:       false,
			TotalRuleSets: len(prevOv.RuleSets),
		}, nil
	}
	nextOv.RuleSets = kept
	reason := fmt.Sprintf("MCP %s 规则集「%s」", act, matchedName)
	err := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, reason)
	s.applyMu.Unlock()
	if err != nil {
		return MutateRuleSetResult{}, err
	}
	s.AuditMCP("info", fmt.Sprintf("对规则集「%s」执行 %s", matchedName, act))
	return MutateRuleSetResult{
		Action:        act,
		Matched:       true,
		Name:          matchedName,
		TotalRuleSets: len(nextOv.RuleSets),
	}, nil
}

func (s *Service) collectKnownTargets(ctx context.Context) (map[string]bool, []string) {
	targets := map[string]bool{}
	groupSet := map[string]bool{}

	if inv, err := s.GetInventory(); err == nil && (len(inv.Groups) > 0 || len(inv.Proxies) > 0) {
		for k := range builtinRuleTargets {
			targets[k] = true
		}
		for _, g := range inv.Groups {
			targets[g.Name] = true
			groupSet[g.Name] = true
		}
		for _, p := range inv.Proxies {
			targets[p.Name] = true
		}
	}
	if s.supervisor != nil && s.supervisor.Status().Running {
		if live, err := s.supervisor.Client().GetProxies(ctx); err == nil && len(live) > 0 {
			for k := range builtinRuleTargets {
				targets[k] = true
			}
			for name, info := range live {
				targets[name] = true
				if len(info.All) > 0 {
					groupSet[name] = true
				}
			}
		}
	}
	groups := make([]string, 0, len(groupSet))
	for name := range groupSet {
		groups = append(groups, name)
	}
	sort.Strings(groups)
	return targets, groups
}

func ruleDedupeKey(typ, payload string) string {
	return strings.ToUpper(strings.TrimSpace(typ)) + "|" + strings.ToLower(strings.TrimSpace(payload))
}

func formatTargetHint(groups []string) string {
	if len(groups) == 0 {
		return "（暂无自定义策略组）"
	}
	if len(groups) > 12 {
		return strings.Join(groups[:12], ", ") + fmt.Sprintf(" 等共 %d 个", len(groups))
	}
	return strings.Join(groups, ", ")
}
