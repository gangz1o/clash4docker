package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
)

func (s *Service) GetInventory() (compiler.Inventory, error) {
	ov, _ := s.store.LoadOverrides()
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
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法编辑节点")
	}
	name, normalizedYAML, err := compiler.ParseSingleItemYAML(rawYAML)
	if err != nil {
		return err
	}

	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)

	// If renaming an existing node, mark original deleted and remove stale patch key.
	orig := strings.TrimSpace(originalName)
	if orig != "" && orig != name {
		delete(nextOv.ProxyPatches, orig)
		nextOv.DeletedProxies = addUniqueString(nextOv.DeletedProxies, orig)
	}
	nextOv.DeletedProxies = removeString(nextOv.DeletedProxies, name)
	nextOv.ProxyPatches[name] = normalizedYAML

	// Optionally append this node into selected strategy groups.
	if len(addToGroups) > 0 {
		runtimeRaw, _ := s.store.ReadRuntimeConfig()
		inv, _ := compiler.ExtractInventory(runtimeRaw, prevOv)
		groupByName := make(map[string]string, len(inv.Groups))
		for _, g := range inv.Groups {
			groupByName[g.Name] = g.YAML
		}
		for _, gName := range addToGroups {
			gYAML := nextOv.GroupPatches[gName]
			if gYAML == "" {
				gYAML = groupByName[gName]
			}
			if gYAML == "" {
				continue
			}
			updatedGroup, err := compiler.AddMemberToGroupYAML(gYAML, name)
			if err == nil {
				nextOv.GroupPatches[gName] = updatedGroup
			}
		}
	}

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("编辑节点「%s」", name))
}

func (s *Service) DeleteProxy(ctx context.Context, name string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除节点")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("节点名称不能为空")
	}

	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)
	delete(nextOv.ProxyPatches, name)
	nextOv.DeletedProxies = addUniqueString(nextOv.DeletedProxies, name)

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("删除节点「%s」", name))
}

func (s *Service) ResetProxyOverride(ctx context.Context, name string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法恢复覆写")
	}
	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)
	delete(nextOv.ProxyPatches, name)
	nextOv.DeletedProxies = removeString(nextOv.DeletedProxies, name)

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("恢复节点「%s」订阅默认", name))
}

func (s *Service) UpsertGroup(ctx context.Context, originalName, rawYAML string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法编辑策略组")
	}
	name, normalizedYAML, err := compiler.ParseSingleItemYAML(rawYAML)
	if err != nil {
		return err
	}

	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)

	orig := strings.TrimSpace(originalName)
	if orig != "" && orig != name {
		delete(nextOv.GroupPatches, orig)
		nextOv.DeletedGroups = addUniqueString(nextOv.DeletedGroups, orig)
	}
	nextOv.DeletedGroups = removeString(nextOv.DeletedGroups, name)
	nextOv.GroupPatches[name] = normalizedYAML

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("编辑策略组「%s」", name))
}

func (s *Service) DeleteGroup(ctx context.Context, name string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除策略组")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("策略组名称不能为空")
	}

	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)
	delete(nextOv.GroupPatches, name)
	nextOv.DeletedGroups = addUniqueString(nextOv.DeletedGroups, name)

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("删除策略组「%s」", name))
}

func (s *Service) ResetGroupOverride(ctx context.Context, name string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法恢复覆写")
	}
	prevOv, _ := s.store.LoadOverrides()
	nextOv := cloneOverrides(prevOv)
	delete(nextOv.GroupPatches, name)
	nextOv.DeletedGroups = removeString(nextOv.DeletedGroups, name)

	return s.commitOverridesLocked(ctx, prevOv, nextOv, fmt.Sprintf("恢复策略组「%s」订阅默认", name))
}

func (s *Service) commitOverridesLocked(ctx context.Context, prev, next config.Overrides, reason string) error {
	if err := s.store.SaveOverrides(next); err != nil {
		return err
	}
	profiles, _ := s.store.LoadProfiles()
	if profiles.ActiveID != "" {
		if err := s.compileAndApplyActiveLocked(ctx, reason, false); err != nil {
			_ = s.store.SaveOverrides(prev)
			return err
		}
	}
	s.audit.Info("inventory", reason+"已生效")
	return nil
}

func cloneOverrides(src config.Overrides) config.Overrides {
	out := config.Overrides{
		PrependRules:   append([]config.CustomRule{}, src.PrependRules...),
		RuleSets:       append([]config.RuleSetBinding{}, src.RuleSets...),
		YAMLOverride:   src.YAMLOverride,
		ProxyPatches:   make(map[string]string, len(src.ProxyPatches)),
		DeletedProxies: append([]string{}, src.DeletedProxies...),
		GroupPatches:   make(map[string]string, len(src.GroupPatches)),
		DeletedGroups:  append([]string{}, src.DeletedGroups...),
	}
	for k, v := range src.ProxyPatches {
		out.ProxyPatches[k] = v
	}
	for k, v := range src.GroupPatches {
		out.GroupPatches[k] = v
	}
	return out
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
