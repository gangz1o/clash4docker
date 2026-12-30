package autoswitch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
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
	maxPersistedScores    = 50
	minRetryBackoff       = 5 * time.Second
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

func (s supervisorController) IsRunning() bool        { return s.sup != nil && s.sup.IsRunning() }
func (s supervisorController) Client() *mihomo.Client { return s.sup.Client() }

// Engine periodically scores proxy nodes by latency + optional egress IP risk
// and automatically selects the optimal node per policy with hysteresis & cooldown.
// Scheduling is event-driven: it sleeps until the exact next due policy or parks
// indefinitely (0 wakeups) when no policies are enabled, Mihomo is stopped, or paused.
type Engine struct {
	store    *config.Store
	ctrl     runtimeController
	sup      *mihomo.Supervisor
	prober   *netprobe.Prober
	audit    *audit.Logger
	onSwitch func(policyName, group, fromNode, toNode, reason string)

	stateMu     sync.Mutex
	probeMu     sync.Mutex
	running     map[string]bool
	scheduled   map[string]bool
	lastAttempt map[string]time.Time

	paused      atomic.Bool
	coreRunning atomic.Bool
	coreDriven  atomic.Bool
	wakeCh      chan struct{}

	loopMu     sync.Mutex
	stopCh     chan struct{}
	stopped    chan struct{}
	runCtx     context.Context
	runCancel  context.CancelFunc
	runWG      sync.WaitGroup
	unsubState func()
	started    bool

	nowFunc func() time.Time
}

func NewEngine(store *config.Store, sup *mihomo.Supervisor, prober *netprobe.Prober, auditLog *audit.Logger) *Engine {
	e := newEngineWithController(store, supervisorController{sup: sup}, prober, auditLog)
	e.sup = sup
	return e
}

func newEngineWithController(store *config.Store, ctrl runtimeController, prober *netprobe.Prober, auditLog *audit.Logger) *Engine {
	return &Engine{
		store:       store,
		ctrl:        ctrl,
		prober:      prober,
		audit:       auditLog,
		running:     map[string]bool{},
		scheduled:   map[string]bool{},
		lastAttempt: map[string]time.Time{},
		wakeCh:      make(chan struct{}, 1),
		nowFunc:     func() time.Time { return time.Now().UTC() },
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
	if e.sup != nil && e.unsubState == nil {
		// Register listener BEFORE sampling IsRunning() so no start/stop edge is ever missed.
		e.unsubState = e.sup.AddStateListener(e.NotifyCoreState)
		if !e.coreDriven.Load() {
			e.coreRunning.Store(e.sup.IsRunning())
			e.coreDriven.Store(true)
		}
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
	unsub := e.unsubState
	e.unsubState = nil
	e.started = false
	e.loopMu.Unlock()

	if unsub != nil {
		unsub()
	}
	if cancel != nil {
		cancel()
	}
	close(stopCh)
	<-stopped
	e.runWG.Wait()
}

// SetPaused pauses or resumes scheduled policy evaluations (e.g. during mobile Doze / laptop sleep).
func (e *Engine) SetPaused(paused bool) {
	if e.paused.Swap(paused) == paused {
		return
	}
	e.signalWake()
}

// IsPaused reports whether scheduled policy evaluations are paused.
func (e *Engine) IsPaused() bool {
	return e.paused.Load()
}

// NotifyConfigChanged wakes the scheduler to recompute the next due policy time immediately.
func (e *Engine) NotifyConfigChanged() {
	e.signalWake()
}

// NotifyCoreState informs the scheduler whether Mihomo is running so it can park with
// zero wakeups while stopped and resume immediately when Mihomo starts.
func (e *Engine) NotifyCoreState(running bool) {
	wasDriven := e.coreDriven.Swap(true)
	prev := e.coreRunning.Swap(running)
	if !wasDriven || prev != running {
		e.signalWake()
	}
}

func (e *Engine) signalWake() {
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

func (e *Engine) isCoreRunning() bool {
	if e.coreDriven.Load() {
		return e.coreRunning.Load()
	}
	return e.ctrl != nil && e.ctrl.IsRunning()
}

func (e *Engine) nextDueDelay() (time.Duration, bool) {
	if e.paused.Load() || e.store == nil || e.store.IsReadOnly() || !e.isCoreRunning() {
		return 0, false
	}
	cfg, err := e.store.LoadAutoSwitch()
	if err != nil || len(cfg.Policies) == 0 {
		return 0, false
	}
	now := e.nowFunc()
	var (
		minWait time.Duration
		found   bool
	)

	e.stateMu.Lock()
	for _, p := range cfg.Policies {
		if !p.Enabled {
			continue
		}
		if e.running[p.ID] || e.scheduled[p.ID] {
			continue
		}
		interval := time.Duration(maxInt(p.IntervalMinutes, 1)) * time.Minute
		state := cfg.States[p.ID]
		var wait time.Duration
		if !state.LastRunAt.IsZero() {
			wait = interval - now.Sub(state.LastRunAt)
			if wait < 0 {
				wait = 0
			}
		}
		if lastAtt, ok := e.lastAttempt[p.ID]; ok {
			backoff := minRetryBackoff - now.Sub(lastAtt)
			if backoff > wait {
				wait = backoff
			}
		}
		if !found || wait < minWait {
			minWait = wait
			found = true
		}
	}
	e.stateMu.Unlock()
	return minWait, found
}

func (e *Engine) loop(stopCh <-chan struct{}, stopped chan<- struct{}) {
	var timer *time.Timer
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
		}
	}
	defer func() {
		stopTimer()
		close(stopped)
	}()

	for {
		delay, hasWork := e.nextDueDelay()
		if !hasWork {
			stopTimer()
			// Zero-timer park: zero wakeups when 0 policies enabled, paused, or Mihomo stopped.
			select {
			case <-stopCh:
				return
			case <-e.wakeCh:
				continue
			}
		}
		if delay <= 0 {
			stopTimer()
			e.runDuePolicies()
			continue
		}
		if timer == nil {
			timer = time.NewTimer(delay)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(delay)
		}

		select {
		case <-stopCh:
			return
		case <-e.wakeCh:
			continue
		case <-timer.C:
			e.runDuePolicies()
		}
	}
}

func (e *Engine) runDuePolicies() {
	if e.paused.Load() || e.store == nil || e.store.IsReadOnly() || !e.isCoreRunning() {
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

		e.stateMu.Lock()
		if e.running[p.ID] || e.scheduled[p.ID] {
			e.stateMu.Unlock()
			continue
		}
		if lastAtt, ok := e.lastAttempt[p.ID]; ok && now.Sub(lastAtt) < minRetryBackoff {
			e.stateMu.Unlock()
			continue
		}
		e.scheduled[p.ID] = true
		e.lastAttempt[p.ID] = now
		e.stateMu.Unlock()

		policyID := p.ID
		e.runWG.Add(1)
		go func(id string) {
			defer e.runWG.Done()
			defer func() {
				e.stateMu.Lock()
				delete(e.scheduled, id)
				e.stateMu.Unlock()
				e.signalWake()
			}()
			ctx, cancel := context.WithTimeout(parentCtx, 4*time.Minute)
			defer cancel()
			_, _ = e.RunPolicy(ctx, id, false)
		}(policyID)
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
	e.NotifyConfigChanged()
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
	delete(e.lastAttempt, policyID)
	if err := e.store.SaveAutoSwitch(cfg); err != nil {
		return false, err
	}
	e.NotifyConfigChanged()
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
