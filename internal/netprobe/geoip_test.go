package netprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseGeoResponseCoords(t *testing.T) {
	t.Run("ipsb_coords", func(t *testing.T) {
		p, err := parseGeoResponse("ipsb", []byte(`{"ip":"104.28.1.2","country":"Hong Kong","country_code":"HK","city":"Hong Kong","latitude":22.3193,"longitude":114.1694,"asn":13335}`))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !p.HasCoords || p.Lat < 22 || p.Lon < 114 {
			t.Fatalf("expected coords from ipsb, got %+v", p)
		}
	})

	t.Run("ipinfo_loc", func(t *testing.T) {
		p, err := parseGeoResponse("ipinfo", []byte(`{"ip":"8.8.8.8","country":"US","region":"California","city":"Mountain View","loc":"37.4056,-122.0775"}`))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !p.HasCoords || p.Lat < 37 || p.Lon > -121 {
			t.Fatalf("expected coords from ipinfo loc, got %+v", p)
		}
	})

	t.Run("ipip_city_fallback", func(t *testing.T) {
		p, err := parseGeoResponse("ipip", []byte(`{"ret":"ok","data":{"ip":"112.10.20.30","location":["中国","浙江","杭州","","电信"]}}`))
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !p.HasCoords || p.Lat < 29.5 || p.Lat > 31 || p.Lon < 119 || p.Lon > 121 {
			t.Fatalf("expected Hangzhou fallback coords, got %+v", p)
		}
	})
}

func TestLookupGeoBatchFiltersAndCaches(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var ips []string
		if err := json.NewDecoder(r.Body).Decode(&ips); err != nil {
			t.Fatalf("decode batch req: %v", err)
		}
		out := make([]map[string]any, 0, len(ips))
		for _, ip := range ips {
			out = append(out, map[string]any{
				"status":      "success",
				"query":       ip,
				"country":     "United States",
				"countryCode": "US",
				"regionName":  "California",
				"city":        "San Jose",
				"lat":         37.3382,
				"lon":         -121.8863,
				"isp":         "Cloudflare",
			})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()

	p := NewProber()
	p.geoBatchURL = srv.URL

	// Private, loopback, CGNAT, and Mihomo Fake-IP (198.18.x.x) must be filtered out.
	res1 := p.LookupGeoBatch(context.Background(), []string{
		"127.0.0.1", "192.168.1.10", "10.0.0.1", "100.64.0.2", "198.18.0.5", "1.1.1.1", "1.1.1.1",
	}, "", false)
	if len(res1.Items) != 1 {
		t.Fatalf("expected 1 public ip resolved, got %+v", res1.Items)
	}
	pt := res1.Items["1.1.1.1"]
	if pt.CountryCode != "US" || pt.City != "San Jose" || pt.Source != "ip-api" {
		t.Fatalf("unexpected geo point: %+v", pt)
	}

	// Second call hits cache with zero extra HTTP requests.
	res2 := p.LookupGeoBatch(context.Background(), []string{"1.1.1.1"}, "", false)
	if len(res2.Items) != 1 || calls != 1 {
		t.Fatalf("expected cache hit (calls=%d), got %+v", calls, res2.Items)
	}
}

func TestMMDBReaderMinimalFixture(t *testing.T) {
	// Build a minimal valid IPv4 24-bit MaxMind DB binary where 0.0.0.0/1 -> JP ("Japan").
	// Node 0: left (bit 0) -> data record 0 (nodeCount + 16 = 17), right (bit 1) -> not found (nodeCount = 1).
	var buf bytes.Buffer
	// 1 node * 6 bytes (24-bit left + 24-bit right)
	buf.Write([]byte{0x00, 0x00, 17, 0x00, 0x00, 1})
	// 16-byte data section separator
	buf.Write(make([]byte, 16))
	// Data record at offset 0: map{"country": map{"iso_code": "JP"}}
	writeMMDBMap := func(w *bytes.Buffer, n int) { w.WriteByte(byte((7 << 5) | n)) }
	writeMMDBStr := func(w *bytes.Buffer, s string) { w.WriteByte(byte((2 << 5) | len(s))); w.WriteString(s) }
	writeMMDBUint16 := func(w *bytes.Buffer, v uint16) { w.WriteByte(byte((5 << 5) | 2)); w.WriteByte(byte(v >> 8)); w.WriteByte(byte(v)) }

	writeMMDBMap(&buf, 1)
	writeMMDBStr(&buf, "country")
	writeMMDBMap(&buf, 1)
	writeMMDBStr(&buf, "iso_code")
	writeMMDBStr(&buf, "JP")

	// Metadata marker + metadata map
	buf.Write(mmdbMetadataMarker)
	writeMMDBMap(&buf, 3)
	writeMMDBStr(&buf, "node_count")
	writeMMDBUint16(&buf, 1)
	writeMMDBStr(&buf, "record_size")
	writeMMDBUint16(&buf, 24)
	writeMMDBStr(&buf, "ip_version")
	writeMMDBUint16(&buf, 4)

	tmp := filepath.Join(t.TempDir(), "country.mmdb")
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	var reader mmdbReader
	reader.SetPaths([]string{tmp})
	defer reader.Close()

	rec, ok := reader.Lookup(netip.MustParseAddr("1.1.1.1"))
	if !ok || rec.countryCode != "JP" {
		t.Fatalf("expected JP from mmdb fixture, got ok=%v rec=%+v", ok, rec)
	}
	if _, ok := reader.Lookup(netip.MustParseAddr("128.0.0.1")); ok {
		t.Fatalf("expected miss for 128.0.0.1 in fixture")
	}

	// Verify Prober falls back cleanly to local MMDB when remote batch endpoint is disabled.
	p := NewProber()
	p.geoBatchURL = ""
	p.SetMMDBPaths(tmp)
	resp := p.LookupGeoBatch(context.Background(), []string{"1.1.1.1"}, "", false)
	pt, found := resp.Items["1.1.1.1"]
	if !found || pt.CountryCode != "JP" || pt.Source != "mmdb" || !validCoords(pt.Lat, pt.Lon) {
		t.Fatalf("expected mmdb fallback point, got %+v", resp.Items)
	}
}
