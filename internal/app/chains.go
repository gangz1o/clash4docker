package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/subparser"
	"gopkg.in/yaml.v3"
)

type ChainStatusItem struct {
	Chain         config.ProxyChain `json:"chain"`
	Status        string            `json:"status"` // "active" | "disabled" | "degraded"
	Issue         string            `json:"issue,omitempty"`
	ResolvedEntry string            `json:"resolvedEntry,omitempty"`
	ResolvedRelay string            `json:"resolvedRelay,omitempty"`
	ResolvedExit  string            `json:"resolvedExit,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
}

type ProfileNodeCatalogEntry struct {
	ProfileID    string                        `json:"profileId"`
	ProfileName  string                        `json:"profileName"`
	Type         config.ProfileType            `json:"type"`
	SourceFormat string                        `json:"sourceFormat,omitempty"`
	Active       bool                          `json:"active"`
	Nodes        []subparser.ParsedNodeSummary `json:"nodes"`
}

// ListProfileNodeCatalog returns lightweight proxy summaries from secondary (non-active, non-composite)
// profiles using top-level YAML slicing so self-built node subscriptions can be referenced in chains
// without reloading large rules sections or duplicating the active profile's nodes.
func (s *Service) ListProfileNodeCatalog() ([]ProfileNodeCatalogEntry, error) {
	state, err := s.store.LoadProfiles()
	if err != nil {
		return nil, err
	}
	out := make([]ProfileNodeCatalogEntry, 0, len(state.Items))
	for _, p := range state.Items {
		if p.Type == config.ProfileTypeComposite || p.ID == state.ActiveID {
			continue
		}
		raw, readErr := s.store.ReadProfileContent(p.ID)
		if readErr != nil || len(raw) == 0 {
			continue
		}
		nodes := subparser.ExtractProxySummaries(raw)
		if len(nodes) == 0 {
			continue
		}
		out = append(out, ProfileNodeCatalogEntry{
			ProfileID:    p.ID,
			ProfileName:  p.Name,
			Type:         p.Type,
			SourceFormat: p.SourceFormat,
			Active:       false,
			Nodes:        nodes,
		})
	}
	return out, nil
}

func (s *Service) isProfileReferencedByActiveChainsLocked(act config.Profile, targetID string) bool {
	ov, err := s.effectiveOverridesForProfile(act)
	if err != nil {
		return false
	}
	for _, ch := range ov.Chains {
		if ch.Enabled && ch.ReferencesProfile(targetID) {
			return true
		}
	}
	return false
}

func (s *Service) chainDeleteGuardForProfileLocked(state config.ProfilesState, targetID string) string {
	if gov, err := s.store.LoadOverrides(); err == nil {
		for _, ch := range gov.Chains {
			if ch.ReferencesProfile(targetID) {
				return fmt.Sprintf("该配置源正被链式代理「%s」引用，请先修改或删除该链式代理", ch.Name)
			}
		}
	}
	for _, item := range state.Items {
		if item.OverrideMode == "isolated" || item.OverrideMode == "merged" {
			if pov, err := s.store.LoadProfileOverrides(item.ID); err == nil {
				for _, ch := range pov.Chains {
					if ch.ReferencesProfile(targetID) {
						return fmt.Sprintf("该配置源正被配置「%s」的链式代理「%s」引用，请先修改后再删除", item.Name, ch.Name)
					}
				}
			}
		}
	}
	return ""
}

func (s *Service) loadProfileNodeYAML(profileID, nodeName string) (*yaml.Node, error) {
	raw, err := s.store.ReadProfileContent(profileID)
	if err != nil {
		return nil, fmt.Errorf("未找到配置源 %s", profileID)
	}
	return compiler.ExtractNamedProxyFromYAML(raw, nodeName)
}

func (s *Service) setCachedChainStatuses(statuses []compiler.ChainCompileStatus) {
	s.setCachedChainStatusesForStamp(s.store.RuntimeConfigStamp(), statuses)
}

func (s *Service) setCachedChainStatusesForStamp(stamp config.FileStamp, statuses []compiler.ChainCompileStatus) {
	cp := cloneChainCompileStatuses(statuses)
	s.metaMu.Lock()
	s.chainCache = cachedChainStatuses{
		stamp:   stamp,
		valid:   stamp.Exists && stamp.Size > 0,
		entries: cp,
	}
	s.metaMu.Unlock()
}

func (s *Service) getCachedChainStatuses(chains []config.ProxyChain) ([]compiler.ChainCompileStatus, bool) {
	stamp := s.store.RuntimeConfigStamp()
	if !stamp.Exists || stamp.Size == 0 {
		return nil, false
	}
	s.metaMu.RLock()
	if !s.chainCache.valid || s.chainCache.stamp != stamp {
		s.metaMu.RUnlock()
		return nil, false
	}
	byID := make(map[string]compiler.ChainCompileStatus, len(s.chainCache.entries))
	for _, st := range s.chainCache.entries {
		byID[st.ChainID] = st
	}
	for _, ch := range chains {
		st, ok := byID[ch.ID]
		if !ok || (ch.Enabled && st.Status == "disabled") || (!ch.Enabled && st.Status != "disabled") {
			s.metaMu.RUnlock()
			return nil, false
		}
	}
	out := cloneChainCompileStatuses(s.chainCache.entries)
	s.metaMu.RUnlock()
	return out, true
}

func cloneChainCompileStatuses(src []compiler.ChainCompileStatus) []compiler.ChainCompileStatus {
	if len(src) == 0 {
		return []compiler.ChainCompileStatus{}
	}
	out := make([]compiler.ChainCompileStatus, len(src))
	for i, st := range src {
		out[i] = st
		if len(st.Warnings) > 0 {
			out[i].Warnings = append([]string{}, st.Warnings...)
		}
	}
	return out
}

func (s *Service) GetChains() ([]ChainStatusItem, error) {
	_, ov := s.activeOverrideScope()
	if len(ov.Chains) == 0 {
		return []ChainStatusItem{}, nil
	}

	var activeProf config.Profile
	profiles, profErr := s.store.LoadProfiles()
	if profErr == nil && profiles.ActiveID != "" {
		for _, item := range profiles.Items {
			if item.ID == profiles.ActiveID {
				activeProf = item
				break
			}
		}
	}

	var statuses []compiler.ChainCompileStatus
	if activeProf.ID != "" {
		if cached, ok := s.getCachedChainStatuses(ov.Chains); ok {
			statuses = cached
		} else if stampBefore := s.store.RuntimeConfigStamp(); stampBefore.Exists && stampBefore.Size > 0 {
			if runtimeYAML, readErr := s.store.ReadRuntimeConfig(); readErr == nil && len(runtimeYAML) > 0 {
				inspectChains := ov.Chains
				if effOv, effErr := s.effectiveOverridesForProfile(activeProf); effErr == nil && len(effOv.Chains) > 0 {
					inspectChains = effOv.Chains
				}
				statuses = compiler.InspectProxyChainsFromRuntime(runtimeYAML, inspectChains, s.loadProfileNodeYAML)
				if s.store.RuntimeConfigStamp() == stampBefore {
					s.setCachedChainStatusesForStamp(stampBefore, statuses)
				}
			}
		}
		if statuses == nil {
			baseYAML, _ := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
			inspectOv := ov
			if effOv, effErr := s.effectiveOverridesForProfile(activeProf); effErr == nil {
				inspectOv = effOv
			}
			statuses = compiler.InspectProxyChains(baseYAML, inspectOv, s.loadProfileNodeYAML)
		}
	} else {
		statuses = compiler.InspectProxyChains(nil, ov, s.loadProfileNodeYAML)
	}
	statusByID := make(map[string]compiler.ChainCompileStatus, len(statuses))
	for _, st := range statuses {
		statusByID[st.ChainID] = st
	}
	out := make([]ChainStatusItem, 0, len(ov.Chains))
	for _, ch := range ov.Chains {
		st, ok := statusByID[ch.ID]
		item := ChainStatusItem{
			Chain:  ch,
			Status: "disabled",
		}
		if ok {
			item.Status = st.Status
			item.Issue = st.Issue
			item.ResolvedEntry = st.ResolvedEntry
			item.ResolvedRelay = st.ResolvedRelay
			item.ResolvedExit = st.ResolvedExit
			item.Warnings = st.Warnings
		} else if ch.Enabled {
			item.Status = "active"
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) UpsertChain(ctx context.Context, ch config.ProxyChain) ([]ChainStatusItem, error) {
	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法编辑链式代理")
	}

	normalized, err := normalizeAndPrepareChain(ch)
	if err != nil {
		return nil, err
	}

	if err := s.applyUpsertChain(ctx, normalized); err != nil {
		return nil, err
	}
	return s.GetChains()
}

func (s *Service) applyUpsertChain(ctx context.Context, normalized config.ProxyChain) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)

	oldName := ""
	updatedIdx := -1
	for i, existing := range nextOv.Chains {
		if existing.ID == normalized.ID {
			updatedIdx = i
			oldName = existing.Name
			continue
		}
		if strings.EqualFold(strings.TrimSpace(existing.Name), normalized.Name) {
			return fmt.Errorf("已存在同名链式代理「%s」", normalized.Name)
		}
	}

	if updatedIdx >= 0 {
		nextOv.Chains[updatedIdx] = normalized
	} else {
		nextOv.Chains = append(nextOv.Chains, normalized)
	}

	// Keep custom rules & rule-sets pointing to the renamed chain in sync.
	if oldName != "" && oldName != normalized.Name {
		for i := range nextOv.PrependRules {
			if nextOv.PrependRules[i].Target == oldName {
				nextOv.PrependRules[i].Target = normalized.Name
			}
		}
		for i := range nextOv.RuleSets {
			if nextOv.RuleSets[i].Target == oldName {
				nextOv.RuleSets[i].Target = normalized.Name
			}
		}
	}

	reason := fmt.Sprintf("保存链式代理「%s」", normalized.Name)
	return s.commitOverridesStrictChainsLocked(ctx, scopeID, prevOv, nextOv, reason)
}

func (s *Service) ToggleChain(ctx context.Context, id string, enabled bool) ([]ChainStatusItem, error) {
	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法修改链式代理")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("链式代理 ID 不能为空")
	}

	if err := s.applyToggleChain(ctx, id, enabled); err != nil {
		return nil, err
	}
	return s.GetChains()
}

func (s *Service) applyToggleChain(ctx context.Context, id string, enabled bool) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)

	idx := -1
	for i := range nextOv.Chains {
		if nextOv.Chains[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("未找到指定的链式代理")
	}
	nextOv.Chains[idx].Enabled = enabled
	action := "启用"
	if !enabled {
		action = "停用"
	}
	reason := fmt.Sprintf("%s链式代理「%s」", action, nextOv.Chains[idx].Name)
	return s.commitOverridesStrictChainsLocked(ctx, scopeID, prevOv, nextOv, reason)
}

func (s *Service) DeleteChain(ctx context.Context, id string) ([]ChainStatusItem, error) {
	if s.store.IsReadOnly() {
		return nil, errors.New("只读模式下无法删除链式代理")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, errors.New("链式代理 ID 不能为空")
	}

	if err := s.applyDeleteChain(ctx, id); err != nil {
		return nil, err
	}
	return s.GetChains()
}

func (s *Service) applyDeleteChain(ctx context.Context, id string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)

	var targetName string
	kept := make([]config.ProxyChain, 0, len(nextOv.Chains))
	for _, ch := range nextOv.Chains {
		if ch.ID == id {
			targetName = ch.Name
			continue
		}
		kept = append(kept, ch)
	}
	if targetName == "" {
		return errors.New("未找到指定的链式代理")
	}

	// Prevent deleting a chain actively referenced by custom rules or rule-sets.
	for _, r := range prevOv.PrependRules {
		if r.Enabled && r.Target == targetName {
			return fmt.Errorf("链式代理「%s」仍被自定义规则（%s,%s）引用，请先修改对应规则", targetName, r.Type, r.Payload)
		}
	}
	for _, rs := range prevOv.RuleSets {
		if rs.Enabled && rs.Target == targetName {
			return fmt.Errorf("链式代理「%s」仍被规则集「%s」引用，请先修改对应规则集目标", targetName, rs.Name)
		}
	}

	nextOv.Chains = kept
	reason := fmt.Sprintf("删除链式代理「%s」", targetName)
	return s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, reason)
}

func (s *Service) commitOverridesStrictChainsLocked(ctx context.Context, scopeID string, prev, next config.Overrides, reason string) error {
	saveFn := func(ov config.Overrides) error {
		if scopeID != "" {
			return s.store.SaveProfileOverrides(scopeID, ov)
		}
		return s.store.SaveOverrides(ov)
	}
	if err := saveFn(next); err != nil {
		return err
	}
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID != "" {
		if err := s.compileAndApplyActiveWithOptsLocked(ctx, reason, false, true); err != nil {
			_ = saveFn(prev)
			return err
		}
	}
	s.audit.Info("chain", reason+"已生效")
	s.notifyWebDAVConfigChanged("chain")
	return nil
}

func normalizeAndPrepareChain(in config.ProxyChain) (config.ProxyChain, error) {
	ch := config.ProxyChain{
		ID:          strings.TrimSpace(in.ID),
		Name:        strings.TrimSpace(in.Name),
		Enabled:     in.Enabled,
		Entry:       config.CloneChainHop(in.Entry),
		Relay:       config.CloneChainHop(in.Relay),
		Exit:        config.CloneChainHop(in.Exit),
		AddToGroups: make([]string, 0, len(in.AddToGroups)),
		Note:        strings.TrimSpace(in.Note),
	}
	if ch.ID == "" {
		ch.ID = config.NewID("chain")
	}
	if ch.Name == "" {
		return config.ProxyChain{}, errors.New("链式代理名称不能为空")
	}
	seenGroup := map[string]bool{}
	for _, g := range in.AddToGroups {
		g = strings.TrimSpace(g)
		if g == "" || seenGroup[g] {
			continue
		}
		seenGroup[g] = true
		ch.AddToGroups = append(ch.AddToGroups, g)
	}

	var err error
	if ch.Entry, err = prepareHop(ch.Entry, "入口", false); err != nil {
		return config.ProxyChain{}, err
	}
	if ch.Relay, err = prepareHop(ch.Relay, "中转", true); err != nil {
		return config.ProxyChain{}, err
	}
	if ch.Exit, err = prepareHop(ch.Exit, "出口", false); err != nil {
		return config.ProxyChain{}, err
	}
	return ch, nil
}

func prepareHop(hop config.ChainHop, label string, allowNone bool) (config.ChainHop, error) {
	hop.Mode = config.ChainHopMode(strings.TrimSpace(string(hop.Mode)))
	if hop.Mode == "" {
		hop.Mode = config.ChainHopNone
	}
	if hop.Mode == config.ChainHopNone {
		if !allowNone {
			return hop, fmt.Errorf("必须配置%s节点", label)
		}
		return config.ChainHop{Mode: config.ChainHopNone}, nil
	}
	switch hop.Mode {
	case config.ChainHopExisting:
		hop.Target = strings.TrimSpace(hop.Target)
		if hop.Target == "" {
			return hop, fmt.Errorf("请选择%s目标节点", label)
		}
		return config.ChainHop{Mode: config.ChainHopExisting, Target: hop.Target}, nil
	case config.ChainHopProfileNode:
		hop.ProfileID = strings.TrimSpace(hop.ProfileID)
		hop.NodeName = strings.TrimSpace(hop.NodeName)
		if hop.ProfileID == "" || hop.NodeName == "" {
			return hop, fmt.Errorf("请选择%s所属自建订阅与节点", label)
		}
		return config.ChainHop{Mode: config.ChainHopProfileNode, ProfileID: hop.ProfileID, NodeName: hop.NodeName}, nil
	case config.ChainHopResidential:
		if hop.Residential == nil {
			return hop, fmt.Errorf("请填写%s住宅代理服务器信息", label)
		}
		spec := *hop.Residential
		spec.Protocol = strings.ToLower(strings.TrimSpace(spec.Protocol))
		if spec.Protocol == "" {
			spec.Protocol = "socks5"
		}
		spec.Server = strings.TrimSpace(spec.Server)
		spec.Username = strings.TrimSpace(spec.Username)
		if spec.Protocol == "socks5" && spec.UDP == nil {
			spec.UDP = config.BoolPtr(true)
		}
		clean := config.ChainHop{Mode: config.ChainHopResidential, Residential: &spec}
		if _, err := compiler.BuildSingleProxyNodeYAML(clean); err != nil {
			return hop, fmt.Errorf("%s住宅代理无效: %w", label, err)
		}
		return clean, nil
	case config.ChainHopURI:
		raw := strings.TrimSpace(hop.RawURI)
		if raw == "" && strings.TrimSpace(hop.ParsedYAML) == "" {
			return hop, fmt.Errorf("请粘贴%s节点链接或 WireGuard 配置", label)
		}
		clean := config.ChainHop{Mode: config.ChainHopURI, RawURI: raw, ParsedYAML: strings.TrimSpace(hop.ParsedYAML)}
		if raw != "" {
			parsedYAML, err := compiler.BuildSingleProxyNodeYAML(clean)
			if err != nil {
				return hop, fmt.Errorf("%s自定义链接解析失败: %w", label, err)
			}
			clean.ParsedYAML = parsedYAML
		}
		return clean, nil
	default:
		return hop, fmt.Errorf("%s来源类型不受支持: %s", label, hop.Mode)
	}
}
