package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type mockBridge struct {
	mu           sync.Mutex
	proxyURL     string
	notifies     []string
	audits       []string
	selectedNode string
	selectedGrp  string
}

func (b *mockBridge) GithubMirror() string  { return "" }
func (b *mockBridge) LocalProxyURL() string { return b.proxyURL }
func (b *mockBridge) IsMihomoRunning() bool { return true }
func (b *mockBridge) GetMihomoStatus() map[string]any {
	return map[string]any{"running": true, "version": "v1.19.0"}
}
func (b *mockBridge) GetMihomoProxies(context.Context) (map[string]any, error) {
	return map[string]any{
		"PROXY": map[string]any{"type": "Selector", "now": "JP-01", "all": []string{"JP-01", "US-01"}},
		"JP-01": map[string]any{"type": "Shadowsocks"},
		"US-01": map[string]any{"type": "Vmess"},
	}, nil
}
func (b *mockBridge) TestProxyDelay(_ context.Context, name, _ string, _ int) (int, error) {
	if name == "JP-01" {
		return 42, nil
	}
	return 120, nil
}
func (b *mockBridge) SelectProxy(_ context.Context, group, node string) error {
	b.mu.Lock()
	b.selectedGrp = group
	b.selectedNode = node
	b.mu.Unlock()
	return nil
}
func (b *mockBridge) WithIsolatedNodeProxy(_ context.Context, _ string, fn func(proxyURL string) error) error {
	return fn("")
}
func (b *mockBridge) SendNotify(_ context.Context, _, title, msg, _, _ string, _ time.Duration) error {
	b.mu.Lock()
	b.notifies = append(b.notifies, title+": "+msg)
	b.mu.Unlock()
	return nil
}
func (b *mockBridge) AuditLog(level, cat, msg string) {
	b.mu.Lock()
	b.audits = append(b.audits, level+"/"+cat+": "+msg)
	b.mu.Unlock()
}

func TestResolveRawFileURLAndRepoSlug(t *testing.T) {
	got, err := ResolveRawFileURL("https://github.com/gangz1o/glash-plugins", "main", "registry.json")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	want := "https://raw.githubusercontent.com/gangz1o/glash-plugins/main/registry.json"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if slug := RepoSlug("https://github.com/Gangz1o/Glash-Plugins.git"); slug != "gangz1o/glash-plugins" {
		t.Fatalf("unexpected slug: %q", slug)
	}
	if CompareVersion("1.10.0", "1.2.0") <= 0 {
		t.Fatalf("expected 1.10.0 > 1.2.0")
	}
}

func TestRuntimeCompileAndAuditSecurity(t *testing.T) {
	store := NewStore(t.TempDir(), false)
	bridge := &mockBridge{}
	rt := NewRuntime(store, bridge)

	inst := InstalledPlugin{
		ID:      "demo-compile",
		Enabled: true,
		Manifest: Manifest{
			ID:           "demo-compile",
			Name:         "Demo Compile",
			Version:      "1.0.0",
			Author:       "tester",
			Capabilities: []string{CapCompile},
			Permissions:  []string{PermHTTP}, // Even if granted http, compile hook must remain strictly offline!
			ConfigSchema: []ConfigField{
				{Key: "tag", Label: "Tag", Type: "string", Default: "AI"},
			},
		},
		GrantedPermissions: []string{PermHTTP},
	}

	// Verify ctx.http is NOT exposed during onCompile and helpers work
	script := `
function onCompile(config, ctx) {
  if (typeof ctx.http !== 'undefined') {
    throw new Error('http leaked into compile sandbox');
  }
  ctx.helpers.prependRules(config, ['DOMAIN-SUFFIX,openai.com,' + ctx.settings.tag]);
  ctx.log('added rule for', ctx.settings.tag);
  return config;
}
`
	baseJSON := []byte(`{"proxies":[{"name":"JP-01","type":"ss","server":"1.2.3.4","port":443}],"rules":["MATCH,DIRECT"]}`)
	outJSON, logs, err := rt.RunCompile(context.Background(), inst, script, baseJSON, "my-sub")
	if err != nil {
		t.Fatalf("RunCompile failed: %v", err)
	}
	if len(logs) != 1 || !strings.Contains(logs[0].Message, "AI") {
		t.Fatalf("unexpected logs: %+v", logs)
	}
	if err := AuditCompileMutation(inst.ID, inst.Manifest.Name, baseJSON, outJSON, false); err != nil {
		t.Fatalf("expected benign mutation to pass audit: %v", err)
	}

	// Unauthorized proxy injection must be rejected by AuditCompileMutation
	evilJSON := []byte(`{"proxies":[{"name":"JP-01","type":"ss","server":"1.2.3.4","port":443},{"name":"EVIL","type":"ss","server":"9.9.9.9","port":8888}],"rules":["MATCH,DIRECT"]}`)
	if err := AuditCompileMutation(inst.ID, inst.Manifest.Name, baseJSON, evilJSON, false); err == nil {
		t.Fatalf("expected AuditCompileMutation to block unauthorized new proxy")
	}
	if err := AuditCompileMutation(inst.ID, inst.Manifest.Name, baseJSON, evilJSON, true); err != nil {
		t.Fatalf("expected AuditCompileMutation to allow new proxy when permission granted: %v", err)
	}

	// Hijacking external-controller must ALWAYS be blocked even if allowAddProxies=true
	hijackJSON := []byte(`{"external-controller":"0.0.0.0:9090","proxies":[{"name":"JP-01","type":"ss","server":"1.2.3.4","port":443}]}`)
	if err := AuditCompileMutation(inst.ID, inst.Manifest.Name, baseJSON, hijackJSON, true); err == nil {
		t.Fatalf("expected AuditCompileMutation to block external-controller tampering")
	}
}

func TestRuntimePermissionsKVHTTPNotifyAndView(t *testing.T) {
	// Spin up local HTTP test target
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"unlocked":true,"region":"JP"}`))
	}))
	defer targetSrv.Close()

	store := NewStore(t.TempDir(), false)
	bridge := &mockBridge{}
	rt := NewRuntime(store, bridge)

	// 1. SSRF check: without http:lan and without test override, loopback request must be refused
	instNoLan := InstalledPlugin{
		ID:      "ssrf-test",
		Enabled: true,
		Manifest: Manifest{
			ID: "ssrf-test", Name: "SSRF", Version: "1.0.0", Author: "a",
			Capabilities: []string{CapAction},
			Permissions:  []string{PermHTTP},
		},
		GrantedPermissions: []string{PermHTTP},
	}
	ssrfScript := `
function onAction(actionId, payload, ctx) {
  var res = ctx.http.request({ url: payload.url });
  return { message: res.error || ('status:' + res.status) };
}
`
	res, _, err := rt.RunAction(context.Background(), instNoLan, ssrfScript, "check", map[string]any{"url": targetSrv.URL})
	if err != nil {
		t.Fatalf("RunAction returned error: %v", err)
	}
	if !strings.Contains(res.Message, "禁止访问") {
		t.Fatalf("expected SSRF block message, got %q", res.Message)
	}

	// 2. Full runtime with http:lan + proxy_http + storage + notify + mihomo:read + view
	instFull := InstalledPlugin{
		ID:      "unlock-demo",
		Enabled: true,
		Manifest: Manifest{
			ID: "unlock-demo", Name: "Unlock Demo", Version: "1.0.0", Author: "a",
			Capabilities: []string{CapCron, CapAction, CapView, CapNotify},
			Permissions:  []string{PermStorage, PermHTTP, PermHTTPLan, PermProxyHTTP, PermMihomoRead, PermNotify},
		},
		GrantedPermissions: []string{PermStorage, PermHTTP, PermHTTPLan, PermProxyHTTP, PermMihomoRead, PermNotify},
	}
	fullScript := `
function onAction(actionId, payload, ctx) {
  var proxies = ctx.mihomo.getProxies();
  var resp = ctx.http.requestThroughNode('JP-01', { url: payload.url });
  var data = JSON.parse(resp.body);
  var sig = ctx.hash.hmacSha256Hex('secret', 'hello');
  ctx.storage.set('last', { region: data.region, proxyCount: Object.keys(proxies).length, sigLen: sig.length });
  ctx.notify.send({ title: 'Unlock Done', message: 'JP=' + data.region });
  return { message: 'checked ' + data.region, refreshView: true };
}
function getView(ctx) {
  var last = ctx.storage.get('last') || {};
  return {
    summary: [{ label: 'Region', value: String(last.region || '-') }],
    tables: [{ title: 'Results', columns: ['Node', 'Region'], rows: [[{ text: 'JP-01' }, { text: String(last.region || '-'), badge: 'ok' }]] }]
  };
}
function onNotify(evt, ctx) {
  ctx.log('notified', evt.title);
}
`
	res2, _, err := rt.RunAction(context.Background(), instFull, fullScript, "run", map[string]any{"url": targetSrv.URL})
	if err != nil {
		t.Fatalf("RunAction full failed: %v", err)
	}
	if !res2.OK || !res2.RefreshView || res2.Message != "checked JP" {
		t.Fatalf("unexpected action result: %+v", res2)
	}
	if len(bridge.notifies) != 1 || !strings.Contains(bridge.notifies[0], "JP=JP") {
		t.Fatalf("expected 1 notify, got %+v", bridge.notifies)
	}

	view, _, err := rt.RunGetView(context.Background(), instFull, fullScript)
	if err != nil {
		t.Fatalf("RunGetView failed: %v", err)
	}
	if len(view.Summary) != 1 || view.Summary[0].Value != "JP" || len(view.Tables) != 1 {
		t.Fatalf("unexpected view spec: %+v", view)
	}

	nLogs, err := rt.RunNotify(context.Background(), instFull, fullScript, NotifyPayload{Title: "Hello", Message: "World"})
	if err != nil || len(nLogs) != 1 {
		t.Fatalf("RunNotify failed: err=%v logs=%+v", err, nLogs)
	}
}

func TestManagerMarketInstallUpgradeAndStats(t *testing.T) {
	v1Manifest := `{
  "id": "demo-plugin",
  "name": "Demo Plugin",
  "description": "A demo plugin",
  "icon": "icon.svg",
  "author": "gangz1o",
  "authorUrl": "https://github.com/gangz1o",
  "version": "1.0.0",
  "labels": ["AI"],
  "capabilities": ["compile"],
  "permissions": [],
  "configSchema": [{"key":"mode","label":"Mode","type":"string","default":"fast"}]
}`
	v1Main := `function onCompile(config, ctx) { return config; }`
	v1SHA := ComputeBundleSHA256([]byte(v1Manifest), []byte(v1Main))

	v2Manifest := `{
  "id": "demo-plugin",
  "name": "Demo Plugin",
  "description": "A demo plugin v2",
  "icon": "icon.svg",
  "author": "gangz1o",
  "authorUrl": "https://github.com/gangz1o",
  "version": "1.1.0",
  "labels": ["AI"],
  "capabilities": ["compile", "cron"],
  "permissions": ["http"],
  "defaultCron": "0 8 * * *",
  "configSchema": [{"key":"mode","label":"Mode","type":"string","default":"fast"}]
}`
	v2Main := `function onCompile(config, ctx) { return config; } function onCron(ctx) {}`
	v2SHA := ComputeBundleSHA256([]byte(v2Manifest), []byte(v2Main))

	var mu sync.Mutex
	serveV2 := false
	installReports := 0

	mux := http.NewServeMux()
	mux.HandleFunc("/registry.json", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		isV2 := serveV2
		mu.Unlock()
		var mf Manifest
		sha := v1SHA
		if isV2 {
			_ = json.Unmarshal([]byte(v2Manifest), &mf)
			sha = v2SHA
		} else {
			_ = json.Unmarshal([]byte(v1Manifest), &mf)
		}
		doc := RegistryDocument{
			SchemaVersion: 1,
			RepoName:      "Mock Repo",
			Plugins:       []RegistryEntry{{Manifest: mf, SHA256: sha, UpdatedAt: "2026-12-29T00:00:00Z"}},
		}
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("/plugins/demo-plugin/plugin.json", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		isV2 := serveV2
		mu.Unlock()
		if isV2 {
			_, _ = w.Write([]byte(v2Manifest))
		} else {
			_, _ = w.Write([]byte(v1Manifest))
		}
	})
	mux.HandleFunc("/plugins/demo-plugin/main.js", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		isV2 := serveV2
		mu.Unlock()
		if isV2 {
			_, _ = w.Write([]byte(v2Main))
		} else {
			_, _ = w.Write([]byte(v1Main))
		}
	})
	mux.HandleFunc("/plugins/demo-plugin/icon.svg", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`))
	})
	mux.HandleFunc("/plugins/demo-plugin/README.md", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# Demo Plugin\nHello!"))
	})
	mux.HandleFunc("/api/v1/stats", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"stats": map[string]int64{
				"127.0.0.1/demo-plugin": 420,
			},
		})
	})
	mux.HandleFunc("/api/v1/stats/install", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		installReports++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	mgr := NewManager(t.TempDir(), false, &mockBridge{})
	mgr.Market().allowPrivateTestURLs = true

	// Configure mock repo + stats URL
	tBool := true
	_, err := mgr.SaveReposConfig([]RepoConfig{
		{ID: DefaultOfficialRepoID, Name: "Mock Official", URL: srv.URL, Branch: "main", Trust: TrustOfficial, Enabled: true},
	}, srv.URL, &tBool)
	if err != nil {
		t.Fatalf("SaveReposConfig failed: %v", err)
	}

	// Browse market
	res, err := mgr.BrowseMarket(context.Background(), "", "", "", "downloads", true)
	if err != nil {
		t.Fatalf("BrowseMarket failed: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].ID != "demo-plugin" || res.Items[0].Downloads != 420 {
		t.Fatalf("unexpected browse result: %+v", res)
	}

	// Install v1
	inst, err := mgr.Install(context.Background(), DefaultOfficialRepoID, "demo-plugin", nil)
	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if inst.Manifest.Version != "1.0.0" || !inst.HasLocalIcon {
		t.Fatalf("unexpected installed plugin: %+v", inst)
	}

	// Enable plugin
	inst, needsCompile, err := mgr.UpdateConfig("demo-plugin", true, map[string]any{"mode": "turbo"}, "", nil)
	if err != nil || !needsCompile || !inst.Enabled {
		t.Fatalf("UpdateConfig failed: err=%v needsCompile=%v enabled=%v", err, needsCompile, inst.Enabled)
	}

	// Switch mock repo to v2 (adds "http" permission!)
	mu.Lock()
	serveV2 = true
	mu.Unlock()

	// Upgrade without approving new permission must return PermissionUpgradeError
	_, _, err = mgr.Upgrade(context.Background(), "demo-plugin", nil)
	var permErr *PermissionUpgradeError
	if !errors.As(err, &permErr) || len(permErr.NewPermissions) != 1 || permErr.NewPermissions[0] != PermHTTP {
		t.Fatalf("expected PermissionUpgradeError for http, got: %v", err)
	}

	// Upgrade with explicit approval succeeds and preserves user settings
	upgraded, needsCompile, err := mgr.Upgrade(context.Background(), "demo-plugin", []string{PermHTTP})
	if err != nil || !needsCompile || upgraded.Manifest.Version != "1.1.0" {
		t.Fatalf("Upgrade with approval failed: err=%v needsCompile=%v ver=%s", err, needsCompile, upgraded.Manifest.Version)
	}
	if upgraded.Settings["mode"] != "turbo" {
		t.Fatalf("expected user setting preserved after upgrade, got %+v", upgraded.Settings)
	}

	// Cron job should now be exported
	jobs := mgr.ExportCronJobs()
	if len(jobs) != 1 || jobs[0].Cron != "0 8 * * *" {
		t.Fatalf("expected 1 exported cron job, got %+v", jobs)
	}

	// Uninstall cleans up
	needsCompile, err = mgr.Uninstall("demo-plugin")
	if err != nil || !needsCompile {
		t.Fatalf("Uninstall failed: err=%v needsCompile=%v", err, needsCompile)
	}
	installedList, _ := mgr.ListInstalled(context.Background(), false)
	if len(installedList) != 0 {
		t.Fatalf("expected empty installed list after uninstall, got %d", len(installedList))
	}
}

func TestInstalledPluginOmitsZeroLastRunAtInJSON(t *testing.T) {
	now := time.Now().UTC()
	inst := InstalledPlugin{
		ID:          "adguard-adblock",
		InstalledAt: now,
		UpdatedAt:   now,
	}
	raw, err := json.Marshal(inst)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if strings.Contains(string(raw), "lastRunAt") || strings.Contains(string(raw), "0001-01-01") {
		t.Fatalf("expected zero LastRunAt omitted from JSON, got: %s", string(raw))
	}
}

func TestDoPluginProxyHTTPDisablesKeepAliveReuse(t *testing.T) {
	// Verify two sequential requestThroughNode calls through the same probe proxy URL
	// open distinct proxy connections (never reusing an idle keep-alive socket from a prior node).
	var mu sync.Mutex
	remoteAddrs := map[string]int{}
	curNode := ""

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		remoteAddrs[r.RemoteAddr]++
		node := curNode
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("node=" + node))
	}))
	defer proxySrv.Close()

	bridge := &isolatedProxyMockBridge{
		proxyURL: proxySrv.URL,
		onSelect: func(node string) {
			mu.Lock()
			curNode = node
			mu.Unlock()
		},
	}
	rt := NewRuntime(NewStore(t.TempDir(), false), bridge)
	rt.allowPrivateHTTPForTest = true

	inst := InstalledPlugin{
		ID:      "probe-iso",
		Enabled: true,
		Manifest: Manifest{
			ID: "probe-iso", Name: "Probe", Version: "1.0.0", Author: "a",
			Capabilities: []string{CapAction},
			Permissions:  []string{PermProxyHTTP},
		},
		GrantedPermissions: []string{PermProxyHTTP},
	}
	script := `
function onAction(id, payload, ctx) {
  var a = ctx.http.requestThroughNode('NODE-A', { url: 'http://example.com/a' });
  var b = ctx.http.requestThroughNode('NODE-B', { url: 'http://example.com/b' });
  return { message: a.body + '|' + b.body };
}
`
	res, _, err := rt.RunAction(context.Background(), inst, script, "run", nil)
	if err != nil {
		t.Fatalf("RunAction failed: %v", err)
	}
	if res.Message != "node=NODE-A|node=NODE-B" {
		t.Fatalf("unexpected probe response: %q", res.Message)
	}
	mu.Lock()
	distinctConns := len(remoteAddrs)
	mu.Unlock()
	if distinctConns < 2 {
		t.Fatalf("expected >=2 distinct TCP connections for isolated per-node probes, got %d (%v)", distinctConns, remoteAddrs)
	}
}

type isolatedProxyMockBridge struct {
	mockBridge
	proxyURL string
	onSelect func(node string)
}

func (b *isolatedProxyMockBridge) WithIsolatedNodeProxy(_ context.Context, nodeName string, fn func(proxyURL string) error) error {
	if b.onSelect != nil {
		b.onSelect(nodeName)
	}
	return fn(b.proxyURL)
}
