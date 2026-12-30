package netprobe

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// ProbePurity inspects IP purity, datacenter/residential type, and proxy/risk score on demand.
func (p *Prober) ProbePurity(ctx context.Context, targetIP, proxyURL string, proxyRunning bool, force bool) PurityReport {
	rawTarget := strings.TrimSpace(targetIP)
	ip := rawTarget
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
	unmapped := addr.Unmap()
	ip = unmapped.String()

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
		cascadeCtx, cancel := context.WithTimeout(ctx, purityCascadeTimeout)
		defer cancel()
		report, probeErr := p.resolvePurityReport(cascadeCtx, ip, rawTarget == "", unmapped.Is4(), useProxy)
		if probeErr != nil {
			return PurityReport{
				CheckedAt: time.Now().UTC(),
				IP:        ip,
				IPType:    "unknown",
				RiskLevel: "unknown",
				Source:    "ippure.com",
				Error:     fmt.Sprintf("纯净度接口暂不可用: %v", probeErr),
			}
		}

		p.mu.Lock()
		p.putPurityCacheLocked(ip, report)
		p.mu.Unlock()
		return report
	})
	return res.(PurityReport)
}

func (p *Prober) resolvePurityReport(ctx context.Context, ip string, implicitTarget, wantV4 bool, useProxy string) (PurityReport, error) {
	// Preserve direct-mock behavior when a caller/test explicitly customizes only purityURLTemplate.
	customIPQueryOnly := p.purityURLTemplate != defaultPurityIPQueryTpl &&
		p.puritySelfURL == defaultPuritySelfURL &&
		p.purityProxyCheckTpl == defaultPurityProxyCheckTpl
	if customIPQueryOnly {
		return p.resolveWithIPQueryAndFallback(ctx, ip, useProxy)
	}

	var lastErr error
	var dubiousIPPure *PurityReport

	// Tier 1: my.ippure.com/v1/info provides continuous 0..100 fraudScore for the current egress IP.
	// Never retry direct when useProxy != "" because ippure always scores the caller's egress IP.
	if p.puritySelfURL != "" && (useProxy != "" || implicitTarget) {
		rep, err := p.fetchIPPure(ctx, ip, useProxy, wantV4)
		if err == nil {
			if rep.RiskScore == "0/100" && rep.IsDatacenter {
				dubiousIPPure = &rep
			} else {
				return rep, nil
			}
		} else {
			lastErr = err
		}
	}

	// Tier 2: proxycheck.io accepts any target IPv4/IPv6 and returns granular risk (0..100) + VPN/TOR/Hosting flags.
	if p.purityProxyCheckTpl != "" && ctx.Err() == nil {
		rep, err := p.fetchProxyCheck(ctx, ip, useProxy)
		if err != nil && useProxy != "" && ctx.Err() == nil {
			rep, err = p.fetchProxyCheck(ctx, ip, "")
		}
		if err == nil {
			return rep, nil
		}
		lastErr = err
	}

	if dubiousIPPure != nil {
		dubiousIPPure.RiskScore = fmt.Sprintf("%d/100", deriveFallbackRiskScore(false, false, false, true, dubiousIPPure.RiskLevel))
		return *dubiousIPPure, nil
	}

	if ctx.Err() != nil {
		return PurityReport{}, ctx.Err()
	}

	// Tier 3 & 4: ipquery.io (with zero-score consistency guard) -> ip-api.com.
	rep, err := p.resolveWithIPQueryAndFallback(ctx, ip, useProxy)
	if err == nil {
		return rep, nil
	}
	if err != nil {
		lastErr = err
	}
	return PurityReport{}, lastErr
}

func (p *Prober) resolveWithIPQueryAndFallback(ctx context.Context, ip, useProxy string) (PurityReport, error) {
	var err error
	if p.purityURLTemplate != "" && ctx.Err() == nil {
		var rep PurityReport
		rep, err = p.fetchIPQuery(ctx, ip, useProxy)
		if err != nil && useProxy != "" && ctx.Err() == nil {
			rep, err = p.fetchIPQuery(ctx, ip, "")
		}
		if err == nil {
			return rep, nil
		}
	}
	if p.purityFallbackTpl != "" && ctx.Err() == nil {
		fb, fbErr := p.fetchIPApiComFallback(ctx, ip, useProxy)
		if fbErr != nil && useProxy != "" && ctx.Err() == nil {
			fb, fbErr = p.fetchIPApiComFallback(ctx, ip, "")
		}
		if fbErr == nil {
			return fb, nil
		}
		if err == nil {
			err = fbErr
		}
	}
	if ctx.Err() != nil {
		return PurityReport{}, ctx.Err()
	}
	if err == nil {
		err = fmt.Errorf("未配置纯净度检测数据源")
	}
	return PurityReport{}, err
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

func clampRiskScore(score int) int {
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

func deriveFallbackRiskScore(isTor, isProxy, isVPN, isDC bool, riskLevel string) int {
	if isTor {
		return 90
	}
	if isProxy && isDC {
		return 65
	}
	if isProxy || isVPN {
		return 55
	}
	if isDC {
		return 40
	}
	switch riskLevel {
	case "high":
		return 75
	case "medium":
		return 40
	case "low":
		return 10
	default:
		return 0
	}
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
