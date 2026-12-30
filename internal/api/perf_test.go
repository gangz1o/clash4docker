package api

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestGzipThresholdSkipsTinyPayloadsAndCompressesLarge(t *testing.T) {
	smallHandler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	reqSmall := httptest.NewRequest(http.MethodGet, "/api/glash/test-small", nil)
	reqSmall.Header.Set("Accept-Encoding", "gzip")
	recSmall := httptest.NewRecorder()
	smallHandler.ServeHTTP(recSmall, reqSmall)

	if recSmall.Code != http.StatusOK {
		t.Fatalf("small status=%d", recSmall.Code)
	}
	if recSmall.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected tiny JSON response to skip gzip, got Content-Encoding=%q", recSmall.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(recSmall.Body.String(), `"ok":true`) {
		t.Fatalf("unexpected tiny JSON body: %q", recSmall.Body.String())
	}

	largePayload := strings.Repeat(`{"node":"hk-01","latency":42},`, 40)
	largeHandler := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("[" + largePayload + "{}]"))
	}))

	reqLarge := httptest.NewRequest(http.MethodGet, "/api/glash/test-large", nil)
	reqLarge.Header.Set("Accept-Encoding", "gzip")
	recLarge := httptest.NewRecorder()
	largeHandler.ServeHTTP(recLarge, reqLarge)

	if recLarge.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected large JSON response to be gzipped, got %q", recLarge.Header().Get("Content-Encoding"))
	}
	gzr, err := gzip.NewReader(recLarge.Body)
	if err != nil {
		t.Fatalf("gzip reader failed: %v", err)
	}
	plain, _ := io.ReadAll(gzr)
	_ = gzr.Close()
	if !strings.Contains(string(plain), `"node":"hk-01"`) {
		t.Fatalf("gunzipped payload corrupted: %s", string(plain))
	}
}

func TestServePrecompressedAssetAndETag304(t *testing.T) {
	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	wantJS := "console.log('glash-precompressed-ok');"
	_, _ = gzw.Write([]byte(wantJS))
	_ = gzw.Close()

	memFS := fstest.MapFS{
		"assets/app.js.gz": &fstest.MapFile{Data: gzBuf.Bytes()},
	}

	// 1. Browser accepting gzip gets pre-compressed bytes directly with ETag.
	f1, _ := memFS.Open("assets/app.js.gz")
	info1, _ := f1.Stat()
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	req1.Header.Set("Accept-Encoding", "gzip, br")
	servePrecompressedAsset(rec1, req1, "assets/app.js", f1, info1.Size(), `"build1"`)
	_ = f1.Close()

	if rec1.Code != http.StatusOK || rec1.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected direct gzip response: status=%d ce=%q", rec1.Code, rec1.Header().Get("Content-Encoding"))
	}
	if !bytes.Equal(rec1.Body.Bytes(), gzBuf.Bytes()) {
		t.Fatal("expected exact pre-compressed bytes without re-compression")
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header on static asset")
	}

	// 2. Conditional GET with matching ETag returns 304 Not Modified with empty body.
	f2, _ := memFS.Open("assets/app.js.gz")
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	req2.Header.Set("Accept-Encoding", "gzip")
	req2.Header.Set("If-None-Match", etag)
	servePrecompressedAsset(rec2, req2, "assets/app.js", f2, info1.Size(), `"build1"`)
	_ = f2.Close()

	if rec2.Code != http.StatusNotModified || rec2.Body.Len() != 0 {
		t.Fatalf("expected 304 Not Modified with empty body, got status=%d len=%d", rec2.Code, rec2.Body.Len())
	}

	// 3. Client without Accept-Encoding: gzip transparently receives decompressed JS.
	f3, _ := memFS.Open("assets/app.js.gz")
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	servePrecompressedAsset(rec3, req3, "assets/app.js", f3, info1.Size(), `"build1"`)
	_ = f3.Close()

	if rec3.Code != http.StatusOK || rec3.Header().Get("Content-Encoding") != "" || rec3.Body.String() != wantJS {
		t.Fatalf("expected inflated fallback: status=%d ce=%q body=%q", rec3.Code, rec3.Header().Get("Content-Encoding"), rec3.Body.String())
	}
}

func BenchmarkAuthManagerCachedCookie(b *testing.B) {
	am := newAuthManager([]byte("0123456789abcdef0123456789abcdef"), func() string { return "super-secret" })
	cookieVal := am.expectedCookieValue("super-secret")
	req := httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookieVal})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !am.isAuthenticated(req) {
			b.Fatal("expected authenticated")
		}
	}
}

func TestGzipSkipsDirectLoopbackAndAuthHardCap(t *testing.T) {
	largePayload := strings.Repeat(`{"node":"hk-01","latency":42},`, 40)
	h := withGzip(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("[" + largePayload + "{}]"))
	}))

	// 1. Direct loopback (127.0.0.1 / ::1) skips dynamic gzip to avoid ~300KB flate churn in WebView.
	for _, addr := range []string{"127.0.0.1:54321", "[::1]:54321"} {
		req := httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
		req.RemoteAddr = addr
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("expected direct loopback %s to skip dynamic gzip, got %q", addr, rec.Header().Get("Content-Encoding"))
		}
	}

	// 2. Proxied loopback with X-Forwarded-For still gzips for remote browser clients.
	reqProxied := httptest.NewRequest(http.MethodGet, "/api/glash/overview", nil)
	reqProxied.RemoteAddr = "127.0.0.1:54321"
	reqProxied.Header.Set("X-Forwarded-For", "203.0.113.5")
	reqProxied.Header.Set("Accept-Encoding", "gzip")
	recProxied := httptest.NewRecorder()
	h.ServeHTTP(recProxied, reqProxied)
	if recProxied.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected reverse-proxied client to still receive gzip, got %q", recProxied.Header().Get("Content-Encoding"))
	}

	// 3. authManager enforces hard 4096 cap even when every tracked IP is locked.
	am := newAuthManager([]byte("0123456789abcdef0123456789abcdef"), func() string { return "secret" })
	now := time.Now()
	am.failMu.Lock()
	for i := 0; i < 4096; i++ {
		locked := make([]time.Time, maxLoginFailuresInIP)
		for j := range locked {
			locked[j] = now.Add(-time.Duration(i%100) * time.Millisecond)
		}
		am.fails[fmt.Sprintf("login:10.%d.%d.%d", (i>>16)&0xff, (i>>8)&0xff, i&0xff)] = locked
	}
	am.failMu.Unlock()

	reqExtra := httptest.NewRequest(http.MethodPost, "/api/glash/auth/login", nil)
	reqExtra.RemoteAddr = "198.51.100.99:12345"
	am.recordLoginFailure(reqExtra)
	am.failMu.Lock()
	sz := len(am.fails)
	am.failMu.Unlock()
	if sz > 4096 {
		t.Fatalf("expected authManager.fails capped at <=4096 even when all entries locked, got %d", sz)
	}
}

type mockCloseWriteConn struct {
	net.Conn
	readDeadlineSet  atomic.Int32
	writeDeadlineSet atomic.Int32
	closeWriteCalled atomic.Int32
}

func (c *mockCloseWriteConn) SetReadDeadline(t time.Time) error {
	c.readDeadlineSet.Add(1)
	return c.Conn.SetReadDeadline(t)
}

func (c *mockCloseWriteConn) SetWriteDeadline(t time.Time) error {
	c.writeDeadlineSet.Add(1)
	return c.Conn.SetWriteDeadline(t)
}

func (c *mockCloseWriteConn) CloseWrite() error {
	c.closeWriteCalled.Add(1)
	return nil
}

func TestDeadlineStreamConnUnidirectionalPushAndCloseWrite(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	mock := &mockCloseWriteConn{Conn: c1}
	wrapped := &deadlineStreamConn{Conn: mock}

	// Simulate unidirectional server-push WebSocket: client sends nothing, server pushes multiple frames.
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 64)
		for i := 0; i < 3; i++ {
			n, err := c2.Read(buf)
			if err != nil || n == 0 {
				t.Errorf("peer read failed on frame %d: %v", i, err)
				return
			}
		}
		// Send one frame back so Read() executes on wrapped conn.
		_, _ = c2.Write([]byte("pong"))
	}()

	for i := 0; i < 3; i++ {
		if _, err := wrapped.Write([]byte(`{"up":10,"down":20}`)); err != nil {
			t.Fatalf("wrapped.Write frame %d failed: %v", i, err)
		}
	}
	if mock.writeDeadlineSet.Load() != 3 {
		t.Fatalf("expected Write() to set write deadline on each write, got %d", mock.writeDeadlineSet.Load())
	}

	reply := make([]byte, 16)
	n, err := wrapped.Read(reply)
	if err != nil || string(reply[:n]) != "pong" {
		t.Fatalf("wrapped.Read failed: n=%d err=%v", n, err)
	}
	if mock.readDeadlineSet.Load() != 0 {
		t.Fatalf("Read() must NOT set read deadline on unidirectional server-push WS, got %d calls", mock.readDeadlineSet.Load())
	}

	if err := wrapped.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite failed: %v", err)
	}
	if mock.closeWriteCalled.Load() != 1 {
		t.Fatalf("expected CloseWrite forwarded to underlying conn once, got %d", mock.closeWriteCalled.Load())
	}
	<-done
}

func TestUIHandlerStaticMissing404AndSPAFallback(t *testing.T) {
	ui := newUIHandler()

	// Missing static assets under /flags/, /flags-rect/, /assets/, or with static extensions must return 404.
	missingAssets := []string{
		"/flags/nonexistent-zz.svg",
		"/flags-rect/nonexistent-zz.svg",
		"/assets/does-not-exist.js",
		"/assets/does-not-exist.css",
		"/missing-icon.png",
		"/missing-favicon.ico",
		"/missing-font.woff2",
		"/missing-image.webp",
		"/ui/flags/nonexistent-zz.svg",
	}
	for _, p := range missingAssets {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		ui.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for missing static asset %q, got %d (ct=%q)", p, rec.Code, rec.Header().Get("Content-Type"))
		}
	}

	// SPA routes without asset extensions must still fall back to index.html (200 OK text/html).
	for _, spaRoute := range []string{"/", "/proxies", "/rules", "/settings", "/ui/overview"} {
		req := httptest.NewRequest(http.MethodGet, spaRoute, nil)
		rec := httptest.NewRecorder()
		ui.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("expected 200 text/html SPA fallback for %q, got %d (ct=%q)", spaRoute, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}
