package autoswitch

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

// RunPolicy executes latency (+ optional Top-K IP risk) evaluation for one policy and switches if needed.
func (e *Engine) RunPolicy(ctx context.Context, policyID string, dryRun bool) (RunResult, error) {
	if e.ctrl == nil || !e.ctrl.IsRunning() {
		return RunResult{}, errors.New("Mihomo 内核未运行，无法执行智能选路评估")
	}

	e.stateMu.Lock()
	if e.running[policyID] {
		e.stateMu.Unlock()
		return RunResult{}, errors.New("该策略正在评估中，请稍候")
	}
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil {
		e.stateMu.Unlock()
		return RunResult{}, err
	}
	var policy *config.AutoSwitchPolicy
	for i := range cfg.Policies {
		if cfg.Policies[i].ID == policyID {
			cp := cfg.Policies[i]
			policy = &cp
			break
		}
	}
	if policy == nil {
		e.stateMu.Unlock()
		return RunResult{}, errors.New("未找到指定的智能选路策略")
	}
	prevState := cfg.States[policyID]
	probePort := cfg.EffectiveProbePort()
	onSwitch := e.onSwitch
	e.running[policyID] = true
	e.stateMu.Unlock()

	defer func() {
		e.stateMu.Lock()
		delete(e.running, policyID)
		e.stateMu.Unlock()
	}()

	client := e.ctrl.Client()
	allProxies, err := client.GetProxies(ctx)
	if err != nil {
		return e.recordFailure(policyID, prevState, dryRun, fmt.Errorf("读取 Mihomo 节点列表失败: %w", err))
	}
	group, ok := allProxies[policy.Group]
	if !ok {
		return e.recordFailure(policyID, prevState, dryRun, fmt.Errorf("未找到目标策略组「%s」", policy.Group))
	}
	if group.Type != "Selector" {
		return e.recordFailure(policyID, prevState, dryRun, fmt.Errorf("策略组「%s」类型为 %s，仅支持 select（手动选择）策略组", policy.Group, group.Type))
	}

	candidates, err := FilterCandidates(group, allProxies, policy.NodeFilter)
	if err != nil {
		return e.recordFailure(policyID, prevState, dryRun, err)
	}
	if len(candidates) == 0 {
		return e.recordFailure(policyID, prevState, dryRun, errors.New("目标策略组中无符合条件的候选节点"))
	}

	now := e.nowFunc()
	evals := e.probeDelaysConcurrently(ctx, client, *policy, candidates, now)

	// Optional IP risk probing through isolated __glash_probe__ selector & loopback HTTP listener.
	// Uses Top-K lowest-latency pruning (always including current node) + egress-IP deduplication
	// to avoid external rate limits and 4-minute timeouts on large subscriptions.
	if policy.EnableRiskCheck {
		_, hasProbeGroup := allProxies[compiler.ProbeGroupName]
		if !hasProbeGroup {
			return e.recordFailure(policyID, prevState, dryRun, errors.New("隔离探测通道尚未就绪，请先开启策略并等待配置重载"))
		}
		probeProxyURL := fmt.Sprintf("http://127.0.0.1:%d", probePort)
		e.probeRiskTopK(ctx, client, *policy, group.Now, probeProxyURL, allProxies[compiler.ProbeGroupName].Now, evals)
	}

	scoreAndSortEvaluations(*policy, evals)

	decision := DecideSwitch(*policy, group.Now, prevState, evals, now)
	switched := false
	currentAfter := group.Now
	lastSwitchedAt := prevState.LastSwitchedAt
	lastSelected := prevState.LastSelected

	if !dryRun && decision.ShouldSwitch && decision.TargetNode != "" && decision.TargetNode != group.Now {
		if err := client.SelectProxy(ctx, policy.Group, decision.TargetNode); err != nil {
			return e.recordFailure(policyID, prevState, dryRun, fmt.Errorf("切换策略组「%s」节点失败: %w", policy.Group, err))
		}
		switched = true
		currentAfter = decision.TargetNode
		lastSwitchedAt = now
		lastSelected = decision.TargetNode
		e.emitInfo(fmt.Sprintf("智能选路 [%s]: %s → %s（%s）", policy.Name, group.Now, decision.TargetNode, decision.Reason))
		if onSwitch != nil {
			go onSwitch(policy.Name, policy.Group, group.Now, decision.TargetNode, decision.Reason)
		}
	} else if !dryRun && currentAfter != "" && lastSelected == "" {
		lastSelected = currentAfter
	}

	nextState := config.PolicyRuntimeState{
		PolicyID:       policyID,
		CurrentNode:    currentAfter,
		LastSelected:   lastSelected,
		LastSwitchedAt: lastSwitchedAt,
		LastRunAt:      now,
		LastReason:     decision.Reason,
		LastError:      "",
		Scores:         trimPersistedScores(evals, currentAfter, maxPersistedScores),
	}
	if dryRun {
		nextState.LastReason = "[仅评分未切换] " + decision.Reason
	}

	if !e.store.IsReadOnly() {
		e.persistState(policyID, nextState)
	}

	return RunResult{
		PolicyID: policyID,
		DryRun:   dryRun,
		Switched: switched,
		State:    nextState,
	}, nil
}

func scoreAndSortEvaluations(policy config.AutoSwitchPolicy, evals []config.NodeEvaluation) {
	// When EnableRiskCheck is active and at least one alive node succeeded risk probing,
	// apply a conservative penalty to unprobed / risk-failed nodes so they cannot outscore probed nodes.
	anyRiskProbed := false
	if policy.EnableRiskCheck {
		for i := range evals {
			if evals[i].Alive && evals[i].RiskScore >= 0 {
				anyRiskProbed = true
				break
			}
		}
	}
	for i := range evals {
		if !evals[i].Alive {
			continue
		}
		latScore, purScore, total := ScoreNodeWithPolicy(policy, evals[i].LatencyMs, evals[i].RiskScore, evals[i].RiskScore >= 0, anyRiskProbed)
		evals[i].LatencyScore = latScore
		evals[i].PurityScore = purScore
		evals[i].TotalScore = total
	}
	SortEvaluations(evals)
}

// trimPersistedScores caps stored PolicyRuntimeState.Scores to top maxAlive alive nodes
// plus the current node (preserving all entries unchanged when len(evals) <= maxAlive)
// to keep autoswitch.yaml and Store.autoSwitchCache compact on 500-2000 node subscriptions.
func trimPersistedScores(evals []config.NodeEvaluation, currentNode string, maxAlive int) []config.NodeEvaluation {
	if maxAlive <= 0 || len(evals) <= maxAlive {
		return evals
	}
	out := make([]config.NodeEvaluation, 0, maxAlive+1)
	hasCurrent := currentNode == ""
	for _, ev := range evals {
		if !ev.Alive {
			continue
		}
		if len(out) >= maxAlive {
			break
		}
		out = append(out, ev)
		if ev.Node == currentNode {
			hasCurrent = true
		}
	}
	if !hasCurrent {
		for _, ev := range evals {
			if ev.Node == currentNode {
				out = append(out, ev)
				break
			}
		}
	}
	return out
}

func (e *Engine) probeDelaysConcurrently(
	ctx context.Context,
	client *mihomo.Client,
	policy config.AutoSwitchPolicy,
	candidates []string,
	now time.Time,
) []config.NodeEvaluation {
	evals := make([]config.NodeEvaluation, len(candidates))
	workers := minInt(delayProbeConcurrency, len(candidates))
	jobs := make(chan int, len(candidates))
	for i := range candidates {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				name := candidates[idx]
				delay, err := probeDelayWithRetry(ctx, client, name, policy.TestURL, policy.TimeoutMs, delayProbeRetries)
				ev := config.NodeEvaluation{
					Node:      name,
					RiskScore: -1,
					CheckedAt: now,
				}
				if err != nil || delay <= 0 {
					ev.Alive = false
					if err != nil {
						ev.Error = err.Error()
					} else {
						ev.Error = "测速超时"
					}
				} else {
					ev.Alive = true
					ev.LatencyMs = delay
				}
				evals[idx] = ev
			}
		}()
	}
	wg.Wait()
	return evals
}

// probeRiskTopK restricts external risk probing to the Top-K lowest-latency alive candidates
// (always keeping currentNode for accurate hysteresis comparison) and deduplicates shared egress IPs.
func (e *Engine) probeRiskTopK(
	ctx context.Context,
	client *mihomo.Client,
	policy config.AutoSwitchPolicy,
	currentNode string,
	probeProxyURL string,
	originalProbeNode string,
	evals []config.NodeEvaluation,
) {
	e.probeMu.Lock()
	defer e.probeMu.Unlock()

	if originalProbeNode != "" {
		defer func() {
			restoreCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = client.SelectProxy(restoreCtx, compiler.ProbeGroupName, originalProbeNode)
		}()
	}

	aliveIdx := make([]int, 0, len(evals))
	for i := range evals {
		if evals[i].Alive {
			aliveIdx = append(aliveIdx, i)
		}
	}
	sort.Slice(aliveIdx, func(a, b int) bool {
		return evals[aliveIdx[a]].LatencyMs < evals[aliveIdx[b]].LatencyMs
	})

	topK := policy.RiskTopK
	if topK <= 0 {
		topK = config.DefaultAutoSwitchRiskTopK
	}
	selected := make([]int, 0, minInt(topK+1, len(aliveIdx)))
	included := map[int]bool{}
	for _, idx := range aliveIdx {
		if len(selected) >= topK {
			break
		}
		selected = append(selected, idx)
		included[idx] = true
	}
	for _, idx := range aliveIdx {
		if evals[idx].Node == currentNode && !included[idx] {
			selected = append(selected, idx)
			included[idx] = true
			break
		}
	}

	ipRiskCache := map[string]RiskResult{}
	for _, i := range selected {
		if ctx.Err() != nil {
			break
		}
		if err := client.SelectProxy(ctx, compiler.ProbeGroupName, evals[i].Node); err != nil {
			evals[i].Error = "切换探测通道失败: " + err.Error()
			continue
		}

		preFetchedIP := ""
		if policy.RiskProvider != config.RiskProviderPing0 {
			if ip, ipErr := fetchEgressIPv4(ctx, probeProxyURL); ipErr == nil && ip != "" {
				preFetchedIP = ip
				if cached, ok := ipRiskCache[ip]; ok {
					applyRiskResult(&evals[i], cached)
					continue
				}
			}
		}

		var res RiskResult
		var probeErr error
	retryLoop:
		for attempt := 0; attempt <= riskProbeRetries; attempt++ {
			res, probeErr = ProbeNodeRiskWithIP(ctx, e.prober, probeProxyURL, policy.RiskProvider, preFetchedIP)
			if probeErr == nil {
				break
			}
			if attempt < riskProbeRetries {
				select {
				case <-ctx.Done():
					probeErr = ctx.Err()
					break retryLoop
				case <-time.After(300 * time.Millisecond):
				}
			}
		}

		applyRiskResult(&evals[i], res)
		if probeErr == nil && res.IP != "" && res.RiskScore >= 0 {
			ipRiskCache[res.IP] = res
		}
		if probeErr != nil && evals[i].Error == "" {
			evals[i].Error = "风控检测失败（已降权）: " + probeErr.Error()
		}
	}
}

func applyRiskResult(ev *config.NodeEvaluation, res RiskResult) {
	ev.EgressIP = res.IP
	ev.CountryCode = res.CountryCode
	ev.IPType = res.IPType
	ev.RiskScore = res.RiskScore
	ev.RiskLevel = res.RiskLevel
	ev.RiskSource = res.Source
}

func (e *Engine) recordFailure(policyID string, prev config.PolicyRuntimeState, dryRun bool, err error) (RunResult, error) {
	next := prev
	next.PolicyID = policyID
	next.LastRunAt = e.nowFunc()
	next.LastError = err.Error()
	if !e.store.IsReadOnly() {
		e.persistState(policyID, next)
	}
	e.emitWarn(fmt.Sprintf("智能选路评估失败 (%s): %v", policyID, err))
	return RunResult{PolicyID: policyID, DryRun: dryRun, State: next}, err
}

func (e *Engine) persistState(policyID string, st config.PolicyRuntimeState) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil {
		return
	}
	cfg.States[policyID] = st
	_ = e.store.SaveAutoSwitch(cfg)
}

func (e *Engine) emitInfo(msg string) {
	if e.audit != nil {
		e.audit.Info("autoswitch", msg)
	}
}

func (e *Engine) emitWarn(msg string) {
	if e.audit != nil {
		e.audit.Warn("autoswitch", msg)
	}
}

func probeDelayWithRetry(ctx context.Context, client *mihomo.Client, name, testURL string, timeoutMs, retries int) (int, error) {
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		d, err := client.TestProxyDelay(ctx, name, testURL, timeoutMs)
		if err == nil && d > 0 {
			return d, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if attempt < retries {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return 0, lastErr
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
