package autoswitch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netprobe"
)

const probeUserAgent = "glash-autoswitch/3.1"

var (
	ping0GeoURL   = "https://ipv4.ping0.cc/geo/json"
	egressIPURLs  = []string{
		"https://api.ip.sb/ip",
		"https://ipinfo.io/ip",
	}
	firstDigitsRe = regexp.MustCompile(`\d+`)
)

type RiskResult struct {
	IP          string
	CountryCode string
	IPType      string
	RiskScore   int // 0..100, -1 if unavailable
	RiskLevel   string
	Source      string
}

// ProbeNodeRisk probes the current node behind probeProxyURL for egress IP and risk score.
func ProbeNodeRisk(
	ctx context.Context,
	prober *netprobe.Prober,
	probeProxyURL string,
	provider config.RiskProvider,
) (RiskResult, error) {
	return ProbeNodeRiskWithIP(ctx, prober, probeProxyURL, provider, "")
}

// ProbeNodeRiskWithIP probes risk score, reusing preFetchedIP when available to avoid duplicate egress IP lookups.
func ProbeNodeRiskWithIP(
	ctx context.Context,
	prober *netprobe.Prober,
	probeProxyURL string,
	provider config.RiskProvider,
	preFetchedIP string,
) (RiskResult, error) {
	if provider == config.RiskProviderPing0 {
		if res, err := fetchPing0Risk(ctx, probeProxyURL); err == nil {
			return res, nil
		}
		// Graceful fallback to built-in auto provider when ping0 is unavailable or rate-limited.
	}
	return probeAutoRisk(ctx, prober, probeProxyURL, preFetchedIP)
}

func probeAutoRisk(ctx context.Context, prober *netprobe.Prober, probeProxyURL, preFetchedIP string) (RiskResult, error) {
	ip := strings.TrimSpace(preFetchedIP)
	if ip == "" {
		var err error
		ip, err = fetchEgressIPv4(ctx, probeProxyURL)
		if err != nil {
			return RiskResult{RiskScore: -1}, err
		}
	}
	if prober == nil {
		return RiskResult{IP: ip, RiskScore: -1, IPType: "unknown", RiskLevel: "unknown"}, nil
	}

	report := prober.ProbePurity(ctx, ip, probeProxyURL, true, false)
	if report.Error != "" {
		return RiskResult{
			IP:        ip,
			IPType:    "unknown",
			RiskLevel: "unknown",
			RiskScore: -1,
			Source:    report.Source,
		}, fmt.Errorf("%s", report.Error)
	}

	score := parsePurityScore(report)
	return RiskResult{
		IP:          firstNonEmpty(report.IP, ip),
		CountryCode: report.CountryCode,
		IPType:      report.IPType,
		RiskScore:   score,
		RiskLevel:   report.RiskLevel,
		Source:      report.Source,
	}, nil
}

func fetchEgressIPv4(ctx context.Context, proxyURL string) (string, error) {
	client, err := newProxyClient(proxyURL, 7*time.Second)
	if err != nil {
		return "", err
	}
	defer client.CloseIdleConnections()
	var lastErr error
	for _, endpoint := range egressIPURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", probeUserAgent)
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("egress IP probe %s HTTP %d", endpoint, resp.StatusCode)
			continue
		}
		rawIP := strings.TrimSpace(string(body))
		if addr, err := netip.ParseAddr(rawIP); err == nil {
			return addr.Unmap().String(), nil
		}
		lastErr = fmt.Errorf("egress IP probe returned non-IP payload: %q", rawIP)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("未配置出口 IP 探测地址")
	}
	return "", lastErr
}

func fetchPing0Risk(ctx context.Context, proxyURL string) (RiskResult, error) {
	client, err := newProxyClient(proxyURL, 8*time.Second)
	if err != nil {
		return RiskResult{RiskScore: -1}, err
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ping0GeoURL, nil)
	if err != nil {
		return RiskResult{RiskScore: -1}, err
	}
	req.Header.Set("User-Agent", probeUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return RiskResult{RiskScore: -1}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return RiskResult{RiskScore: -1}, fmt.Errorf("ping0 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return RiskResult{RiskScore: -1}, err
	}

	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return RiskResult{RiskScore: -1}, fmt.Errorf("解析 ping0 JSON 失败: %w", err)
	}

	ip := strings.TrimSpace(anyToString(raw["ip"]))
	if ip == "" {
		return RiskResult{RiskScore: -1}, fmt.Errorf("ping0 返回缺少 ip 字段")
	}
	score, ok := parseFlexibleInt(raw["iprisk"])
	if !ok {
		return RiskResult{RiskScore: -1}, fmt.Errorf("ping0 返回缺少有效的 iprisk 字段")
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	ipType := classifyPing0Type(anyToString(raw["type"]), anyToString(raw["iptype"]), raw["isidc"])
	riskLevel := "low"
	if score >= 70 {
		riskLevel = "high"
	} else if score >= 30 || ipType == "datacenter" {
		riskLevel = "medium"
	}

	cc := strings.ToUpper(strings.TrimSpace(firstNonEmpty(
		anyToString(raw["country_code"]),
		anyToString(raw["code"]),
	)))
	if len(cc) != 2 {
		cc = inferPing0CountryCode(anyToString(raw["province"]), anyToString(raw["country"]))
	}

	return RiskResult{
		IP:          ip,
		CountryCode: cc,
		IPType:      ipType,
		RiskScore:   score,
		RiskLevel:   riskLevel,
		Source:      "ping0.cc",
	}, nil
}

func parsePurityScore(report netprobe.PurityReport) int {
	if s := strings.TrimSpace(report.RiskScore); s != "" {
		if m := firstDigitsRe.FindString(s); m != "" {
			if n, err := strconv.Atoi(m); err == nil {
				if n < 0 {
					n = 0
				}
				if n > 100 {
					n = 100
				}
				if n > 0 || (!report.IsTor && !report.IsProxy && !report.IsVPN && !report.IsDatacenter) {
					return n
				}
			}
		}
	}
	// Fallback mapping when source (e.g. ip-api.com) does not return a numeric 0..100 score,
	// or reports 0 alongside explicit datacenter/proxy/VPN/Tor flags.
	if report.IsTor {
		return 90
	}
	if report.IsProxy && report.IsDatacenter {
		return 65
	}
	if report.IsProxy || report.IsVPN {
		return 55
	}
	if report.IsDatacenter {
		return 40
	}
	switch report.RiskLevel {
	case "high":
		return 75
	case "medium":
		return 40
	case "low":
		return 10
	default:
		return -1
	}
}

func parseFlexibleInt(v any) (int, bool) {
	switch val := v.(type) {
	case float64:
		return int(val + 0.5), true
	case int:
		return val, true
	case string:
		m := firstDigitsRe.FindString(strings.TrimSpace(val))
		if m == "" {
			return 0, false
		}
		n, err := strconv.Atoi(m)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func classifyPing0Type(rawType, rawIPType string, rawIsIDC any) string {
	combined := strings.ToLower(rawType + " " + rawIPType)
	if strings.Contains(combined, "住宅") || strings.Contains(combined, "家庭") || strings.Contains(combined, "isp") || strings.Contains(combined, "residential") {
		return "residential"
	}
	if strings.Contains(combined, "机房") || strings.Contains(combined, "idc") || strings.Contains(combined, "datacenter") || strings.Contains(combined, "hosting") {
		return "datacenter"
	}
	if isIDC, ok := parseFlexibleBool(rawIsIDC); ok {
		if isIDC {
			return "datacenter"
		}
		return "residential"
	}
	return "unknown"
}

func parseFlexibleBool(v any) (bool, bool) {
	switch val := v.(type) {
	case bool:
		return val, true
	case float64:
		return val != 0, true
	case int:
		return val != 0, true
	case string:
		s := strings.ToLower(strings.TrimSpace(val))
		if s == "true" || s == "1" || s == "yes" {
			return true, true
		}
		if s == "false" || s == "0" || s == "no" {
			return false, true
		}
	}
	return false, false
}

func inferPing0CountryCode(province, country string) string {
	for _, raw := range []string{province, country} {
		s := strings.TrimSpace(raw)
		switch s {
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
		case "法国", "France":
			return "FR"
		case "荷兰", "Netherlands":
			return "NL"
		case "加拿大", "Canada":
			return "CA"
		case "澳大利亚", "Australia":
			return "AU"
		case "印度", "India":
			return "IN"
		case "中国", "中国大陆", "China":
			return "CN"
		}
	}
	return ""
}

func anyToString(v any) string {
	if v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	default:
		return fmt.Sprintf("%v", s)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func newProxyClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		Proxy:                 nil,
		DisableKeepAlives:     true, // Prevent stale socket reuse across probe-node switches.
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	if strings.TrimSpace(proxyURL) != "" {
		u, err := url.Parse(proxyURL)
		if err != nil {
			return nil, fmt.Errorf("无效的探测代理地址: %w", err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}
