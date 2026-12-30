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

func TestProbePurityCascadeAndZeroScoreGuard(t *testing.T) {
	t.Run("ippure primary via proxy", func(t *testing.T) {
		proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ip":             "103.42.183.106",
				"asn":            62468,
				"asOrganization": "HK UNITE TELECOMMUNICATIONS",
				"country":        "Hong Kong SAR China",
				"countryCode":    "HK",
				"fraudScore":     21,
				"isResidential":  false,
				"isBroadcast":    true,
			})
		}))
		defer proxySrv.Close()

		p := NewProber()
		p.puritySelfURL = "http://ippure.invalid/v1/info"
		p.purityProxyCheckTpl = ""
		p.purityURLTemplate = ""
		p.purityFallbackTpl = ""

		rep := p.ProbePurity(context.Background(), "103.42.183.106", proxySrv.URL, true, true)
		if rep.Error != "" || rep.Source != "ippure.com" || rep.RiskScore != "21/100" || rep.IPType != "datacenter" || rep.RiskLevel != "medium" || rep.ASN != "AS62468" || rep.CountryCode != "HK" {
			t.Fatalf("unexpected ippure report: %+v", rep)
		}
	})

	t.Run("ippure ip mismatch falls back to proxycheck", func(t *testing.T) {
		selfHits := 0
		pcHits := 0
		proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host == "ippure.invalid" {
				selfHits++
				// Simulate dual-stack IPv6 egress when querying IPv4 target.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ip":            "2400:cb00::1",
					"asn":           "AS62468",
					"fraudScore":    10,
					"isResidential": false,
				})
				return
			}
			pcHits++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"103.42.183.106": map[string]any{
					"asn":          "AS62468",
					"organisation": "VpsQuan L.L.C.",
					"country":      "Hong Kong",
					"isocode":      "HK",
					"proxy":        "yes",
					"type":         "VPN",
					"risk":         66,
				},
			})
		}))
		defer proxySrv.Close()

		p := NewProber()
		p.puritySelfURL = "http://ippure.invalid/v1/info"
		p.purityProxyCheckTpl = "http://proxycheck.invalid/v2/%s"
		p.purityURLTemplate = ""
		p.purityFallbackTpl = ""

		rep := p.ProbePurity(context.Background(), "103.42.183.106", proxySrv.URL, true, true)
		if selfHits != 1 || pcHits != 1 {
			t.Fatalf("expected Tier 1 -> Tier 2 cascade (selfHits=%d, pcHits=%d)", selfHits, pcHits)
		}
		if rep.Error != "" || rep.Source != "proxycheck.io" || rep.RiskScore != "66/100" || !rep.IsVPN || !rep.IsProxy || rep.RiskLevel != "medium" {
			t.Fatalf("unexpected proxycheck fallback report: %+v", rep)
		}
	})

	t.Run("ippure dubious zero datacenter score upgrades via proxycheck and handles string asn", func(t *testing.T) {
		selfHits := 0
		pcHits := 0
		proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host == "ippure.invalid" {
				selfHits++
				_ = json.NewEncoder(w).Encode(map[string]any{
					"ip":            "45.33.32.156",
					"asn":           "AS63949",
					"fraudScore":    0,
					"isResidential": false,
				})
				return
			}
			pcHits++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"45.33.32.156": map[string]any{
					"asn":          "AS63949",
					"organisation": "Linode",
					"country":      "United States",
					"isocode":      "US",
					"proxy":        "no",
					"type":         "Hosting",
					"risk":         33,
				},
			})
		}))
		defer proxySrv.Close()

		p := NewProber()
		p.puritySelfURL = "http://ippure.invalid/v1/info"
		p.purityProxyCheckTpl = "http://proxycheck.invalid/v2/%s"
		p.purityURLTemplate = ""
		p.purityFallbackTpl = ""

		rep := p.ProbePurity(context.Background(), "45.33.32.156", proxySrv.URL, true, true)
		if selfHits != 1 || pcHits != 1 || rep.Source != "proxycheck.io" || rep.RiskScore != "33/100" {
			t.Fatalf("expected dubious DC 0/100 upgraded by proxycheck (selfHits=%d pcHits=%d): %+v", selfHits, pcHits, rep)
		}
	})

	t.Run("ipquery datacenter zero score derives non-zero fallback", func(t *testing.T) {
		iqSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ip": "149.28.128.1",
				"isp": map[string]any{
					"asn": "AS20473",
					"org": "The Constant Company, LLC",
				},
				"location": map[string]any{
					"country":      "Singapore",
					"country_code": "SG",
				},
				"risk": map[string]any{
					"is_datacenter": true,
					"risk_score":    0,
				},
			})
		}))
		defer iqSrv.Close()

		p := NewProber()
		p.puritySelfURL = ""
		p.purityProxyCheckTpl = ""
		p.purityURLTemplate = iqSrv.URL + "/%s"
		p.purityFallbackTpl = ""

		rep := p.ProbePurity(context.Background(), "149.28.128.1", "", false, true)
		if rep.Error != "" || rep.Source != "ipquery.io" || rep.RiskScore != "40/100" || rep.RiskLevel != "medium" || rep.IPType != "datacenter" {
			t.Fatalf("expected ipquery DC zero-score derived to 40/100, got: %+v", rep)
		}
	})

	t.Run("ipquery clean residential preserves 0/100", func(t *testing.T) {
		iqSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ip": "73.15.20.1",
				"isp": map[string]any{
					"asn": "AS7922",
					"org": "Comcast Cable Communications, LLC",
				},
				"location": map[string]any{
					"country":      "United States",
					"country_code": "US",
				},
				"risk": map[string]any{
					"is_datacenter": false,
					"risk_score":    0,
				},
			})
		}))
		defer iqSrv.Close()

		p := NewProber()
		p.puritySelfURL = ""
		p.purityProxyCheckTpl = ""
		p.purityURLTemplate = iqSrv.URL + "/%s"
		p.purityFallbackTpl = ""

		rep := p.ProbePurity(context.Background(), "73.15.20.1", "", false, true)
		if rep.Error != "" || rep.RiskScore != "0/100" || rep.RiskLevel != "low" || rep.IPType != "residential" {
			t.Fatalf("expected clean residential preserved at 0/100, got: %+v", rep)
		}
	})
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
