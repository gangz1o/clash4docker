package netprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const (
	geoBatchCacheTTL  = 30 * time.Minute
	maxGeoCacheSize   = 512
	maxGeoBatchInput  = 24
	geoBatchTimeout   = 3200 * time.Millisecond
	geoBatchCooldown  = 60 * time.Second
	defaultGeoBatchEP = "http://ip-api.com/batch?fields=status,query,country,countryCode,regionName,city,lat,lon,isp,org"
)

type cachedGeoEntry struct {
	point   GeoPoint
	found   bool
	savedAt time.Time
}

var (
	cgnatPrefix  = netip.MustParsePrefix("100.64.0.0/10")
	fakeIPPrefix = netip.MustParsePrefix("198.18.0.0/15")
)

func isPublicRoutableIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	if addr.Is4() && (cgnatPrefix.Contains(addr) || fakeIPPrefix.Contains(addr)) {
		return false
	}
	return true
}

// SetMMDBPaths configures candidate local MaxMind DB paths (e.g. country.mmdb) for offline GeoIP fallback.
func (p *Prober) SetMMDBPaths(paths ...string) {
	p.mmdb.SetPaths(paths)
}

// LookupGeoBatch resolves geographic coordinates for up to 24 public IPs using an in-memory TTL cache,
// a single batched remote GeoIP request, and zero-RAM local country.mmdb fallback.
func (p *Prober) LookupGeoBatch(ctx context.Context, rawIPs []string, proxyURL string, proxyRunning bool) GeoLookupResponse {
	items := make(map[string]GeoPoint)
	var misses []netip.Addr
	seen := make(map[string]struct{}, maxGeoBatchInput)

	now := time.Now()
	p.mu.Lock()
	for _, raw := range rawIPs {
		if len(seen) >= maxGeoBatchInput {
			break
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if !isPublicRoutableIP(addr) {
			continue
		}
		canon := addr.String()
		if _, dup := seen[canon]; dup {
			continue
		}
		seen[canon] = struct{}{}
		if ent, ok := p.geoCache[canon]; ok && now.Sub(ent.savedAt) < geoBatchCacheTTL {
			if ent.found {
				items[canon] = ent.point
			}
			continue
		}
		misses = append(misses, addr)
	}
	cooldownActive := now.Before(p.geoRemoteCooldownUntil)
	batchURL := p.geoBatchURL
	p.mu.Unlock()

	if len(misses) == 0 {
		return GeoLookupResponse{Items: items}
	}

	resolved := make(map[string]GeoPoint, len(misses))
	if !cooldownActive && batchURL != "" {
		remoteProxy := ""
		if proxyRunning {
			remoteProxy = proxyURL
		}
		remote, rateLimited := fetchGeoBatchRemote(ctx, batchURL, misses, remoteProxy)
		if rateLimited {
			p.mu.Lock()
			p.geoRemoteCooldownUntil = time.Now().Add(geoBatchCooldown)
			p.mu.Unlock()
		}
		for k, v := range remote {
			resolved[k] = v
		}
	}

	// Fill any remaining misses locally via zero-RAM country.mmdb + centroid coordinates.
	for _, addr := range misses {
		canon := addr.String()
		if _, ok := resolved[canon]; ok {
			continue
		}
		if rec, ok := p.mmdb.Lookup(addr); ok {
			lat, lon := rec.lat, rec.lon
			hasCoords := rec.hasCoords
			source := "mmdb"
			if !hasCoords {
				lat, lon, hasCoords = lookupFallbackCoords(rec.countryCode, "", rec.cityName)
			}
			if hasCoords {
				resolved[canon] = GeoPoint{
					IP:          canon,
					Country:     rec.countryName,
					CountryCode: rec.countryCode,
					City:        rec.cityName,
					Lat:         lat,
					Lon:         lon,
					Source:      source,
				}
			}
		}
	}

	saveTime := time.Now()
	p.mu.Lock()
	if len(p.geoCache)+len(misses) > maxGeoCacheSize {
		p.evictGeoCacheLocked(saveTime)
	}
	for _, addr := range misses {
		canon := addr.String()
		if pt, ok := resolved[canon]; ok {
			p.geoCache[canon] = cachedGeoEntry{point: pt, found: true, savedAt: saveTime}
			items[canon] = pt
		} else {
			p.geoCache[canon] = cachedGeoEntry{found: false, savedAt: saveTime}
		}
	}
	p.mu.Unlock()

	return GeoLookupResponse{Items: items}
}

func (p *Prober) evictGeoCacheLocked(now time.Time) {
	for k, v := range p.geoCache {
		if now.Sub(v.savedAt) >= geoBatchCacheTTL {
			delete(p.geoCache, k)
		}
	}
	if len(p.geoCache) >= maxGeoCacheSize {
		p.geoCache = make(map[string]cachedGeoEntry, maxGeoBatchInput*2)
	}
}

func fetchGeoBatchRemote(ctx context.Context, endpoint string, addrs []netip.Addr, proxyURL string) (map[string]GeoPoint, bool) {
	queries := make([]string, 0, len(addrs))
	for _, a := range addrs {
		queries = append(queries, a.String())
	}
	payload, err := json.Marshal(queries)
	if err != nil {
		return nil, false
	}
	reqCtx, cancel := context.WithTimeout(ctx, geoBatchTimeout)
	defer cancel()

	client := newProbeHTTPClient(proxyURL, "tcp", geoBatchTimeout)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, true
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil, false
	}

	var rows []struct {
		Status      string  `json:"status"`
		Query       string  `json:"query"`
		Country     string  `json:"country"`
		CountryCode string  `json:"countryCode"`
		RegionName  string  `json:"regionName"`
		City        string  `json:"city"`
		Lat         float64 `json:"lat"`
		Lon         float64 `json:"lon"`
		ISP         string  `json:"isp"`
		Org         string  `json:"org"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, false
	}
	out := make(map[string]GeoPoint, len(rows))
	for _, row := range rows {
		if row.Status != "success" || row.Query == "" {
			continue
		}
		addr, err := netip.ParseAddr(strings.TrimSpace(row.Query))
		if err != nil {
			continue
		}
		canon := addr.Unmap().String()
		lat, lon := row.Lat, row.Lon
		okCoords := validCoords(lat, lon)
		cc := normalizeCountryCode(row.CountryCode)
		if !okCoords {
			lat, lon, okCoords = lookupFallbackCoords(cc, row.RegionName, row.City)
		}
		if !okCoords {
			continue
		}
		out[canon] = GeoPoint{
			IP:          canon,
			Country:     strings.TrimSpace(row.Country),
			CountryCode: cc,
			Region:      strings.TrimSpace(row.RegionName),
			City:        strings.TrimSpace(row.City),
			ISP:         firstNonEmpty(row.Org, row.ISP),
			Lat:         lat,
			Lon:         lon,
			Source:      "ip-api",
		}
	}
	return out, false
}
