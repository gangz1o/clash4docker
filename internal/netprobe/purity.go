package netprobe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ProbePurity inspects IP purity, datacenter/residential type, and proxy/risk score on demand.
func (p *Prober) ProbePurity(ctx context.Context, targetIP, proxyURL string, proxyRunning bool, force bool) PurityReport {
	ip := strings.TrimSpace(targetIP)
	if ip == "" {
		eg := p.ProbeEgress(ctx, proxyURL, proxyRunning, false)
		if eg.Proxy.IPv4 != nil {
			ip = eg.Proxy.IPv4.IP
		} else if eg.Proxy.IPv6 != nil {
			ip = eg.Proxy.IPv6.IP
		} else if eg.Direct.IPv4 != nil {
			ip = eg.Direct.IPv4.IP
		}
	}
	if ip == "" {
		return PurityReport{
			CheckedAt: time.Now().UTC(),
			IPType:    "unknown",
			RiskLevel: "unknown",
			Error:     "未能获取待检测的出口 IP，请先刷新出口探测",
		}
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return PurityReport{
			CheckedAt: time.Now().UTC(),
			IP:        ip,
			IPType:    "unknown",
			RiskLevel: "unknown",
			Error:     "IP 地址格式无效",
		}
	}
	ip = addr.Unmap().String()

	p.mu.Lock()
	if !force {
		if cached, ok := p.purityCache[ip]; ok && time.Since(cached.CheckedAt) < purityCacheTTL {
			cached.Cached = true
			p.mu.Unlock()
			return cached
		}
	}
	p.mu.Unlock()

	useProxy := ""
	if proxyRunning && proxyURL != "" {
		useProxy = proxyURL
	}

	sfKey := fmt.Sprintf("purity:%s:%s:%v", ip, useProxy, force)
	res := p.sf.Do(sfKey, func() any {
		report, err := p.fetchIPQuery(ctx, ip, useProxy)
		if err != nil && useProxy != "" {
			report, err = p.fetchIPQuery(ctx, ip, "")
		}
		if err != nil {
			fb, fbErr := p.fetchIPApiComFallback(ctx, ip, useProxy)
			if fbErr != nil && useProxy != "" {
				fb, fbErr = p.fetchIPApiComFallback(ctx, ip, "")
			}
			if fbErr == nil {
				report = fb
				err = nil
			}
		}
		if err != nil {
			return PurityReport{
				CheckedAt: time.Now().UTC(),
				IP:        ip,
				IPType:    "unknown",
				RiskLevel: "unknown",
				Source:    "ipquery.io",
				Error:     fmt.Sprintf("纯净度接口暂不可用: %v", err),
			}
		}

		p.mu.Lock()
		p.putPurityCacheLocked(ip, report)
		p.mu.Unlock()
		return report
	})
	return res.(PurityReport)
}

func (p *Prober) putPurityCacheLocked(ip string, report PurityReport) {
	if len(p.purityCache) >= maxPurityCacheSize {
		now := time.Now()
		for k, v := range p.purityCache {
			if now.Sub(v.CheckedAt) >= purityCacheTTL {
				delete(p.purityCache, k)
			}
		}
		for len(p.purityCache) >= maxPurityCacheSize {
			var oldestKey string
			var oldestTime time.Time
			for k, v := range p.purityCache {
				if oldestKey == "" || v.CheckedAt.Before(oldestTime) {
					oldestKey = k
					oldestTime = v.CheckedAt
				}
			}
			if oldestKey == "" {
				break
			}
			delete(p.purityCache, oldestKey)
		}
	}
	p.purityCache[ip] = report
}

func (p *Prober) fetchIPQuery(ctx context.Context, ip, proxyURL string) (PurityReport, error) {
	endpoint := fmt.Sprintf(p.purityURLTemplate, url.PathEscape(ip))
	client := newProbeHTTPClient(proxyURL, "tcp", 6*time.Second)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PurityReport{}, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return PurityReport{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PurityReport{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return PurityReport{}, err
	}

	var raw struct {
		IP  string `json:"ip"`
		ISP struct {
			ASN string `json:"asn"`
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"isp"`
		Location struct {
			Country     string `json:"country"`
			CountryCode string `json:"country_code"`
		} `json:"location"`
		Risk struct {
			IsMobile     bool `json:"is_mobile"`
			IsVPN        bool `json:"is_vpn"`
			IsTor        bool `json:"is_tor"`
			IsProxy      bool `json:"is_proxy"`
			IsDatacenter bool `json:"is_datacenter"`
			RiskScore    int  `json:"risk_score"`
		} `json:"risk"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return PurityReport{}, err
	}
	if raw.IP == "" {
		return PurityReport{}, fmt.Errorf("empty ipquery payload")
	}

	org := firstNonEmpty(raw.ISP.Org, raw.ISP.ISP)
	isDC := raw.Risk.IsDatacenter || looksLikeHostingOrg(org)
	ipType := "residential"
	if isDC {
		ipType = "datacenter"
	} else if raw.Risk.IsMobile {
		ipType = "residential"
	} else if org == "" {
		ipType = "unknown"
	}

	riskLevel := classifyScoreRisk(
		raw.Risk.IsTor,
		raw.Risk.IsProxy,
		raw.Risk.IsVPN,
		isDC,
		raw.Risk.RiskScore,
	)

	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           raw.IP,
		IPType:       ipType,
		RiskLevel:    riskLevel,
		RiskScore:    fmt.Sprintf("%d/100", raw.Risk.RiskScore),
		IsDatacenter: isDC,
		IsProxy:      raw.Risk.IsProxy,
		IsVPN:        raw.Risk.IsVPN,
		IsTor:        raw.Risk.IsTor,
		IsAbuser:     raw.Risk.RiskScore >= 70,
		ASN:          normalizeASN(raw.ISP.ASN),
		Company:      org,
		CountryCode:  normalizeCountryCode(raw.Location.CountryCode),
		Country:      raw.Location.Country,
		Source:       "ipquery.io",
	}, nil
}

func (p *Prober) fetchIPApiComFallback(ctx context.Context, ip, proxyURL string) (PurityReport, error) {
	endpoint := fmt.Sprintf(p.purityFallbackTpl, url.PathEscape(ip))
	client := newProbeHTTPClient(proxyURL, "tcp", 5*time.Second)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PurityReport{}, err
	}
	req.Header.Set("User-Agent", defaultUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return PurityReport{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PurityReport{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return PurityReport{}, err
	}

	var raw struct {
		Status      string `json:"status"`
		Country     string `json:"country"`
		CountryCode string `json:"countryCode"`
		ISP         string `json:"isp"`
		Org         string `json:"org"`
		AS          string `json:"as"`
		Mobile      bool   `json:"mobile"`
		Proxy       bool   `json:"proxy"`
		Hosting     bool   `json:"hosting"`
		Query       string `json:"query"`
	}
	if err := json.Unmarshal(body, &raw); err != nil || raw.Status != "success" {
		return PurityReport{}, fmt.Errorf("invalid ip-api response")
	}

	asn, asOrg := splitASNOrg(raw.AS)
	company := firstNonEmpty(raw.Org, raw.ISP, asOrg)
	isDC := raw.Hosting || looksLikeHostingOrg(company)
	ipType := "residential"
	if isDC {
		ipType = "datacenter"
	} else if company == "" {
		ipType = "unknown"
	}
	riskLevel := "low"
	if raw.Proxy {
		riskLevel = "medium"
	} else if isDC {
		riskLevel = "medium"
	}

	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           firstNonEmpty(raw.Query, ip),
		IPType:       ipType,
		RiskLevel:    riskLevel,
		IsDatacenter: isDC,
		IsProxy:      raw.Proxy,
		ASN:          asn,
		Company:      company,
		CountryCode:  normalizeCountryCode(raw.CountryCode),
		Country:      raw.Country,
		Source:       "ip-api.com",
	}, nil
}

func classifyScoreRisk(isTor, isProxy, isVPN, isDC bool, score int) string {
	if isTor || score >= 70 {
		return "high"
	}
	if isProxy || isVPN || isDC || score >= 30 {
		return "medium"
	}
	return "low"
}

func normalizeASN(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToUpper(s), "AS") {
		if idx := strings.IndexByte(s, ' '); idx > 2 {
			return strings.ToUpper(s[:idx])
		}
		return strings.ToUpper(s)
	}
	return "AS" + s
}

func looksLikeHostingOrg(org string) bool {
	lower := strings.ToLower(org)
	for _, kw := range []string{
		"amazon", "aws", "google cloud", "microsoft", "azure", "cloudflare",
		"digitalocean", "linode", "akamai", "vultr", "hetzner", "ovh",
		"alibaba", "tencent", "oracle", "datacenter", "hosting", "cloud",
		"choopa", "m247", "zenlayer", "dmit", "bandwagon", "it7", "vps",
		"idc", "colo", "server",
	} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
