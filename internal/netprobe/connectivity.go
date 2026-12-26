package netprobe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

func defaultConnectivityTargets() []ConnectivityTarget {
	return []ConnectivityTarget{
		{ID: "baidu", Name: "百度", Group: "direct", URL: "https://www.baidu.com/favicon.ico"},
		{ID: "bilibili", Name: "Bilibili", Group: "direct", URL: "https://www.bilibili.com/favicon.ico"},
		{ID: "google", Name: "Google", Group: "proxy", URL: "https://www.gstatic.com/generate_204"},
		{ID: "github", Name: "GitHub", Group: "proxy", URL: "https://github.com/robots.txt"},
		{ID: "cloudflare", Name: "Cloudflare", Group: "proxy", URL: "https://cp.cloudflare.com/generate_204"},
		{ID: "openai", Name: "OpenAI", Group: "proxy", URL: "https://api.openai.com/v1/models"},
	}
}

// ProbeConnectivity tests domestic (direct) and overseas (proxy) reachability through local Mihomo.
func (p *Prober) ProbeConnectivity(ctx context.Context, proxyURL string, proxyRunning bool, force bool) ConnectivityReport {
	if !proxyRunning || proxyURL == "" {
		items := make([]ConnectivityTarget, len(p.connectTargets))
		for i, t := range p.connectTargets {
			t.Reachable = false
			t.Error = "代理未运行"
			items[i] = t
		}
		return ConnectivityReport{
			CheckedAt:    time.Now().UTC(),
			ProxyRunning: false,
			Items:        items,
		}
	}

	p.mu.Lock()
	if !force && p.connectCache != nil &&
		p.connectProxyKey == proxyURL &&
		p.connectRunStatus == proxyRunning &&
		time.Since(p.connectCache.CheckedAt) < connectCacheTTL {
		cp := *p.connectCache
		cp.Items = append([]ConnectivityTarget(nil), p.connectCache.Items...)
		cp.Cached = true
		p.mu.Unlock()
		return cp
	}
	p.mu.Unlock()

	sfKey := fmt.Sprintf("connect:%s:%v", proxyURL, force)
	res := p.sf.Do(sfKey, func() any {
		results := make([]ConnectivityTarget, len(p.connectTargets))
		var wg sync.WaitGroup
		for i, target := range p.connectTargets {
			wg.Add(1)
			go func(idx int, t ConnectivityTarget) {
				defer wg.Done()
				results[idx] = probeSingleTarget(ctx, proxyURL, t)
			}(i, target)
		}
		wg.Wait()

		report := ConnectivityReport{
			CheckedAt:    time.Now().UTC(),
			ProxyRunning: true,
			Items:        results,
		}

		p.mu.Lock()
		p.connectCache = &report
		p.connectProxyKey = proxyURL
		p.connectRunStatus = proxyRunning
		p.mu.Unlock()
		return report
	})
	return res.(ConnectivityReport)
}

func probeSingleTarget(ctx context.Context, proxyURL string, target ConnectivityTarget) ConnectivityTarget {
	client := newProbeHTTPClient(proxyURL, "tcp", 5*time.Second)
	defer client.CloseIdleConnections()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	method := http.MethodGet
	if target.ID == "baidu" || target.ID == "bilibili" {
		method = http.MethodHead
	}
	req, err := http.NewRequestWithContext(reqCtx, method, target.URL, nil)
	if err != nil {
		target.Error = err.Error()
		return target
	}
	req.Header.Set("User-Agent", defaultUserAgent)

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		target.Error = simplifyNetErr(err)
		return target
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
	_ = resp.Body.Close()

	target.LatencyMs = time.Since(start).Milliseconds()
	target.StatusCode = resp.StatusCode

	// OpenAI API returns HTTP 401 without an API key when reachable, and 403 when geo-blocked.
	if target.ID == "openai" {
		if resp.StatusCode == http.StatusUnauthorized || (resp.StatusCode >= 200 && resp.StatusCode < 400) {
			target.Reachable = true
			return target
		}
		if resp.StatusCode == http.StatusForbidden {
			target.Reachable = false
			target.Error = "地区受限 (403)"
			return target
		}
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		target.Reachable = true
	} else {
		target.Reachable = false
		target.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return target
}

func simplifyNetErr(err error) string {
	msg := err.Error()
	switch {
	case msg == "":
		return "连接失败"
	case strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "Client.Timeout"):
		return "超时"
	case strings.Contains(msg, "connection refused"):
		return "连接被拒绝"
	case strings.Contains(msg, "EOF") || strings.Contains(msg, "reset by peer"):
		return "连接中断"
	default:
		return "不可达"
	}
}
