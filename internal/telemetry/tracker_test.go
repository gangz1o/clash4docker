package telemetry

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/memguard"
	"github.com/gangz1o/clash4docker/internal/mihomo"
)

func TestTrackerIncrementalDeltasAndPersistence(t *testing.T) {
	dir := t.TempDir()
	tr := newTrackerWithProvider(dir, nil)
	fixed := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	tr.nowFunc = func() time.Time { return fixed }

	// First snapshot: connection c1 has 100 up / 500 down.
	tr.RecordConnections([]mihomo.ConnectionItem{
		{
			ID:          "c1",
			Upload:      100,
			Download:    500,
			Chains:      []string{"JP-01", "PROXY"},
			Rule:        "DOMAIN-SUFFIX",
			RulePayload: "google.com",
			Metadata:    mihomo.ConnectionMetadata{SourceIP: "192.168.1.50"},
		},
	})
	// Second snapshot: c1 grows to 150 up / 900 down -> delta should be +50 / +400 (NOT double-counted!).
	tr.RecordConnections([]mihomo.ConnectionItem{
		{
			ID:          "c1",
			Upload:      150,
			Download:    900,
			Chains:      []string{"JP-01", "PROXY"},
			Rule:        "DOMAIN-SUFFIX",
			RulePayload: "google.com",
			Metadata:    mihomo.ConnectionMetadata{SourceIP: "192.168.1.50"},
		},
		{
			ID:          "c2",
			Upload:      20,
			Download:    80,
			Chains:      []string{"DIRECT"},
			Rule:        "GEOIP",
			RulePayload: "CN",
			Metadata:    mihomo.ConnectionMetadata{SourceIP: "192.168.1.60"},
		},
	})

	snap := tr.Snapshot()
	if snap.TotalUpload != 170 || snap.TotalDownload != 980 {
		t.Fatalf("unexpected totals: up=%d down=%d (want 170/980)", snap.TotalUpload, snap.TotalDownload)
	}
	if len(snap.TopClients) != 2 || snap.TopClients[0].Key != "192.168.1.50" || snap.TopClients[0].Connections != 1 {
		t.Fatalf("unexpected topClients: %+v", snap.TopClients)
	}
	if len(snap.TopProxies) != 2 || snap.TopProxies[0].Key != "JP-01" {
		t.Fatalf("unexpected topProxies: %+v", snap.TopProxies)
	}

	// Flush and reload from disk into a fresh tracker instance.
	tr.Flush()
	tr2 := newTrackerWithProvider(dir, nil)
	snap2 := tr2.Snapshot()
	if snap2.TotalUpload != 170 || snap2.TotalDownload != 980 {
		t.Fatalf("persisted reload mismatch: up=%d down=%d", snap2.TotalUpload, snap2.TotalDownload)
	}

	tr2.Reset()
	if s := tr2.Snapshot(); s.TotalUpload != 0 || s.TotalDownload != 0 {
		t.Fatalf("expected reset totals to be zero, got %+v", s)
	}
}

func TestTrackerIdleBackoffAndSeenConnsShrink(t *testing.T) {
	tr := newTrackerWithProvider("", nil)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	tr.nowFunc = func() time.Time { return now }

	// Simulate a 300-connection burst followed by full drain -> seenConnsPeak must shrink back to 0.
	burst := make([]mihomo.SlimConnectionItem, 300)
	for i := range burst {
		burst[i] = mihomo.SlimConnectionItem{
			ID:       fmt.Sprintf("conn-%d", i),
			Upload:   10,
			Download: 20,
		}
	}
	tr.RecordSlimConnections(burst)
	if tr.seenConnsPeak != 300 {
		t.Fatalf("expected peak=300, got %d", tr.seenConnsPeak)
	}

	now = now.Add(5 * time.Second)
	tr.RecordSlimConnections(nil)
	if len(tr.seenConns) != 0 || tr.seenConnsPeak != 0 {
		t.Fatalf("expected seenConns map shrunk after burst drain, len=%d peak=%d", len(tr.seenConns), tr.seenConnsPeak)
	}

	// Verify adaptive idle backoff: when /traffic stream is up and quiet for >=15s with 0 connections,
	// sampling skips until idleSampleInterval (30s) has elapsed.
	tr.trafficStreamUp.Store(true)
	now = now.Add(16 * time.Second)
	if !tr.shouldSkipIdleSample() {
		t.Fatal("expected idle sample to be skipped during quiet window")
	}
	now = now.Add(20 * time.Second)
	if tr.shouldSkipIdleSample() {
		t.Fatal("expected sample to run once idleSampleInterval has elapsed")
	}
	// Traffic resumes -> immediate active sampling.
	tr.RecordTrafficDelta(1024, 2048)
	if tr.shouldSkipIdleSample() {
		t.Fatal("expected immediate sampling when traffic resumes")
	}
}

type mockStreamProvider struct {
	items []mihomo.SlimConnectionItem
}

func (m mockStreamProvider) IsRunning() bool                    { return true }
func (m mockStreamProvider) TrafficEndpoint() (string, string)  { return "", "" }
func (m mockStreamProvider) StreamConnectionsSlim(_ context.Context, visit func(item *mihomo.SlimConnectionItem)) error {
	var scratch mihomo.SlimConnectionItem
	for i := range m.items {
		scratch = m.items[i]
		visit(&scratch)
	}
	return nil
}

func TestParseTrafficLineAndStreamingSampleOnce(t *testing.T) {
	up, down, ok := parseTrafficLine([]byte(`{"up":12345,"down":67890}`))
	if !ok || up != 12345 || down != 67890 {
		t.Fatalf("parseTrafficLine failed: up=%d down=%d ok=%v", up, down, ok)
	}
	if up2, down2, ok2 := parseTrafficLine([]byte(`{"down": 99, "up": 0}`)); !ok2 || up2 != 0 || down2 != 99 {
		t.Fatalf("parseTrafficLine reversed order failed: up=%d down=%d ok=%v", up2, down2, ok2)
	}

	// Stream 200 connections (> streamBatchSize=64) to exercise multi-batch streaming + generation eviction.
	items := make([]mihomo.SlimConnectionItem, 200)
	for i := range items {
		items[i] = mihomo.SlimConnectionItem{
			ID:          fmt.Sprintf("stream-c-%d", i),
			Metadata:    mihomo.SlimConnectionMetadata{SourceIP: "192.168.1.10"},
			Upload:      100,
			Download:    500,
			Chains:      []string{"SG-01", "PROXY"},
			Rule:        "MATCH",
			RulePayload: "",
		}
	}
	tr := newTrackerWithProvider("", mockStreamProvider{items: items})
	tr.SampleOnce(context.Background())

	snap := tr.Snapshot()
	if snap.TotalUpload != 20000 || snap.TotalDownload != 100000 {
		t.Fatalf("streaming SampleOnce totals mismatch: up=%d down=%d", snap.TotalUpload, snap.TotalDownload)
	}
	if len(tr.seenConns) != 200 {
		t.Fatalf("expected 200 tracked connections, got %d", len(tr.seenConns))
	}

	// Second sample with empty list must evict all 200 via generation watermark.
	tr.provider = mockStreamProvider{items: nil}
	tr.SampleOnce(context.Background())
	if len(tr.seenConns) != 0 {
		t.Fatalf("expected all stale connections evicted by generation, got %d", len(tr.seenConns))
	}
}

func BenchmarkParseTrafficLine(b *testing.B) {
	line := []byte(`{"up":1048576,"down":20971520}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		up, down, ok := parseTrafficLine(line)
		if !ok || up != 1048576 || down != 20971520 {
			b.Fatal("unexpected parse result")
		}
	}
}

func BenchmarkRecordTrafficDelta(b *testing.B) {
	tr := newTrackerWithProvider("", nil)
	fixed := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	tr.nowFunc = func() time.Time { return fixed }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr.RecordTrafficDelta(512, 4096)
	}
}

func BenchmarkRecordSlimConnections500(b *testing.B) {
	tr := newTrackerWithProvider("", nil)
	fixed := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	tr.nowFunc = func() time.Time { return fixed }
	conns := make([]mihomo.SlimConnectionItem, 500)
	for i := range conns {
		conns[i] = mihomo.SlimConnectionItem{
			ID:       fmt.Sprintf("c-%d", i),
			Metadata: mihomo.SlimConnectionMetadata{SourceIP: "192.168.1.2"},
			Upload:   1000,
			Download: 5000,
			Chains:   []string{"JP-01"},
			Rule:     "MATCH",
		}
	}
	tr.RecordSlimConnections(conns)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr.RecordSlimConnections(conns)
	}
}

type controllableProvider struct {
	running     atomic.Bool
	sampleCount atomic.Int32
	baseURL     string
}

func (p *controllableProvider) IsRunning() bool                   { return p.running.Load() }
func (p *controllableProvider) TrafficEndpoint() (string, string) { return p.baseURL, "" }
func (p *controllableProvider) StreamConnectionsSlim(_ context.Context, _ func(item *mihomo.SlimConnectionItem)) error {
	p.sampleCount.Add(1)
	return nil
}

func TestTrackerPauseAndZeroPollWhenStopped(t *testing.T) {
	var streamConnects atomic.Int32
	var activeStreams atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/traffic" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		streamConnects.Add(1)
		activeStreams.Add(1)
		defer activeStreams.Add(-1)

		flusher, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"up\":100,\"down\":200}\n"))
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	dir := t.TempDir()
	prov := &controllableProvider{baseURL: srv.URL}
	prov.running.Store(false)

	tr := newTrackerWithProvider(dir, prov)
	tr.sampleIntervalOverride = 20 * time.Millisecond
	tr.flushIntervalOverride = 10 * time.Second

	// Seed seenConns before start to verify NotifyCoreState(false) clears it.
	tr.RecordSlimConnections([]mihomo.SlimConnectionItem{{ID: "c1", Upload: 10, Download: 20}})
	if len(tr.seenConns) != 1 {
		t.Fatalf("expected 1 seenConn, got %d", len(tr.seenConns))
	}

	// 1. Start while Mihomo is stopped: zero /traffic connects and zero /connections polls.
	tr.NotifyCoreState(false)
	if len(tr.seenConns) != 0 || tr.seenConnsPeak != 0 {
		t.Fatalf("expected seenConns cleared on stop, len=%d peak=%d", len(tr.seenConns), tr.seenConnsPeak)
	}
	tr.Start()
	defer tr.Stop()

	time.Sleep(80 * time.Millisecond)
	if streamConnects.Load() != 0 || prov.sampleCount.Load() != 0 {
		t.Fatalf("expected zero wakeups/polls when stopped, streams=%d samples=%d", streamConnects.Load(), prov.sampleCount.Load())
	}

	// 2. Mihomo starts -> NotifyCoreState(true) wakes loop immediately, connects /traffic and polls.
	prov.running.Store(true)
	tr.NotifyCoreState(true)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (streamConnects.Load() == 0 || prov.sampleCount.Load() == 0 || tr.Snapshot().TotalDownload < 220) {
		time.Sleep(15 * time.Millisecond)
	}
	if streamConnects.Load() == 0 || prov.sampleCount.Load() == 0 {
		t.Fatalf("expected tracker to wake on NotifyCoreState(true), streams=%d samples=%d", streamConnects.Load(), prov.sampleCount.Load())
	}

	// 3. SetPaused(true) immediately closes the /traffic stream, suspends polling, and flushes dirty state asynchronously.
	tr.SetPaused(true)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && activeStreams.Load() > 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if activeStreams.Load() != 0 {
		t.Fatalf("expected /traffic stream closed immediately on SetPaused(true), active=%d", activeStreams.Load())
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(dir, "telemetry.json")); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(filepath.Join(dir, "telemetry.json")); err != nil {
		t.Fatalf("expected dirty telemetry flushed asynchronously on SetPaused(true): %v", err)
	}

	samplesAtPause := prov.sampleCount.Load()
	connectsAtPause := streamConnects.Load()
	time.Sleep(90 * time.Millisecond)
	if prov.sampleCount.Load() != samplesAtPause || streamConnects.Load() != connectsAtPause {
		t.Fatalf("expected zero polls/streams while paused, samples %d->%d streams %d->%d",
			samplesAtPause, prov.sampleCount.Load(), connectsAtPause, streamConnects.Load())
	}

	// 4. SetPaused(false) reconnects cleanly.
	tr.SetPaused(false)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && streamConnects.Load() <= connectsAtPause {
		time.Sleep(15 * time.Millisecond)
	}
	if streamConnects.Load() <= connectsAtPause {
		t.Fatalf("expected /traffic stream to reconnect after SetPaused(false)")
	}

	// 5. Tight-memory / mobile relaxes disk flush interval to 5 minutes.
	t.Setenv("GLASH_MOBILE", "1")
	memguard.Init()
	t.Cleanup(func() { memguard.Init() })
	trTight := newTrackerWithProvider("", nil)
	if got := trTight.effectiveFlushInterval(); got != 5*time.Minute {
		t.Fatalf("expected 5m flush interval on mobile/tight memory, got %v", got)
	}
}
