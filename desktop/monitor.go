package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	maxTrayGroups      = 12
	maxTrayNodes       = 32
	activePollInterval = 3 * time.Second
)

type runtimeMonitor struct {
	svc             *app.Service
	mihomoBin       string
	sysProxyEnabled func() bool
	httpClient      *http.Client
	streamClient    *http.Client

	mu           sync.RWMutex
	snap         traySnapshot
	mutationGen  atomic.Uint64
	activeDemand atomic.Bool
	speedDemand  atomic.Bool
	paused       atomic.Bool
	pollWakeCh   chan struct{}
	streamWakeCh chan struct{}
	refreshReqCh chan struct{}

	refreshMu      sync.Mutex
	reqMu          sync.Mutex
	refreshPending bool
	refreshWaiters []chan struct{}

	lifeMu       sync.Mutex
	runCtx       context.Context
	cancel       context.CancelFunc
	offCoreState func()
	wg           sync.WaitGroup
	streamMu     sync.Mutex
	streamCancel context.CancelFunc
	lastDown     atomic.Int64
	lastUp       atomic.Int64

	subMu       sync.RWMutex
	nextSubID   uint64
	snapSubs    map[uint64]func(traySnapshot)
	trafficSubs map[uint64]func(down, up int64)

	delayMu sync.RWMutex
	delays  map[string]int
	probing bool

	// Optional test hooks (nil in production).
	trafficBackoffs []time.Duration
	isRunningFn     func() bool
}

func newRuntimeMonitor(svc *app.Service, mihomoBin string, sysProxyEnabled func() bool) *runtimeMonitor {
	tr := netutil.LoopbackTransport()
	return &runtimeMonitor{
		svc:             svc,
		mihomoBin:       mihomoBin,
		sysProxyEnabled: sysProxyEnabled,
		httpClient:      &http.Client{Transport: tr, Timeout: 3 * time.Second},
		streamClient:    &http.Client{Transport: tr},
		snap:            traySnapshot{MihomoExists: isExecutableFile(mihomoBin), Mode: "rule"},
		pollWakeCh:      make(chan struct{}, 1),
		streamWakeCh:    make(chan struct{}, 1),
		refreshReqCh:    make(chan struct{}, 1),
		snapSubs:        make(map[uint64]func(traySnapshot)),
		trafficSubs:     make(map[uint64]func(down, up int64)),
		delays:          make(map[string]int),
	}
}

func (m *runtimeMonitor) Start(ctx context.Context) {
	if m == nil {
		return
	}
	ctx = nonNilContext(ctx)
	m.lifeMu.Lock()
	if m.cancel != nil {
		m.lifeMu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	m.runCtx = runCtx
	m.cancel = cancel
	if m.svc != nil && m.svc.Supervisor() != nil {
		m.offCoreState = m.svc.Supervisor().AddStateListener(m.onCoreStateChanged)
	}
	m.wg.Add(2)
	m.lifeMu.Unlock()

	go func() { defer m.wg.Done(); m.runPoller(runCtx) }()
	go func() { defer m.wg.Done(); m.runTrafficStream(runCtx) }()
}

func (m *runtimeMonitor) Stop() {
	if m == nil {
		return
	}
	m.lifeMu.Lock()
	cancel := m.cancel
	offState := m.offCoreState
	m.cancel = nil
	m.runCtx = nil
	m.offCoreState = nil
	m.lifeMu.Unlock()

	if offState != nil {
		offState()
	}
	m.cancelActiveStream()
	if cancel != nil {
		cancel()
		m.wg.Wait()
	}
}

func (m *runtimeMonitor) onCoreStateChanged(running bool) {
	if m == nil {
		return
	}
	if running {
		if !m.paused.Load() && (m.activeDemand.Load() || m.speedDemand.Load()) {
			signalChan(m.streamWakeCh)
		}
	} else {
		m.cancelActiveStream()
		if m.lastDown.Load() != 0 || m.lastUp.Load() != 0 {
			m.publishTraffic(0, 0)
		}
	}
	m.RequestRefresh()
}

func (m *runtimeMonitor) SetPaused(paused bool) {
	if m == nil || m.paused.Swap(paused) == paused {
		return
	}
	if paused {
		m.cancelActiveStream()
		if m.lastDown.Load() != 0 || m.lastUp.Load() != 0 {
			m.publishTraffic(0, 0)
		}
		signalChan(m.pollWakeCh)
		return
	}
	signalChan(m.pollWakeCh)
	if m.activeDemand.Load() || m.speedDemand.Load() {
		signalChan(m.streamWakeCh)
	}
}

func (m *runtimeMonitor) IsPaused() bool {
	if m == nil {
		return false
	}
	return m.paused.Load()
}

func (m *runtimeMonitor) SetActiveDemand(active bool) {
	if m != nil && m.activeDemand.Swap(active) != active {
		signalChan(m.pollWakeCh)
		m.syncStreamDemand(active)
	}
}

func (m *runtimeMonitor) SetSpeedDemand(want bool) {
	if m != nil && m.speedDemand.Swap(want) != want {
		m.syncStreamDemand(want)
	}
}

func (m *runtimeMonitor) syncStreamDemand(on bool) {
	if on {
		if !m.paused.Load() {
			signalChan(m.streamWakeCh)
		}
	} else if !m.activeDemand.Load() && !m.speedDemand.Load() {
		m.cancelActiveStream()
	}
}

// RequestRefresh coalesces an asynchronous full refresh inside runPoller without spawning a goroutine.
func (m *runtimeMonitor) RequestRefresh() {
	if m == nil {
		return
	}
	m.lifeMu.Lock()
	started := m.cancel != nil
	m.lifeMu.Unlock()
	if !started {
		return
	}
	m.reqMu.Lock()
	m.refreshPending = true
	m.reqMu.Unlock()
	signalChan(m.refreshReqCh)
}

// RefreshNow triggers a coalesced full refresh and waits for it to complete (or for ctx cancellation).
// When runPoller is active it routes through the poller loop (bound to runCtx and m.wg);
// otherwise it runs synchronously serialized by refreshMu.
func (m *runtimeMonitor) RefreshNow(ctx context.Context) {
	if m == nil {
		return
	}
	ctx = nonNilContext(ctx)
	if ctx.Err() != nil {
		return
	}

	m.lifeMu.Lock()
	runCtx := m.runCtx
	started := m.cancel != nil
	m.lifeMu.Unlock()

	if !started {
		if !m.paused.Load() {
			m.refresh(ctx, true)
		}
		return
	}
	if m.paused.Load() {
		return
	}

	done := make(chan struct{})
	m.reqMu.Lock()
	m.refreshPending = true
	m.refreshWaiters = append(m.refreshWaiters, done)
	m.reqMu.Unlock()
	signalChan(m.refreshReqCh)

	select {
	case <-done:
	case <-ctx.Done():
	case <-runCtx.Done():
	}
}

func (m *runtimeMonitor) takeRefreshWaiters() (pending bool, waiters []chan struct{}) {
	m.reqMu.Lock()
	pending = m.refreshPending
	waiters = m.refreshWaiters
	m.refreshPending = false
	m.refreshWaiters = nil
	m.reqMu.Unlock()
	return pending, waiters
}

func (m *runtimeMonitor) closeAllRefreshWaiters() {
	_, waiters := m.takeRefreshWaiters()
	for _, ch := range waiters {
		close(ch)
	}
}

func (m *runtimeMonitor) StartCore(ctx context.Context) error {
	return m.runCoreAction(ctx, func(c context.Context) error { return m.svc.StartMihomo(c) })
}

func (m *runtimeMonitor) RestartCore(ctx context.Context) error {
	return m.runCoreAction(ctx, func(c context.Context) error { return m.svc.RestartMihomo(c) })
}

func (m *runtimeMonitor) runCoreAction(ctx context.Context, fn func(context.Context) error) error {
	if m == nil || m.svc == nil {
		return errors.New("runtime monitor unavailable")
	}
	callCtx, cancel := context.WithTimeout(nonNilContext(ctx), 45*time.Second)
	defer cancel()
	if err := fn(callCtx); err != nil {
		return err
	}
	m.RequestRefresh()
	if !m.paused.Load() && (m.activeDemand.Load() || m.speedDemand.Load()) {
		signalChan(m.streamWakeCh)
	}
	return nil
}

func (m *runtimeMonitor) StopCore(disableSysProxy func() error) error {
	if m == nil || m.svc == nil {
		return errors.New("runtime monitor unavailable")
	}
	if err := m.svc.StopMihomo(); err != nil {
		return err
	}
	if disableSysProxy != nil {
		if err := disableSysProxy(); err != nil {
			log.Printf("[glash-desktop] 停止内核后关闭系统代理失败: %v", err)
		}
	}
	m.cancelActiveStream()
	m.publishTraffic(0, 0)
	m.RequestRefresh()
	return nil
}

func (m *runtimeMonitor) runPoller(ctx context.Context) {
	defer m.closeAllRefreshWaiters()

	var timer *time.Timer
	var timerC <-chan time.Time

	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		timerC = nil
	}
	defer stopTimer()

	syncTimer := func() {
		if m.paused.Load() || !m.activeDemand.Load() {
			stopTimer()
			return
		}
		if timer == nil {
			timer = time.NewTimer(activePollInterval)
		} else {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(activePollInterval)
		}
		timerC = timer.C
	}

	syncTimer()
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.pollWakeCh:
			if m.paused.Load() {
				stopTimer()
				m.closeAllRefreshWaiters()
				continue
			}
			syncTimer()
		case <-m.refreshReqCh:
			pending, waiters := m.takeRefreshWaiters()
			if (pending || len(waiters) > 0) && !m.paused.Load() {
				m.refresh(ctx, true)
				syncTimer()
			}
			for _, ch := range waiters {
				close(ch)
			}
		case <-timerC:
			timerC = nil
			if !m.paused.Load() && m.activeDemand.Load() {
				m.refresh(ctx, true)
			}
			syncTimer()
		}
	}
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func signalChan(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
