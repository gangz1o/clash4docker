package telemetry

import (
	"testing"
	"time"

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
