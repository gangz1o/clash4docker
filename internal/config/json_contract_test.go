package config

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEmptySlicesMarshalAsJSONArray(t *testing.T) {
	t.Run("HomeGatewayConfig zero and default", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cfg  HomeGatewayConfig
		}{
			{
				name: "zero-value",
				cfg: HomeGatewayConfig{
					Endpoints: []HomeEndpoint{{ID: "ep1", Name: "Home"}},
				},
			},
			{
				name: "default",
				cfg:  DefaultHomeGatewayConfig(),
			},
		} {
			raw, err := json.Marshal(tc.cfg)
			if err != nil {
				t.Fatalf("%s marshal failed: %v", tc.name, err)
			}
			s := string(raw)
			for _, want := range []string{`"mappings":[]`, `"advertiseRoutes":[]`} {
				if !strings.Contains(s, want) {
					t.Fatalf("%s JSON missing %s: %s", tc.name, want, s)
				}
			}
			if tc.name == "zero-value" && !strings.Contains(s, `"allowedLans":[]`) {
				t.Fatalf("%s JSON missing \"allowedLans\":[]: %s", tc.name, s)
			}
			if strings.Contains(s, `"mappings":null`) ||
				strings.Contains(s, `"advertiseRoutes":null`) ||
				strings.Contains(s, `"allowedLans":null`) ||
				strings.Contains(s, `"endpoints":null`) {
				t.Fatalf("%s JSON emitted null for slice field: %s", tc.name, s)
			}
		}

		// Also verify pure empty HomeGatewayConfig{} emits "endpoints":[].
		raw, err := json.Marshal(HomeGatewayConfig{})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"endpoints":[]`, `"advertiseRoutes":[]`, `"mappings":[]`} {
			if !strings.Contains(string(raw), want) {
				t.Fatalf("empty HomeGatewayConfig JSON missing %s: %s", want, raw)
			}
		}
	})

	t.Run("SnifferSettings zero and cleared", func(t *testing.T) {
		for _, sniffer := range []SnifferSettings{
			{},
			{Override: true, Enable: true, SkipDomain: []string{}},
		} {
			raw, err := json.Marshal(sniffer)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"skipDomain":[]`) {
				t.Fatalf("SnifferSettings JSON missing \"skipDomain\":[]: %s", raw)
			}
		}
	})

	t.Run("ProxyChain zero and cloned", func(t *testing.T) {
		for _, ch := range []ProxyChain{
			{ID: "c1", Name: "Chain 1"},
			CloneProxyChains([]ProxyChain{{ID: "c2", Name: "Chain 2"}})[0],
		} {
			raw, err := json.Marshal(ch)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), `"addToGroups":[]`) {
				t.Fatalf("ProxyChain JSON missing \"addToGroups\":[]: %s", raw)
			}
		}
	})

	t.Run("Store round-trip normalizes empty slices", func(t *testing.T) {
		st := NewStore(t.TempDir())
		if err := st.Init(); err != nil {
			t.Fatal(err)
		}
		homeCfg, err := st.LoadHomeGateway()
		if err != nil {
			t.Fatal(err)
		}
		homeCfg.Endpoints = []HomeEndpoint{{ID: "ep1", Name: "Snell", Protocol: HomeProtocolSnell, Port: 10815}}
		if err := st.SaveHomeGateway(homeCfg); err != nil {
			t.Fatal(err)
		}
		loadedHome, err := st.LoadHomeGateway()
		if err != nil {
			t.Fatal(err)
		}
		rawHome, _ := json.Marshal(loadedHome)
		for _, want := range []string{`"mappings":[]`, `"advertiseRoutes":[]`, `"allowedLans":[]`} {
			if !strings.Contains(string(rawHome), want) {
				t.Fatalf("loaded HomeGatewayConfig JSON missing %s: %s", want, rawHome)
			}
		}

		settings, err := st.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		settings.Sniffer.SkipDomain = nil
		if err := st.SaveSettings(settings); err != nil {
			t.Fatal(err)
		}
		loadedSettings, err := st.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		rawSettings, _ := json.Marshal(loadedSettings)
		if !strings.Contains(string(rawSettings), `"skipDomain":[]`) {
			t.Fatalf("loaded Settings JSON missing \"skipDomain\":[]: %s", rawSettings)
		}

		ov := DefaultOverrides()
		ov.Chains = []ProxyChain{{ID: "c1", Name: "DirectChain"}}
		if err := st.SaveOverrides(ov); err != nil {
			t.Fatal(err)
		}
		loadedOv, err := st.LoadOverrides()
		if err != nil {
			t.Fatal(err)
		}
		rawOv, _ := json.Marshal(loadedOv)
		if !strings.Contains(string(rawOv), `"addToGroups":[]`) {
			t.Fatalf("loaded Overrides JSON missing \"addToGroups\":[]: %s", rawOv)
		}
	})
}

func TestZeroTimestampsOmittedInJSON(t *testing.T) {
	settings := DefaultSettings()
	rawSettings, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawSettings), "0001-01-01") || strings.Contains(string(rawSettings), `"lastUpdatedAt"`) {
		t.Fatalf("zero Geodata.LastUpdatedAt should be omitted in JSON, got: %s", rawSettings)
	}

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	settings.Geodata.LastUpdatedAt = now
	rawSettings2, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rawSettings2), `"lastUpdatedAt":"2026-12-30T12:00:00Z"`) {
		t.Fatalf("non-zero Geodata.LastUpdatedAt missing in JSON, got: %s", rawSettings2)
	}

	for _, tc := range []struct {
		name string
		val  any
	}{
		{"Profile", Profile{ID: "p1", Name: "Local", Type: ProfileTypeLocal}},
		{"PolicyRuntimeState", PolicyRuntimeState{PolicyID: "asw1"}},
		{"WebDAVSyncState", WebDAVSyncState{}},
	} {
		raw, err := json.Marshal(tc.val)
		if err != nil {
			t.Fatalf("%s marshal failed: %v", tc.name, err)
		}
		if strings.Contains(string(raw), "0001-01-01") {
			t.Fatalf("%s emitted Go zero timestamp in JSON: %s", tc.name, raw)
		}
	}
}
