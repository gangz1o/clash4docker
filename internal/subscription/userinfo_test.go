package subscription

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gangz1o/clash4docker/internal/scheduler"
)

func TestParseUserInfo(t *testing.T) {
	info := ParseUserInfo("upload=1024; download=2048; total=1048576; expire=1767225600")
	if info == nil {
		t.Fatal("expected parsed user info")
	}
	if info.Upload != 1024 || info.Download != 2048 || info.Total != 1048576 || info.Expire != 1767225600 {
		t.Fatalf("unexpected userinfo: %+v", info)
	}
	// Scientific notation & float compatibility.
	sci := ParseUserInfo("upload=1.5e3; download=2048.4; total=1.07e+12; expire=1767225600")
	if sci == nil || sci.Upload != 1500 || sci.Download != 2048 || sci.Total != 1070000000000 {
		t.Fatalf("unexpected scientific notation userinfo: %+v", sci)
	}
	if ParseUserInfo("garbage") != nil {
		t.Fatal("expected nil for invalid header")
	}
}

func TestFetchNoRetryOn4xxOrHTMLAndParsesHeaders(t *testing.T) {
	var hits404 atomic.Int32
	srv404 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits404.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv404.Close()

	if _, err := Fetch(context.Background(), FetchOptions{URL: srv404.URL, Retries: 3}); err == nil {
		t.Fatal("expected 404 fetch error")
	}
	if hits404.Load() != 1 {
		t.Fatalf("expected 404 not to retry, hits=%d", hits404.Load())
	}

	var hitsHTML atomic.Int32
	srvHTML := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitsHTML.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Expired</body></html>"))
	}))
	defer srvHTML.Close()

	if _, err := Fetch(context.Background(), FetchOptions{URL: srvHTML.URL, Retries: 3}); err == nil {
		t.Fatal("expected HTML fetch error")
	}
	if hitsHTML.Load() != 1 {
		t.Fatalf("expected HTML page not to retry, hits=%d", hitsHTML.Load())
	}

	srvOK := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Profile-Update-Interval", "12")
		w.Header().Set("Profile-Web-Page-Url", "https://panel.example.com/sub")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("proxies:\n  - name: n1\n    type: socks5\n    server: 1.1.1.1\n    port: 1080\n"))
	}))
	defer srvOK.Close()

	res, err := Fetch(context.Background(), FetchOptions{URL: srvOK.URL})
	if err != nil {
		t.Fatalf("expected valid fetch, got %v", err)
	}
	if res.UpdateInterval != 12 || res.WebPageURL != "https://panel.example.com/sub" {
		t.Fatalf("expected parsed profile headers, got %+v", res)
	}
}

func TestValidateCron(t *testing.T) {
	if err := scheduler.ValidateCron("0 */6 * * *"); err != nil {
		t.Fatalf("valid cron rejected: %v", err)
	}
	if err := scheduler.ValidateCron("0 * * * *;touch /tmp/pwn"); err == nil {
		t.Fatal("expected injection cron to fail")
	}
	if err := scheduler.ValidateCron("* * *"); err == nil {
		t.Fatal("expected 3-field cron to fail")
	}
}
