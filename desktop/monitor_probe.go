package main

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	probeThrottleWindow = 150 * time.Millisecond
	probeConcurrency    = 6
	delayProbeURL       = "https://www.gstatic.com/generate_204"
	delayProbeTimeoutMs = 3500
	maxTrackedDelays    = 512
)

func (m *runtimeMonitor) clearDelays() {
	if m == nil {
		return
	}
	m.delayMu.Lock()
	if len(m.delays) > 0 {
		clear(m.delays)
	}
	m.delayMu.Unlock()
}

func (m *runtimeMonitor) pruneDelays(groups []trayGroup) {
	if m == nil {
		return
	}
	m.delayMu.Lock()
	defer m.delayMu.Unlock()
	if len(m.delays) == 0 {
		return
	}
	if len(groups) == 0 {
		clear(m.delays)
		return
	}
	valid := make(map[string]struct{}, len(groups)*8)
	for _, g := range groups {
		for _, name := range g.All {
			valid[name] = struct{}{}
		}
	}
	for k := range m.delays {
		if _, ok := valid[k]; !ok {
			delete(m.delays, k)
		}
	}
	enforceDelayCapLocked(m.delays)
}

func (m *runtimeMonitor) recordDelay(nodeName string, val int) {
	if m == nil || nodeName == "" {
		return
	}
	m.delayMu.Lock()
	if _, exists := m.delays[nodeName]; !exists && len(m.delays) >= maxTrackedDelays {
		for k := range m.delays {
			delete(m.delays, k)
			if len(m.delays) < maxTrackedDelays {
				break
			}
		}
	}
	m.delays[nodeName] = val
	m.delayMu.Unlock()
}

func enforceDelayCapLocked(delays map[string]int) {
	for len(delays) > maxTrackedDelays {
		for k := range delays {
			delete(delays, k)
			if len(delays) <= maxTrackedDelays {
				break
			}
		}
	}
}

func (m *runtimeMonitor) DelaySnapshot() map[string]int {
	if m == nil {
		return map[string]int{}
	}
	m.delayMu.RLock()
	cp := make(map[string]int, len(m.delays))
	for k, v := range m.delays {
		cp[k] = v
	}
	m.delayMu.RUnlock()
	return cp
}

func (m *runtimeMonitor) IsProbing() bool {
	if m == nil {
		return false
	}
	m.delayMu.RLock()
	p := m.probing
	m.delayMu.RUnlock()
	return p
}

// ProbeGroupDelays runs concurrency-bounded delay probes for all nodes in group,
// coalescing onBatch callbacks to at most once per 150ms plus one final flush.
func (m *runtimeMonitor) ProbeGroupDelays(ctx context.Context, group string, onBatch func(delays map[string]int)) bool {
	if m == nil || m.svc == nil || m.svc.Supervisor() == nil || group == "" {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	nodes := m.selectorGroupNodes(group)
	if len(nodes) == 0 {
		return false
	}

	m.delayMu.Lock()
	if m.probing {
		m.delayMu.Unlock()
		return false
	}
	m.probing = true
	m.delayMu.Unlock()
	defer func() {
		m.delayMu.Lock()
		m.probing = false
		m.delayMu.Unlock()
	}()

	var dirty atomic.Bool
	stopFlush := m.startProbeFlushLoop(ctx, &dirty, onBatch)

	client := m.svc.Supervisor().Client()
	sem := make(chan struct{}, probeConcurrency)
	var wg sync.WaitGroup
dispatch:
	for _, name := range nodes {
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			break dispatch
		case sem <- struct{}{}:
		}
		nodeName := name
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			ms, err := client.TestProxyDelay(probeCtx, nodeName, delayProbeURL, delayProbeTimeoutMs)
			if ctx.Err() != nil {
				return
			}
			val := ms
			if err != nil || ms <= 0 {
				val = -1
			}
			m.recordDelay(nodeName, val)
			dirty.Store(true)
		}()
	}

	wg.Wait()
	stopFlush()
	if onBatch != nil && ctx.Err() == nil {
		onBatch(m.DelaySnapshot())
	}
	return true
}

func (m *runtimeMonitor) selectorGroupNodes(group string) []string {
	for _, g := range m.Snapshot().SelectorGroups {
		if g.Name == group {
			return g.All
		}
	}
	return nil
}

func (m *runtimeMonitor) startProbeFlushLoop(ctx context.Context, dirty *atomic.Bool, onBatch func(map[string]int)) func() {
	if onBatch == nil {
		return func() {}
	}
	stopCh, doneCh := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(doneCh)
		ticker := time.NewTicker(probeThrottleWindow)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if dirty.Swap(false) && ctx.Err() == nil {
					onBatch(m.DelaySnapshot())
				}
			}
		}
	}()
	return func() {
		close(stopCh)
		<-doneCh
	}
}
