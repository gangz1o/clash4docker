package autoswitch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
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
