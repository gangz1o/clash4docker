package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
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
