package netutil

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestApplyGithubMirror(t *testing.T) {
	u := "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb"
	got := ApplyGithubMirror(u, "https://ghfast.top/")
	want := "https://ghfast.top/" + u
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	nonGH := "https://example.com/file.bin"
	if ApplyGithubMirror(nonGH, "https://ghfast.top") != nonGH {
		t.Fatalf("non-github URL must not be rewritten")
	}
}

func TestFetchBytesFallsBackToProxyWhenPreferProxyFalse(t *testing.T) {
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("via-proxy-ok"))
	}))
	defer proxySrv.Close()

	// Use an unreachable target directly so direct attempt fails and falls back to proxySrv.
	body, status, err := FetchBytes(context.Background(), FetchOptions{
		URL:         "http://127.0.0.1:1/test-fallback",
		ProxyURL:    proxySrv.URL,
		PreferProxy: false,
		Timeout:     3 * time.Second,
	})
	if err != nil {
		t.Fatalf("expected proxy fallback to succeed, got err=%v", err)
	}
	if status != http.StatusOK || string(body) != "via-proxy-ok" || proxyHits.Load() != 1 {
		t.Fatalf("unexpected fallback result: status=%d body=%q proxyHits=%d", status, string(body), proxyHits.Load())
	}
}

func TestFetchStreamAndTransportEviction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("stream-payload-12345"))
	}))
	defer srv.Close()

	var buf bytes.Buffer
	status, err := FetchStream(context.Background(), FetchOptions{
		URL:      srv.URL,
		MaxBytes: 1024,
		Timeout:  5 * time.Second,
	}, func(r io.Reader) error {
		_, err := io.Copy(&buf, r)
		return err
	})
	if err != nil || status != http.StatusOK || buf.String() != "stream-payload-12345" {
		t.Fatalf("FetchStream mismatch: status=%d err=%v body=%q", status, err, buf.String())
	}

	// Verify ProxyTransport eviction beyond 32 entries succeeds without panicking or leaking.
	for i := 0; i < 40; i++ {
		tr, err := ProxyTransport(fmt.Sprintf("http://127.0.0.1:%d", 20000+i))
		if err != nil || tr == nil {
			t.Fatalf("ProxyTransport failed at %d: %v", i, err)
		}
	}
}
