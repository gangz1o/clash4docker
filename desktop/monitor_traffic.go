package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

func (m *runtimeMonitor) LastTraffic() (down, up int64) {
	if m == nil {
		return 0, 0
	}
	return m.lastDown.Load(), m.lastUp.Load()
}

func (m *runtimeMonitor) newCtlRequest(ctx context.Context, endpoint string) (*http.Request, bool) {
	if m.svc == nil {
		return nil, false
	}
	base := strings.TrimSpace(m.svc.InternalCtl())
	if base == "" {
		return nil, false
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+endpoint, nil)
	if err != nil {
		return nil, false
	}
	if sec := m.svc.InternalSecret(); sec != "" {
		req.Header.Set("Authorization", "Bearer "+sec)
	}
	return req, true
}

func (m *runtimeMonitor) fetchMihomoMode(ctx context.Context) string {
	req, ok := m.newCtlRequest(ctx, "/configs")
	if !ok {
		return ""
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return ""
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode >= 400 {
		return ""
	}
	var payload struct {
		Mode string `json:"mode"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&payload) != nil {
		return ""
	}
	switch mode := strings.ToLower(strings.TrimSpace(payload.Mode)); mode {
	case "rule", "global", "direct":
		return mode
	default:
		return ""
	}
}

var defaultTrafficRetryBackoffs = []time.Duration{
	2 * time.Second,
	4 * time.Second,
	8 * time.Second,
	15 * time.Second,
	30 * time.Second,
}

func (m *runtimeMonitor) isCoreRunning() bool {
	if m.isRunningFn != nil {
		return m.isRunningFn()
	}
	return m.svc != nil && m.svc.Supervisor() != nil && m.svc.Supervisor().IsRunning()
}

func (m *runtimeMonitor) trafficBackoff(errCount int) time.Duration {
	steps := m.trafficBackoffs
	if len(steps) == 0 {
		steps = defaultTrafficRetryBackoffs
	}
	if errCount <= 0 {
		return steps[0]
	}
	idx := errCount - 1
	if idx >= len(steps) {
		idx = len(steps) - 1
	}
	return steps[idx]
}

func (m *runtimeMonitor) runTrafficStream(ctx context.Context) {
	want := func() bool {
		return !m.paused.Load() && (m.activeDemand.Load() || m.speedDemand.Load())
	}
	clearTraffic := func() {
		if m.lastDown.Load() != 0 || m.lastUp.Load() != 0 {
			m.publishTraffic(0, 0)
		}
	}

	errCount := 0
	for ctx.Err() == nil {
		if !want() || !m.isCoreRunning() {
			clearTraffic()
			errCount = 0
			select {
			case <-ctx.Done():
				return
			case <-m.streamWakeCh:
			}
			continue
		}

		ok, gotSample := m.streamTrafficOnce(ctx, want)
		if gotSample {
			errCount = 0
		}
		if !want() || !m.isCoreRunning() {
			clearTraffic()
			errCount = 0
			continue
		}

		var delay time.Duration
		if !ok || !gotSample {
			clearTraffic()
			errCount++
			delay = m.trafficBackoff(errCount)
		} else {
			delay = 1500 * time.Millisecond
		}
		if !waitOrWake(ctx, m.streamWakeCh, delay) {
			return
		}
	}
}

func (m *runtimeMonitor) streamTrafficOnce(ctx context.Context, want func() bool) (ok bool, gotSample bool) {
	streamCtx, streamCancel := context.WithCancel(ctx)
	m.streamMu.Lock()
	m.streamCancel = streamCancel
	m.streamMu.Unlock()
	defer func() {
		m.streamMu.Lock()
		m.streamCancel = nil
		m.streamMu.Unlock()
		streamCancel()
	}()
	if !want() {
		return true, false
	}

	req, okReq := m.newCtlRequest(streamCtx, "/traffic")
	if !okReq {
		return false, false
	}
	resp, err := m.streamClient.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, false
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() && streamCtx.Err() == nil && want() {
		var sample struct {
			Up   int64 `json:"up"`
			Down int64 `json:"down"`
		}
		if json.Unmarshal(scanner.Bytes(), &sample) == nil {
			gotSample = true
			m.publishTraffic(sample.Down, sample.Up)
		}
	}
	if err := scanner.Err(); err != nil && streamCtx.Err() == nil && want() {
		return false, gotSample
	}
	return true, gotSample
}

func (m *runtimeMonitor) cancelActiveStream() {
	m.streamMu.Lock()
	cancel := m.streamCancel
	m.streamCancel = nil
	m.streamMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *runtimeMonitor) publishTraffic(down, up int64) {
	m.lastDown.Store(down)
	m.lastUp.Store(up)
	for _, fn := range copySubscribers(&m.subMu, m.trafficSubs) {
		fn(down, up)
	}
}

func waitOrWake(ctx context.Context, wake <-chan struct{}, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-wake:
		return true
	case <-timer.C:
		return true
	}
}

func extractSelectorGroups(proxies map[string]mihomo.ProxyInfo) []trayGroup {
	var groups []trayGroup
	for _, info := range proxies {
		if info.Hidden || !strings.EqualFold(info.Type, "Selector") || len(info.All) == 0 {
			continue
		}
		nodes := info.All
		if len(nodes) > maxTrayNodes {
			nodes = nodes[:maxTrayNodes]
		}
		groups = append(groups, trayGroup{Name: info.Name, Now: info.Now, All: append([]string(nil), nodes...)})
	}
	sort.Slice(groups, func(i, j int) bool {
		pi, pj := groupSortWeight(groups[i].Name), groupSortWeight(groups[j].Name)
		if pi != pj {
			return pi < pj
		}
		return groups[i].Name < groups[j].Name
	})
	if len(groups) > maxTrayGroups {
		groups = groups[:maxTrayGroups]
	}
	return groups
}

func groupSortWeight(name string) int {
	upper := strings.ToUpper(strings.TrimSpace(name))
	switch {
	case upper == "PROXY" || strings.Contains(name, "节点选择") || strings.Contains(name, "手动选择"):
		return 0
	case upper == "GLOBAL":
		return 99
	default:
		return 10
	}
}

func effectiveProxyPorts(p app.EffectivePorts) (httpPort, socksPort int) {
	if p.Mixed > 0 {
		httpPort, socksPort = p.Mixed, p.Mixed
	}
	if httpPort == 0 && p.HTTP > 0 {
		httpPort = p.HTTP
	}
	if socksPort == 0 && p.Socks > 0 {
		socksPort = p.Socks
	}
	if httpPort == 0 {
		httpPort = socksPort
	}
	if socksPort == 0 {
		socksPort = httpPort
	}
	return httpPort, socksPort
}

func effectivePrimaryPort(p app.EffectivePorts) int {
	if httpPort, socksPort := effectiveProxyPorts(p); httpPort > 0 {
		return httpPort
	} else {
		return socksPort
	}
}

func formatMenuBarTraffic(downBytes, upBytes int64) string {
	if downBytes < 1024 && upBytes < 1024 {
		return ""
	}
	return fmt.Sprintf(" ↓%s ↑%s", formatCompactRate(downBytes), formatCompactRate(upBytes))
}

func formatCompactRate(bps int64) string {
	return formatTrafficRate(bps, [4]string{"B", "K", "M", "G"})
}

func formatRateWithUnit(bps int64) string {
	return formatTrafficRate(bps, [4]string{" B/s", " KB/s", " MB/s", " GB/s"})
}

func formatTrafficRate(bps int64, u [4]string) string {
	if bps < 0 {
		bps = 0
	}
	switch {
	case bps >= 1024*1024*1024:
		return fmt.Sprintf("%.1f%s", float64(bps)/(1024*1024*1024), u[3])
	case bps >= 1024*1024:
		return fmt.Sprintf("%.1f%s", float64(bps)/(1024*1024), u[2])
	case bps >= 1024:
		return fmt.Sprintf("%d%s", bps/1024, u[1])
	default:
		return fmt.Sprintf("%d%s", bps, u[0])
	}
}

func truncateLabel(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}
