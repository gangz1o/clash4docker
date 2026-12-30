package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

func TestEnsureRequiredGeodataForYAMLAutoDownloadsASN(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		// streamDownloadToTemp requires >= 1024 bytes.
		_, _ = w.Write(bytes.Repeat([]byte("A"), 2048))
	}))
	defer srv.Close()

	origURL := geodataDownloadURLs["ASN.mmdb"]
	geodataDownloadURLs["ASN.mmdb"] = srv.URL + "/GeoLite2-ASN.mmdb"
	defer func() { geodataDownloadURLs["ASN.mmdb"] = origURL }()

	cfgDir := t.TempDir()
	svc, err := NewService(Options{
		ConfigDir: cfgDir,
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// Config without IP-ASN must NOT trigger download.
	if err := svc.EnsureRequiredGeodataForYAML(context.Background(), []byte("rules:\n  - DOMAIN,example.com,DIRECT\n")); err != nil {
		t.Fatalf("EnsureRequiredGeodataForYAML (no ASN) failed: %v", err)
	}
	if hits != 0 {
		t.Fatalf("expected 0 downloads when no IP-ASN rule present, got %d", hits)
	}

	// Config with IP-ASN must auto-download ASN.mmdb.
	if err := svc.EnsureRequiredGeodataForYAML(context.Background(), []byte("rules:\n  - IP-ASN,13335,DIRECT,no-resolve\n")); err != nil {
		t.Fatalf("EnsureRequiredGeodataForYAML (with ASN) failed: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected 1 download for missing ASN.mmdb, got %d", hits)
	}
	info, err := os.Stat(filepath.Join(cfgDir, "ASN.mmdb"))
	if err != nil || info.Size() != 2048 {
		t.Fatalf("expected ASN.mmdb written with size 2048, err=%v info=%v", err, info)
	}

	// Second call must hit cache on disk with 0 extra downloads.
	if err := svc.EnsureRequiredGeodataForYAML(context.Background(), []byte("rules:\n  - IP-ASN,13335,DIRECT,no-resolve\n")); err != nil {
		t.Fatalf("EnsureRequiredGeodataForYAML second call failed: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected 0 additional downloads once ASN.mmdb exists, got %d", hits)
	}
}

func TestAddCustomRulesNormalizationAndRegexComma(t *testing.T) {
	cfgDir := t.TempDir()
	svc, err := NewService(Options{ConfigDir: cfgDir}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	res, err := svc.AddCustomRules(context.Background(), []config.CustomRule{
		{Type: "IP-ASN", Payload: "AS13335", Target: "DIRECT", NoResolve: true},
		{Type: "SRC-IP-CIDR", Payload: "192.168.1.10/32", Target: "DIRECT", NoResolve: true},
		{Type: "DOMAIN-REGEX", Payload: `^[a-z]{1,5}\.example\.com$`, Target: "DIRECT"},
	}, "top", true, false)
	if err != nil {
		t.Fatalf("AddCustomRules failed: %v", err)
	}
	if len(res.Added) != 3 {
		t.Fatalf("expected 3 added rules, got %+v", res.Added)
	}
	if res.Added[0].Payload != "13335" || !res.Added[0].NoResolve {
		t.Fatalf("expected IP-ASN normalized to 13335 with NoResolve=true, got %+v", res.Added[0])
	}
	if res.Added[1].NoResolve {
		t.Fatalf("expected SRC-IP-CIDR NoResolve stripped to false, got %+v", res.Added[1])
	}
	if res.Added[2].Payload != `^[a-z]{1,5}\.example\.com$` {
		t.Fatalf("expected DOMAIN-REGEX with comma preserved, got %+v", res.Added[2])
	}

	// Invalid non-numeric IP-ASN must be rejected cleanly.
	_, err = svc.AddCustomRules(context.Background(), []config.CustomRule{
		{Type: "IP-ASN", Payload: "cloudflare", Target: "DIRECT"},
	}, "top", true, false)
	if err == nil || !strings.Contains(err.Error(), "纯数字 ASN") {
		t.Fatalf("expected invalid IP-ASN error, got %v", err)
	}
}

func TestEnsureRequiredGeodataConcurrentSingleflightAndLockFreedom(t *testing.T) {
	var hits atomic.Int32
	inFlight := make(chan struct{}, 1)
	release := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		select {
		case inFlight <- struct{}{}:
		default:
		}
		<-release
		_, _ = w.Write(bytes.Repeat([]byte("A"), 2048))
	}))
	defer srv.Close()

	origURL := geodataDownloadURLs["ASN.mmdb"]
	geodataDownloadURLs["ASN.mmdb"] = srv.URL + "/GeoLite2-ASN.mmdb"
	defer func() { geodataDownloadURLs["ASN.mmdb"] = origURL }()

	cfgDir := t.TempDir()
	svc, err := NewService(Options{ConfigDir: cfgDir}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	const workers = 4
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errCh <- svc.EnsureRequiredGeodataForYAML(context.Background(), []byte("rules:\n  - IP-ASN,13335,DIRECT,no-resolve\n"))
		}()
	}

	// Wait until remote download is actively in flight, then prove applyMu is NOT held.
	select {
	case <-inFlight:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("timed out waiting for in-flight download")
	}
	if !svc.applyMu.TryLock() {
		close(release)
		t.Fatal("applyMu MUST NOT be held during remote GeoData auto-download")
	}
	svc.applyMu.Unlock()
	close(release)

	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent EnsureRequiredGeodataForYAML failed: %v", err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected exactly 1 singleflight HTTP download across %d concurrent callers, got %d", workers, got)
	}
}
