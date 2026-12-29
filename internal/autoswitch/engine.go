package autoswitch

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/audit"
	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netprobe"
)

const (
	delayProbeConcurrency = 6
	delayProbeRetries     = 1
	riskProbeRetries      = 1
)

type StatusSnapshot struct {
	Config           config.AutoSwitchConfig `json:"config"`
	RunningPolicyIDs []string                `json:"runningPolicyIds"`
	ProbeEnabled     bool                    `json:"probeEnabled"`
	ProbePort        int                     `json:"probePort"`
}

type RunResult struct {
	PolicyID string                    `json:"policyId"`
	DryRun   bool                      `json:"dryRun"`
	Switched bool                      `json:"switched"`
	State    config.PolicyRuntimeState `json:"state"`
}

type runtimeController interface {
	IsRunning() bool
	Client() *mihomo.Client
}

type supervisorController struct {
	sup *mihomo.Supervisor
}

func (s supervisorController) IsRunning() bool        { return s.sup != nil && s.sup.Status().Running }
func (s supervisorController) Client() *mihomo.Client { return s.sup.Client() }

// Engine periodically scores proxy nodes by latency + optional egress IP risk
// and automatically selects the optimal node per policy with hysteresis & cooldown.
type Engine struct {
	store    *config.Store
	ctrl     runtimeController
	prober   *netprobe.Prober
	audit    *audit.Logger
	onSwitch func(policyName, group, fromNode, toNode, reason string)

	stateMu sync.Mutex
	probeMu sync.Mutex
	running map[string]bool

	loopMu    sync.Mutex
	stopCh    chan struct{}
	stopped   chan struct{}
	runCtx    context.Context
	runCancel context.CancelFunc
	started   bool

	nowFunc func() time.Time
}

func NewEngine(store *config.Store, sup *mihomo.Supervisor, prober *netprobe.Prober, auditLog *audit.Logger) *Engine {
	return newEngineWithController(store, supervisorController{sup: sup}, prober, auditLog)
}

func newEngineWithController(store *config.Store, ctrl runtimeController, prober *netprobe.Prober, auditLog *audit.Logger) *Engine {
	return &Engine{
		store:   store,
		ctrl:    ctrl,
		prober:  prober,
		audit:   auditLog,
		running: map[string]bool{},
		nowFunc: func() time.Time { return time.Now().UTC() },
	}
}

func (e *Engine) SetOnSwitch(fn func(policyName, group, fromNode, toNode, reason string)) {
	e.stateMu.Lock()
	defer e.stateMu.Unlock()
	e.onSwitch = fn
}

// WithIsolatedNodeProxy temporarily selects nodeName on the hidden __glash_probe__ selector
// under probeMu and invokes fn with the loopback probe HTTP proxy URL without disturbing business traffic.
func (e *Engine) WithIsolatedNodeProxy(ctx context.Context, nodeName string, fn func(proxyURL string) error) error {
	if e.ctrl == nil || !e.ctrl.IsRunning() {
		return errors.New("Mihomo 内核未运行，无法使用隔离探测通道")
	}
	probePort := config.DefaultAutoSwitchProbePort
	if e.store != nil && !e.store.IsReadOnly() {
		if cfg, err := e.store.LoadAutoSwitch(); err == nil {
			probePort = cfg.EffectiveProbePort()
		}
	}

	e.probeMu.Lock()
	defer e.probeMu.Unlock()

	client := e.ctrl.Client()
	allProxies, err := client.GetProxies(ctx)
	if err != nil {
		return fmt.Errorf("读取 Mihomo 节点列表失败: %w", err)
	}
	probeGrp, ok := allProxies[compiler.ProbeGroupName]
	if !ok {
		return errors.New("隔离探测通道尚未就绪，请先启用需探测权限的插件并等待配置重载")
	}
	originalNode := probeGrp.Now
	if err := client.SelectProxy(ctx, compiler.ProbeGroupName, nodeName); err != nil {
		return fmt.Errorf("切换探测通道至节点「%s」失败: %w", nodeName, err)
	}
	if originalNode != "" && originalNode != nodeName {
		defer func() {
			restoreCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = client.SelectProxy(restoreCtx, compiler.ProbeGroupName, originalNode)
		}()
	}
	return fn(fmt.Sprintf("http://127.0.0.1:%d", probePort))
}

func (e *Engine) Start() {
	e.loopMu.Lock()
	defer e.loopMu.Unlock()
	if e.started {
		return
	}
	e.stopCh = make(chan struct{})
	e.stopped = make(chan struct{})
	e.runCtx, e.runCancel = context.WithCancel(context.Background())
	e.started = true
	go e.loop(e.stopCh, e.stopped)
}

func (e *Engine) Stop() {
	e.loopMu.Lock()
	if !e.started {
		e.loopMu.Unlock()
		return
	}
	stopCh := e.stopCh
	stopped := e.stopped
	cancel := e.runCancel
	e.started = false
	e.loopMu.Unlock()

	if cancel != nil {
		cancel()
	}
	close(stopCh)
	<-stopped
}

func (e *Engine) loop(stopCh <-chan struct{}, stopped chan<- struct{}) {
	defer close(stopped)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			e.runDuePolicies()
		}
	}
}

func (e *Engine) runDuePolicies() {
	if e.store == nil || e.store.IsReadOnly() || e.ctrl == nil || !e.ctrl.IsRunning() {
		return
	}
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil || len(cfg.Policies) == 0 {
		return
	}
	e.loopMu.Lock()
	parentCtx := e.runCtx
	e.loopMu.Unlock()
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	now := e.nowFunc()
	for _, p := range cfg.Policies {
		if !p.Enabled {
			continue
		}
		interval := time.Duration(maxInt(p.IntervalMinutes, 1)) * time.Minute
		state := cfg.States[p.ID]
		if !state.LastRunAt.IsZero() && now.Sub(state.LastRunAt) < interval {
			continue
		}
		policyID := p.ID
		go func() {
			ctx, cancel := context.WithTimeout(parentCtx, 4*time.Minute)
			defer cancel()
			_, _ = e.RunPolicy(ctx, policyID, false)
		}()
	}
}

func (e *Engine) Status() (StatusSnapshot, error) {
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil {
		return StatusSnapshot{}, err
	}
	e.stateMu.Lock()
	runningIDs := make([]string, 0, len(e.running))
	for id, active := range e.running {
		if active {
			runningIDs = append(runningIDs, id)
		}
	}
	e.stateMu.Unlock()

	return StatusSnapshot{
		Config:           cfg,
		RunningPolicyIDs: runningIDs,
		ProbeEnabled:     cfg.HasEnabledRiskPolicy(),
		ProbePort:        cfg.EffectiveProbePort(),
	}, nil
}

// SavePolicy validates and persists a policy; returns whether the probe listener requirement changed.
func (e *Engine) SavePolicy(policy config.AutoSwitchPolicy) (config.AutoSwitchPolicy, bool, error) {
	if e.store.IsReadOnly() {
		return config.AutoSwitchPolicy{}, false, errors.New("只读模式下无法修改智能选路策略")
	}
	normalized, err := config.NormalizeAndValidateAutoSwitchPolicy(policy)
	if err != nil {
		return config.AutoSwitchPolicy{}, false, err
	}

	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	cfg, err := e.store.LoadAutoSwitch()
	if err != nil {
		return config.AutoSwitchPolicy{}, false, err
	}
	hadProbe := cfg.HasEnabledRiskPolicy()

	// Prevent enabling multiple conflicting policies targeting the same strategy group.
	if normalized.Enabled {
		for _, existing := range cfg.Policies {
			if existing.ID != normalized.ID && existing.Enabled && existing.Group == normalized.Group {
				return config.AutoSwitchPolicy{}, false, fmt.Errorf("策略组「%s」已存在启用中的策略「%s」，请先停用冲突策略", normalized.Group, existing.Name)
			}
		}
	}

	found := false
	for i := range cfg.Policies {
		if cfg.Policies[i].ID == normalized.ID {
			cfg.Policies[i] = normalized
			found = true
			break
		}
	}
	if !found {
		cfg.Policies = append(cfg.Policies, normalized)
	}
	if err := e.store.SaveAutoSwitch(cfg); err != nil {
		return config.AutoSwitchPolicy{}, false, err
	}
	needsProbe := cfg.HasEnabledRiskPolicy()
	return normalized, hadProbe != needsProbe, nil
}

// DeletePolicy removes a policy and its runtime state; returns whether probe listener state changed.
func (e *Engine) DeletePolicy(policyID string) (bool, error) {
	if e.store.IsReadOnly() {
		return false, errors.New("只读模式下无法删除智能选路策略")
	}
	e.stateMu.Lock()
	defer e.stateMu.Unlock()

	cfg, err := e.store.LoadAutoSwitch()
	if err != nil {
		return false, err
	}
	hadProbe := cfg.HasEnabledRiskPolicy()

	next := make([]config.AutoSwitchPolicy, 0, len(cfg.Policies))
	removed := false
	for _, p := range cfg.Policies {
		if p.ID == policyID {
			removed = true
			continue
		}
		next = append(next, p)
	}
	if !removed {
		return false, errors.New("未找到指定的智能选路策略")
	}
	cfg.Policies = next
	delete(cfg.States, policyID)
	if err := e.store.SaveAutoSwitch(cfg); err != nil {
		return false, err
	}
	return hadProbe != cfg.HasEnabledRiskPolicy(), nil
}

// RestorePersistedSelections restores last selected nodes for enabled policies after Mihomo starts or reloads.
func (e *Engine) RestorePersistedSelections(ctx context.Context) {
	if e.store == nil || e.store.IsReadOnly() || e.ctrl == nil || !e.ctrl.IsRunning() {
		return
	}
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil || len(cfg.Policies) == 0 {
		return
	}
	proxies, err := e.ctrl.Client().GetProxies(ctx)
	if err != nil {
		return
	}
	for _, p := range cfg.Policies {
		if !p.Enabled {
			continue
		}
		st, ok := cfg.States[p.ID]
		if !ok || st.LastSelected == "" {
			continue
		}
		group, exists := proxies[p.Group]
		if !exists || group.Type != "Selector" || group.Now == st.LastSelected {
			continue
		}
		if !containsString(group.All, st.LastSelected) {
			continue
		}
		if err := e.ctrl.Client().SelectProxy(ctx, p.Group, st.LastSelected); err == nil {
			e.emitInfo(fmt.Sprintf("已恢复策略组「%s」上次智能选路节点：%s", p.Group, st.LastSelected))
		}
	}
}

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

	// Compute final scores & sort descending.
	// When EnableRiskCheck is active and at least one alive node succeeded risk probing,
	// apply a conservative penalty to unprobed / risk-failed nodes so they cannot outscore probed nodes and cause oscillation.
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
		latScore, purScore, total := ScoreNodeWithPolicy(*policy, evals[i].LatencyMs, evals[i].RiskScore, evals[i].RiskScore >= 0, anyRiskProbed)
		evals[i].LatencyScore = latScore
		evals[i].PurityScore = purScore
		evals[i].TotalScore = total
	}
	SortEvaluations(evals)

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
		Scores:         evals,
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
	// Ensure currentNode is also risk-probed if alive so hysteresis stays apples-to-apples.
	for _, idx := range aliveIdx {
		if evals[idx].Node == currentNode && !included[idx] {
			selected = append(selected, idx)
			included[idx] = true
			break
		}
	}

	// Local round-scoped cache keyed by egress IP so nodes sharing a landing IP skip duplicate risk API hits.
	ipRiskCache := map[string]RiskResult{}

	for _, i := range selected {
		if ctx.Err() != nil {
			break
		}
		if err := client.SelectProxy(ctx, compiler.ProbeGroupName, evals[i].Node); err != nil {
			evals[i].Error = "切换探测通道失败: " + err.Error()
			continue
		}

		// For auto provider, fetch egress IP once and reuse both for round cache lookup and risk probing.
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
