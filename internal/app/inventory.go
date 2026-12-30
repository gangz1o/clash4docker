package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Service) activeOverrideScope() (profileID string, ov config.Overrides) {
	profiles, _ := s.store.LoadProfiles()
	for _, p := range profiles.Items {
		if p.ID == profiles.ActiveID && p.OverrideMode == "isolated" {
			pov, _ := s.store.LoadProfileOverrides(p.ID)
			return p.ID, pov
		}
	}
	gov, _ := s.store.LoadOverrides()
	return "", gov
}

func (s *Service) GetInventory() (compiler.Inventory, error) {
	_, ov := s.activeOverrideScope()
	raw, err := s.store.ReadRuntimeConfig()
	if err != nil {
		return compiler.Inventory{
			Proxies:        []compiler.ProxyItemSummary{},
			Groups:         []compiler.GroupItemSummary{},
			DeletedProxies: ov.DeletedProxies,
			DeletedGroups:  ov.DeletedGroups,
		}, nil
	}
	return compiler.ExtractInventory(raw, ov)
}

func (s *Service) UpsertProxy(ctx context.Context, originalName, rawYAML string, addToGroups []string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法编辑节点")
	}
	name, normalizedYAML, err := compiler.ParseSingleItemYAML(rawYAML)
	if err != nil {
		return err
	}

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)

	// If renaming an existing node, preserve its strategy group memberships instead of dropping it.
	orig := strings.TrimSpace(originalName)
	if orig == "GLOBAL" && name != "GLOBAL" {
		return errors.New("内置策略组 GLOBAL 不支持重命名")
	}
	if orig != "" && orig != name {
		delete(nextOv.ProxyPatches, orig)
		nextOv.DeletedProxies = addUniqueString(nextOv.DeletedProxies, orig)
		replaceMemberAcrossOverrides(&nextOv, orig, name)
		// For unpatched groups in the current compiled config that contain orig, incrementally add new name.
		if runtimeRaw, readErr := s.store.ReadRuntimeConfig(); readErr == nil && len(runtimeRaw) > 0 {
			if inv, invErr := compiler.ExtractInventory(runtimeRaw, prevOv); invErr == nil {
				for _, g := range inv.Groups {
					if _, hasPatch := nextOv.GroupPatches[g.Name]; hasPatch {
						continue
					}
					for _, m := range g.Proxies {
						if m == orig {
							nextOv.GroupMemberAdds[g.Name] = addUniqueString(nextOv.GroupMemberAdds[g.Name], name)
							nextOv.GroupMemberRemovals[g.Name] = removeString(nextOv.GroupMemberRemovals[g.Name], name)
							break
						}
					}
				}
			}
		}
	}
	nextOv.DeletedProxies = removeString(nextOv.DeletedProxies, name)
	nextOv.ProxyPatches[name] = normalizedYAML

	// Incrementally append this node into selected strategy groups without freezing whole group snapshots.
	if len(addToGroups) > 0 {
		for _, gName := range addToGroups {
			gName = strings.TrimSpace(gName)
			if gName == "" {
				continue
			}
			nextOv.GroupMemberAdds[gName] = addUniqueString(nextOv.GroupMemberAdds[gName], name)
			nextOv.GroupMemberRemovals[gName] = removeString(nextOv.GroupMemberRemovals[gName], name)
		}
	}

	return s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("编辑节点「%s」", name))
}

func (s *Service) DeleteProxy(ctx context.Context, name string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除节点")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("节点名称不能为空")
	}

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)
	delete(nextOv.ProxyPatches, name)
	nextOv.DeletedProxies = addUniqueString(nextOv.DeletedProxies, name)
	removeMemberFromIncrementalMaps(&nextOv, name)

	return s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("删除节点「%s」", name))
}

func (s *Service) ResetProxyOverride(ctx context.Context, name string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法恢复覆写")
	}
	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)
	delete(nextOv.ProxyPatches, name)
	nextOv.DeletedProxies = removeString(nextOv.DeletedProxies, name)

	return s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("恢复节点「%s」订阅默认", name))
}

func (s *Service) UpsertGroup(ctx context.Context, originalName, rawYAML string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法编辑策略组")
	}
	name, normalizedYAML, err := compiler.ParseSingleItemYAML(rawYAML)
	if err != nil {
		return err
	}

	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)

	orig := strings.TrimSpace(originalName)
	if orig == "GLOBAL" && name != "GLOBAL" {
		return errors.New("内置策略组 GLOBAL 不支持重命名")
	}
	if orig != "" && orig != name {
		delete(nextOv.GroupPatches, orig)
		nextOv.DeletedGroups = addUniqueString(nextOv.DeletedGroups, orig)
		if adds, ok := nextOv.GroupMemberAdds[orig]; ok {
			nextOv.GroupMemberAdds[name] = append(nextOv.GroupMemberAdds[name], adds...)
			delete(nextOv.GroupMemberAdds, orig)
		}
		if rems, ok := nextOv.GroupMemberRemovals[orig]; ok {
			nextOv.GroupMemberRemovals[name] = append(nextOv.GroupMemberRemovals[name], rems...)
			delete(nextOv.GroupMemberRemovals, orig)
		}
		replaceMemberAcrossOverrides(&nextOv, orig, name)
		// Update PrependRules & RuleSets referencing the renamed group.
		for i := range nextOv.PrependRules {
			if nextOv.PrependRules[i].Target == orig {
				nextOv.PrependRules[i].Target = name
			}
		}
		for i := range nextOv.RuleSets {
			if nextOv.RuleSets[i].Target == orig {
				nextOv.RuleSets[i].Target = name
			}
		}
	}
	nextOv.DeletedGroups = removeString(nextOv.DeletedGroups, name)
	nextOv.GroupPatches[name] = normalizedYAML

	if err := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("编辑策略组「%s」", name)); err != nil {
		return err
	}
	// Sync AutoSwitch policies referencing the renamed group.
	if orig != "" && orig != name {
		s.syncAutoSwitchOnGroupChange(orig, name)
	}
	return nil
}

func (s *Service) DeleteGroup(ctx context.Context, name string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除策略组")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("策略组名称不能为空")
	}
	if name == "GLOBAL" {
		return errors.New("GLOBAL 为内核内置策略组，无法删除；如需还原默认请使用恢复默认")
	}

	scopeID, prevOv := s.activeOverrideScope()
	// Guard against breaking custom rules / rule-sets that actively point to this group.
	for _, r := range prevOv.PrependRules {
		if r.Enabled && r.Target == name {
			return fmt.Errorf("策略组「%s」仍被自定义规则（%s,%s）引用，请先修改对应规则后再删除", name, r.Type, r.Payload)
		}
	}
	for _, rs := range prevOv.RuleSets {
		if rs.Enabled && rs.Target == name {
			return fmt.Errorf("策略组「%s」仍被规则集「%s」引用，请先修改对应规则集目标后再删除", name, rs.Name)
		}
	}

	nextOv := config.CloneOverrides(prevOv)
	delete(nextOv.GroupPatches, name)
	delete(nextOv.GroupMemberAdds, name)
	delete(nextOv.GroupMemberRemovals, name)
	removeMemberFromIncrementalMaps(&nextOv, name)
	nextOv.DeletedGroups = addUniqueString(nextOv.DeletedGroups, name)

	if err := s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("删除策略组「%s」", name)); err != nil {
		return err
	}
	s.syncAutoSwitchOnGroupChange(name, "")
	return nil
}

func (s *Service) ResetGroupOverride(ctx context.Context, name string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法恢复覆写")
	}
	scopeID, prevOv := s.activeOverrideScope()
	nextOv := config.CloneOverrides(prevOv)
	delete(nextOv.GroupPatches, name)
	delete(nextOv.GroupMemberAdds, name)
	delete(nextOv.GroupMemberRemovals, name)
	nextOv.DeletedGroups = removeString(nextOv.DeletedGroups, name)

	return s.commitOverridesLocked(ctx, scopeID, prevOv, nextOv, fmt.Sprintf("恢复策略组「%s」订阅默认", name))
}

func replaceMemberAcrossOverrides(ov *config.Overrides, oldName, newName string) {
	for gName, gYAML := range ov.GroupPatches {
		if updated, changed, err := compiler.ReplaceMemberInGroupYAML(gYAML, oldName, newName); err == nil && changed {
			ov.GroupPatches[gName] = updated
		}
	}
	for gName, members := range ov.GroupMemberAdds {
		next := make([]string, 0, len(members))
		for _, m := range members {
			if m == oldName {
				m = newName
			}
			next = addUniqueString(next, m)
		}
		ov.GroupMemberAdds[gName] = next
	}
	for gName, members := range ov.GroupMemberRemovals {
		next := make([]string, 0, len(members))
		for _, m := range members {
			if m == oldName {
				m = newName
			}
			next = addUniqueString(next, m)
		}
		ov.GroupMemberRemovals[gName] = next
	}
	for i := range ov.Chains {
		if ov.Chains[i].Entry.Mode == config.ChainHopExisting && ov.Chains[i].Entry.Target == oldName {
			ov.Chains[i].Entry.Target = newName
		}
		if ov.Chains[i].Relay.Mode == config.ChainHopExisting && ov.Chains[i].Relay.Target == oldName {
			ov.Chains[i].Relay.Target = newName
		}
		if ov.Chains[i].Exit.Mode == config.ChainHopExisting && ov.Chains[i].Exit.Target == oldName {
			ov.Chains[i].Exit.Target = newName
		}
		for gi, g := range ov.Chains[i].AddToGroups {
			if g == oldName {
				ov.Chains[i].AddToGroups[gi] = newName
			}
		}
	}
}

func removeMemberFromIncrementalMaps(ov *config.Overrides, member string) {
	for gName, members := range ov.GroupMemberAdds {
		next := removeString(members, member)
		if len(next) == 0 {
			delete(ov.GroupMemberAdds, gName)
		} else {
			ov.GroupMemberAdds[gName] = next
		}
	}
	for gName, members := range ov.GroupMemberRemovals {
		next := removeString(members, member)
		if len(next) == 0 {
			delete(ov.GroupMemberRemovals, gName)
		} else {
			ov.GroupMemberRemovals[gName] = next
		}
	}
}

func (s *Service) syncAutoSwitchOnGroupChange(oldGroup, newGroup string) {
	cfg, err := s.store.LoadAutoSwitch()
	if err != nil {
		return
	}
	changed := false
	nextPolicies := make([]config.AutoSwitchPolicy, 0, len(cfg.Policies))
	for _, p := range cfg.Policies {
		if p.Group == oldGroup {
			changed = true
			if newGroup == "" {
				delete(cfg.States, p.ID)
				continue
			}
			p.Group = newGroup
		}
		nextPolicies = append(nextPolicies, p)
	}
	if changed {
		cfg.Policies = nextPolicies
		_ = s.store.SaveAutoSwitch(cfg)
		if s.autoSwitch != nil {
			s.autoSwitch.NotifyConfigChanged()
		}
	}
}

func (s *Service) commitOverridesLocked(ctx context.Context, scopeID string, prev, next config.Overrides, reason string) error {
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
		if err := s.compileAndApplyActiveLocked(ctx, reason, false); err != nil {
			_ = saveFn(prev)
			return err
		}
	}
	s.audit.Info("inventory", reason+"已生效")
	s.notifyWebDAVConfigChanged("inventory")
	return nil
}

func addUniqueString(list []string, target string) []string {
	for _, item := range list {
		if item == target {
			return list
		}
	}
	return append(list, target)
}

func removeString(list []string, target string) []string {
	out := make([]string, 0, len(list))
	for _, item := range list {
		if item != target {
			out = append(out, item)
		}
	}
	return out
}
