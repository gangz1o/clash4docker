package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/egoist/mygo"
	"github.com/gangz1o/clash4docker/internal/api"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

func TestShouldForwardToGlashAPI(t *testing.T) {
	forwardCases := []string{
		"/healthz",
		"/proxy.pac",
		"/mcp",
		"/api/glash/overview",
		"/api/glash/mihomo/local/traffic",
		"/version",
		"/proxies/PROXY",
		"/connections",
	}
	for _, p := range forwardCases {
		if !shouldForwardToGlashAPI(p) {
			t.Errorf("expected %q to forward to Glash API", p)
		}
	}

	uiCases := []string{
		"/",
		"/ui",
		"/ui/",
		"/ui/proxies",
		"/assets/index.js",
		"/flags/us.svg",
	}
	for _, p := range uiCases {
		if shouldForwardToGlashAPI(p) {
			t.Errorf("expected %q to be served by desktop UI handler", p)
		}
	}
}

func TestDesktopBootAndInfoEndpoints(t *testing.T) {
	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: "127.0.0.1:19999",
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	apiSrv := api.NewServer(svc)
	settingsStore := newDesktopSettingsStore(tmp)
	srv := newDesktopHTTPServer(svc, apiSrv.Handler(), "", newSystemProxyManager(), settingsStore, nil, filepath.Join(tmp, "bin", "mihomo"), filepath.Join(tmp, "config"))

	req := httptest.NewRequest(http.MethodGet, "/desktop/boot?nonce="+srv.bootNonce, nil)
	req.RemoteAddr = "198.51.100.10:12345"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for remote IP, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/desktop/boot?nonce=wrong", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong nonce, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/desktop/boot?nonce="+srv.bootNonce, nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Fatalf("expected 302 -> /, got %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// Even if /ui/api/... is ever requested, it forwards cleanly to the Glash API instead of returning HTML.
	req = httptest.NewRequest(http.MethodGet, "/ui/api/glash/auth/status", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mode":"setup"`) {
		t.Fatalf("expected /ui/api/glash/auth/status JSON, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/desktop/info", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"desktop":true`) {
		t.Fatalf("unexpected /desktop/info response: %d %s", rec.Code, rec.Body.String())
	}

	// Desktop settings endpoint reads and persists updates over loopback.
	req = httptest.NewRequest(http.MethodPut, "/desktop/settings", strings.NewReader(`{"closeToTray":false,"silentStart":true,"theme":"dark","systemProxyBypass":["localhost","*.corp.local"]}`))
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"closeToTray":false`) || !strings.Contains(rec.Body.String(), `"*.corp.local"`) {
		t.Fatalf("unexpected PUT /desktop/settings response: %d %s", rec.Code, rec.Body.String())
	}

	// Reloading from disk preserves saved settings cleanly.
	reloaded := newDesktopSettingsStore(tmp).Get()
	if reloaded.CloseToTray || !reloaded.SilentStart || reloaded.Theme != "dark" || len(reloaded.SystemProxyBypass) != 2 {
		t.Fatalf("reloaded desktop settings mismatch: %+v", reloaded)
	}
}

func TestSeedManagedCoreFromGzipLifecycle(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "bin", "mihomo")

	v1Payload := []byte("#!/bin/sh\necho mihomo-v1\n")
	v1Gz := mustGzipBytes(t, v1Payload)

	// 1. First launch seeds the bundled core.
	seeded, err := seedManagedCoreFromGzip(v1Gz, target)
	if err != nil || !seeded {
		t.Fatalf("expected initial seed to succeed, seeded=%v err=%v", seeded, err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, v1Payload) {
		t.Fatalf("unexpected seeded binary content: %q err=%v", string(got), err)
	}

	// 2. Second launch with identical bundled core is a no-op.
	seeded, err = seedManagedCoreFromGzip(v1Gz, target)
	if err != nil || seeded {
		t.Fatalf("expected repeat launch not to re-seed, seeded=%v err=%v", seeded, err)
	}

	// 3. App upgrade with newer bundled core refreshes an uncustomized binary.
	v2Payload := []byte("#!/bin/sh\necho mihomo-v2\n")
	v2Gz := mustGzipBytes(t, v2Payload)
	seeded, err = seedManagedCoreFromGzip(v2Gz, target)
	if err != nil || !seeded {
		t.Fatalf("expected app upgrade to refresh uncustomized core, seeded=%v err=%v", seeded, err)
	}
	got, _ = os.ReadFile(target)
	if !bytes.Equal(got, v2Payload) {
		t.Fatalf("expected v2 payload after refresh, got %q", string(got))
	}

	// 4. If user upgrades core in-panel (custom content), subsequent app upgrade must NOT overwrite it.
	customPayload := []byte("#!/bin/sh\necho user-smart-core\n")
	if err := os.WriteFile(target, customPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	v3Gz := mustGzipBytes(t, []byte("#!/bin/sh\necho mihomo-v3\n"))
	seeded, err = seedManagedCoreFromGzip(v3Gz, target)
	if err != nil || seeded {
		t.Fatalf("expected customized core to be preserved, seeded=%v err=%v", seeded, err)
	}
	got, _ = os.ReadFile(target)
	if !bytes.Equal(got, customPayload) {
		t.Fatalf("customized core was overwritten: got %q", string(got))
	}
}

func TestPrepareMihomoBinarySidecarSeed(t *testing.T) {
	tmp := t.TempDir()
	resDir := filepath.Join(tmp, "res")
	userDir := filepath.Join(tmp, "user")
	_ = os.MkdirAll(resDir, 0o755)

	bundled := filepath.Join(resDir, "mihomo")
	if err := os.WriteFile(bundled, []byte("#!/bin/sh\necho sidecar\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok, src := prepareMihomoBinary("", resDir, userDir)
	expectedManaged := filepath.Join(userDir, "bin", "mihomo")
	if !ok || got != expectedManaged || src != "resources" {
		t.Fatalf("expected seeded managed path %q (source=resources), got %q (ok=%v, source=%s)", expectedManaged, got, ok, src)
	}
}

func TestFormatMenuBarTrafficAndGroups(t *testing.T) {
	if s := formatMenuBarTraffic(512, 256); s != "" {
		t.Fatalf("expected idle traffic to render empty, got %q", s)
	}
	if s := formatMenuBarTraffic(2*1024*1024, 64*1024); s != " ↓2.0M ↑64K" {
		t.Fatalf("unexpected formatted traffic: %q", s)
	}

	groups := extractSelectorGroups(map[string]mihomo.ProxyInfo{
		"GLOBAL": {Name: "GLOBAL", Type: "Selector", Now: "PROXY", All: []string{"PROXY", "DIRECT"}},
		"PROXY":  {Name: "PROXY", Type: "Selector", Now: "HK-01", All: []string{"HK-01", "JP-01"}},
		"Auto":   {Name: "Auto", Type: "URLTest", Now: "HK-01", All: []string{"HK-01", "JP-01"}},
		"AI":     {Name: "AI", Type: "Selector", Now: "US-01", All: []string{"US-01"}},
	})
	if len(groups) != 3 {
		t.Fatalf("expected 3 selector groups, got %d", len(groups))
	}
	if groups[0].Name != "PROXY" || groups[1].Name != "AI" || groups[2].Name != "GLOBAL" {
		t.Fatalf("unexpected group ordering: %+v", groups)
	}
}

func TestDesktopChromeAndFlyoutHelpers(t *testing.T) {
	script := desktopChromePreloadScript(false)
	if !strings.Contains(script, "__GLASH_DESKTOP__") || !strings.Contains(script, "contextmenu") {
		t.Fatalf("expected desktop chrome script to install marker and contextmenu guard")
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		css := buildDesktopChromeCSS(goos)
		if !strings.Contains(css, "scrollbar-width: none") || !strings.Contains(css, "::-webkit-scrollbar") {
			t.Fatalf("expected %s CSS to preserve hidden scrollbars", goos)
		}
		if strings.Contains(css, "*, *::before, *::after") {
			t.Fatalf("expected %s CSS not to use redundant pseudo-element wildcard scrollbar selector", goos)
		}
		if strings.Contains(css, "body::after") {
			t.Fatalf("expected %s CSS not to contain dead body::after rule", goos)
		}
		if !strings.Contains(css, ".workspace-topbar {\n  --app-region: drag;") {
			t.Fatalf("expected %s CSS to configure --app-region: drag on .workspace-topbar", goos)
		}
		if strings.Contains(css, ".icon-rail,\n.workspace-topbar") || strings.Contains(css, ".workspace-topbar,\n.icon-rail") {
			t.Fatalf("expected %s CSS not to share drag rule with .icon-rail", goos)
		}
		// Inspect every CSS rule block (stripping comments) to guarantee .icon-rail never receives --app-region: drag.
		for _, block := range strings.Split(stripCSSComments(css), "}") {
			parts := strings.SplitN(block, "{", 2)
			if len(parts) != 2 {
				continue
			}
			sel, decl := parts[0], parts[1]
			if strings.Contains(sel, ".icon-rail") && strings.Contains(decl, "app-region: drag") {
				t.Fatalf("expected %s CSS not to put --app-region: drag on .icon-rail; got selector %q", goos, strings.TrimSpace(sel))
			}
		}
	}
	if !strings.Contains(buildDesktopChromeCSS("windows"), "--mygo-titlebar-inset-right") {
		t.Fatalf("expected windows CSS to clear right caption buttons via --mygo-titlebar-inset-right")
	}
	if !strings.Contains(buildDesktopChromeCSS("linux"), "--mygo-titlebar-inset-left") {
		t.Fatalf("expected linux CSS to support dynamic left/right GTK titlebar insets")
	}
	if got := formatRateWithUnit(1536 * 1024); got != "1.5 MB/s" {
		t.Fatalf("unexpected formatted rate: %q", got)
	}
	if idx := modeToIndex("global"); idx != 1 || indexToMode(idx) != "global" {
		t.Fatalf("mode index roundtrip failed")
	}
}

func TestDesktopSettingsCSRFProtection(t *testing.T) {
	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: "127.0.0.1:19998",
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	var callbackCount atomic.Int32
	settingsStore := newDesktopSettingsStore(tmp)
	srv := newDesktopHTTPServer(
		svc,
		api.NewServer(svc).Handler(),
		"",
		newSystemProxyManager(),
		settingsStore,
		func(DesktopSettings) { callbackCount.Add(1) },
		filepath.Join(tmp, "bin", "mihomo"),
		filepath.Join(tmp, "config"),
	)

	const validBody = `{"closeToTray":false,"theme":"dark","systemProxyBypass":["localhost","*.internal"]}`

	// 1. Foreign / invalid Origin headers must be rejected with 403.
	badOrigins := []struct {
		name    string
		method  string
		host    string
		origins []string
	}{
		{"https foreign origin on PUT", http.MethodPut, "127.0.0.1:19095", []string{"https://evil.example"}},
		{"http foreign origin on POST", http.MethodPost, "127.0.0.1:19095", []string{"http://evil.example"}},
		{"null origin on PUT", http.MethodPut, "127.0.0.1:19095", []string{"null"}},
		{"mismatched loopback port", http.MethodPut, "127.0.0.1:19095", []string{"http://127.0.0.1:9999"}},
		{"mismatched loopback host", http.MethodPost, "127.0.0.1:19095", []string{"http://localhost:19095"}},
		{"multiple origin headers", http.MethodPut, "127.0.0.1:19095", []string{"http://127.0.0.1:19095", "https://evil.example"}},
		{"origin with path", http.MethodPut, "127.0.0.1:19095", []string{"http://127.0.0.1:19095/evil"}},
	}
	for _, tc := range badOrigins {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+"/desktop/settings", strings.NewReader(validBody))
			req.RemoteAddr = "127.0.0.1:51234"
			req.Host = tc.host
			req.Header.Set("Content-Type", "application/json")
			for _, orig := range tc.origins {
				req.Header.Add("Origin", orig)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for %s, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}

	// 2. Missing or non-JSON Content-Type must be rejected with 415 on both PUT and POST.
	badContentTypes := []struct {
		method string
		ct     string
	}{
		{http.MethodPut, ""},
		{http.MethodPost, ""},
		{http.MethodPut, "text/plain"},
		{http.MethodPost, "application/x-www-form-urlencoded"},
		{http.MethodPost, "multipart/form-data; boundary=abc"},
	}
	for _, tc := range badContentTypes {
		req := httptest.NewRequest(tc.method, "http://127.0.0.1:19095/desktop/settings", strings.NewReader(validBody))
		req.RemoteAddr = "127.0.0.1:51234"
		req.Host = "127.0.0.1:19095"
		if tc.ct != "" {
			req.Header.Set("Content-Type", tc.ct)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("expected 415 for %s Content-Type=%q, got %d (%s)", tc.method, tc.ct, rec.Code, rec.Body.String())
		}
	}

	// 3. Non-loopback RemoteAddr must be rejected with 403 even with valid headers.
	remoteReq := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:19095/desktop/settings", strings.NewReader(validBody))
	remoteReq.RemoteAddr = "203.0.113.5:51234"
	remoteReq.Host = "127.0.0.1:19095"
	remoteReq.Header.Set("Content-Type", "application/json")
	remoteRec := httptest.NewRecorder()
	srv.ServeHTTP(remoteRec, remoteReq)
	if remoteRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback IP, got %d", remoteRec.Code)
	}

	// 4. Invalid JSON body with valid loopback + application/json -> 400.
	badJSONReq := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:19095/desktop/settings", strings.NewReader(`{"theme":`))
	badJSONReq.RemoteAddr = "127.0.0.1:51234"
	badJSONReq.Host = "127.0.0.1:19095"
	badJSONReq.Header.Set("Content-Type", "application/json")
	badJSONRec := httptest.NewRecorder()
	srv.ServeHTTP(badJSONRec, badJSONReq)
	if badJSONRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", badJSONRec.Code)
	}
	if callbackCount.Load() != 0 {
		t.Fatalf("expected rejected requests not to invoke onSettings, got %d", callbackCount.Load())
	}

	// 5. Valid loopback JSON requests (no Origin, matching IPv4 Origin, matching IPv6 Origin, charset param) -> 200.
	validCases := []struct {
		name   string
		method string
		remote string
		host   string
		origin string
		ct     string
		body   string
	}{
		{"PUT loopback without Origin", http.MethodPut, "127.0.0.1:51234", "127.0.0.1:19095", "", "application/json", validBody},
		{"POST matching IPv4 Origin with charset", http.MethodPost, "127.0.0.1:51235", "127.0.0.1:19095", "http://127.0.0.1:19095", "application/json; charset=utf-8", `{"closeToTray":true,"theme":"light"}`},
		{"PUT matching IPv6 Origin", http.MethodPut, "[::1]:51236", "[::1]:19095", "http://[::1]:19095", "application/json", `{"closeToTray":false,"theme":"dark"}`},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+"/desktop/settings", strings.NewReader(tc.body))
			req.RemoteAddr = tc.remote
			req.Host = tc.host
			req.Header.Set("Content-Type", tc.ct)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for %s, got %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
	if got := callbackCount.Load(); got != int32(len(validCases)) {
		t.Fatalf("expected onSettings called %d times, got %d", len(validCases), got)
	}
}

func TestRuntimeMonitorSnapshotDeepCopyAndUnsubscribeRace(t *testing.T) {
	mon := newRuntimeMonitor(nil, "", nil)
	if mon.httpClient.Transport != netutil.LoopbackTransport() {
		t.Fatalf("expected runtimeMonitor httpClient to use netutil.LoopbackTransport()")
	}
	if mon.streamClient.Transport != netutil.LoopbackTransport() {
		t.Fatalf("expected runtimeMonitor streamClient to use netutil.LoopbackTransport()")
	}

	mon.mu.Lock()
	mon.snap = traySnapshot{
		Running:       true,
		Initialized:   true,
		Mode:          "rule",
		ActiveProfile: "work",
		SelectorGroups: []trayGroup{
			{Name: "PROXY", Now: "HK-01", All: []string{"HK-01", "JP-01", "US-01"}},
			{Name: "AI", Now: "US-01", All: []string{"US-01", "SG-01"}},
		},
	}
	mon.mu.Unlock()

	// Mutating a returned Snapshot must never mutate internal monitor state.
	snap1 := mon.Snapshot()
	snap1.SelectorGroups[0].Now = "CORRUPTED"
	snap1.SelectorGroups[0].All[0] = "CORRUPTED"
	snap1.SelectorGroups = append(snap1.SelectorGroups, trayGroup{Name: "ROGUE"})

	snap2 := mon.Snapshot()
	if len(snap2.SelectorGroups) != 2 || snap2.SelectorGroups[0].Now != "HK-01" || snap2.SelectorGroups[0].All[0] != "HK-01" {
		t.Fatalf("Snapshot() did not return a deep copy: %+v", snap2.SelectorGroups)
	}

	// Verify OnSnapshot and OnTraffic unsubscribe cleanly and idempotently.
	var snapCount, trafficCount atomic.Int64
	offSnap := mon.OnSnapshot(func(s traySnapshot) {
		snapCount.Add(1)
		if len(s.SelectorGroups) > 0 && len(s.SelectorGroups[0].All) > 0 {
			s.SelectorGroups[0].All[0] = "SUBSCRIBER-MUTATION"
		}
	})
	offTraffic := mon.OnTraffic(func(down, up int64) {
		trafficCount.Add(1)
	})

	mon.SetCoreDownloading(true)
	mon.publishTraffic(2048, 1024)
	if snapCount.Load() != 1 || trafficCount.Load() != 1 {
		t.Fatalf("expected 1 snapshot & 1 traffic notification, got snap=%d traffic=%d", snapCount.Load(), trafficCount.Load())
	}
	if got := mon.Snapshot().SelectorGroups[0].All[0]; got != "HK-01" {
		t.Fatalf("subscriber mutation leaked into monitor snapshot: %q", got)
	}

	offSnap()
	offSnap() // idempotent
	offTraffic()
	offTraffic() // idempotent
	mon.SetCoreDownloading(false)
	mon.publishTraffic(4096, 2048)
	if snapCount.Load() != 1 || trafficCount.Load() != 1 {
		t.Fatalf("unsubscribed callbacks still fired: snap=%d traffic=%d", snapCount.Load(), trafficCount.Load())
	}

	// High-concurrency -race stress: writers mutate groups/downloading/traffic while readers
	// and dynamic subscribers aggressively mutate their returned Snapshot() copies.
	var wg sync.WaitGroup
	nodes := []string{"HK-01", "JP-01", "US-01"}
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 150; i++ {
				mon.updateGroupNow("PROXY", nodes[(i+id)%len(nodes)], "")
				mon.SetCoreDownloading(i%2 == 0)
				mon.publishTraffic(int64(i*1024), int64(i*512))
			}
		}(w)
	}
	for r := 0; r < 6; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				s := mon.Snapshot()
				for gi := range s.SelectorGroups {
					s.SelectorGroups[gi].Now = "MUTATED"
					for ni := range s.SelectorGroups[gi].All {
						s.SelectorGroups[gi].All[ni] = "MUTATED"
					}
				}
				_, _ = mon.LastTraffic()
			}
		}()
	}
	for s := 0; s < 4; s++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 80; i++ {
				off := mon.OnSnapshot(func(cp traySnapshot) {
					if len(cp.SelectorGroups) > 0 && len(cp.SelectorGroups[0].All) > 0 {
						cp.SelectorGroups[0].All[0] = "SUB-RACE"
					}
				})
				_ = mon.Snapshot()
				off()
			}
		}()
	}
	wg.Wait()

	final := mon.Snapshot()
	if len(final.SelectorGroups) != 2 || final.SelectorGroups[0].All[0] != "HK-01" {
		t.Fatalf("monitor internal state corrupted after concurrent stress: %+v", final.SelectorGroups)
	}
}

func TestRuntimeMonitorProbeGroupDelaysThrottleAndCancel(t *testing.T) {
	var inFlight, maxInFlight atomic.Int32
	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/delay") {
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer inFlight.Add(-1)
			select {
			case <-r.Context().Done():
				return
			case <-time.After(15 * time.Millisecond):
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]int{"delay": 42})
			return
		}
		if r.URL.Path == "/configs" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"mode":"global"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockCtl.Close()

	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: mockCtl.Listener.Addr().String(),
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	mon := newRuntimeMonitor(svc, "", nil)
	if mode := mon.fetchMihomoMode(context.Background()); mode != "global" {
		t.Fatalf("expected fetchMihomoMode=global via LoopbackTransport, got %q", mode)
	}

	nodes := make([]string, 14)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("NODE-%02d", i)
	}
	mon.mu.Lock()
	mon.snap.SelectorGroups = []trayGroup{{Name: "PROXY", Now: nodes[0], All: nodes}}
	mon.mu.Unlock()

	var batchCalls atomic.Int32
	var lastBatch map[string]int
	var batchMu sync.Mutex
	ok := mon.ProbeGroupDelays(context.Background(), "PROXY", func(delays map[string]int) {
		batchCalls.Add(1)
		// Mutate callback copy to verify isolation under -race.
		delays["MUTATED"] = 999
		batchMu.Lock()
		lastBatch = delays
		batchMu.Unlock()
	})
	if !ok {
		t.Fatalf("expected ProbeGroupDelays to execute")
	}
	if mon.IsProbing() {
		t.Fatalf("expected IsProbing() to be false after completion")
	}
	if maxInFlight.Load() > probeConcurrency {
		t.Fatalf("expected max concurrency <= %d, got %d", probeConcurrency, maxInFlight.Load())
	}
	if got := batchCalls.Load(); got < 1 || got >= int32(len(nodes)) {
		t.Fatalf("expected throttled batch callbacks (1..%d), got %d", len(nodes)-1, got)
	}
	ds := mon.DelaySnapshot()
	if _, leaked := ds["MUTATED"]; leaked {
		t.Fatalf("callback mutation leaked into DelaySnapshot()")
	}
	for _, n := range nodes {
		if ds[n] != 42 {
			t.Fatalf("expected node %s delay=42, got %d", n, ds[n])
		}
	}
	batchMu.Lock()
	if len(lastBatch) < len(nodes) {
		t.Fatalf("expected guaranteed final flush containing all %d nodes, got %d", len(nodes), len(lastBatch))
	}
	batchMu.Unlock()

	// Context cancellation stops probe cleanly without invoking final flush.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	var cancelledBatches atomic.Int32
	if !mon.ProbeGroupDelays(cancelCtx, "PROXY", func(map[string]int) { cancelledBatches.Add(1) }) {
		t.Fatalf("expected ProbeGroupDelays with cancelled ctx to run and exit cleanly")
	}
	if cancelledBatches.Load() != 0 {
		t.Fatalf("expected 0 batches for pre-cancelled ctx, got %d", cancelledBatches.Load())
	}
}

func TestFlyoutSignalEqualityAndBuilders(t *testing.T) {
	f := newDesktopFlyout(nil, nil, nil)
	f.groupNames.Set([]string{"PROXY", "AI"})
	f.groupNames.Set([]string{"PROXY", "AI"}) // equal slice handled by slices.Equal without panic
	if got := f.groupNames.Peek(); len(got) != 2 || got[0] != "PROXY" {
		t.Fatalf("unexpected groupNames signal: %+v", got)
	}

	groups := []trayGroup{{Name: "PROXY", Now: "HK-01", All: []string{"HK-01", "JP-01"}}}
	rows := buildNodeRows(groups, "PROXY", map[string]int{"HK-01": 35, "JP-01": -1})
	if len(rows) != 2 || !rows[0].Selected || rows[0].DelayMs != 35 || rows[1].Selected || rows[1].DelayMs != -1 {
		t.Fatalf("unexpected buildNodeRows output: %+v", rows)
	}
	f.nodeRows.Set(rows)
	f.nodeRows.Set(append([]flyoutNodeRow(nil), rows...)) // equal slice handled by slices.Equal
	if got := f.nodeRows.Peek(); len(got) != 2 || got[0].Name != "HK-01" {
		t.Fatalf("unexpected nodeRows signal: %+v", got)
	}

	hdr := buildFlyoutHeaderState(traySnapshot{
		Running:       true,
		Initialized:   true,
		MihomoExists:  true,
		ActiveProfile: "MyProfile",
		Ports:         app.EffectivePorts{Mixed: 7890},
	}, true, true)
	if hdr.Badge != "运行中" || !strings.Contains(hdr.Sub, "7890") || !strings.Contains(hdr.SysProxySub, "127.0.0.1:7890") {
		t.Fatalf("unexpected flyout header state: %+v", hdr)
	}
}

func stripCSSComments(css string) string {
	var out strings.Builder
	for len(css) > 0 {
		start := strings.Index(css, "/*")
		if start < 0 {
			out.WriteString(css)
			break
		}
		out.WriteString(css[:start])
		end := strings.Index(css[start+2:], "*/")
		if end < 0 {
			break
		}
		css = css[start+2+end+2:]
	}
	return out.String()
}

func mustGzipBytes(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// trackingFS counts Open() calls and bytes read on tracked paths so tests can prove repeat launches
// compare the 64-byte .sha256 stamp without opening or reading any bytes from mihomo.gz.
type trackingFS struct {
	fs.FS
	mu    sync.Mutex
	opens map[string]int
	reads map[string]int64
}

type trackingFile struct {
	fs.File
	parent *trackingFS
	name   string
}

func (tf *trackingFile) Read(p []byte) (int, error) {
	n, err := tf.File.Read(p)
	if n > 0 {
		tf.parent.mu.Lock()
		if tf.parent.reads == nil {
			tf.parent.reads = map[string]int64{}
		}
		tf.parent.reads[tf.name] += int64(n)
		tf.parent.mu.Unlock()
	}
	return n, err
}

func (tfs *trackingFS) Stat(name string) (fs.FileInfo, error) {
	return fs.Stat(tfs.FS, name)
}

func (tfs *trackingFS) Open(name string) (fs.File, error) {
	tfs.mu.Lock()
	if tfs.opens == nil {
		tfs.opens = map[string]int{}
	}
	tfs.opens[name]++
	tfs.mu.Unlock()
	f, err := tfs.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return &trackingFile{File: f, parent: tfs, name: name}, nil
}

func (tfs *trackingFS) openCount(name string) int {
	tfs.mu.Lock()
	defer tfs.mu.Unlock()
	return tfs.opens[name]
}

func (tfs *trackingFS) bytesRead(name string) int64 {
	tfs.mu.Lock()
	defer tfs.mu.Unlock()
	return tfs.reads[name]
}

func TestSeedManagedCoreFromEmbeddedFSStreamingAndStamp(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "bin", "mihomo")

	v1Payload := []byte("#!/bin/sh\necho mihomo-stream-v1\n")
	v1Gz := mustGzipBytes(t, v1Payload)
	v1SHA := sha256Hex(v1Gz)

	// 1. With .sha256 stamp present: first launch extracts by streaming (1 open of archive).
	tfs := &trackingFS{
		FS: fstest.MapFS{
			embeddedCoreArchivePath: {Data: v1Gz, Mode: 0o644},
			embeddedCoreSHA256Path:  {Data: []byte(v1SHA + "  mihomo.gz\n"), Mode: 0o644},
		},
	}
	present, seeded, err := seedManagedCoreFromEmbeddedFS(tfs, embeddedCoreArchivePath, embeddedCoreSHA256Path, target)
	if err != nil || !present || !seeded {
		t.Fatalf("expected first streaming seed to succeed, present=%v seeded=%v err=%v", present, seeded, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, v1Payload) {
		t.Fatalf("unexpected extracted payload: %q err=%v", string(got), err)
	}
	if opens := tfs.openCount(embeddedCoreArchivePath); opens != 1 {
		t.Fatalf("expected archive opened exactly once on first launch with stamp, got %d", opens)
	}
	readsAfterFirst := tfs.bytesRead(embeddedCoreArchivePath)

	// 2. Repeat launch with matching .sha256 stamp must NOT open or read the archive at all (0 opens, 0 bytes).
	present, seeded, err = seedManagedCoreFromEmbeddedFS(tfs, embeddedCoreArchivePath, embeddedCoreSHA256Path, target)
	if err != nil || !present || seeded {
		t.Fatalf("expected repeat launch no-op, present=%v seeded=%v err=%v", present, seeded, err)
	}
	if opens := tfs.openCount(embeddedCoreArchivePath); opens != 1 {
		t.Fatalf("repeat launch with valid .sha256 stamp should not re-open archive; opens=%d", opens)
	}
	if reads := tfs.bytesRead(embeddedCoreArchivePath); reads != readsAfterFirst {
		t.Fatalf("repeat launch with valid .sha256 stamp should read 0 extra bytes; before=%d after=%d", readsAfterFirst, reads)
	}

	// 3. Fallback when .sha256 stamp is absent: streams archive for hash and upgrades uncustomized core.
	v2Payload := []byte("#!/bin/sh\necho mihomo-stream-v2\n")
	v2Gz := mustGzipBytes(t, v2Payload)
	tfsNoStamp := &trackingFS{
		FS: fstest.MapFS{
			embeddedCoreArchivePath: {Data: v2Gz, Mode: 0o644},
		},
	}
	present, seeded, err = seedManagedCoreFromEmbeddedFS(tfsNoStamp, embeddedCoreArchivePath, embeddedCoreSHA256Path, target)
	if err != nil || !present || !seeded {
		t.Fatalf("expected streaming fallback without .sha256 to upgrade uncustomized core, present=%v seeded=%v err=%v", present, seeded, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, v2Payload) {
		t.Fatalf("expected v2 payload after fallback upgrade, got %q err=%v", string(got), err)
	}
	// Repeat without stamp streams once for hash check and skips extraction.
	present, seeded, err = seedManagedCoreFromEmbeddedFS(tfsNoStamp, embeddedCoreArchivePath, embeddedCoreSHA256Path, target)
	if err != nil || !present || seeded {
		t.Fatalf("expected repeat fallback launch no-op, present=%v seeded=%v err=%v", present, seeded, err)
	}
	if opens := tfsNoStamp.openCount(embeddedCoreArchivePath); opens != 3 {
		t.Fatalf("expected 2 opens for initial hash+extract + 1 open for repeat hash check = 3, got %d", opens)
	}

	// 4. Missing archive reports present=false cleanly.
	present, seeded, err = seedManagedCoreFromEmbeddedFS(fstest.MapFS{}, embeddedCoreArchivePath, embeddedCoreSHA256Path, target)
	if err != nil || present || seeded {
		t.Fatalf("expected missing archive to report present=false, got present=%v seeded=%v err=%v", present, seeded, err)
	}
}

func TestDefaultDesktopSettingsShowMenuBarSpeedOff(t *testing.T) {
	cfg := defaultDesktopSettings()
	if cfg.ShowMenuBarSpeed {
		t.Fatalf("expected ShowMenuBarSpeed default to be false on all platforms")
	}
	if !cfg.CloseToTray {
		t.Fatalf("expected CloseToTray default to remain true")
	}
}

func TestRuntimeMonitorZeroSpinWhenStoppedAndBackoff(t *testing.T) {
	var trafficHits atomic.Int32
	mockCtl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/traffic" {
			trafficHits.Add(1)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockCtl.Close()

	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: mockCtl.Listener.Addr().String(),
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	var isRunningChecks atomic.Int32
	var coreRunning atomic.Bool
	mon := newRuntimeMonitor(svc, "", nil)
	mon.trafficBackoffs = []time.Duration{
		20 * time.Millisecond,
		40 * time.Millisecond,
		80 * time.Millisecond,
		150 * time.Millisecond,
		300 * time.Millisecond,
	}
	mon.isRunningFn = func() bool {
		isRunningChecks.Add(1)
		return coreRunning.Load()
	}

	// Verify exponential backoff curve matches 2s -> 4s -> 8s -> 15s -> 30s by default.
	defaultMon := newRuntimeMonitor(nil, "", nil)
	wantBackoffs := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second, 30 * time.Second, 30 * time.Second}
	for i, want := range wantBackoffs {
		if got := defaultMon.trafficBackoff(i + 1); got != want {
			t.Fatalf("trafficBackoff(%d) = %v, want %v", i+1, got, want)
		}
	}

	mon.SetSpeedDemand(true)
	mon.Start(context.Background())
	defer mon.Stop()

	// While Mihomo is stopped, runTrafficStream must block on streamWakeCh (zero 1.5s spin).
	time.Sleep(120 * time.Millisecond)
	if hits := trafficHits.Load(); hits != 0 {
		t.Fatalf("expected 0 /traffic calls when core is stopped, got %d", hits)
	}
	if checks := isRunningChecks.Load(); checks > 2 {
		t.Fatalf("expected runTrafficStream to park without spinning while stopped; isRunning checks=%d", checks)
	}

	// Transitioning core to running wakes stream immediately and backs off exponentially on 503.
	coreRunning.Store(true)
	mon.onCoreStateChanged(true)
	time.Sleep(110 * time.Millisecond)
	hits := trafficHits.Load()
	// With 20ms, 40ms, 80ms backoff: 1st at ~0ms, 2nd at ~20ms, 3rd at ~60ms, 4th at ~140ms -> expect 2..4 hits, never a tight spin.
	if hits < 2 || hits > 4 {
		t.Fatalf("expected exponential backoff (2..4 hits in 110ms), got %d", hits)
	}

	// Transitioning core back to stopped cancels stream and returns to zero-spin park.
	coreRunning.Store(false)
	mon.onCoreStateChanged(false)
	time.Sleep(25 * time.Millisecond)
	hitsAfterStop := trafficHits.Load()
	checksAfterStop := isRunningChecks.Load()
	time.Sleep(100 * time.Millisecond)
	if trafficHits.Load() != hitsAfterStop {
		t.Fatalf("expected no further /traffic calls after stop")
	}
	if delta := isRunningChecks.Load() - checksAfterStop; delta > 1 {
		t.Fatalf("expected zero-spin park after core stop; extra checks=%d", delta)
	}
}

func TestRuntimeMonitorLiteStatusCoalescedRefreshAndDiff(t *testing.T) {
	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: "127.0.0.1:19997",
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	mon := newRuntimeMonitor(svc, filepath.Join(tmp, "bin", "mihomo"), nil)
	var notifications atomic.Int32
	off := mon.OnSnapshot(func(traySnapshot) {
		notifications.Add(1)
	})
	defer off()

	mon.Start(context.Background())

	// First RefreshNow populates ports from GetLiteStatus() (diff against zero-value initial ports -> 1 notify).
	mon.RefreshNow(context.Background())
	snap := mon.Snapshot()
	if snap.Ports.Mixed == 0 && snap.Ports.HTTP == 0 {
		t.Fatalf("expected GetLiteStatus() default ports to be populated, got %+v", snap.Ports)
	}
	if got := notifications.Load(); got != 1 {
		t.Fatalf("expected 1 snapshot notification on initial change, got %d", got)
	}

	// Burst of concurrent RefreshNow + RequestRefresh with unchanged state must coalesce cleanly and emit 0 notifications.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		mon.RequestRefresh()
		wg.Add(1)
		go func() {
			defer wg.Done()
			mon.RefreshNow(context.Background())
		}()
	}
	wg.Wait()
	if got := notifications.Load(); got != 1 {
		t.Fatalf("expected snapshot diff to suppress unchanged notifications, got %d", got)
	}

	// With activeDemand == false, idle poller stays parked (zero periodic notifications).
	time.Sleep(80 * time.Millisecond)
	if got := notifications.Load(); got != 1 {
		t.Fatalf("expected zero idle notifications when activeDemand=false, got %d", got)
	}

	mon.Stop()
}

func TestRuntimeMonitorDelaysPruneProfileClearAndCap(t *testing.T) {
	mon := newRuntimeMonitor(nil, "", nil)

	// 1. Hard cap of 512 entries must never be exceeded.
	for i := 0; i < 700; i++ {
		mon.recordDelay(fmt.Sprintf("NODE-%04d", i), 20+i)
	}
	if n := len(mon.DelaySnapshot()); n != maxTrackedDelays {
		t.Fatalf("expected delays capped at %d, got %d", maxTrackedDelays, n)
	}

	// 2. Updating an existing node keeps size <= 512 and preserves the updated value.
	mon.recordDelay("KEEP-01", 35)
	mon.recordDelay("KEEP-02", 88)
	mon.recordDelay("STALE-99", 120)
	if n := len(mon.DelaySnapshot()); n > maxTrackedDelays {
		t.Fatalf("expected delays <= %d after updates, got %d", maxTrackedDelays, n)
	}

	// 3. Pruning removes every node absent from current SelectorGroups.
	mon.pruneDelays([]trayGroup{
		{Name: "PROXY", Now: "KEEP-01", All: []string{"KEEP-01", "KEEP-02"}},
	})
	ds := mon.DelaySnapshot()
	if len(ds) != 2 || ds["KEEP-01"] != 35 || ds["KEEP-02"] != 88 {
		t.Fatalf("expected only KEEP-01 & KEEP-02 after prune, got %+v", ds)
	}
	if _, ok := ds["STALE-99"]; ok {
		t.Fatalf("expected STALE-99 to be pruned")
	}

	// 4. Profile switch clears delays completely.
	mon.clearDelays()
	if n := len(mon.DelaySnapshot()); n != 0 {
		t.Fatalf("expected clearDelays to empty map, got %d entries", n)
	}
}

func TestPowerPauseResumeAndTrayBatteryIdleThrottling(t *testing.T) {
	tmp := t.TempDir()
	svc, err := app.NewService(app.Options{
		ConfigDir:   filepath.Join(tmp, "config"),
		GeodataDir:  filepath.Join(tmp, "geodata"),
		HooksDir:    filepath.Join(tmp, "hooks.d"),
		MihomoBin:   filepath.Join(tmp, "bin", "mihomo"),
		PIDFile:     filepath.Join(tmp, "mihomo.pid"),
		InternalCtl: "127.0.0.1:19996",
	}, "test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer svc.Shutdown()

	mon := newRuntimeMonitor(svc, "", nil)
	mon.Start(context.Background())
	defer mon.Stop()

	var nowMu sync.Mutex
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	getNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	var onBattery atomic.Bool
	var idleDur atomic.Int64
	var titles []string
	var titleMu sync.Mutex
	titleCount := func() int {
		titleMu.Lock()
		defer titleMu.Unlock()
		return len(titles)
	}
	lastTitle := func() string {
		titleMu.Lock()
		defer titleMu.Unlock()
		if len(titles) == 0 {
			return ""
		}
		return titles[len(titles)-1]
	}

	waitCond := func(desc string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", desc)
	}

	// Prove handleTraffic never blocks on mygo.Power queries even when the power probe stalls.
	blockProbe := make(chan struct{})
	probeStarted := make(chan struct{}, 1)
	dt := &desktopTray{
		monitor: mon,
		nowFn:   getNow,
		batteryFn: func() bool {
			select {
			case probeStarted <- struct{}{}:
			default:
			}
			<-blockProbe
			return onBattery.Load()
		},
		idleFn: func() time.Duration { return time.Duration(idleDur.Load()) },
		titleFn: func(title string) {
			titleMu.Lock()
			titles = append(titles, title)
			titleMu.Unlock()
		},
	}
	dt.showSpeed.Store(true)

	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()
	d := &desktopApp{
		svc:       svc,
		monitor:   mon,
		tray:      dt,
		appCtx:    appCtx,
		appCancel: appCancel,
	}

	// First frame triggers async power sampling without blocking the caller even while probe is blocked.
	start := time.Now()
	dt.handleTraffic(10*1024, 2*1024)
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("handleTraffic blocked on power probe (%v)", elapsed)
	}
	select {
	case <-probeStarted:
	case <-time.After(300 * time.Millisecond):
		t.Fatalf("expected async power probe to start")
	}
	close(blockProbe)
	waitCond("initial async power sample completion", func() bool {
		return !dt.powerSampling.Load()
	})

	// On AC power: 1Hz updates pass through.
	advance(time.Second)
	dt.handleTraffic(20*1024, 4*1024)
	if got := titleCount(); got != 2 {
		t.Fatalf("expected 2 AC menu-bar title updates at 1s interval, got %d", got)
	}

	// Switch to battery (advance past battery cache TTL) -> async refresh picks up battery, then throttles to 3s!
	onBattery.Store(true)
	advance(menuBarBatteryCacheTTL + time.Second)
	dt.handleTraffic(30*1024, 6*1024) // triggers async battery sample + updates title (count=3)
	waitCond("cached onBattery=true", func() bool {
		dt.mu.RLock()
		defer dt.mu.RUnlock()
		return dt.cachedOnBattery && !dt.powerSampling.Load()
	})
	advance(time.Second)
	dt.handleTraffic(40*1024, 8*1024) // throttled (1s < 3s)
	advance(time.Second)
	dt.handleTraffic(50*1024, 10*1024) // throttled (2s < 3s)
	advance(time.Second)
	dt.handleTraffic(60*1024, 12*1024) // applied (3s >= 3s, count=4)
	if got := titleCount(); got != 4 {
		t.Fatalf("expected battery throttling to allow only 2 updates across 3s (total 4), got %d", got)
	}

	// System idle >= 2m pauses menu-bar speed and clears title once async idle sample refreshes.
	idleDur.Store(int64(menuBarIdlePauseThreshold + time.Second))
	advance(menuBarIdleSampleInterval + time.Second)
	dt.handleTraffic(70*1024, 14*1024) // triggers async idle sample
	waitCond("cached idle >= threshold", func() bool {
		dt.mu.RLock()
		defer dt.mu.RUnlock()
		return dt.cachedIdle >= menuBarIdlePauseThreshold && !dt.powerSampling.Load()
	})
	advance(time.Second)
	dt.handleTraffic(80*1024, 16*1024)
	if got := lastTitle(); got != "" {
		t.Fatalf("expected idle pause to clear menu-bar title, got %q", got)
	}
	idleDur.Store(0)
	advance(menuBarIdleSampleInterval + time.Second)

	// Nested screen lock + suspend -> resume (still locked) -> unlock-screen.
	// svc.SetPowerSaveMode runs asynchronously off the UI main thread and converges cleanly.
	d.onPowerEvent("lock-screen")
	if !mon.IsPaused() || !dt.paused.Load() {
		t.Fatalf("expected lock-screen to immediately pause mon=%v tray=%v", mon.IsPaused(), dt.paused.Load())
	}
	waitCond("svc powerSave=true after lock-screen", svc.IsPowerSaveMode)

	d.onPowerEvent("suspend")
	d.onPowerEvent("resume")
	if !svc.IsPowerSaveMode() || !mon.IsPaused() {
		t.Fatalf("expected resume while still locked to stay paused")
	}

	d.onPowerEvent("unlock-screen")
	if mon.IsPaused() || dt.paused.Load() {
		t.Fatalf("expected unlock-screen to immediately resume mon=%v tray=%v", mon.IsPaused(), dt.paused.Load())
	}
	waitCond("svc powerSave=false after unlock-screen", func() bool { return !svc.IsPowerSaveMode() })

	// Rapid lock -> unlock converges cleanly to active without out-of-order clobber.
	d.onPowerEvent("suspend")
	d.ensureAwake()
	if mon.IsPaused() {
		t.Fatalf("expected ensureAwake to resume monitor immediately")
	}
	waitCond("svc powerSave=false after rapid suspend+ensureAwake", func() bool { return !svc.IsPowerSaveMode() })
	d.shutdownBackend()
}

func TestMainWindowHideGraceTimerLifecycle(t *testing.T) {
	var destroyedCount atomic.Int32
	fakeWin := &mygo.Window{}
	d := &desktopApp{
		mainWin:       fakeWin,
		mainHideGrace: 40 * time.Millisecond,
		destroyMainWinFn: func(*mygo.Window) {
			destroyedCount.Add(1)
		},
	}

	// 1. Reopening before grace expires cancels destruction.
	d.scheduleMainWindowDestroy(fakeWin)
	time.Sleep(15 * time.Millisecond)
	d.cancelMainHideTimer()
	time.Sleep(45 * time.Millisecond)
	if destroyedCount.Load() != 0 {
		t.Fatalf("expected cancelled hide timer not to destroy window, got %d", destroyedCount.Load())
	}
	d.winMu.Lock()
	stillPresent := d.mainWin == fakeWin
	d.winMu.Unlock()
	if !stillPresent {
		t.Fatalf("expected mainWin reference to remain intact after cancel")
	}

	// 2. Letting grace timer expire destroys window and clears mainWin reference.
	d.scheduleMainWindowDestroy(fakeWin)
	deadline := time.Now().Add(300 * time.Millisecond)
	for destroyedCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if destroyedCount.Load() != 1 {
		t.Fatalf("expected hide grace timer to destroy window once, got %d", destroyedCount.Load())
	}
	d.winMu.Lock()
	cleared := d.mainWin == nil
	d.winMu.Unlock()
	if !cleared {
		t.Fatalf("expected mainWin to be nil after grace destroy")
	}

	// 3. Quitting cancels pending timer so it never fires after closeUI/shutdown.
	fakeWin2 := &mygo.Window{}
	d.winMu.Lock()
	d.mainWin = fakeWin2
	d.winMu.Unlock()
	d.scheduleMainWindowDestroy(fakeWin2)
	d.quitting.Store(true)
	d.cancelMainHideTimer()
	time.Sleep(60 * time.Millisecond)
	if destroyedCount.Load() != 1 {
		t.Fatalf("expected quitting cancel not to fire timer, got %d", destroyedCount.Load())
	}
}

func TestDesktopAppShutdownWaitsAndBlocksNewActions(t *testing.T) {
	appCtx, appCancel := context.WithCancel(context.Background())
	var bootCancelled atomic.Bool
	d := &desktopApp{
		appCtx:    appCtx,
		appCancel: appCancel,
		bootCancel: func() {
			bootCancelled.Store(true)
		},
	}

	done, ok := d.beginAction()
	if !ok {
		t.Fatalf("expected beginAction to succeed before shutdown")
	}

	actionFinished := make(chan struct{})
	go func() {
		defer done()
		defer close(actionFinished)
		<-d.baseContext().Done()
		time.Sleep(20 * time.Millisecond)
	}()

	shutdownDone := make(chan struct{})
	go func() {
		d.shutdownBackend()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatalf("shutdownBackend timed out")
	}
	select {
	case <-actionFinished:
	default:
		t.Fatalf("expected shutdownBackend to wait for in-flight action before returning")
	}
	if !bootCancelled.Load() {
		t.Fatalf("expected shutdownBackend to invoke bootCancel")
	}
	if _, ok := d.beginAction(); ok {
		t.Fatalf("expected beginAction to reject new actions after shutdown")
	}
}

func TestDesktopUIHandlerStaticAsset404Parity(t *testing.T) {
	uiFS := fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><html><body>SPA</body></html>")},
		"flags/us.svg":      {Data: []byte("<svg></svg>")},
		"assets/app.js.gz":  {Data: mustGzipBytes(t, []byte("console.log('ok')"))},
	}
	h := newDesktopUIHandler(uiFS)

	// Missing static assets must return 404 (not SPA index.html 200).
	missingAssets := []string{
		"/flags/missing.svg",
		"/flags-rect/zz.svg",
		"/assets/nonexistent.js",
		"/ui/flags/missing.svg",
		"/favicon.ico",
		"/manifest.webmanifest",
		"/chunks/foo.css",
	}
	for _, p := range missingAssets {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for missing static asset %q, got %d (%q)", p, rec.Code, rec.Body.String())
		}
	}

	// Existing assets serve 200.
	for _, p := range []string{"/flags/us.svg", "/assets/app.js"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for existing asset %q, got %d", p, rec.Code)
		}
	}

	// SPA routes still fall back to index.html with 200.
	for _, p := range []string{"/", "/proxies", "/ui/rules", "/settings/dns"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SPA") {
			t.Fatalf("expected SPA index.html 200 for route %q, got %d (%q)", p, rec.Code, rec.Body.String())
		}
	}
}
