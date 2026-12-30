package autoswitch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gangz1o/clash4docker/internal/audit"
	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/mihomo"
	"github.com/gangz1o/clash4docker/internal/netprobe"
)

func TestScoringModesAndWeights(t *testing.T) {
	// Node A: fast (100ms -> lat 93.3) but high risk (80 -> purity 20)
	// Node B: moderate (300ms -> lat 80.0) and clean (10 -> purity 90)
	balanced := config.AutoSwitchPolicy{Mode: config.AutoSwitchBalanced, EnableRiskCheck: true, MaxLatencyMs: 1500}
	_, _, scoreA := ScoreNode(balanced, 100, 80, true)
	_, _, scoreB := ScoreNode(balanced, 300, 10, true)
	if scoreB <= scoreA {
		t.Fatalf("balanced mode should prefer clean Node B (%.1f) over risky Node A (%.1f)", scoreB, scoreA)
	}

	riskFirst := config.AutoSwitchPolicy{Mode: config.AutoSwitchRiskFirst, EnableRiskCheck: true, MaxLatencyMs: 1500}
	_, _, rA := ScoreNode(riskFirst, 100, 80, true)
	_, _, rB := ScoreNode(riskFirst, 300, 10, true)
	if rB-rA <= scoreB-scoreA {
		t.Fatalf("risk_first should widen advantage for clean node: risk_first=%.1f vs balanced=%.1f", rB-rA, scoreB-scoreA)
	}

	latFirst := config.AutoSwitchPolicy{Mode: config.AutoSwitchLatencyFirst, EnableRiskCheck: true, MaxLatencyMs: 1500}
	_, _, lA := ScoreNode(latFirst, 50, 40, true)
	_, _, lB := ScoreNode(latFirst, 900, 10, true)
	if lA <= lB {
		t.Fatalf("latency_first should prefer 50ms node (%.1f) over 900ms node (%.1f)", lA, lB)
	}

	// Risk check disabled => pure latency score.
	noRisk := config.AutoSwitchPolicy{Mode: config.AutoSwitchRiskFirst, EnableRiskCheck: false, MaxLatencyMs: 1500}
	latScore, purScore, total := ScoreNode(noRisk, 150, 95, true)
	if purScore != 0 || total != latScore {
		t.Fatalf("expected pure latency score when risk check disabled, got lat=%.1f pur=%.1f total=%.1f", latScore, purScore, total)
	}
}

func TestDecideSwitchHysteresisCooldownAndFailover(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	policy := config.AutoSwitchPolicy{
		EnableRiskCheck: true,
		MinScoreDelta:   10,
		CooldownMinutes: 15,
		MaxRiskScore:    70,
	}

	// 1. Delta below threshold -> stay.
	evals := []config.NodeEvaluation{
		{Node: "HK-1", Alive: true, LatencyMs: 120, RiskScore: 20, TotalScore: 80},
		{Node: "HK-2", Alive: true, LatencyMs: 90, RiskScore: 15, TotalScore: 87},
	}
	d := DecideSwitch(policy, "HK-1", config.PolicyRuntimeState{}, evals, now)
	if d.ShouldSwitch {
		t.Fatalf("expected no switch when delta (7) < minScoreDelta (10): %+v", d)
	}

	// 2. Delta >= threshold but within cooldown -> stay.
	evals[1].TotalScore = 95
	recentSwitch := config.PolicyRuntimeState{LastSwitchedAt: now.Add(-5 * time.Minute)}
	d = DecideSwitch(policy, "HK-1", recentSwitch, evals, now)
	if d.ShouldSwitch {
		t.Fatalf("expected cooldown to suppress switch: %+v", d)
	}

	// 3. Past cooldown and delta >= threshold -> switch!
	oldSwitch := config.PolicyRuntimeState{LastSwitchedAt: now.Add(-20 * time.Minute)}
	d = DecideSwitch(policy, "HK-1", oldSwitch, evals, now)
	if !d.ShouldSwitch || d.TargetNode != "HK-2" {
		t.Fatalf("expected switch to HK-2, got %+v", d)
	}

	// 4. Current node exceeds MaxRiskScore -> immediate failover even inside cooldown!
	evals[0].RiskScore = 85
	evals[0].TotalScore = 82
	evals[1].RiskScore = 15
	evals[1].TotalScore = 84 // small delta, inside cooldown
	d = DecideSwitch(policy, "HK-1", recentSwitch, evals, now)
	if !d.ShouldSwitch || !d.Failover || d.TargetNode != "HK-2" {
		t.Fatalf("expected immediate risk failover to HK-2, got %+v", d)
	}

	// 5. Current node dead -> immediate failover even inside cooldown!
	evals[0].Alive = false
	evals[0].RiskScore = 10
	d = DecideSwitch(policy, "HK-1", recentSwitch, evals, now)
	if !d.ShouldSwitch || !d.Failover || d.TargetNode != "HK-2" {
		t.Fatalf("expected dead-node failover to HK-2, got %+v", d)
	}
}

func TestFilterCandidatesSkipsBuiltinsGroupsAndAppliesRegex(t *testing.T) {
	group := mihomo.ProxyInfo{
		Name: "AI",
		Type: "Selector",
		All:  []string{"DIRECT", "REJECT", "SubGroup", "HK-01", "JP-01", "US-01"},
	}
	all := map[string]mihomo.ProxyInfo{
		"SubGroup": {Name: "SubGroup", Type: "URLTest"},
		"HK-01":    {Name: "HK-01", Type: "Vless"},
		"JP-01":    {Name: "JP-01", Type: "Shadowsocks"},
		"US-01":    {Name: "US-01", Type: "Trojan"},
	}
	got, err := FilterCandidates(group, all, "JP|US")
	if err != nil {
		t.Fatalf("FilterCandidates failed: %v", err)
	}
	if len(got) != 2 || got[0] != "JP-01" || got[1] != "US-01" {
		t.Fatalf("unexpected filtered candidates: %+v", got)
	}
}

func TestPing0RiskParsingAndEndToEndEngineRun(t *testing.T) {
	var mu sync.Mutex
	selected := map[string]string{
		"AI-OUT":                "US-Dirty",
		compiler.ProbeGroupName: "DIRECT",
	}
	probeSelections := []string{}

	// Mock Mihomo Controller API.
	mihomoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proxies":
			mu.Lock()
			resp := map[string]any{
				"proxies": map[string]any{
					"AI-OUT": map[string]any{
						"name": "AI-OUT",
						"type": "Selector",
						"now":  selected["AI-OUT"],
						"all":  []string{"US-Dirty", "JP-Clean", "Dead-Node", "DIRECT"},
					},
					compiler.ProbeGroupName: map[string]any{
						"name":   compiler.ProbeGroupName,
						"type":   "Selector",
						"hidden": true,
						"now":    selected[compiler.ProbeGroupName],
						"all":    []string{"US-Dirty", "JP-Clean", "Dead-Node", "DIRECT"},
					},
					"US-Dirty":  map[string]any{"name": "US-Dirty", "type": "Vless"},
					"JP-Clean":  map[string]any{"name": "JP-Clean", "type": "Vless"},
					"Dead-Node": map[string]any{"name": "Dead-Node", "type": "Vless"},
				},
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(resp)

		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/delay"):
			node := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/proxies/"), "/delay")
			switch node {
			case "US-Dirty":
				_ = json.NewEncoder(w).Encode(map[string]int{"delay": 110})
			case "JP-Clean":
				_ = json.NewEncoder(w).Encode(map[string]int{"delay": 180})
			default:
				w.WriteHeader(http.StatusGatewayTimeout)
			}

		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/proxies/"):
			grp := strings.TrimPrefix(r.URL.Path, "/proxies/")
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			selected[grp] = body.Name
			if grp == compiler.ProbeGroupName {
				probeSelections = append(probeSelections, body.Name)
			}
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mihomoSrv.Close()

	// Mock HTTP proxy that serves ping0 JSON differently based on which node __glash_probe__ currently points to!
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		activeProbe := selected[compiler.ProbeGroupName]
		mu.Unlock()
		switch activeProbe {
		case "US-Dirty":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ip":           "203.0.113.10",
				"iprisk":       "82%",
				"type":         "机房IP",
				"country_code": "US",
			})
		case "JP-Clean":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ip":           "198.51.100.20",
				"iprisk":       "8%",
				"type":         "住宅IP",
				"country_code": "JP",
			})
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer proxySrv.Close()

	origPing0 := ping0GeoURL
	t.Cleanup(func() { ping0GeoURL = origPing0 })
	// Use http:// URL so Go's HTTP proxy transport forwards plain HTTP requests directly to proxySrv.
	ping0GeoURL = "http://ping0.invalid/geo/json"

	proxyURL, err := url.Parse(proxySrv.URL)
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	probePort, err := strconv.Atoi(proxyURL.Port())
	if err != nil {
		t.Fatalf("parse proxy port: %v", err)
	}

	store := config.NewStore(t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatalf("store init: %v", err)
	}
	cfg := config.DefaultAutoSwitchConfig()
	cfg.ProbePort = probePort
	if err := store.SaveAutoSwitch(cfg); err != nil {
		t.Fatalf("save autoswitch config: %v", err)
	}

	mockCtrl := fakeController{running: true, client: mihomo.NewClient(mihomoSrv.URL, "")}
	engine := newEngineWithController(store, mockCtrl, netprobe.NewProber(), audit.NewLogger(""))

	savedPolicy, probeChanged, err := engine.SavePolicy(config.AutoSwitchPolicy{
		Name:            "AI 出口优选",
		Enabled:         true,
		Group:           "AI-OUT",
		Mode:            config.AutoSwitchRiskFirst,
		EnableRiskCheck: true,
		RiskProvider:    config.RiskProviderPing0,
		IntervalMinutes: 10,
		MinScoreDelta:   10,
		CooldownMinutes: 15,
		MaxRiskScore:    70,
	})
	if err != nil {
		t.Fatalf("SavePolicy failed: %v", err)
	}
	if !probeChanged {
		t.Fatalf("expected probeChanged=true when enabling first risk policy")
	}

	// 1. Dry-run evaluates and restores __glash_probe__ without switching AI-OUT.
	dryRes, err := engine.RunPolicy(context.Background(), savedPolicy.ID, true)
	if err != nil {
		t.Fatalf("RunPolicy dryRun failed: %v", err)
	}
	if dryRes.Switched {
		t.Fatalf("expected Switched=false on dryRun")
	}
	mu.Lock()
	afterDryBiz := selected["AI-OUT"]
	afterDryProbe := selected[compiler.ProbeGroupName]
	mu.Unlock()
	if afterDryBiz != "US-Dirty" {
		t.Fatalf("dryRun must not switch business group, got %q", afterDryBiz)
	}
	if afterDryProbe != "DIRECT" {
		t.Fatalf("expected __glash_probe__ restored to DIRECT, got %q (history: %v)", afterDryProbe, probeSelections)
	}

	// 2. Live run switches AI-OUT from US-Dirty (82% risk) to JP-Clean (8% risk) and persists state.
	liveRes, err := engine.RunPolicy(context.Background(), savedPolicy.ID, false)
	if err != nil {
		t.Fatalf("RunPolicy live failed: %v", err)
	}
	if !liveRes.Switched || liveRes.State.CurrentNode != "JP-Clean" || liveRes.State.LastSelected != "JP-Clean" {
		t.Fatalf("expected live switch to JP-Clean, got %+v", liveRes)
	}
	if len(liveRes.State.Scores) != 3 || liveRes.State.Scores[0].Node != "JP-Clean" || liveRes.State.Scores[2].Alive {
		t.Fatalf("unexpected sorted scores: %+v", liveRes.State.Scores)
	}
	mu.Lock()
	afterLiveBiz := selected["AI-OUT"]
	afterLiveProbe := selected[compiler.ProbeGroupName]
	mu.Unlock()
	if afterLiveBiz != "JP-Clean" {
		t.Fatalf("expected AI-OUT switched to JP-Clean, got %q", afterLiveBiz)
	}
	if afterLiveProbe != "DIRECT" {
		t.Fatalf("expected __glash_probe__ restored to DIRECT after live run, got %q", afterLiveProbe)
	}

	// 3. Simulate container restart resetting AI-OUT -> RestorePersistedSelections restores JP-Clean.
	mu.Lock()
	selected["AI-OUT"] = "US-Dirty"
	mu.Unlock()
	engine.RestorePersistedSelections(context.Background())
	mu.Lock()
	restored := selected["AI-OUT"]
	mu.Unlock()
	if restored != "JP-Clean" {
		t.Fatalf("expected RestorePersistedSelections to restore JP-Clean, got %q", restored)
	}
}

type fakeController struct {
	running bool
	client  *mihomo.Client
}

func (f fakeController) IsRunning() bool        { return f.running }
func (f fakeController) Client() *mihomo.Client { return f.client }

func TestTopKRiskNoOscillationAndConflictRejection(t *testing.T) {
	// Verify that with >TopK nodes (TopK=2, 5 alive nodes) where probed datacenter nodes
	// have risk=50 (purity=50, total<80), unprobed nodes (RiskScore=-1) NEVER beat probed nodes
	// and never cause round-to-round oscillation.
	policy := config.AutoSwitchPolicy{
		Name:            "TopK-Stable",
		Enabled:         true,
		Group:           "PROXY",
		Mode:            config.AutoSwitchRiskFirst,
		EnableRiskCheck: true,
		RiskTopK:        2,
		MinScoreDelta:   5,
		CooldownMinutes: 0,
		MaxLatencyMs:    1500,
	}

	evals := []config.NodeEvaluation{
		{Node: "Node-1", Alive: true, LatencyMs: 50, RiskScore: 50},  // probed DC node
		{Node: "Node-2", Alive: true, LatencyMs: 60, RiskScore: 45},  // probed DC node (cleanest)
		{Node: "Node-3", Alive: true, LatencyMs: 70, RiskScore: -1},  // outside Top-K (unprobed!)
		{Node: "Node-4", Alive: true, LatencyMs: 40, RiskScore: -1},  // risk probe failed!
		{Node: "Node-5", Alive: true, LatencyMs: 120, RiskScore: -1}, // outside Top-K
	}
	for i := range evals {
		lat, pur, tot := ScoreNodeWithPolicy(policy, evals[i].LatencyMs, evals[i].RiskScore, evals[i].RiskScore >= 0, true)
		evals[i].LatencyScore = lat
		evals[i].PurityScore = pur
		evals[i].TotalScore = tot
	}
	SortEvaluations(evals)
	if evals[0].Node != "Node-2" {
		t.Fatalf("expected probed Node-2 to rank #1 over unprobed/failed nodes, got %+v", evals)
	}
	dec := DecideSwitch(policy, "Node-1", config.PolicyRuntimeState{}, evals, time.Now())
	if dec.TargetNode == "Node-3" || dec.TargetNode == "Node-4" || dec.TargetNode == "Node-5" {
		t.Fatalf("unprobed/risk-failed node must never be selected when probed nodes exist: %+v", dec)
	}

	// Verify graceful degradation to latency-only ranking when ALL risk probes fail.
	allFailed := []config.NodeEvaluation{
		{Node: "Slow", Alive: true, LatencyMs: 300, RiskScore: -1},
		{Node: "Fast", Alive: true, LatencyMs: 40, RiskScore: -1},
	}
	for i := range allFailed {
		lat, pur, tot := ScoreNodeWithPolicy(policy, allFailed[i].LatencyMs, allFailed[i].RiskScore, false, false)
		allFailed[i].LatencyScore = lat
		allFailed[i].PurityScore = pur
		allFailed[i].TotalScore = tot
	}
	SortEvaluations(allFailed)
	decAllFail := DecideSwitch(policy, "Slow", config.PolicyRuntimeState{}, allFailed, time.Now())
	if !decAllFail.ShouldSwitch || decAllFail.TargetNode != "Fast" {
		t.Fatalf("expected pure-latency fallback to Fast when all risk probes fail, got %+v", decAllFail)
	}

	// Verify SavePolicy rejects enabling two conflicting policies on the same Group.
	store := config.NewStore(t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatalf("store init: %v", err)
	}
	eng := newEngineWithController(store, fakeController{}, netprobe.NewProber(), audit.NewLogger(""))
	if _, _, err := eng.SavePolicy(config.AutoSwitchPolicy{
		Name: "P1", Enabled: true, Group: "AI", Mode: config.AutoSwitchBalanced,
	}); err != nil {
		t.Fatalf("first policy save failed: %v", err)
	}
	if _, _, err := eng.SavePolicy(config.AutoSwitchPolicy{
		Name: "P2", Enabled: true, Group: "AI", Mode: config.AutoSwitchRiskFirst,
	}); err == nil {
		t.Fatalf("expected conflict error when enabling second policy on same group AI")
	}
	// Disabled second policy on same group is allowed.
	if _, _, err := eng.SavePolicy(config.AutoSwitchPolicy{
		Name: "P2-disabled", Enabled: false, Group: "AI", Mode: config.AutoSwitchRiskFirst,
	}); err != nil {
		t.Fatalf("disabled second policy should be allowed: %v", err)
	}
}

func TestEngineZeroPolicyParkEventWakeStopWaitAndScoreCap(t *testing.T) {
	// 1. Score capping keeps top 50 alive + current node (<=51) for large subscriptions.
	evals := make([]config.NodeEvaluation, 120)
	for i := range evals {
		evals[i] = config.NodeEvaluation{
			Node:       fmt.Sprintf("Node-%03d", i),
			Alive:      i < 90,
			TotalScore: float64(100 - i),
		}
	}
	trimmed := trimPersistedScores(evals, "Node-075", maxPersistedScores)
	if len(trimmed) != 51 {
		t.Fatalf("expected 50 top alive + 1 current node = 51, got %d", len(trimmed))
	}
	if trimmed[50].Node != "Node-075" {
		t.Fatalf("expected current node appended, got %q", trimmed[50].Node)
	}
	// If current node is already in top 50, total stays 50.
	trimmed2 := trimPersistedScores(evals, "Node-005", maxPersistedScores)
	if len(trimmed2) != 50 {
		t.Fatalf("expected 50 when current node is already in top 50, got %d", len(trimmed2))
	}

	// 2. Event-driven loop parks with 0 polls when 0 policies enabled or paused or stopped,
	//    wakes on NotifyConfigChanged/NotifyCoreState, and Stop() waits for in-flight RunPolicy.
	var proxyHits atomic.Int32
	inFlightStarted := make(chan struct{}, 1)
	releaseRun := make(chan struct{})

	mihomoSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/proxies" {
			proxyHits.Add(1)
			select {
			case inFlightStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseRun:
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"proxies": map[string]any{
					"PROXY": map[string]any{"name": "PROXY", "type": "Selector", "now": "N1", "all": []string{"N1"}},
					"N1":    map[string]any{"name": "N1", "type": "Vless"},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]int{"delay": 50})
	}))
	defer mihomoSrv.Close()

	store := config.NewStore(t.TempDir())
	if err := store.Init(); err != nil {
		t.Fatalf("store init: %v", err)
	}
	ctrl := fakeController{running: true, client: mihomo.NewClient(mihomoSrv.URL, "")}
	eng := newEngineWithController(store, ctrl, netprobe.NewProber(), audit.NewLogger(""))
	eng.NotifyCoreState(true)

	// 0 enabled policies -> nextDueDelay reports no work (parks indefinitely).
	if _, hasWork := eng.nextDueDelay(); hasWork {
		t.Fatal("expected hasWork=false with 0 enabled policies")
	}
	eng.Start()
	time.Sleep(50 * time.Millisecond)
	if proxyHits.Load() != 0 {
		t.Fatalf("expected 0 proxy hits with 0 policies, got %d", proxyHits.Load())
	}

	// Pause engine, add enabled policy -> still parks with 0 hits while paused.
	eng.SetPaused(true)
	if _, _, err := eng.SavePolicy(config.AutoSwitchPolicy{
		Name: "Auto", Enabled: true, Group: "PROXY", Mode: config.AutoSwitchLatencyFirst, IntervalMinutes: 10,
	}); err != nil {
		t.Fatalf("SavePolicy failed: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if proxyHits.Load() != 0 {
		t.Fatalf("expected 0 proxy hits while paused, got %d", proxyHits.Load())
	}

	// Unpause -> wakes immediately and dispatches RunPolicy.
	eng.SetPaused(false)
	select {
	case <-inFlightStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("expected RunPolicy to wake and start after SetPaused(false)")
	}

	// Engine.Stop() cancels runCtx and waits until the in-flight RunPolicy goroutine finishes.
	stopDone := make(chan struct{})
	go func() {
		eng.Stop()
		close(stopDone)
	}()
	close(releaseRun)
	select {
	case <-stopDone:
	case <-time.After(3 * time.Second):
		t.Fatal("Engine.Stop() did not finish waiting for in-flight RunPolicy goroutine")
	}
}

func TestParsePurityScoreZeroGuardAndPing0IsIDC(t *testing.T) {
	// Guard against datacenter/proxy reports carrying bogus "0/100".
	if got := parsePurityScore(netprobe.PurityReport{
		IPType:       "datacenter",
		RiskLevel:    "medium",
		RiskScore:    "0/100",
		IsDatacenter: true,
	}); got != 40 {
		t.Fatalf("expected datacenter 0/100 guarded to 40, got %d", got)
	}
	if got := parsePurityScore(netprobe.PurityReport{
		IPType:       "datacenter",
		RiskLevel:    "medium",
		RiskScore:    "0/100",
		IsDatacenter: true,
		IsProxy:      true,
	}); got != 65 {
		t.Fatalf("expected proxy+datacenter 0/100 guarded to 65, got %d", got)
	}
	// Clean residential 0/100 must be preserved.
	if got := parsePurityScore(netprobe.PurityReport{
		IPType:    "residential",
		RiskLevel: "low",
		RiskScore: "0/100",
	}); got != 0 {
		t.Fatalf("expected clean residential 0/100 preserved, got %d", got)
	}

	// Verify modern ping0.cc JSON payload with boolean `isidc` and Chinese province/country fields.
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ip":       "103.42.183.106",
			"country":  "中国",
			"province": "香港",
			"city":     "香港",
			"asn":      "AS62468",
			"org":      "HK UNITE TELECOMMUNICATIONS",
			"isidc":    true,
			"iprisk":   16,
		})
	}))
	defer proxySrv.Close()

	origPing0 := ping0GeoURL
	t.Cleanup(func() { ping0GeoURL = origPing0 })
	ping0GeoURL = "http://ping0.invalid/geo/json"

	res, err := fetchPing0Risk(context.Background(), proxySrv.URL)
	if err != nil {
		t.Fatalf("fetchPing0Risk failed: %v", err)
	}
	if res.IP != "103.42.183.106" || res.IPType != "datacenter" || res.CountryCode != "HK" || res.RiskScore != 16 || res.RiskLevel != "medium" {
		t.Fatalf("unexpected modern ping0 result: %+v", res)
	}
}
