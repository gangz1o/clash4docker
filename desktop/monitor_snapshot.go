package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
)

type trayGroup struct {
	Name string
	Now  string
	All  []string
}

type traySnapshot struct {
	Running         bool
	Initialized     bool
	MihomoExists    bool
	CoreVersion     string
	ActiveProfile   string
	Mode            string // rule | global | direct
	Ports           app.EffectivePorts
	SelectorGroups  []trayGroup
	CoreDownloading bool
}

func (m *runtimeMonitor) Snapshot() traySnapshot {
	if m == nil {
		return traySnapshot{Mode: "rule"}
	}
	m.mu.RLock()
	cp := cloneTraySnapshot(m.snap)
	m.mu.RUnlock()
	return cp
}

func (m *runtimeMonitor) SetCoreDownloading(v bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.snap.CoreDownloading == v {
		m.mu.Unlock()
		return
	}
	m.snap.CoreDownloading = v
	out := cloneTraySnapshot(m.snap)
	m.mu.Unlock()
	m.notifySnapshot(out)
}

func (m *runtimeMonitor) OnSnapshot(fn func(traySnapshot)) (off func()) {
	if m == nil || fn == nil {
		return func() {}
	}
	return registerSubscriber(m, m.snapSubs, fn)
}

func (m *runtimeMonitor) OnTraffic(fn func(down, up int64)) (off func()) {
	if m == nil || fn == nil {
		return func() {}
	}
	return registerSubscriber(m, m.trafficSubs, fn)
}

func (m *runtimeMonitor) SwitchMode(ctx context.Context, mode string) error {
	if m == nil || m.svc == nil || m.svc.Supervisor() == nil {
		return errors.New("runtime monitor unavailable")
	}
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized != "rule" && normalized != "global" && normalized != "direct" {
		return fmt.Errorf("unsupported proxy mode: %q", mode)
	}
	callCtx, cancel := context.WithTimeout(nonNilContext(ctx), 5*time.Second)
	defer cancel()
	if err := m.svc.Supervisor().Client().PatchConfig(callCtx, map[string]any{"mode": normalized}); err != nil {
		m.notifySnapshot(m.Snapshot())
		return err
	}
	m.mu.Lock()
	m.mutationGen.Add(1)
	m.snap.Mode = normalized
	out := cloneTraySnapshot(m.snap)
	m.mu.Unlock()
	m.notifySnapshot(out)
	m.RefreshNow(ctx)
	return nil
}

func (m *runtimeMonitor) SelectProxy(ctx context.Context, group, node string) error {
	if m == nil || m.svc == nil || m.svc.Supervisor() == nil {
		return errors.New("runtime monitor unavailable")
	}
	// Optimistic update under lock for zero-race instant feedback before Mihomo responds.
	prevNow, found, myGen := m.updateGroupNow(group, node, "")
	callCtx, cancel := context.WithTimeout(nonNilContext(ctx), 5*time.Second)
	defer cancel()
	if err := m.svc.Supervisor().Client().SelectProxy(callCtx, group, node); err != nil {
		if found {
			m.updateGroupNow(group, prevNow, node)
		}
		return err
	}
	if m.mutationGen.Load() == myGen {
		m.updateGroupNow(group, node, "")
	}
	m.RefreshNow(ctx)
	return nil
}

func (m *runtimeMonitor) updateGroupNow(group, next, expectCur string) (prev string, found bool, gen uint64) {
	m.mu.Lock()
	for i := range m.snap.SelectorGroups {
		if m.snap.SelectorGroups[i].Name == group {
			if expectCur != "" && m.snap.SelectorGroups[i].Now != expectCur {
				break
			}
			prev, m.snap.SelectorGroups[i].Now, found = m.snap.SelectorGroups[i].Now, next, true
			break
		}
	}
	gen = m.mutationGen.Add(1)
	out := cloneTraySnapshot(m.snap)
	m.mu.Unlock()
	if found {
		m.notifySnapshot(out)
	}
	return prev, found, gen
}

func (m *runtimeMonitor) refresh(ctx context.Context, fetchAll bool) {
	ctx = nonNilContext(ctx)
	if ctx.Err() != nil {
		return
	}
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()

	if m.svc == nil {
		exists := isExecutableFile(m.mihomoBin)
		m.mu.Lock()
		if m.snap.MihomoExists == exists {
			m.mu.Unlock()
			return
		}
		m.snap.MihomoExists = exists
		out := cloneTraySnapshot(m.snap)
		m.mu.Unlock()
		m.notifySnapshot(out)
		return
	}

	startGen := m.mutationGen.Load()
	lite, prev := m.svc.GetLiteStatus(), m.Snapshot()
	next := snapshotFromLiteStatus(lite, isExecutableFile(m.mihomoBin), prev.Mode)
	if prev.ActiveProfile != next.ActiveProfile {
		m.clearDelays()
	}

	if lite.Running {
		probeCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
		if mode := m.fetchMihomoMode(probeCtx); mode != "" {
			next.Mode = mode
		}
		needProxies := fetchAll || !prev.Running || len(prev.SelectorGroups) == 0 || prev.ActiveProfile != next.ActiveProfile
		if needProxies && m.svc.Supervisor() != nil {
			if proxies, err := m.svc.Supervisor().Client().GetProxies(probeCtx); err == nil {
				next.SelectorGroups = extractSelectorGroups(proxies)
				m.pruneDelays(next.SelectorGroups)
			} else if prev.Running && prev.ActiveProfile == next.ActiveProfile {
				next.SelectorGroups = prev.SelectorGroups
			}
		} else if !needProxies {
			next.SelectorGroups = prev.SelectorGroups
		}
		cancel()
		if !prev.Running && !m.paused.Load() && (m.activeDemand.Load() || m.speedDemand.Load()) {
			signalChan(m.streamWakeCh)
		}
	} else if m.lastDown.Load() != 0 || m.lastUp.Load() != 0 {
		m.publishTraffic(0, 0)
	}

	m.mu.Lock()
	if m.mutationGen.Load() != startGen {
		m.mu.Unlock()
		return
	}
	next.CoreDownloading = m.snap.CoreDownloading
	if traySnapshotsEqual(m.snap, next) {
		m.mu.Unlock()
		return
	}
	m.snap = cloneTraySnapshot(next)
	out := cloneTraySnapshot(m.snap)
	m.mu.Unlock()
	m.notifySnapshot(out)
}

func snapshotFromLiteStatus(lite app.LiteStatus, mihomoExists bool, prevMode string) traySnapshot {
	mode := "rule"
	if lite.Running && prevMode != "" {
		mode = prevMode
	}
	return traySnapshot{
		Running:       lite.Running,
		Initialized:   lite.Initialized,
		MihomoExists:  mihomoExists,
		CoreVersion:   lite.CoreVersion,
		ActiveProfile: lite.ActiveProfile,
		Ports: app.EffectivePorts{
			HTTP:  lite.HTTPPort,
			Socks: lite.SocksPort,
			Mixed: lite.MixedPort,
		},
		Mode: mode,
	}
}

func (m *runtimeMonitor) notifySnapshot(snap traySnapshot) {
	subs := copySubscribers(&m.subMu, m.snapSubs)
	for i, fn := range subs {
		if i == len(subs)-1 {
			fn(snap)
		} else {
			fn(cloneTraySnapshot(snap))
		}
	}
}

func traySnapshotsEqual(a, b traySnapshot) bool {
	if a.Running != b.Running ||
		a.Initialized != b.Initialized ||
		a.MihomoExists != b.MihomoExists ||
		a.CoreVersion != b.CoreVersion ||
		a.ActiveProfile != b.ActiveProfile ||
		a.Mode != b.Mode ||
		a.Ports != b.Ports ||
		a.CoreDownloading != b.CoreDownloading ||
		len(a.SelectorGroups) != len(b.SelectorGroups) {
		return false
	}
	for i := range a.SelectorGroups {
		ga, gb := &a.SelectorGroups[i], &b.SelectorGroups[i]
		if ga.Name != gb.Name || ga.Now != gb.Now || !slices.Equal(ga.All, gb.All) {
			return false
		}
	}
	return true
}

func cloneTraySnapshot(s traySnapshot) traySnapshot {
	cp := s
	if len(s.SelectorGroups) == 0 {
		cp.SelectorGroups = nil
		return cp
	}
	cp.SelectorGroups = make([]trayGroup, len(s.SelectorGroups))
	for i, g := range s.SelectorGroups {
		cp.SelectorGroups[i] = trayGroup{Name: g.Name, Now: g.Now, All: append([]string(nil), g.All...)}
	}
	return cp
}

func registerSubscriber[T any](m *runtimeMonitor, subs map[uint64]T, fn T) func() {
	m.subMu.Lock()
	m.nextSubID++
	id := m.nextSubID
	subs[id] = fn
	m.subMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.subMu.Lock()
			delete(subs, id)
			m.subMu.Unlock()
		})
	}
}

func copySubscribers[T any](mu *sync.RWMutex, subs map[uint64]T) []T {
	mu.RLock()
	fns := make([]T, 0, len(subs))
	for _, fn := range subs {
		fns = append(fns, fn)
	}
	mu.RUnlock()
	return fns
}
