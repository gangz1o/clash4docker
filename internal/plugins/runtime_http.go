package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/netutil"
)

func (r *Runtime) doPluginProxyHTTP(ctx context.Context, nodeName string, opts map[string]any, allowLAN bool) map[string]any {
	nodeName = strings.TrimSpace(nodeName)
	if nodeName == "" {
		return map[string]any{"ok": false, "status": 0, "error": "nodeName 不能为空"}
	}
	var result map[string]any
	err := r.bridge.WithIsolatedNodeProxy(ctx, nodeName, func(proxyURL string) error {
		result = r.doPluginHTTP(ctx, opts, proxyURL, allowLAN)
		return nil
	})
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": err.Error()}
	}
	return result
}

func (r *Runtime) doPluginHTTP(ctx context.Context, opts map[string]any, forcedProxyURL string, allowLAN bool) map[string]any {
	started := time.Now()
	if opts == nil {
		return map[string]any{"ok": false, "status": 0, "error": "缺少请求参数"}
	}
	rawURL, _ := opts["url"].(string)
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return map[string]any{"ok": false, "status": 0, "error": "无效的请求 URL"}
	}
	if !allowLAN {
		if err := validatePublicURL(ctx, u); err != nil {
			return map[string]any{"ok": false, "status": 0, "error": err.Error()}
		}
	}

	method, _ := opts["method"].(string)
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}

	timeoutMs := 10000
	if tm, ok := toInt64(opts["timeoutMs"]); ok && tm >= 500 && tm <= 30000 {
		timeoutMs = int(tm)
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond

	followRedirects := true
	if fr, ok := opts["followRedirects"].(bool); ok {
		followRedirects = fr
	}

	proxyMode, _ := opts["proxy"].(string)
	proxyURL := forcedProxyURL
	if proxyURL == "" {
		switch strings.ToLower(strings.TrimSpace(proxyMode)) {
		case "local", "auto":
			if r.bridge != nil {
				proxyURL = r.bridge.LocalProxyURL()
			}
		case "direct", "":
			proxyURL = ""
		}
	}

	var reqBody io.Reader
	if bodyVal, ok := opts["body"]; ok && bodyVal != nil {
		switch b := bodyVal.(type) {
		case string:
			reqBody = strings.NewReader(b)
		default:
			if encoded, err := json.Marshal(b); err == nil {
				reqBody = bytes.NewReader(encoded)
			}
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, u.String(), reqBody)
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": err.Error()}
	}
	req.Header.Set("User-Agent", "glash-plugin/1.0")
	if hdrs, ok := opts["headers"].(map[string]any); ok {
		for k, v := range hdrs {
			if vs, ok := v.(string); ok {
				req.Header.Set(k, vs)
			}
		}
	}

	client, cleanupTransport, err := buildSafePluginHTTPClient(proxyURL, timeout, allowLAN, followRedirects, forcedProxyURL != "")
	if err != nil {
		return map[string]any{"ok": false, "status": 0, "error": err.Error()}
	}
	if cleanupTransport != nil {
		defer cleanupTransport()
	}

	resp, err := client.Do(req)
	if err != nil {
		return map[string]any{
			"ok":        false,
			"status":    0,
			"elapsedMs": time.Since(started).Milliseconds(),
			"error":     err.Error(),
		}
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, MaxHTTPRespBytes))
	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		if len(vals) > 0 {
			respHeaders[strings.ToLower(k)] = vals[0]
		}
	}

	return map[string]any{
		"ok":        resp.StatusCode >= 200 && resp.StatusCode < 300,
		"status":    resp.StatusCode,
		"headers":   respHeaders,
		"body":      string(respBytes),
		"finalUrl":  resp.Request.URL.String(),
		"elapsedMs": time.Since(started).Milliseconds(),
		"error":     "",
	}
}

func buildSafePluginHTTPClient(proxyURL string, timeout time.Duration, allowLAN, followRedirects, isolatedProxy bool) (*http.Client, func(), error) {
	checkRedirect := func(req *http.Request, via []*http.Request) error {
		if !followRedirects {
			return http.ErrUseLastResponse
		}
		if len(via) >= 6 {
			return fmt.Errorf("重定向次数过多")
		}
		if !allowLAN {
			return validatePublicURL(req.Context(), req.URL)
		}
		return nil
	}

	if proxyURL != "" {
		if isolatedProxy {
			parsed, err := url.Parse(strings.TrimSpace(proxyURL))
			if err != nil || parsed.Scheme == "" || parsed.Host == "" {
				return nil, nil, fmt.Errorf("无效的隔离探测代理地址: %s", proxyURL)
			}
			// Dedicated non-keepalive transport ensures every requestThroughNode call
			// dials a fresh tunnel through the newly selected __glash_probe__ node
			// instead of reusing a previous node's pooled TLS connection.
			tr := &http.Transport{
				Proxy:                 http.ProxyURL(parsed),
				DisableKeepAlives:     true,
				MaxIdleConns:          -1,
				MaxIdleConnsPerHost:   -1,
				DialContext:           (&net.Dialer{Timeout: min(timeout, 10*time.Second), KeepAlive: -1}).DialContext,
				TLSHandshakeTimeout:   min(timeout, 10*time.Second),
				ResponseHeaderTimeout: timeout,
			}
			return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: checkRedirect}, tr.CloseIdleConnections, nil
		}
		tr, err := netutil.ProxyTransport(proxyURL)
		if err != nil {
			return nil, nil, err
		}
		return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: checkRedirect}, nil, nil
	}
	if allowLAN {
		return &http.Client{Transport: netutil.DirectTransport(), Timeout: timeout, CheckRedirect: checkRedirect}, nil, nil
	}

	// DNS-rebinding-safe public-only direct transport (Fake-IP aware for transparent proxy hosts).
	dialer := &net.Dialer{Timeout: min(timeout, 10*time.Second)}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if addr, err := netip.ParseAddr(host); err == nil {
				if isNonPublicLiteralAddr(addr) {
					return nil, fmt.Errorf("禁止访问内网或回环地址")
				}
				return dialer.DialContext(dctx, network, address)
			}
			ips, err := net.DefaultResolver.LookupNetIP(dctx, "ip", host)
			if err != nil {
				return nil, err
			}
			var preferred netip.Addr
			for _, ip := range ips {
				if isDisallowedResolvedIP(ip) {
					return nil, fmt.Errorf("域名解析到内网地址，已拒绝访问")
				}
				if !preferred.IsValid() || (preferred.Is6() && ip.Is4()) {
					preferred = ip
				}
			}
			if !preferred.IsValid() {
				return nil, fmt.Errorf("域名未解析到有效地址")
			}
			return dialer.DialContext(dctx, network, net.JoinHostPort(preferred.String(), port))
		},
		TLSHandshakeTimeout:   min(timeout, 10*time.Second),
		ResponseHeaderTimeout: timeout,
	}
	return &http.Client{Transport: tr, Timeout: timeout, CheckRedirect: checkRedirect}, tr.CloseIdleConnections, nil
}
