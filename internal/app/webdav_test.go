package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/webdav"
)

type testWebDAVBackend struct {
	mu       sync.Mutex
	dirs     map[string]bool
	files    map[string][]byte
	modTimes map[string]time.Time
}

func startTestWebDAVServer(t *testing.T) (*httptest.Server, *testWebDAVBackend) {
	t.Helper()
	b := &testWebDAVBackend{
		dirs:     map[string]bool{"/": true, "/dav": true},
		files:    map[string][]byte{},
		modTimes: map[string]time.Time{},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean(r.URL.Path)
		b.mu.Lock()
		defer b.mu.Unlock()

		switch r.Method {
		case "MKCOL":
			if b.dirs[clean] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if !b.dirs[path.Dir(clean)] {
				w.WriteHeader(http.StatusConflict)
				return
			}
			b.dirs[clean] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			if !b.dirs[path.Dir(clean)] {
				w.WriteHeader(http.StatusConflict)
				return
			}
			raw, _ := io.ReadAll(r.Body)
			b.files[clean] = raw
			b.modTimes[clean] = time.Now().UTC()
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			data, ok := b.files[clean]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			if _, ok := b.files[clean]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			delete(b.files, clean)
			delete(b.modTimes, clean)
			w.WriteHeader(http.StatusNoContent)
		case "PROPFIND":
			if !b.dirs[clean] {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var sb strings.Builder
			sb.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
			sb.WriteString(fmt.Sprintf(`<D:response><D:href>%s/</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, clean))
			if r.Header.Get("Depth") != "0" {
				keys := make([]string, 0)
				for k := range b.files {
					if path.Dir(k) == clean {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					sb.WriteString(fmt.Sprintf(`<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype/><D:getcontentlength>%d</D:getcontentlength><D:getlastmodified>%s</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, k, len(b.files[k]), b.modTimes[k].Format(http.TimeFormat)))
				}
			}
			sb.WriteString(`</D:multistatus>`)
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(sb.String()))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, b
}

func newTestWebDAVService(t *testing.T) *Service {
	t.Helper()
	svc, err := NewService(Options{
		ConfigDir: t.TempDir(),
		MihomoBin: "/nonexistent/mihomo",
	}, "3.9.0-test")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	t.Cleanup(svc.Shutdown)
	return svc
}

func TestComputePortableHashIgnoresVolatileMetadata(t *testing.T) {
	scope := config.DefaultWebDAVSyncScope()
	scope.DNSAndSniffer = true

	b1 := BackupBundle{
		Settings: config.DefaultSettings(),
		Profiles: config.ProfilesState{
			ActiveID: "sub-1",
			Items: []config.Profile{
				{
					ID:         "sub-1",
					Name:       "Airport",
					Type:       config.ProfileTypeSubscription,
					URL:        "https://example.com/sub",
					UpdatedAt:  time.Now().Add(-time.Hour),
					LastStatus: "ok",
					SizeBytes:  1024,
					UserInfo:   &config.SubscriptionUserInfo{Upload: 100, Download: 200, Total: 1000},
				},
			},
		},
		ProfileContents: map[string]string{"sub-1": "proxies: []"},
		Overrides:       config.DefaultOverrides(),
	}
	b2 := b1
	b2.Settings.Geodata.LastUpdatedAt = time.Now()
	b2.Profiles.Items = []config.Profile{
		{
			ID:         "sub-1",
			Name:       "Airport",
			Type:       config.ProfileTypeSubscription,
			URL:        "https://example.com/sub",
			UpdatedAt:  time.Now(),
			LastStatus: "ok",
			SizeBytes:  4096,
			UserInfo:   &config.SubscriptionUserInfo{Upload: 500, Download: 900, Total: 1000},
		},
	}
	b2.ProfileContents = map[string]string{"sub-1": "proxies: [{name: refreshed}]"}

	h1 := ComputePortableHash(b1, scope)
	h2 := ComputePortableHash(b2, scope)
	if h1 != h2 {
		t.Fatalf("expected volatile subscription refresh metadata not to alter hash: %s != %s", h1, h2)
	}

	// Real rule edit MUST change hash.
	b3 := b2
	b3.Overrides.PrependRules = []config.CustomRule{{ID: "r1", Enabled: true, Type: "DOMAIN", Payload: "example.com", Target: "DIRECT"}}
	h3 := ComputePortableHash(b3, scope)
	if h3 == h1 {
		t.Fatalf("expected rule edit to change portable hash")
	}
}

func TestFilterBundleByScopeRedactsUnselectedHostSecrets(t *testing.T) {
	full := BackupBundle{
		SchemaVersion: 2,
		Settings:      config.DefaultSettings(),
		Profiles:      config.ProfilesState{ActiveID: "p1", Items: []config.Profile{{ID: "p1", Name: "Sub"}}},
		Overrides:     config.DefaultOverrides(),
		Home: &config.HomeGatewayConfig{
			PublicHost: "home.example.com",
		},
	}
	full.Settings.Secret = "super-secret-panel-pass"
	full.Settings.Ports.MixedPort = 8899
	full.Settings.TUN.Enable = true
	full.Settings.MCP.Token = "mcp-secret-token"

	portable := FilterBundleByScope(full, config.DefaultWebDAVSyncScope())
	if portable.Settings.Secret != "" {
		t.Fatalf("expected panel secret to be omitted from default portable sync bundle")
	}
	if portable.Settings.Ports.MixedPort != 0 {
		t.Fatalf("expected host ports to be omitted from default portable sync bundle")
	}
	if portable.Settings.TUN.Enable {
		t.Fatalf("expected TUN config to be omitted from default portable sync bundle")
	}
	if portable.Settings.MCP.Token != "" {
		t.Fatalf("expected MCP token to be omitted from default portable sync bundle")
	}
	if portable.Home != nil {
		t.Fatalf("expected Home gateway config to be omitted from default portable sync bundle")
	}
	if len(portable.Profiles.Items) != 1 {
		t.Fatalf("expected profiles to be preserved")
	}
}

func TestMultiDeviceCrossPlatformSyncConflictAndBackupLifecycle(t *testing.T) {
	srv, davMem := startTestWebDAVServer(t)
	ctx := context.Background()

	// Device A: NAS / Router with custom port, secret, TUN, plus portable profiles/rules.
	devA := newTestWebDAVService(t)
	stA := config.DefaultSettings()
	stA.Initialized = true
	stA.Secret = "router-only-secret"
	stA.Ports.MixedPort = 8890
	stA.TUN.Enable = true
	if err := devA.Store().SaveSettings(stA); err != nil {
		t.Fatal(err)
	}
	if err := devA.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "p-main",
		Items:    []config.Profile{{ID: "p-main", Name: "主机场", Type: config.ProfileTypeSubscription, URL: "https://sub.example.com/a"}},
	}); err != nil {
		t.Fatal(err)
	}
	ovA := config.DefaultOverrides()
	ovA.PrependRules = []config.CustomRule{{ID: "r1", Enabled: true, Type: "DOMAIN", Payload: "openai.com", Target: "AI"}}
	if err := devA.Store().SaveOverrides(ovA); err != nil {
		t.Fatal(err)
	}

	wdA := config.DefaultWebDAVConfig()
	wdA.Enabled = true
	wdA.URL = srv.URL + "/dav"
	wdA.RemoteDir = "/glash"
	wdA.DeviceName = "OpenWrt-Home"
	wdA.ProxyMode = config.WebDAVProxyDirect
	wdA.EncryptionEnabled = true
	wdA.EncryptionPass = "shared-e2ee-pass"
	wdA.MaxBackups = 2
	if _, err := devA.SaveWebDAVConfig(ctx, wdA); err != nil {
		t.Fatalf("devA SaveWebDAVConfig failed: %v", err)
	}

	// Device A initial push.
	resA, err := devA.SyncWebDAV(ctx, "auto")
	if err != nil {
		t.Fatalf("devA initial SyncWebDAV failed: %v", err)
	}
	if resA.Action != "push" || resA.Status.Remote == nil || resA.Status.Remote.Revision != 1 || !resA.Status.Remote.Encrypted {
		t.Fatalf("unexpected devA push result: %+v", resA)
	}

	// Device B: MacBook with different local port, no password, TUN off, no profiles yet.
	devB := newTestWebDAVService(t)
	stB := config.DefaultSettings()
	stB.Initialized = true
	stB.Secret = ""
	stB.Ports.MixedPort = 7890
	stB.TUN.Enable = false
	if err := devB.Store().SaveSettings(stB); err != nil {
		t.Fatal(err)
	}
	wdB := wdA
	wdB.DeviceName = "MacBook-Pro"
	if _, err := devB.SaveWebDAVConfig(ctx, wdB); err != nil {
		t.Fatalf("devB SaveWebDAVConfig failed: %v", err)
	}

	// Device B auto-sync should pull portable config while preserving MacBook's host settings!
	resB, err := devB.SyncWebDAV(ctx, "auto")
	if err != nil {
		t.Fatalf("devB initial pull failed: %v", err)
	}
	if resB.Action != "pull" {
		t.Fatalf("expected devB action=pull, got %s", resB.Action)
	}
	gotStB, _ := devB.Store().LoadSettings()
	if gotStB.Secret != "" || gotStB.Ports.MixedPort != 7890 || gotStB.TUN.Enable {
		t.Fatalf("cross-platform sync leaked router host settings onto MacBook: secret=%q port=%d tun=%v",
			gotStB.Secret, gotStB.Ports.MixedPort, gotStB.TUN.Enable)
	}
	gotProfB, _ := devB.Store().LoadProfiles()
	gotOvB, _ := devB.Store().LoadOverrides()
	if len(gotProfB.Items) != 1 || gotProfB.Items[0].Name != "主机场" || len(gotOvB.PrependRules) != 1 {
		t.Fatalf("MacBook did not receive portable profiles/rules: profs=%+v ov=%+v", gotProfB, gotOvB)
	}

	// Now create a two-way conflict: Device A edits rules and pushes v2; Device B edits rules locally before pulling.
	ovA.PrependRules = append(ovA.PrependRules, config.CustomRule{ID: "r2", Enabled: true, Type: "DOMAIN", Payload: "claude.ai", Target: "AI"})
	_ = devA.Store().SaveOverrides(ovA)
	if res2, err := devA.SyncWebDAV(ctx, "push"); err != nil || res2.Action != "push" || res2.Status.Remote.Revision != 2 {
		t.Fatalf("devA v2 push failed: err=%v res=%+v", err, res2)
	}

	gotOvB.PrependRules = append(gotOvB.PrependRules, config.CustomRule{ID: "r3", Enabled: true, Type: "DOMAIN", Payload: "github.com", Target: "PROXY"})
	_ = devB.Store().SaveOverrides(gotOvB)

	probeB, err := devB.GetWebDAVStatus(ctx, true)
	if err != nil {
		t.Fatalf("devB probe failed: %v", err)
	}
	if probeB.SyncStatus != WebDAVSyncConflict {
		t.Fatalf("expected conflict on devB, got %s (%s)", probeB.SyncStatus, probeB.StatusMessage)
	}

	// Safe auto sync and safe push must NOT overwrite cloud silently.
	if conflictRes, err := devB.SyncWebDAV(ctx, "auto"); err != nil || conflictRes.Action != "conflict" {
		t.Fatalf("expected auto sync to report conflict, err=%v action=%s", err, conflictRes.Action)
	}
	if conflictPush, err := devB.SyncWebDAV(ctx, "push"); err != nil || conflictPush.Action != "conflict" {
		t.Fatalf("expected safe push to report conflict, err=%v action=%s", err, conflictPush.Action)
	}

	// Resolve via force_push on devB -> v3, then devA pulls v3 cleanly.
	if fpRes, err := devB.SyncWebDAV(ctx, "force_push"); err != nil || fpRes.Action != "push" || fpRes.Status.Remote.Revision != 3 {
		t.Fatalf("devB force_push failed: err=%v res=%+v", err, fpRes)
	}
	if pullA, err := devA.SyncWebDAV(ctx, "auto"); err != nil || pullA.Action != "pull" {
		t.Fatalf("devA auto pull of v3 failed: err=%v res=%+v", err, pullA)
	}
	gotOvA, _ := devA.Store().LoadOverrides()
	if len(gotOvA.PrependRules) != 2 || gotOvA.PrependRules[1].Payload != "github.com" {
		t.Fatalf("devA did not converge to v3 rules: %+v", gotOvA.PrependRules)
	}

	// Full backup retention test: create 3 backups with MaxBackups=2 and verify pruning.
	// Also place an unrelated file in backups/ to ensure pruning only touches glash-backup-*.
	davMem.mu.Lock()
	davMem.files["/dav/glash/backups/custom-note.json"] = []byte(`{}`)
	davMem.modTimes["/dav/glash/backups/custom-note.json"] = time.Now().Add(-24 * time.Hour)
	davMem.mu.Unlock()

	for i := 0; i < 3; i++ {
		if _, err := devA.CreateWebDAVBackup(ctx); err != nil {
			t.Fatalf("CreateWebDAVBackup #%d failed: %v", i, err)
		}
		time.Sleep(1100 * time.Millisecond)
	}
	cat, err := devA.ListWebDAVBackups(ctx)
	if err != nil {
		t.Fatalf("ListWebDAVBackups failed: %v", err)
	}
	managedCount := 0
	hasCustom := false
	for _, b := range cat.Backups {
		if strings.HasPrefix(b.Name, "glash-backup-") {
			managedCount++
		}
		if b.Name == "custom-note.json" {
			hasCustom = true
		}
	}
	if managedCount != 2 {
		t.Fatalf("expected retention pruning to keep 2 managed backups, got %d (%+v)", managedCount, cat.Backups)
	}
	if !hasCustom {
		t.Fatalf("expected unrelated user file in backups/ to survive pruning")
	}

	// Setup wizard restore on a brand-new uninitialized Device C from cloud sync archive.
	devC := newTestWebDAVService(t)
	setupReq := SetupWebDAVRequest{
		URL:            srv.URL + "/dav",
		RemoteDir:      "/glash",
		ProxyMode:      config.WebDAVProxyDirect,
		EncryptionPass: "shared-e2ee-pass",
		Target:         "sync",
		Mode:           "scoped",
		SaveConfig:     true,
		DeviceName:     "Android-Phone",
	}
	setupCat, err := devC.ListSetupWebDAVCatalog(ctx, setupReq)
	if err != nil || setupCat.SyncManifest == nil || setupCat.SyncManifest.Revision != 3 {
		t.Fatalf("ListSetupWebDAVCatalog failed: err=%v cat=%+v", err, setupCat)
	}
	if err := devC.RestoreSetupWebDAV(ctx, setupReq, true); err != nil {
		t.Fatalf("RestoreSetupWebDAV failed: %v", err)
	}
	stC, _ := devC.Store().LoadSettings()
	if !stC.Initialized {
		t.Fatalf("expected devC to be marked initialized after setup WebDAV restore")
	}
	wdC, _ := devC.Store().LoadWebDAV()
	if !wdC.Enabled || wdC.DeviceName != "Android-Phone" || wdC.State.LastSyncedRevision != 3 {
		t.Fatalf("expected saved WebDAV config on devC, got %+v", wdC)
	}
}

// TestLiveWebDAVE2E runs a full multi-device E2E sync/conflict/backup/setup-restore suite
// against a real WebDAV server when GLASH_WEBDAV_E2E_URL is set, and cleans up its temporary remote dir.
func TestLiveWebDAVE2E(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("GLASH_WEBDAV_E2E_URL"))
	if baseURL == "" {
		t.Skip("set GLASH_WEBDAV_E2E_URL / USER / PASS to run live WebDAV E2E test")
	}
	user := strings.TrimSpace(os.Getenv("GLASH_WEBDAV_E2E_USER"))
	pass := os.Getenv("GLASH_WEBDAV_E2E_PASS")
	// Use a sub-directory under /glash so Jianguoyun allows full DELETE cleanup (returns 204).
	remoteDir := fmt.Sprintf("/glash/e2e-%d", time.Now().Unix())
	e2eePass := "glash-e2e-passphrase-2026"

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Cleanup remote temporary directory when test finishes.
	cleanupClient, err := webdav.NewClient(webdav.ClientOptions{
		BaseURL:   baseURL,
		Username:  user,
		Password:  pass,
		RemoteDir: "",
		ProxyMode: config.WebDAVProxyDirect,
		Timeout:   30 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient cleanup failed: %v", err)
	}
	defer func() {
		// Delete temporary E2E directory (trailing slash per RFC 4918 / Jianguoyun).
		_ = cleanupClient.DeleteDir(context.Background(), strings.TrimPrefix(remoteDir, "/"))
		cleanupClient.Close()
	}()

	devA := newTestWebDAVService(t)
	stA := config.DefaultSettings()
	stA.Initialized = true
	stA.Secret = "openwrt-local-secret"
	stA.Ports.MixedPort = 8890
	stA.TUN.Enable = true
	if err := devA.Store().SaveSettings(stA); err != nil {
		t.Fatal(err)
	}
	if err := devA.Store().SaveProfiles(config.ProfilesState{
		ActiveID: "p-live",
		Items: []config.Profile{
			{ID: "p-live", Name: "E2E测试订阅", Type: config.ProfileTypeSubscription, URL: "https://example.com/sub.yaml"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	ovA := config.DefaultOverrides()
	ovA.PrependRules = []config.CustomRule{{ID: "r1", Enabled: true, Type: "DOMAIN", Payload: "openai.com", Target: "AI"}}
	if err := devA.Store().SaveOverrides(ovA); err != nil {
		t.Fatal(err)
	}

	wdA := config.DefaultWebDAVConfig()
	wdA.Enabled = true
	wdA.URL = baseURL
	wdA.Username = user
	wdA.Password = pass
	wdA.RemoteDir = remoteDir
	wdA.DeviceName = "OpenWrt-E2E"
	wdA.ProxyMode = config.WebDAVProxyDirect
	wdA.EncryptionEnabled = true
	wdA.EncryptionPass = e2eePass
	wdA.MaxBackups = 2

	t.Logf("[1/6] Testing live WebDAV connection & MKCOL on %s%s ...", baseURL, remoteDir)
	if err := devA.TestWebDAVConnection(ctx, wdA); err != nil {
		t.Fatalf("TestWebDAVConnection failed: %v", err)
	}
	if _, err := devA.SaveWebDAVConfig(ctx, wdA); err != nil {
		t.Fatalf("SaveWebDAVConfig failed: %v", err)
	}

	t.Logf("[2/6] Device A pushing encrypted sync bundle v1 ...")
	resA, err := devA.SyncWebDAV(ctx, "auto")
	if err != nil {
		t.Fatalf("devA initial push failed: %v", err)
	}
	if resA.Action != "push" || resA.Status.Remote == nil || resA.Status.Remote.Revision != 1 || !resA.Status.Remote.Encrypted {
		t.Fatalf("unexpected devA push result: %+v", resA)
	}

	t.Logf("[3/6] Device B (MacBook) probing and pulling cross-platform config ...")
	devB := newTestWebDAVService(t)
	stB := config.DefaultSettings()
	stB.Initialized = true
	stB.Secret = ""
	stB.Ports.MixedPort = 7890
	stB.TUN.Enable = false
	_ = devB.Store().SaveSettings(stB)
	wdB := wdA
	wdB.DeviceName = "MacBook-E2E"
	if _, err := devB.SaveWebDAVConfig(ctx, wdB); err != nil {
		t.Fatalf("devB SaveWebDAVConfig failed: %v", err)
	}
	probeB, err := devB.GetWebDAVStatus(ctx, true)
	if err != nil || probeB.SyncStatus != WebDAVSyncRemoteAhead {
		t.Fatalf("expected devB remote_ahead, got status=%s err=%v msg=%s", probeB.SyncStatus, err, probeB.StatusMessage)
	}
	resB, err := devB.SyncWebDAV(ctx, "auto")
	if err != nil || resB.Action != "pull" {
		t.Fatalf("devB pull failed: err=%v res=%+v", err, resB)
	}
	gotStB, _ := devB.Store().LoadSettings()
	if gotStB.Secret != "" || gotStB.Ports.MixedPort != 7890 || gotStB.TUN.Enable {
		t.Fatalf("host settings leaked onto devB: secret=%q port=%d tun=%v", gotStB.Secret, gotStB.Ports.MixedPort, gotStB.TUN.Enable)
	}
	gotOvB, _ := devB.Store().LoadOverrides()
	if len(gotOvB.PrependRules) != 1 || gotOvB.PrependRules[0].Payload != "openai.com" {
		t.Fatalf("devB missing synced rule: %+v", gotOvB.PrependRules)
	}

	t.Logf("[4/6] Testing two-way conflict detection & force_push resolution ...")
	ovA.PrependRules = append(ovA.PrependRules, config.CustomRule{ID: "r2", Enabled: true, Type: "DOMAIN", Payload: "anthropic.com", Target: "AI"})
	_ = devA.Store().SaveOverrides(ovA)
	if r2, err := devA.SyncWebDAV(ctx, "push"); err != nil || r2.Action != "push" || r2.Status.Remote.Revision != 2 {
		t.Fatalf("devA push v2 failed: err=%v res=%+v", err, r2)
	}
	gotOvB.PrependRules = append(gotOvB.PrependRules, config.CustomRule{ID: "r3", Enabled: true, Type: "DOMAIN", Payload: "github.com", Target: "PROXY"})
	_ = devB.Store().SaveOverrides(gotOvB)
	if confRes, err := devB.SyncWebDAV(ctx, "auto"); err != nil || confRes.Action != "conflict" {
		t.Fatalf("expected conflict on devB, err=%v res=%+v", err, confRes)
	}
	if fpRes, err := devB.SyncWebDAV(ctx, "force_push"); err != nil || fpRes.Action != "push" || fpRes.Status.Remote.Revision != 3 {
		t.Fatalf("devB force_push v3 failed: err=%v res=%+v", err, fpRes)
	}
	if pullA, err := devA.SyncWebDAV(ctx, "auto"); err != nil || pullA.Action != "pull" {
		t.Fatalf("devA auto pull v3 failed: err=%v res=%+v", err, pullA)
	}

	t.Logf("[5/6] Testing full timestamped backups, PROPFIND listing & retention pruning ...")
	for i := 0; i < 3; i++ {
		if _, err := devA.CreateWebDAVBackup(ctx); err != nil {
			t.Fatalf("CreateWebDAVBackup #%d failed: %v", i, err)
		}
		if i < 2 {
			time.Sleep(1100 * time.Millisecond)
		}
	}
	cat, err := devA.ListWebDAVBackups(ctx)
	if err != nil {
		t.Fatalf("ListWebDAVBackups failed: %v", err)
	}
	if len(cat.Backups) != 2 {
		t.Fatalf("expected 2 retained backups after pruning, got %d (%+v)", len(cat.Backups), cat.Backups)
	}

	t.Logf("[6/6] Testing Setup Wizard WebDAV list & restore on fresh Device C ...")
	devC := newTestWebDAVService(t)
	setupReq := SetupWebDAVRequest{
		URL:            baseURL,
		Username:       user,
		Password:       pass,
		RemoteDir:      remoteDir,
		ProxyMode:      config.WebDAVProxyDirect,
		EncryptionPass: e2eePass,
		Target:         cat.Backups[0].Path,
		Mode:           "scoped",
		SaveConfig:     true,
		DeviceName:     "Android-E2E",
	}
	setupCat, err := devC.ListSetupWebDAVCatalog(ctx, setupReq)
	if err != nil || setupCat.SyncManifest == nil || len(setupCat.Backups) != 2 {
		t.Fatalf("ListSetupWebDAVCatalog failed: err=%v cat=%+v", err, setupCat)
	}
	if err := devC.RestoreSetupWebDAV(ctx, setupReq, true); err != nil {
		t.Fatalf("RestoreSetupWebDAV failed: %v", err)
	}
	stC, _ := devC.Store().LoadSettings()
	ovC, _ := devC.Store().LoadOverrides()
	if !stC.Initialized || len(ovC.PrependRules) != 2 {
		t.Fatalf("devC setup restore incomplete: init=%v rules=%+v", stC.Initialized, ovC.PrependRules)
	}
	t.Logf("Live Jianguoyun E2E test PASSED! Cleaning up %s ...", remoteDir)
}

func TestWebDAVEmptyBackupsMarshalAsJSONArray(t *testing.T) {
	// Zero-value structs must serialize "backups":[] (never omitted and never null).
	rawReport, err := json.Marshal(WebDAVStatusReport{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawReport), `"backups":[]`) {
		t.Fatalf("empty WebDAVStatusReport JSON missing \"backups\":[]: %s", rawReport)
	}

	rawCatalog, err := json.Marshal(WebDAVRemoteCatalog{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCatalog), `"backups":[]`) {
		t.Fatalf("empty WebDAVRemoteCatalog JSON missing \"backups\":[]: %s", rawCatalog)
	}

	// Fresh unconfigured service status and empty remote WebDAV folder must both emit "backups":[].
	svc := newTestWebDAVService(t)
	ctx := context.Background()
	st, err := svc.GetWebDAVStatus(ctx, false)
	if err != nil {
		t.Fatalf("GetWebDAVStatus(false): %v", err)
	}
	rawSt, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawSt), `"backups":[]`) {
		t.Fatalf("unconfigured GetWebDAVStatus JSON missing \"backups\":[]: %s", rawSt)
	}

	srv, _ := startTestWebDAVServer(t)
	defer srv.Close()
	cat, err := svc.ListSetupWebDAVCatalog(ctx, SetupWebDAVRequest{
		URL:       srv.URL + "/dav",
		RemoteDir: "glash-empty",
		ProxyMode: config.WebDAVProxyDirect,
	})
	if err != nil {
		t.Fatalf("ListSetupWebDAVCatalog on empty folder: %v", err)
	}
	rawCat, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawCat), `"backups":[]`) {
		t.Fatalf("empty remote ListSetupWebDAVCatalog JSON missing \"backups\":[]: %s", rawCat)
	}
}

func TestWebDAVCompositeTemplateClearSync(t *testing.T) {
	scope := config.DefaultWebDAVSyncScope()

	// 1. MergeBundleByScope must NOT resurrect local composite template when incoming cleared it,
	// while still falling back to local cached body for remote subscriptions.
	local := BackupBundle{
		SchemaVersion: 2,
		Profiles: config.ProfilesState{
			ActiveID: "prof-comp",
			Items: []config.Profile{
				{ID: "prof-sub", Name: "Sub", Type: config.ProfileTypeSubscription, URL: "https://example.com/sub.yaml"},
				{ID: "prof-comp", Name: "Comp", Type: config.ProfileTypeComposite, SourceIDs: []string{"prof-sub"}},
			},
		},
		ProfileContents: map[string]string{
			"prof-sub":  "proxies:\n  - name: S1\n    type: ss\n    server: 1.1.1.1\n    port: 443\n    cipher: aes-256-gcm\n    password: p\n",
			"prof-comp": "rules:\n  - \"DOMAIN,stale.example,DIRECT\"\n  - \"MATCH,🚀 节点选择\"\n",
		},
	}
	incoming := BackupBundle{
		SchemaVersion:   2,
		Profiles:        local.Profiles,
		ProfileContents: map[string]string{}, // remote sub cache omitted; composite template cleared
	}
	merged := MergeBundleByScope(local, incoming, scope)
	if merged.ProfileContents["prof-sub"] == "" {
		t.Fatal("expected remote subscription to keep local cached content when omitted in incoming metadata")
	}
	if merged.ProfileContents["prof-comp"] != "" {
		t.Fatalf("expected cleared composite template not to be resurrected from local, got %q", merged.ProfileContents["prof-comp"])
	}

	// 2. importBackupWithOptions clears stale composite template on disk without touching .overrides.yaml.
	svc := newTestWebDAVService(t)
	st := config.DefaultSettings()
	st.Initialized = true
	if err := svc.Store().SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store().SaveProfiles(local.Profiles); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store().WriteProfileContent("prof-sub", []byte(local.ProfileContents["prof-sub"])); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store().WriteProfileContent("prof-comp", []byte(local.ProfileContents["prof-comp"])); err != nil {
		t.Fatal(err)
	}
	keepOv := config.DefaultOverrides()
	keepOv.PrependRules = []config.CustomRule{{ID: "r1", Enabled: true, Type: "DOMAIN", Payload: "keep.example", Target: "DIRECT"}}
	if err := svc.Store().SaveProfileOverrides("prof-comp", keepOv); err != nil {
		t.Fatal(err)
	}

	restoreBundle := BackupBundle{
		SchemaVersion:    2,
		Settings:         st,
		Profiles:         local.Profiles,
		Overrides:        config.DefaultOverrides(),
		ProfileContents:  map[string]string{"prof-sub": local.ProfileContents["prof-sub"]},
		ProfileOverrides: map[string]config.Overrides{"prof-comp": keepOv},
	}
	if err := svc.importBackupWithOptions(context.Background(), restoreBundle, false, false, true, false); err != nil {
		t.Fatalf("importBackupWithOptions failed: %v", err)
	}
	compTpl, err := svc.Store().ReadProfileContent("prof-comp")
	if err != nil {
		t.Fatalf("ReadProfileContent(prof-comp) failed: %v", err)
	}
	if len(compTpl) != 0 {
		t.Fatalf("expected stale composite template to be cleared on restore, got %q", string(compTpl))
	}
	loadedOv, err := svc.Store().LoadProfileOverrides("prof-comp")
	if err != nil || len(loadedOv.PrependRules) != 1 || loadedOv.PrependRules[0].Payload != "keep.example" {
		t.Fatalf("expected composite profile overrides preserved, got %+v err=%v", loadedOv, err)
	}
	mergedYAML, err := svc.buildCompositeYAML(local.Profiles, local.Profiles.Items[1])
	if err != nil {
		t.Fatalf("buildCompositeYAML after restore failed: %v", err)
	}
	if strings.Contains(string(mergedYAML), "stale.example") || !strings.Contains(string(mergedYAML), "GEOSITE,cn,DIRECT") {
		t.Fatalf("expected default generated composite rules after restore, got:\n%s", string(mergedYAML))
	}
}
