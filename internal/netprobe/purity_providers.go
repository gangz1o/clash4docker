package netprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (p *Prober) fetchIPPure(ctx context.Context, expectedIP, proxyURL string, wantV4 bool) (PurityReport, error) {
	network := "tcp"
	if proxyURL == "" {
		if wantV4 {
			network = "tcp4"
		} else {
			network = "tcp6"
		}
	}
	client := newProbeHTTPClient(proxyURL, network, 4*time.Second)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.puritySelfURL, nil)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return PurityReport{}, err
	}

	var raw struct {
		IP             string `json:"ip"`
		ASN            any    `json:"asn"`
		ASOrganization string `json:"asOrganization"`
		Country        string `json:"country"`
		CountryCode    string `json:"countryCode"`
		FraudScore     any    `json:"fraudScore"`
		IsResidential  *bool  `json:"isResidential"`
		IsBroadcast    bool   `json:"isBroadcast"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return PurityReport{}, err
	}
	retAddr, err := netip.ParseAddr(strings.TrimSpace(raw.IP))
	if err != nil {
		return PurityReport{}, fmt.Errorf("invalid ippure ip: %q", raw.IP)
	}
	retIP := retAddr.Unmap().String()
	if expectedIP != "" && retIP != expectedIP {
		return PurityReport{}, fmt.Errorf("ippure egress ip mismatch: got %s want %s", retIP, expectedIP)
	}
	fraudVal, ok := parseJSONFloat(raw.FraudScore)
	if !ok {
		return PurityReport{}, fmt.Errorf("ippure payload missing fraudScore")
	}

	org := strings.TrimSpace(raw.ASOrganization)
	isDC := (raw.IsResidential != nil && !*raw.IsResidential) || looksLikeHostingOrg(org)
	score := clampRiskScore(int(math.Round(fraudVal)))

	ipType := "unknown"
	if isDC {
		ipType = "datacenter"
	} else if (raw.IsResidential != nil && *raw.IsResidential) || org != "" {
		ipType = "residential"
	}

	riskLevel := classifyScoreRisk(false, false, false, isDC, score)
	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           retIP,
		IPType:       ipType,
		RiskLevel:    riskLevel,
		RiskScore:    fmt.Sprintf("%d/100", score),
		IsDatacenter: isDC,
		IsAbuser:     score >= 70,
		ASN:          normalizeASN(formatJSONScalar(raw.ASN)),
		Company:      org,
		CountryCode:  normalizeCountryCode(raw.CountryCode),
		Country:      strings.TrimSpace(raw.Country),
		Source:       "ippure.com",
	}, nil
}

func (p *Prober) fetchProxyCheck(ctx context.Context, ip, proxyURL string) (PurityReport, error) {
	endpoint := fmt.Sprintf(p.purityProxyCheckTpl, url.PathEscape(ip))
	client := newProbeHTTPClient(proxyURL, "tcp", 4500*time.Millisecond)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil {
		return PurityReport{}, err
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(body, &envelope); err != nil {
		return PurityReport{}, err
	}
	var status string
	if rawStatus, ok := envelope["status"]; ok {
		_ = json.Unmarshal(rawStatus, &status)
	}
	if status != "ok" && status != "warning" {
		return PurityReport{}, fmt.Errorf("proxycheck status %q", status)
	}

	entryRaw, found := findProxyCheckIPEntry(envelope, ip)
	if !found {
		return PurityReport{}, fmt.Errorf("proxycheck payload missing ip entry")
	}
	var entry struct {
		ASN          any    `json:"asn"`
		Provider     string `json:"provider"`
		Organisation string `json:"organisation"`
		Country      string `json:"country"`
		ISOCode      string `json:"isocode"`
		Proxy        string `json:"proxy"`
		Type         string `json:"type"`
		Risk         any    `json:"risk"`
	}
	dec := json.NewDecoder(bytes.NewReader(entryRaw))
	dec.UseNumber()
	if err := dec.Decode(&entry); err != nil {
		return PurityReport{}, err
	}
	riskVal, ok := parseJSONFloat(entry.Risk)
	if !ok {
		return PurityReport{}, fmt.Errorf("proxycheck payload missing risk")
	}

	org := firstNonEmpty(entry.Organisation, entry.Provider)
	isProxy := strings.EqualFold(strings.TrimSpace(entry.Proxy), "yes")
	typLower := strings.ToLower(strings.TrimSpace(entry.Type))
	isTor := typLower == "tor"
	isVPN := typLower == "vpn" || strings.Contains(typLower, "vpn")
	isDC := typLower == "hosting" || isVPN || looksLikeHostingOrg(org)

	ipType := classifyProxyCheckIPType(typLower, isDC, org)
	score := clampRiskScore(int(math.Round(riskVal)))
	if score == 0 && (isTor || isProxy || isVPN || isDC) {
		score = deriveFallbackRiskScore(isTor, isProxy, isVPN, isDC, "")
	}
	riskLevel := classifyScoreRisk(isTor, isProxy, isVPN, isDC, score)

	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           ip,
		IPType:       ipType,
		RiskLevel:    riskLevel,
		RiskScore:    fmt.Sprintf("%d/100", score),
		IsDatacenter: isDC,
		IsProxy:      isProxy,
		IsVPN:        isVPN,
		IsTor:        isTor,
		IsAbuser:     score >= 70,
		ASN:          normalizeASN(formatJSONScalar(entry.ASN)),
		Company:      org,
		CountryCode:  normalizeCountryCode(entry.ISOCode),
		Country:      strings.TrimSpace(entry.Country),
		Source:       "proxycheck.io",
	}, nil
}

func findProxyCheckIPEntry(envelope map[string]json.RawMessage, targetIP string) (json.RawMessage, bool) {
	if raw, ok := envelope[targetIP]; ok {
		return raw, true
	}
	wantAddr, err := netip.ParseAddr(targetIP)
	if err != nil {
		return nil, false
	}
	wantNorm := wantAddr.Unmap()
	for k, v := range envelope {
		if k == "status" || k == "message" || k == "node" || k == "query time" {
			continue
		}
		if addr, parseErr := netip.ParseAddr(k); parseErr == nil && addr.Unmap() == wantNorm {
			return v, true
		}
	}
	return nil, false
}

func classifyProxyCheckIPType(typLower string, isDC bool, org string) string {
	switch typLower {
	case "business":
		if isDC {
			return "datacenter"
		}
		return "business"
	case "education":
		return "education"
	case "government":
		return "government"
	case "residential", "wireless":
		if isDC {
			return "datacenter"
		}
		return "residential"
	}
	if isDC {
		return "datacenter"
	}
	if org != "" {
		return "residential"
	}
	return "unknown"
}

func (p *Prober) fetchIPQuery(ctx context.Context, ip, proxyURL string) (PurityReport, error) {
	endpoint := fmt.Sprintf(p.purityURLTemplate, url.PathEscape(ip))
	client := newProbeHTTPClient(proxyURL, "tcp", 4500*time.Millisecond)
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

	score := clampRiskScore(raw.Risk.RiskScore)
	if score == 0 && (raw.Risk.IsTor || raw.Risk.IsProxy || raw.Risk.IsVPN || isDC) {
		score = deriveFallbackRiskScore(raw.Risk.IsTor, raw.Risk.IsProxy, raw.Risk.IsVPN, isDC, "")
	}

	riskLevel := classifyScoreRisk(
		raw.Risk.IsTor,
		raw.Risk.IsProxy,
		raw.Risk.IsVPN,
		isDC,
		score,
	)

	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           raw.IP,
		IPType:       ipType,
		RiskLevel:    riskLevel,
		RiskScore:    fmt.Sprintf("%d/100", score),
		IsDatacenter: isDC,
		IsProxy:      raw.Risk.IsProxy,
		IsVPN:        raw.Risk.IsVPN,
		IsTor:        raw.Risk.IsTor,
		IsAbuser:     score >= 70,
		ASN:          normalizeASN(raw.ISP.ASN),
		Company:      org,
		CountryCode:  normalizeCountryCode(raw.Location.CountryCode),
		Country:      raw.Location.Country,
		Source:       "ipquery.io",
	}, nil
}

func (p *Prober) fetchIPApiComFallback(ctx context.Context, ip, proxyURL string) (PurityReport, error) {
	endpoint := fmt.Sprintf(p.purityFallbackTpl, url.PathEscape(ip))
	client := newProbeHTTPClient(proxyURL, "tcp", 4*time.Second)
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
	if raw.Proxy || isDC {
		riskLevel = "medium"
	}
	riskScore := ""
	if ipType != "unknown" {
		riskScore = fmt.Sprintf("%d/100", deriveFallbackRiskScore(false, raw.Proxy, false, isDC, riskLevel))
	}

	return PurityReport{
		CheckedAt:    time.Now().UTC(),
		IP:           firstNonEmpty(raw.Query, ip),
		IPType:       ipType,
		RiskLevel:    riskLevel,
		RiskScore:    riskScore,
		IsDatacenter: isDC,
		IsProxy:      raw.Proxy,
		ASN:          asn,
		Company:      company,
		CountryCode:  normalizeCountryCode(raw.CountryCode),
		Country:      raw.Country,
		Source:       "ip-api.com",
	}, nil
}

func parseJSONFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case json.Number:
		f, err := val.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case float64:
		return val, !math.IsNaN(val) && !math.IsInf(val, 0)
	case int:
		return float64(val), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	default:
		return 0, false
	}
}

func formatJSONScalar(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(val)
	case json.Number:
		return val.String()
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", val))
	}
}
