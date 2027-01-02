package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/notify"
	"github.com/gangz1o/clash4docker/internal/scheduler"
	"github.com/gangz1o/clash4docker/internal/subparser"
	"github.com/gangz1o/clash4docker/internal/subscription"
)

type ShareLinkParseResult struct {
	YAML      string                        `json:"yaml"`
	Converted bool                          `json:"converted"`
	Count     int                           `json:"count"`
	Nodes     []subparser.ParsedNodeSummary `json:"nodes"`
	Warnings  []string                      `json:"warnings,omitempty"`
}

func (s *Service) ParseShareLinks(rawText string) (ShareLinkParseResult, error) {
	res, err := subparser.ParseDetailed([]byte(rawText))
	if err != nil {
		return ShareLinkParseResult{}, err
	}
	nodes := res.Nodes
	if nodes == nil {
		nodes = []subparser.ParsedNodeSummary{}
	}
	return ShareLinkParseResult{
		YAML:      string(res.YAML),
		Converted: res.Converted,
		Count:     res.Count,
		Nodes:     nodes,
		Warnings:  res.Warnings,
	}, nil
}

// ReadProfileContent returns the stored raw YAML for a profile.
// Composite profiles have an optional template YAML, so a missing file returns empty bytes instead of ErrNotExist.
func (s *Service) ReadProfileContent(id string) ([]byte, error) {
	raw, err := s.store.ReadProfileContent(id)
	if err == nil {
		return raw, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		if state, loadErr := s.store.LoadProfiles(); loadErr == nil {
			if idx := findProfileIdx(state.Items, id); idx >= 0 && state.Items[idx].Type == config.ProfileTypeComposite {
				return []byte{}, nil
			}
		}
	}
	return nil, err
}

func (s *Service) prepareProfileContent(p *config.Profile, rawYAML *string) (content []byte, nodeCount int, hasNew bool, err error) {
	rawYAMLProvided := rawYAML != nil
	rawYAMLStr := ""
	if rawYAML != nil {
		rawYAMLStr = *rawYAML
	}

	switch p.Type {
	case config.ProfileTypeLocal:
		if strings.TrimSpace(rawYAMLStr) == "" {
			if p.SourceFormat == "nodes" {
				if rawYAMLProvided {
					return nil, 0, false, errors.New("自建节点订阅至少需要包含 1 个有效节点")
				}
				if existing, readErr := s.store.ReadProfileContent(p.ID); readErr != nil || len(strings.TrimSpace(string(existing))) == 0 {
					return nil, 0, false, errors.New("自建节点订阅至少需要包含 1 个有效节点")
				}
			} else if _, readErr := s.store.ReadProfileContent(p.ID); readErr != nil {
				return nil, 0, false, errors.New("本地配置内容不能为空")
			}
			return nil, 0, false, nil
		}

		raw := []byte(rawYAMLStr)
		if p.SourceFormat == "nodes" {
			parsed, parseErr := subparser.ParseDetailed(raw)
			if parseErr != nil {
				return nil, 0, false, parseErr
			}
			if parsed.Count == 0 {
				return nil, 0, false, errors.New("自建节点订阅至少需要包含 1 个有效节点")
			}
			return parsed.YAML, parsed.Count, true, nil
		}
		if err := compiler.ValidateSource(raw); err != nil {
			if parsed, parseErr := subparser.ParseDetailed(raw); parseErr == nil && parsed.Converted {
				return parsed.YAML, parsed.Count, true, nil
			}
			return nil, 0, false, err
		}
		return raw, len(subparser.ExtractProxySummaries(raw)), true, nil

	case config.ProfileTypeComposite:
		cleanedIDs := make([]string, 0, len(p.SourceIDs))
		seen := map[string]bool{}
		for _, sid := range p.SourceIDs {
			sid = strings.TrimSpace(sid)
			if sid == "" || sid == p.ID || seen[sid] {
				continue
			}
			seen[sid] = true
			cleanedIDs = append(cleanedIDs, sid)
		}
		if len(cleanedIDs) == 0 {
			return nil, 0, false, errors.New("多源融合配置至少需要选择 1 个上游配置源")
		}
		p.SourceIDs = cleanedIDs
		if !rawYAMLProvided {
			return nil, 0, false, nil
		}
		if strings.TrimSpace(rawYAMLStr) == "" {
			return []byte{}, 0, true, nil
		}
		tpl := []byte(rawYAMLStr)
		if err := compiler.ValidateCompositeTemplate(tpl); err != nil {
			return nil, 0, false, err
		}
		return tpl, 0, true, nil
	}
	return nil, 0, false, nil
}

func (s *Service) SaveProfile(ctx context.Context, p config.Profile, rawYAML *string, activate bool) (config.Profile, error) {
	if s.store.IsReadOnly() {
		return config.Profile{}, errors.New("只读模式下无法管理配置源")
	}
	if err := scheduler.ValidateCron(p.Cron); err != nil {
		return config.Profile{}, err
	}

	if p.ID == "" {
		p.ID = config.NewID("prof")
	}
	if p.Type == "" {
		p.Type = config.ProfileTypeSubscription
	}
	if p.Name == "" {
		p.Name = "未命名配置"
	}
	if p.Type == config.ProfileTypeSubscription && p.UserAgent == "" {
		p.UserAgent = "clash.meta"
	}
	if p.ProxyStrategy == "" {
		p.ProxyStrategy = config.ProxyStrategyAuto
	}
	if p.OverrideMode != "" && p.OverrideMode != "global" && p.OverrideMode != "isolated" && p.OverrideMode != "merged" {
		return config.Profile{}, errors.New("覆写模式仅支持 global、isolated 或 merged")
	}
	if p.SourceFormat != "" && p.SourceFormat != "yaml" && p.SourceFormat != "nodes" {
		return config.Profile{}, errors.New("本地配置格式仅支持 yaml 或 nodes")
	}
	if p.Type != config.ProfileTypeLocal {
		p.SourceFormat = ""
	}

	// Prepare local/composite content validation before taking applyMu.
	preparedContent, preparedNodeCount, hasNewContent, err := s.prepareProfileContent(&p, rawYAML)
	if err != nil {
		return config.Profile{}, err
	}

	// For new subscriptions without cached content, fetch & validate BEFORE committing to profiles.yaml
	// so a failed fetch never leaves a dangling ActiveID pointing to a missing file.
	var fetchedSub *subscription.FetchResult
	if p.Type == config.ProfileTypeSubscription {
		if _, readErr := s.store.ReadProfileContent(p.ID); readErr != nil {
			res, err := s.fetchWithStrategy(ctx, p, p.ProxyStrategy)
			if err != nil {
				return config.Profile{}, fmt.Errorf("首次拉取订阅失败（未激活该配置）: %w", err)
			}
			fetchedSub = &res
			preparedContent = res.Body
			preparedNodeCount = len(subparser.ExtractProxySummaries(res.Body))
			hasNewContent = true
		}
	}

	var isActiveAfterSave bool

	// Phase 1: short critical section to persist profile metadata and content.
	s.applyMu.Lock()
	state, _ := s.store.LoadProfiles()
	prevState := state
	prevState.Items = append([]config.Profile{}, state.Items...)

	var compiledFetched []byte
	var compiledMeta compiler.RuntimeMeta
	var hasCompiledMeta bool
	if fetchedSub != nil {
		settings, _ := s.store.LoadSettings()
		overrides, _ := s.effectiveOverridesForProfile(p)
		var err error
		compiledFetched, compiledMeta, err = s.compileBytesWithMeta(ctx, fetchedSub.Body, settings, overrides, true, p.Name)
		if err != nil {
			s.applyMu.Unlock()
			return config.Profile{}, fmt.Errorf("首次校验订阅配置失败（未激活该配置）: %w", err)
		}
		hasCompiledMeta = true
		if fetchedSub.UserInfo != nil {
			p.UserInfo = fetchedSub.UserInfo
		}
		if fetchedSub.WebPageURL != "" {
			p.WebPageURL = fetchedSub.WebPageURL
		}
		if fetchedSub.UpdateInterval > 0 {
			p.UpdateInterval = fetchedSub.UpdateInterval
		}
	}

	var prevContent []byte
	var prevHadContent bool
	needRollbackSnapshot := hasNewContent && (p.Type == config.ProfileTypeComposite || activate || state.ActiveID == "" || state.ActiveID == p.ID)
	if hasNewContent {
		if needRollbackSnapshot {
			if existing, readErr := s.store.ReadProfileContent(p.ID); readErr == nil {
				prevContent = existing
				prevHadContent = true
			}
		}
		if p.Type == config.ProfileTypeComposite && len(preparedContent) == 0 {
			if err := s.store.RemoveProfileYAML(p.ID); err != nil {
				s.applyMu.Unlock()
				return config.Profile{}, err
			}
		} else if err := s.store.WriteProfileContent(p.ID, preparedContent); err != nil {
			s.applyMu.Unlock()
			return config.Profile{}, err
		}
		p.UpdatedAt = time.Now().UTC()
		p.LastStatus = "ok"
		p.LastError = ""
		p.SizeBytes = int64(len(preparedContent))
		p.NodeCount = preparedNodeCount
	}
	rollbackContent := func() {
		if !hasNewContent || !needRollbackSnapshot {
			return
		}
		if prevHadContent {
			_ = s.store.WriteProfileContent(p.ID, prevContent)
		} else {
			_ = s.store.RemoveProfileYAML(p.ID)
		}
	}

	found := false
	for i := range state.Items {
		if state.Items[i].ID == p.ID {
			if !hasNewContent {
				p.UpdatedAt = state.Items[i].UpdatedAt
				p.LastStatus = state.Items[i].LastStatus
				p.LastError = state.Items[i].LastError
				p.SizeBytes = state.Items[i].SizeBytes
				p.NodeCount = state.Items[i].NodeCount
			}
			if p.Type == config.ProfileTypeSubscription && fetchedSub == nil {
				p.UserInfo = state.Items[i].UserInfo
				if p.WebPageURL == "" {
					p.WebPageURL = state.Items[i].WebPageURL
				}
				if p.UpdateInterval == 0 {
					p.UpdateInterval = state.Items[i].UpdateInterval
				}
			}
			state.Items[i] = p
			found = true
			break
		}
	}
	if !found {
		state.Items = append(state.Items, p)
	}
	if activate || state.ActiveID == "" {
		state.ActiveID = p.ID
	}

	if p.Type == config.ProfileTypeComposite {
		merged, err := s.buildCompositeYAML(state, p)
		if err != nil {
			rollbackContent()
			s.applyMu.Unlock()
			return config.Profile{}, err
		}
		p.UpdatedAt = time.Now().UTC()
		p.LastStatus = "ok"
		p.LastError = ""
		p.SizeBytes = int64(len(merged))
		p.NodeCount = len(subparser.ExtractProxySummaries(merged))
		for i := range state.Items {
			if state.Items[i].ID == p.ID {
				state.Items[i] = p
				break
			}
		}
	}

	if err := s.store.SaveProfiles(state); err != nil {
		rollbackContent()
		s.applyMu.Unlock()
		return config.Profile{}, err
	}

	isActiveAfterSave = state.ActiveID == p.ID
	if isActiveAfterSave {
		var applyErr error
		if len(compiledFetched) > 0 {
			// Reuse the already compiled & validated bytes + extracted metadata.
			var metaPtr *compiler.RuntimeMeta
			if hasCompiledMeta {
				metaPtr = &compiledMeta
			}
			applyErr = s.applyCompiledConfigWithMetaLocked(ctx, compiledFetched, metaPtr, "保存并激活配置源: "+p.Name)
		} else {
			applyErr = s.compileAndApplyActiveLocked(ctx, "保存并激活配置源: "+p.Name, false)
		}
		if applyErr != nil {
			_ = s.store.SaveProfiles(prevState)
			rollbackContent()
			s.applyMu.Unlock()
			return config.Profile{}, applyErr
		}
	} else if hasNewContent && state.ActiveID != "" && s.isProfileReferencedByActiveLocked(state, p.ID) {
		// Automatically recompile active config when a referenced composite child or chain source profile is edited.
		if err := s.compileAndApplyActiveLocked(ctx, "关联配置源更新: "+p.Name, false); err != nil {
			s.audit.Warn("profile", fmt.Sprintf("配置源「%s」已保存，但热重载关联激活配置失败: %v", p.Name, err))
		}
	}
	s.applyMu.Unlock()

	s.syncScheduler()
	s.notifyWebDAVConfigChanged("profile-save")
	s.audit.Info("profile", fmt.Sprintf("配置源「%s」已保存", p.Name))
	return p, nil
}

func (s *Service) DeleteProfile(id string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法删除配置源")
	}
	state, _ := s.store.LoadProfiles()
	if state.ActiveID == id {
		return errors.New("不能删除当前正在激活的配置源，请先切换到其他配置")
	}
	if reason := s.profileDeleteGuardLocked(state, id); reason != "" {
		return errors.New(reason)
	}
	next := make([]config.Profile, 0, len(state.Items))
	for _, item := range state.Items {
		if item.ID != id {
			next = append(next, item)
		}
	}
	state.Items = next
	if err := s.store.SaveProfiles(state); err != nil {
		return err
	}
	_ = s.store.DeleteProfileContent(id)
	s.syncScheduler()
	s.notifyWebDAVConfigChanged("profile-delete")
	s.audit.Info("profile", "已删除配置源 "+id)
	return nil
}

func (s *Service) ActivateProfile(ctx context.Context, id string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法切换配置源")
	}
	state, _ := s.store.LoadProfiles()
	prevActive := state.ActiveID
	found := false
	for _, item := range state.Items {
		if item.ID == id {
			found = true
			break
		}
	}
	if !found {
		return errors.New("配置源不存在")
	}
	state.ActiveID = id
	if err := s.store.SaveProfiles(state); err != nil {
		return err
	}
	if err := s.compileAndApplyActiveLocked(ctx, "切换配置源", false); err != nil {
		state.ActiveID = prevActive
		_ = s.store.SaveProfiles(state)
		return err
	}
	s.audit.Info("profile", "已切换激活配置源: "+id)
	s.notifyWebDAVConfigChanged("profile-activate")
	return nil
}

// RefreshProfile downloads remote subscription completely outside applyMu,
// validates & compiles the new payload, then acquires applyMu briefly for atomic commit + hot reload.
func (s *Service) RefreshProfile(ctx context.Context, id string, overrideStrategy config.ProxyStrategy) error {
	return s.refreshProfileInternal(ctx, id, overrideStrategy, false)
}

func (s *Service) refreshProfileInternal(ctx context.Context, id string, overrideStrategy config.ProxyStrategy, skipApply bool) error {
	if s.store.IsReadOnly() {
		return errors.New("只读模式下无法更新订阅")
	}
	taskKey := "refresh:" + id
	if !s.acquireTask(taskKey) {
		return errors.New("该订阅正在后台更新中，请稍候")
	}
	defer s.releaseTask(taskKey)

	state, err := s.store.LoadProfiles()
	if err != nil {
		return err
	}
	idx := findProfileIdx(state.Items, id)
	if idx < 0 {
		return errors.New("配置源不存在")
	}
	p := state.Items[idx]

	// Composite profile refresh: refresh all subscription children with skipApply=true, then compile & reload once.
	if p.Type == config.ProfileTypeComposite {
		for _, sid := range p.SourceIDs {
			childIdx := findProfileIdx(state.Items, sid)
			if childIdx >= 0 && state.Items[childIdx].Type == config.ProfileTypeSubscription {
				if err := s.refreshProfileInternal(ctx, sid, overrideStrategy, true); err != nil {
					s.audit.Warn("subscription", fmt.Sprintf("融合源「%s」刷新失败（保留旧缓存）: %v", state.Items[childIdx].Name, err))
				}
			}
		}
		if skipApply {
			return nil
		}
		s.applyMu.Lock()
		defer s.applyMu.Unlock()
		curState, _ := s.store.LoadProfiles()
		if curState.ActiveID == p.ID {
			if err := s.compileAndApplyActiveLocked(ctx, "刷新融合配置: "+p.Name, true); err != nil {
				return err
			}
		}
		s.audit.Info("subscription", fmt.Sprintf("融合配置「%s」已同步更新", p.Name))
		return nil
	}

	if p.Type != config.ProfileTypeSubscription {
		return errors.New("本地配置不支持远程拉取")
	}

	strategy := p.ProxyStrategy
	if overrideStrategy != "" {
		strategy = overrideStrategy
	}
	if strategy == "" {
		strategy = config.ProxyStrategyAuto
	}

	// Perform all remote HTTP I/O outside applyMu!
	res, err := s.fetchWithStrategy(ctx, p, strategy)
	if err != nil {
		s.recordProfileError(p.ID, p.Name, err)
		return err
	}
	if err := s.ensureGeodataForYAMLOutsideLock(ctx, res.Body); err != nil {
		s.recordProfileError(p.ID, p.Name, err)
		return err
	}

	// Short critical section for compile, disk write, reload, and metadata commit.
	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	settings, _ := s.store.LoadSettings()
	overrides, _ := s.effectiveOverridesForProfile(p)
	compiled, compiledMeta, err := s.compileBytesWithMeta(ctx, res.Body, settings, overrides, true, p.Name)
	if err != nil {
		s.recordProfileErrorLocked(p.ID, p.Name, fmt.Errorf("校验失败，保留旧配置: %w", err))
		return err
	}

	if err := s.store.WriteProfileContent(p.ID, res.Body); err != nil {
		return err
	}

	curState, _ := s.store.LoadProfiles()
	curIdx := findProfileIdx(curState.Items, p.ID)
	if curIdx < 0 {
		return errors.New("配置源在更新过程中已被删除")
	}

	if !skipApply {
		// Determine if this profile is directly active OR referenced by the active composite profile.
		isDirectlyActive := curState.ActiveID == p.ID
		isCompositeChild := false
		if !isDirectlyActive && curState.ActiveID != "" {
			if actIdx := findProfileIdx(curState.Items, curState.ActiveID); actIdx >= 0 {
				act := curState.Items[actIdx]
				if act.Type == config.ProfileTypeComposite {
					for _, sid := range act.SourceIDs {
						if sid == p.ID {
							isCompositeChild = true
							break
						}
					}
				}
			}
		}

		if isDirectlyActive {
			if err := s.applyCompiledConfigWithMetaLocked(ctx, compiled, &compiledMeta, "订阅更新: "+p.Name); err != nil {
				s.recordProfileErrorLocked(p.ID, p.Name, err)
				return err
			}
		} else if isCompositeChild {
			if err := s.compileAndApplyActiveLocked(ctx, "融合源更新: "+p.Name, true); err != nil {
				s.audit.Warn("subscription", fmt.Sprintf("子订阅「%s」已更新，但重编融合配置失败: %v", p.Name, err))
			}
		}
	}

	curState.Items[curIdx].UpdatedAt = time.Now().UTC()
	curState.Items[curIdx].LastStatus = "ok"
	curState.Items[curIdx].LastError = ""
	curState.Items[curIdx].SizeBytes = int64(len(res.Body))
	curState.Items[curIdx].NodeCount = len(subparser.ExtractProxySummaries(res.Body))
	if res.UserInfo != nil {
		curState.Items[curIdx].UserInfo = res.UserInfo
	}
	if res.WebPageURL != "" {
		curState.Items[curIdx].WebPageURL = res.WebPageURL
	}
	if res.UpdateInterval > 0 {
		curState.Items[curIdx].UpdateInterval = res.UpdateInterval
	}
	_ = s.store.SaveProfiles(curState)

	msg := fmt.Sprintf("订阅「%s」更新成功 (%d bytes)", p.Name, len(res.Body))
	if !skipApply {
		msg = fmt.Sprintf("订阅「%s」更新并热重载成功 (%d bytes)", p.Name, len(res.Body))
	}
	if res.Converted {
		msg += " [已自动转换分享链接]"
	}
	s.audit.Info("subscription", msg)
	if !skipApply {
		go s.checkSubscriptionAlerts()
	}
	return nil
}

func (s *Service) recordProfileError(profileID, name string, err error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	s.recordProfileErrorLocked(profileID, name, err)
}

func (s *Service) recordProfileErrorLocked(profileID, name string, err error) {
	curState, loadErr := s.store.LoadProfiles()
	if loadErr == nil {
		if idx := findProfileIdx(curState.Items, profileID); idx >= 0 {
			curState.Items[idx].LastStatus = "error"
			curState.Items[idx].LastError = err.Error()
			_ = s.store.SaveProfiles(curState)
		}
	}
	s.audit.Error("subscription", fmt.Sprintf("订阅「%s」更新失败: %v", name, err))
	s.notifier.Emit(notify.Event{
		Key:      "sub-fail:" + profileID,
		Category: "sub_fail",
		Level:    "error",
		Title:    fmt.Sprintf("订阅「%s」更新失败", name),
		Message:  err.Error(),
		Cooldown: 30 * time.Minute,
	})
}

func (s *Service) checkSubscriptionAlerts() {
	settings, err := s.store.LoadSettings()
	if err != nil || !settings.Notify.Enabled {
		return
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil {
		return
	}
	now := time.Now()
	for _, p := range profiles.Items {
		if p.UserInfo == nil {
			continue
		}
		ui := p.UserInfo
		if settings.Notify.Events.SubExpireDays > 0 && ui.Expire > 0 {
			expireAt := time.Unix(ui.Expire, 0)
			daysLeft := int(expireAt.Sub(now).Hours() / 24)
			if daysLeft <= settings.Notify.Events.SubExpireDays {
				s.notifier.Emit(notify.Event{
					Key:      "sub-expire:" + p.ID,
					Category: "sub_expire",
					Level:    "warn",
					Title:    fmt.Sprintf("订阅「%s」即将到期", p.Name),
					Message:  fmt.Sprintf("到期时间：%s（剩余约 %d 天），请及时续费。", expireAt.Format("2006-01-02"), daysLeft),
					Cooldown: 12 * time.Hour,
				})
			}
		}
		if settings.Notify.Events.TrafficPercent > 0 && ui.Total > 0 {
			used := ui.Upload + ui.Download
			pct := int(float64(used) * 100 / float64(ui.Total))
			if pct >= settings.Notify.Events.TrafficPercent {
				s.notifier.Emit(notify.Event{
					Key:      "sub-traffic:" + p.ID,
					Category: "sub_traffic",
					Level:    "warn",
					Title:    fmt.Sprintf("订阅「%s」流量使用达 %d%%", p.Name, pct),
					Message:  fmt.Sprintf("已用 %.2f GB / 总量 %.2f GB，超过阈值 %d%%。", float64(used)/(1024*1024*1024), float64(ui.Total)/(1024*1024*1024), settings.Notify.Events.TrafficPercent),
					Cooldown: 12 * time.Hour,
				})
			}
		}
	}
}

func (s *Service) resolveProfileSourceYAML(state config.ProfilesState, profileID string) ([]byte, error) {
	idx := findProfileIdx(state.Items, profileID)
	if idx < 0 {
		return s.store.ReadProfileContent(profileID)
	}
	p := state.Items[idx]
	if p.Type == config.ProfileTypeComposite {
		return s.buildCompositeYAML(state, p)
	}
	return s.store.ReadProfileContent(profileID)
}

func (s *Service) buildCompositeYAML(state config.ProfilesState, p config.Profile) ([]byte, error) {
	sources := make([]compiler.CompositeSource, 0, len(p.SourceIDs))
	for _, sid := range p.SourceIDs {
		childIdx := findProfileIdx(state.Items, sid)
		if childIdx < 0 {
			continue
		}
		child := state.Items[childIdx]
		if child.Type == config.ProfileTypeComposite {
			continue
		}
		content, err := s.store.ReadProfileContent(child.ID)
		if err != nil || len(content) == 0 {
			continue
		}
		sources = append(sources, compiler.CompositeSource{
			ID:   child.ID,
			Name: child.Name,
			YAML: content,
		})
	}
	var templateYAML []byte
	if rawTpl, err := s.store.ReadProfileContent(p.ID); err == nil && len(rawTpl) > 0 {
		templateYAML = rawTpl
	}
	return compiler.MergeCompositeProfiles(sources, templateYAML)
}

func (s *Service) fetchWithStrategy(ctx context.Context, p config.Profile, strategy config.ProxyStrategy) (subscription.FetchResult, error) {
	opts := subscription.FetchOptions{
		URL:       p.URL,
		UserAgent: p.UserAgent,
		Retries:   2,
	}

	switch strategy {
	case config.ProxyStrategyDirect:
		return subscription.Fetch(ctx, opts)
	case config.ProxyStrategyLocal:
		opts.ProxyURL = s.localHTTPProxyURL()
		return subscription.Fetch(ctx, opts)
	case config.ProxyStrategyExternal:
		if p.ExternalProxy == "" {
			return subscription.FetchResult{}, errors.New("未配置外部下载代理")
		}
		opts.ProxyURL = p.ExternalProxy
		return subscription.Fetch(ctx, opts)
	default: // auto: prefer local running Mihomo proxy -> direct -> external proxy
		if s.supervisor.Status().Running {
			if localProxy := s.localHTTPProxyURL(); localProxy != "" {
				tryLocal := opts
				tryLocal.ProxyURL = localProxy
				if res, err := subscription.Fetch(ctx, tryLocal); err == nil {
					return res, nil
				}
			}
		}
		if res, err := subscription.Fetch(ctx, opts); err == nil {
			return res, nil
		} else if p.ExternalProxy != "" {
			tryExt := opts
			tryExt.ProxyURL = p.ExternalProxy
			return subscription.Fetch(ctx, tryExt)
		} else {
			return subscription.FetchResult{}, err
		}
	}
}

func (s *Service) findProfileCopy(id string) config.Profile {
	state, _ := s.store.LoadProfiles()
	for _, item := range state.Items {
		if item.ID == id {
			return item
		}
	}
	return config.Profile{}
}

func findProfileIdx(items []config.Profile, id string) int {
	for i := range items {
		if items[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Service) isProfileReferencedByActiveLocked(state config.ProfilesState, targetID string) bool {
	actIdx := findProfileIdx(state.Items, state.ActiveID)
	if actIdx < 0 {
		return false
	}
	act := state.Items[actIdx]
	if act.Type == config.ProfileTypeComposite {
		for _, sid := range act.SourceIDs {
			if sid == targetID {
				return true
			}
		}
	}
	return s.isProfileReferencedByActiveChainsLocked(act, targetID)
}

func (s *Service) profileDeleteGuardLocked(state config.ProfilesState, targetID string) string {
	for _, item := range state.Items {
		if item.Type == config.ProfileTypeComposite {
			for _, sid := range item.SourceIDs {
				if sid == targetID {
					return fmt.Sprintf("该配置源正被融合配置「%s」引用，请先移出引用后再删除", item.Name)
				}
			}
		}
	}
	return s.chainDeleteGuardForProfileLocked(state, targetID)
}
