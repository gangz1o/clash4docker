package netprobe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseGeoResponses(t *testing.T) {
	t.Run("ipsb", func(t *testing.T) {
		p, err := parseGeoResponse("ipsb", []byte(`{"ip":"104.28.1.2","country":"Hong Kong","country_code":"hk","region":"Central","city":"Hong Kong","asn":13335,"asn_organization":"Cloudflare, Inc."}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.IP != "104.28.1.2" || p.ASN != "AS13335" || p.Org != "Cloudflare, Inc." {
			t.Fatalf("unexpected profile: %+v", p)
		}
	})

	t.Run("ipip", func(t *testing.T) {
		p, err := parseGeoResponse("ipip", []byte(`{"ret":"ok","data":{"ip":"112.10.20.30","location":["中国","浙江","杭州","","电信"]}}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.CountryCode != "CN" || p.Region != "浙江" || p.City != "杭州" || p.Org != "电信" {
			t.Fatalf("unexpected ipip profile: %+v", p)
		}
	})

	t.Run("ipinfo", func(t *testing.T) {
		p, err := parseGeoResponse("ipinfo", []byte(`{"ip":"1.1.1.1","country":"AU","region":"QLD","city":"Brisbane","org":"AS13335 Cloudflare, Inc."}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.ASN != "AS13335" || p.Org != "Cloudflare, Inc." || p.CountryCode != "AU" {
			t.Fatalf("unexpected ipinfo profile: %+v", p)
		}
	})

	t.Run("cftrace", func(t *testing.T) {
		p, err := parseGeoResponse("cftrace", []byte("fl=12f\nip=203.0.113.5\nloc=SG\n"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.IP != "203.0.113.5" || p.CountryCode != "SG" {
			t.Fatalf("unexpected cftrace profile: %+v", p)
		}
	})
}

func TestAssessDualStack(t *testing.T) {
	v4Direct := &IPProfile{IP: "112.10.1.1", Version: "v4"}
	v4Proxy := &IPProfile{IP: "104.28.1.2", Version: "v4"}
	v6Direct := &IPProfile{IP: "240e:1234::1", Version: "v6"}
	v6Proxy := &IPProfile{IP: "2606:4700::2", Version: "v6"}

	cases := []struct {
		name     string
		running  bool
		proxy    DualStackResult
		direct   DualStackResult
		wantCode string
		wantLvl  string
	}{
		{"stopped", false, DualStackResult{}, DualStackResult{IPv4: v4Direct}, "proxy_stopped", "info"},
		{"unreachable", true, DualStackResult{}, DualStackResult{IPv4: v4Direct}, "proxy_unreachable", "warn"},
		{"same_v4", true, DualStackResult{IPv4: v4Direct}, DualStackResult{IPv4: v4Direct}, "proxy_same_as_direct", "warn"},
		{"ipv6_leak", true, DualStackResult{IPv4: v4Proxy, IPv6: v6Direct}, DualStackResult{IPv4: v4Direct, IPv6: v6Direct}, "ipv6_same_as_direct", "warn"},
		{"ipv6_direct_only", true, DualStackResult{IPv4: v4Proxy}, DualStackResult{IPv4: v4Direct, IPv6: v6Direct}, "ipv6_direct_only", "info"},
		{"dual_stack_ok", true, DualStackResult{IPv4: v4Proxy, IPv6: v6Proxy}, DualStackResult{IPv4: v4Direct, IPv6: v6Direct}, "dual_stack_ok", "ok"},
		{"v4_only_ok", true, DualStackResult{IPv4: v4Proxy}, DualStackResult{IPv4: v4Direct}, "v4_only", "ok"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := AssessDualStack(tc.running, tc.proxy, tc.direct)
			if got.Code != tc.wantCode || got.Level != tc.wantLvl {
				t.Fatalf("got (%s, %s), want (%s, %s)", got.Code, got.Level, tc.wantCode, tc.wantLvl)
			}
		})
	}
}

func TestProbePurityAndCache(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ip": "104.28.1.2",
			"isp": map[string]any{
				"asn": "AS13335",
				"org": "Cloudflare, Inc.",
				"isp": "Cloudflare, Inc.",
			},
			"location": map[string]any{
				"country":      "Hong Kong",
				"country_code": "HK",
			},
			"risk": map[string]any{
				"is_mobile":     false,
				"is_vpn":        false,
				"is_tor":        false,
				"is_proxy":      false,
				"is_datacenter": true,
				"risk_score":    15,
			},
		})
	}))
	defer srv.Close()

	p := NewProber()
	p.purityURLTemplate = srv.URL + "/%s"

	rep1 := p.ProbePurity(context.Background(), "104.28.1.2", "", false, false)
	if rep1.Error != "" || rep1.IPType != "datacenter" || rep1.RiskLevel != "medium" || rep1.ASN != "AS13335" || rep1.RiskScore != "15/100" || rep1.Cached {
		t.Fatalf("unexpected first purity report: %+v", rep1)
	}

	rep2 := p.ProbePurity(context.Background(), "104.28.1.2", "", false, false)
	if !rep2.Cached || calls != 1 {
		t.Fatalf("expected cached purity report on second call (calls=%d, cached=%v)", calls, rep2.Cached)
	}
}

func TestProbeConnectivityStoppedAndLive(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/openai" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/blocked" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer targetSrv.Close()

	// Simple local HTTP forward proxy for unit test.
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, r.RequestURI, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		w.WriteHeader(resp.StatusCode)
	}))
	defer proxySrv.Close()

	p := NewProber()
	p.connectTargets = []ConnectivityTarget{
		{ID: "google", Name: "Google", Group: "proxy", URL: targetSrv.URL + "/204"},
		{ID: "openai", Name: "OpenAI", Group: "proxy", URL: targetSrv.URL + "/openai"},
		{ID: "baidu", Name: "百度", Group: "direct", URL: targetSrv.URL + "/blocked"},
	}

	stopped := p.ProbeConnectivity(context.Background(), "", false, true)
	if stopped.ProxyRunning || len(stopped.Items) != 3 || stopped.Items[0].Reachable {
		t.Fatalf("unexpected stopped connectivity report: %+v", stopped)
	}

	live := p.ProbeConnectivity(context.Background(), proxySrv.URL, true, true)
	if !live.ProxyRunning || !live.Items[0].Reachable || !live.Items[1].Reachable || live.Items[2].Reachable {
		t.Fatalf("unexpected live connectivity results: %+v", live.Items)
	}
}
