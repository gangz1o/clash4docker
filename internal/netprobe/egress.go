package netprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultUserAgent           = "glash-netprobe/3.0"
	egressCacheTTL             = 45 * time.Second
	connectCacheTTL            = 30 * time.Second
	purityCacheTTL             = 5 * time.Minute
	maxPurityCacheSize         = 500
	singleProbeTimeout         = 4500 * time.Millisecond
	purityCascadeTimeout       = 14 * time.Second
	defaultPuritySelfURL       = "https://my.ippure.com/v1/info"
	defaultPurityProxyCheckTpl = "https://proxycheck.io/v2/%s?vpn=1&asn=1&risk=1"
	defaultPurityIPQueryTpl    = "https://api.ipquery.io/%s"
	defaultPurityFallbackTpl   = "http://ip-api.com/json/%s?fields=status,country,countryCode,isp,org,as,mobile,proxy,hosting,query"
)

type sfCall struct {
	wg  sync.WaitGroup
	val any
}

type singleflightGroup struct {
	mu sync.Mutex
	m  map[string]*sfCall
}

func (g *singleflightGroup) Do(key string, fn func() any) any {
	g.mu.Lock()
	if g.m == nil {
		g.m = make(map[string]*sfCall)
	}
	if c, ok := g.m[key]; ok {
		g.mu.Unlock()
		c.wg.Wait()
		return c.val
	}
	c := &sfCall{}
	c.wg.Add(1)
	g.m[key] = c
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.m, key)
		g.mu.Unlock()
		c.wg.Done()
	}()
	c.val = fn()
	return c.val
}

type geoEndpoint struct {
	name   string
	url    string
	parser string // ipsb | ipip | ipwho | ipinfo | cftrace | ipify
}

// Prober performs server-side direct & proxy egress, purity, and connectivity probes with TTL caching & singleflight.
type Prober struct {
	directV4Endpoints   []geoEndpoint
	proxyV4Endpoints    []geoEndpoint
	ipv6Endpoints       []geoEndpoint
	puritySelfURL       string
	purityProxyCheckTpl string
	purityURLTemplate   string
	purityFallbackTpl   string
	geoBatchURL         string
	connectTargets      []ConnectivityTarget

	sf                     singleflightGroup
	mu                     sync.Mutex
	egressCache            *EgressReport
	egressProxyKey         string
	egressRunStatus        bool
	connectCache           *ConnectivityReport
	connectProxyKey        string
	connectRunStatus       bool
	purityCache            map[string]PurityReport
	geoCache               map[string]cachedGeoEntry
	geoRemoteCooldownUntil time.Time
	mmdb                   mmdbReader
}

// NewProber returns a Prober configured with multi-provider resilient endpoints.
func NewProber() *Prober {
	return &Prober{
		directV4Endpoints: []geoEndpoint{
			{name: "ipip.net", url: "https://myip.ipip.net/json", parser: "ipip"},
			{name: "ip.sb", url: "https://api-ipv4.ip.sb/geoip", parser: "ipsb"},
			{name: "ipwho.is", url: "https://ipwho.is/", parser: "ipwho"},
			{name: "ipinfo.io", url: "https://ipinfo.io/json", parser: "ipinfo"},
			{name: "cloudflare", url: "https://1.1.1.1/cdn-cgi/trace", parser: "cftrace"},
		},
		proxyV4Endpoints: []geoEndpoint{
			{name: "ip.sb", url: "https://api-ipv4.ip.sb/geoip", parser: "ipsb"},
			{name: "ipwho.is", url: "https://ipwho.is/", parser: "ipwho"},
			{name: "ipinfo.io", url: "https://ipinfo.io/json", parser: "ipinfo"},
			{name: "cloudflare", url: "https://1.1.1.1/cdn-cgi/trace", parser: "cftrace"},
		},
		ipv6Endpoints: []geoEndpoint{
			{name: "ip.sb", url: "https://api-ipv6.ip.sb/geoip", parser: "ipsb"},
			{name: "ipify", url: "https://api6.ipify.org?format=json", parser: "ipify"},
		},
		puritySelfURL:       defaultPuritySelfURL,
		purityProxyCheckTpl: defaultPurityProxyCheckTpl,
		purityURLTemplate:   defaultPurityIPQueryTpl,
		purityFallbackTpl:   defaultPurityFallbackTpl,
		geoBatchURL:       defaultGeoBatchEP,
		connectTargets:    defaultConnectivityTargets(),
		purityCache:       make(map[string]PurityReport),
		geoCache:          make(map[string]cachedGeoEntry),
	}
}

// InvalidateCache clears cached probe responses (e.g., after proxy start/stop/reload).
func (p *Prober) InvalidateCache() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.egressCache = nil
	p.connectCache = nil
}

// PurgeCache clears all cached egress, connectivity, GeoIP, and IP purity entries under memory pressure.
func (p *Prober) PurgeCache() {
	p.mu.Lock()
	p.egressCache = nil
	p.connectCache = nil
	p.purityCache = make(map[string]PurityReport)
	p.geoCache = make(map[string]cachedGeoEntry)
	p.mu.Unlock()
	p.mmdb.Close()
}

// ProbeEgress checks Direct (v4+v6) and Proxy (v4+v6) exits concurrently and evaluates dual-stack posture.
func (p *Prober) ProbeEgress(ctx context.Context, proxyURL string, proxyRunning bool, force bool) EgressReport {
	p.mu.Lock()
	if !force && p.egressCache != nil &&
		p.egressRunStatus == proxyRunning &&
		p.egressProxyKey == proxyURL &&
		time.Since(p.egressCache.CheckedAt) < egressCacheTTL {
		cp := *p.egressCache
		cp.Cached = true
		p.mu.Unlock()
		return cp
	}
	p.mu.Unlock()

	key := fmt.Sprintf("egress:%v:%s:%v", proxyRunning, proxyURL, force)
	res := p.sf.Do(key, func() any {
		var (
			wg               sync.WaitGroup
			directV4, dirV6  *IPProfile
			proxyV4, proxyV6 *IPProfile
		)

		wg.Add(2)
		go func() {
			defer wg.Done()
			directV4 = p.probeChain(ctx, "", "tcp4", "v4", p.directV4Endpoints)
		}()
		go func() {
			defer wg.Done()
			dirV6 = p.probeChain(ctx, "", "tcp6", "v6", p.ipv6Endpoints)
		}()

		if proxyRunning && proxyURL != "" {
			wg.Add(2)
			go func() {
				defer wg.Done()
				proxyV4 = p.probeChain(ctx, proxyURL, "tcp", "v4", p.proxyV4Endpoints)
			}()
			go func() {
				defer wg.Done()
				proxyV6 = p.probeChain(ctx, proxyURL, "tcp", "v6", p.ipv6Endpoints)
			}()
		}

		wg.Wait()

		report := EgressReport{
			CheckedAt:    time.Now().UTC(),
			ProxyRunning: proxyRunning,
			Proxy:        DualStackResult{IPv4: proxyV4, IPv6: proxyV6},
			Direct:       DualStackResult{IPv4: directV4, IPv6: dirV6},
		}
		report.Assessment = AssessDualStackWithTUN(report.ProxyRunning, hasActiveTUNInterface(), report.Proxy, report.Direct)

		p.mu.Lock()
		p.egressCache = &report
		p.egressProxyKey = proxyURL
		p.egressRunStatus = proxyRunning
		p.mu.Unlock()
		return report
	})
	return res.(EgressReport)
}

// AssessDualStack evaluates split-routing and IPv6 leak posture from proxy vs direct probe results.
func AssessDualStack(proxyRunning bool, proxy, direct DualStackResult) DualStackAssessment {
	return AssessDualStackWithTUN(proxyRunning, false, proxy, direct)
}

// AssessDualStackWithTUN evaluates dual-stack posture while recognizing Linux TUN auto-route capture.
func AssessDualStackWithTUN(proxyRunning, tunActive bool, proxy, direct DualStackResult) DualStackAssessment {
	if !proxyRunning {
		return DualStackAssessment{
			Level:   "info",
			Code:    "proxy_stopped",
			Message: "代理服务已关闭，当前仅展示容器宿主机直连出口信息",
		}
	}
	if proxy.IPv4 == nil && proxy.IPv6 == nil {
		return DualStackAssessment{
			Level:   "warn",
			Code:    "proxy_unreachable",
			Message: "代理出口探测失败，请检查当前节点是否在线或测速是否超时",
		}
	}
	if proxy.IPv4 != nil && direct.IPv4 != nil && proxy.IPv4.IP == direct.IPv4.IP {
		if tunActive {
			return DualStackAssessment{
				Level:   "info",
				Code:    "tun_direct_hijacked",
				Message: "检测到 TUN 透明接管已启用：容器内直连探测流量同样经由 TUN 转发，因此直连与代理出口 IP 表现一致（属正常现象）",
			}
		}
		return DualStackAssessment{
			Level:   "warn",
			Code:    "proxy_same_as_direct",
			Message: "代理 IPv4 出口与直连 IP 相同，当前可能处于直连模式或节点未接管流量",
		}
	}
	if proxy.IPv6 != nil && direct.IPv6 != nil && proxy.IPv6.IP == direct.IPv6.IP {
		if tunActive {
			return DualStackAssessment{
				Level:   "info",
				Code:    "tun_direct_hijacked",
				Message: "检测到 TUN 透明接管已启用：容器内直连 IPv6 探测已由 TUN 接管，与代理出口一致",
			}
		}
		return DualStackAssessment{
			Level:   "warn",
			Code:    "ipv6_same_as_direct",
			Message: "检测到代理 IPv6 与容器直连 IPv6 相同，存在双栈 IPv6 泄漏风险",
		}
	}
	if direct.IPv6 != nil && proxy.IPv6 == nil {
		return DualStackAssessment{
			Level:   "info",
			Code:    "ipv6_direct_only",
			Message: "宿主机具备 IPv6，但当前节点仅检测到 IPv4 出口，请留意 IPv6 规则分流",
		}
	}
	if proxy.IPv4 != nil && proxy.IPv6 != nil {
		return DualStackAssessment{
			Level:   "ok",
			Code:    "dual_stack_ok",
			Message: "IPv4 / IPv6 双栈代理出口均已隔离保护",
		}
	}
	return DualStackAssessment{
		Level:   "ok",
		Code:    "v4_only",
		Message: "IPv4 代理出口正常，未检测到 IPv6 泄漏",
	}
}

func hasActiveTUNInterface() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		if name == "meta" || name == "mihomo" || strings.HasPrefix(name, "glash") || strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "utun") {
			if addrs, aErr := ifc.Addrs(); aErr == nil && len(addrs) > 0 {
				for _, a := range addrs {
					// Mihomo TUN typically binds 198.18.0.1/30 or 172.19.0.1/30
					s := a.String()
					if strings.HasPrefix(s, "198.18.") || strings.HasPrefix(s, "172.19.") || name == "meta" || name == "mihomo" || strings.HasPrefix(name, "glash") {
						return true
					}
				}
			}
		}
	}
	return false
}

// probeChain races all configured geo endpoints concurrently and returns the first valid IPProfile,
// canceling slower endpoints immediately instead of blocking serially up to 22.5s.
func (p *Prober) probeChain(ctx context.Context, proxyURL, network, wantVersion string, endpoints []geoEndpoint) *IPProfile {
	if len(endpoints) == 0 || ctx.Err() != nil {
		return nil
	}
	timeout := singleProbeTimeout
	if wantVersion == "v6" {
		timeout = 3200 * time.Millisecond
	}
	raceCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := newProbeHTTPClient(proxyURL, network, timeout)
	defer client.CloseIdleConnections()
	resultCh := make(chan *IPProfile, len(endpoints))
	var wg sync.WaitGroup
	for _, ep := range endpoints {
		ep := ep
		wg.Add(1)
		go func() {
			defer wg.Done()
			prof, err := fetchGeoEndpoint(raceCtx, client, ep, wantVersion)
			if err == nil && prof != nil && prof.IP != "" {
				select {
				case resultCh <- prof:
				default:
				}
			}
		}()
	}

	doneCh := make(chan struct{})
	go func() {
		wg.Wait()
		close(doneCh)
	}()

	select {
	case prof := <-resultCh:
		cancel()
		return prof
	case <-doneCh:
		select {
		case prof := <-resultCh:
			return prof
		default:
			return nil
		}
	case <-raceCtx.Done():
		return nil
	}
}

func newProbeHTTPClient(proxyURL, network string, timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: -1}
	tr := &http.Transport{
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
	}
	if proxyURL != "" {
		if u, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
		tr.DialContext = dialer.DialContext
	} else {
		tr.Proxy = nil
		tr.DialContext = func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		}
	}
	return &http.Client{Transport: tr, Timeout: timeout}
}

func fetchGeoEndpoint(ctx context.Context, client *http.Client, ep geoEndpoint, wantVersion string) (*IPProfile, error) {
	reqCtx, cancel := context.WithTimeout(ctx, client.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, ep.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json, text/plain")

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return nil, err
	}
	latency := time.Since(start).Milliseconds()

	prof, err := parseGeoResponse(ep.parser, body)
	if err != nil {
		return nil, err
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(prof.IP))
	if err != nil {
		return nil, fmt.Errorf("invalid ip %q", prof.IP)
	}
	addr = addr.Unmap()
	isV6 := addr.Is6()
	if wantVersion == "v4" && isV6 {
		return nil, fmt.Errorf("expected ipv4, got %s", addr)
	}
	if wantVersion == "v6" && !isV6 {
		return nil, fmt.Errorf("expected ipv6, got %s", addr)
	}

	prof.IP = addr.String()
	if isV6 {
		prof.Version = "v6"
	} else {
		prof.Version = "v4"
	}
	prof.CountryCode = normalizeCountryCode(prof.CountryCode)
	if !prof.HasCoords {
		if lat, lon, ok := lookupFallbackCoords(prof.CountryCode, prof.Region, prof.City); ok {
			prof.Lat = lat
			prof.Lon = lon
			prof.HasCoords = true
		}
	}
	prof.Source = ep.name
	prof.LatencyMs = latency
	return prof, nil
}

func parseGeoResponse(parser string, body []byte) (*IPProfile, error) {
	switch parser {
	case "ipsb":
		var raw struct {
			IP          string  `json:"ip"`
			Country     string  `json:"country"`
			CountryCode string  `json:"country_code"`
			Region      string  `json:"region"`
			City        string  `json:"city"`
			Latitude    float64 `json:"latitude"`
			Longitude   float64 `json:"longitude"`
			ASN         int     `json:"asn"`
			ASNOrg      string  `json:"asn_organization"`
			ISP         string  `json:"isp"`
			Org         string  `json:"organization"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		asn := ""
		if raw.ASN > 0 {
			asn = fmt.Sprintf("AS%d", raw.ASN)
		}
		org := firstNonEmpty(raw.ASNOrg, raw.ISP, raw.Org)
		hasCoords := validCoords(raw.Latitude, raw.Longitude)
		return &IPProfile{
			IP:          raw.IP,
			Country:     raw.Country,
			CountryCode: raw.CountryCode,
			Region:      raw.Region,
			City:        raw.City,
			Lat:         raw.Latitude,
			Lon:         raw.Longitude,
			HasCoords:   hasCoords,
			ASN:         asn,
			Org:         org,
		}, nil

	case "ipip":
		var raw struct {
			Ret  string `json:"ret"`
			Data struct {
				IP       string   `json:"ip"`
				Location []string `json:"location"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &raw); err != nil || raw.Ret != "ok" {
			return nil, fmt.Errorf("invalid ipip response")
		}
		loc := raw.Data.Location
		get := func(i int) string {
			if i < len(loc) {
				return strings.TrimSpace(loc[i])
			}
			return ""
		}
		country := get(0)
		code := inferCountryCodeFromCN(country)
		org := get(4)
		if org == "" && len(loc) > 3 {
			org = get(3)
		}
		region := get(1)
		city := get(2)
		lat, lon, hasCoords := lookupFallbackCoords(code, region, city)
		return &IPProfile{
			IP:          raw.Data.IP,
			Country:     country,
			CountryCode: code,
			Region:      region,
			City:        city,
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasCoords,
			Org:         org,
		}, nil

	case "ipwho":
		var raw struct {
			Success     bool    `json:"success"`
			IP          string  `json:"ip"`
			Country     string  `json:"country"`
			CountryCode string  `json:"country_code"`
			Region      string  `json:"region"`
			City        string  `json:"city"`
			Latitude    float64 `json:"latitude"`
			Longitude   float64 `json:"longitude"`
			Connection  struct {
				ASN int    `json:"asn"`
				Org string `json:"org"`
				ISP string `json:"isp"`
			} `json:"connection"`
		}
		if err := json.Unmarshal(body, &raw); err != nil || !raw.Success {
			return nil, fmt.Errorf("invalid ipwho response")
		}
		asn := ""
		if raw.Connection.ASN > 0 {
			asn = fmt.Sprintf("AS%d", raw.Connection.ASN)
		}
		hasCoords := validCoords(raw.Latitude, raw.Longitude)
		return &IPProfile{
			IP:          raw.IP,
			Country:     raw.Country,
			CountryCode: raw.CountryCode,
			Region:      raw.Region,
			City:        raw.City,
			Lat:         raw.Latitude,
			Lon:         raw.Longitude,
			HasCoords:   hasCoords,
			ASN:         asn,
			Org:         firstNonEmpty(raw.Connection.ISP, raw.Connection.Org),
		}, nil

	case "ipinfo":
		var raw struct {
			IP      string `json:"ip"`
			Country string `json:"country"`
			Region  string `json:"region"`
			City    string `json:"city"`
			Loc     string `json:"loc"`
			Org     string `json:"org"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		asn, org := splitASNOrg(raw.Org)
		lat, lon, hasCoords := parseLatLonPair(raw.Loc)
		return &IPProfile{
			IP:          raw.IP,
			Country:     raw.Country,
			CountryCode: raw.Country,
			Region:      raw.Region,
			City:        raw.City,
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasCoords,
			ASN:         asn,
			Org:         org,
		}, nil

	case "cftrace":
		prof := &IPProfile{}
		for _, line := range strings.Split(string(body), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch k {
			case "ip":
				prof.IP = strings.TrimSpace(v)
			case "loc":
				prof.CountryCode = strings.TrimSpace(v)
				prof.Country = strings.TrimSpace(v)
			}
		}
		if prof.IP == "" {
			return nil, fmt.Errorf("missing ip in cf trace")
		}
		if lat, lon, ok := lookupFallbackCoords(prof.CountryCode, "", ""); ok {
			prof.Lat = lat
			prof.Lon = lon
			prof.HasCoords = true
		}
		return prof, nil

	case "ipify":
		var raw struct {
			IP string `json:"ip"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		return &IPProfile{IP: raw.IP}, nil

	default:
		return nil, fmt.Errorf("unknown parser %s", parser)
	}
}

func parseLatLonPair(raw string) (float64, float64, bool) {
	a, b, ok := strings.Cut(strings.TrimSpace(raw), ",")
	if !ok {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if err1 != nil || err2 != nil || !validCoords(lat, lon) {
		return 0, 0, false
	}
	return lat, lon, true
}

func splitASNOrg(s string) (asn, org string) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "AS") {
		if idx := strings.IndexByte(s, ' '); idx > 2 {
			return s[:idx], strings.TrimSpace(s[idx+1:])
		}
		return s, ""
	}
	return "", s
}

func normalizeCountryCode(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if len(c) == 2 && c[0] >= 'A' && c[0] <= 'Z' && c[1] >= 'A' && c[1] <= 'Z' {
		return c
	}
	return ""
}

func inferCountryCodeFromCN(country string) string {
	switch strings.TrimSpace(country) {
	case "中国", "中国大陆", "China":
		return "CN"
	case "香港", "中国香港", "Hong Kong":
		return "HK"
	case "台湾", "中国台湾", "Taiwan":
		return "TW"
	case "澳门", "中国澳门", "Macao":
		return "MO"
	case "日本", "Japan":
		return "JP"
	case "新加坡", "Singapore":
		return "SG"
	case "美国", "United States":
		return "US"
	case "韩国", "South Korea":
		return "KR"
	case "英国", "United Kingdom":
		return "GB"
	case "德国", "Germany":
		return "DE"
	default:
		return ""
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
