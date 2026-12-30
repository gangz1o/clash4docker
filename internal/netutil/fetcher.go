package netutil

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	directTransportOnce sync.Once
	directTransport     *http.Transport

	loopbackTransportOnce sync.Once
	loopbackTransport     *http.Transport

	proxyTransportMu sync.RWMutex
	proxyTransports  = map[string]*http.Transport{}
)

// DirectTransport returns a shared compact http.Transport bypassing environment proxy settings.
func DirectTransport() *http.Transport {
	directTransportOnce.Do(func() {
		directTransport = &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          16,
			MaxIdleConnsPerHost:   6,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
	})
	return directTransport
}

// LoopbackTransport returns a dedicated lean http.Transport for local Mihomo controller calls,
// disabling transparent Accept-Encoding gzip negotiation overhead on localhost.
func LoopbackTransport() *http.Transport {
	loopbackTransportOnce.Do(func() {
		loopbackTransport = &http.Transport{
			Proxy: nil,
			DialContext: (&net.Dialer{
				Timeout:   2 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			DisableCompression:    true,
			MaxIdleConns:          8,
			MaxIdleConnsPerHost:   8,
			IdleConnTimeout:       30 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
	})
	return loopbackTransport
}

// CloseIdleConnections releases idle HTTP/TLS connections across all shared transports
// to reclaim socket buffers and per-connection goroutines under memory pressure.
func CloseIdleConnections() {
	if directTransport != nil {
		directTransport.CloseIdleConnections()
	}
	if loopbackTransport != nil {
		loopbackTransport.CloseIdleConnections()
	}
	proxyTransportMu.RLock()
	for _, tr := range proxyTransports {
		tr.CloseIdleConnections()
	}
	proxyTransportMu.RUnlock()
}

// ProxyTransport returns a shared http.Transport configured for the given proxy URL.
// When proxyURL is empty, DirectTransport is returned.
func ProxyTransport(proxyURL string) (*http.Transport, error) {
	key := strings.TrimSpace(proxyURL)
	if key == "" {
		return DirectTransport(), nil
	}
	parsed, err := url.Parse(key)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("无效的代理地址: %s", proxyURL)
	}

	proxyTransportMu.RLock()
	if tr, ok := proxyTransports[key]; ok {
		proxyTransportMu.RUnlock()
		return tr, nil
	}
	proxyTransportMu.RUnlock()

	proxyTransportMu.Lock()
	defer proxyTransportMu.Unlock()
	if tr, ok := proxyTransports[key]; ok {
		return tr, nil
	}
	tr := &http.Transport{
		Proxy: http.ProxyURL(parsed),
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          12,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	// Cap cache size to prevent unbounded growth on arbitrary user proxy strings.
	if len(proxyTransports) > 12 {
		for _, old := range proxyTransports {
			old.CloseIdleConnections()
		}
		proxyTransports = map[string]*http.Transport{}
	}
	proxyTransports[key] = tr
	return tr, nil
}

// NewHTTPClient builds an http.Client backed by shared connection pools.
func NewHTTPClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	tr, err := ProxyTransport(proxyURL)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}

// ApplyGithubMirror rewrites GitHub download/raw URLs with an optional mirror prefix.
// Example mirror: "https://ghfast.top" -> "https://ghfast.top/https://github.com/..."
func ApplyGithubMirror(rawURL, mirror string) string {
	m := strings.TrimRight(strings.TrimSpace(mirror), "/")
	if m == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	host := strings.ToLower(u.Host)
	if host != "github.com" && host != "raw.githubusercontent.com" && host != "objects.githubusercontent.com" {
		return rawURL
	}
	return m + "/" + rawURL
}

// FetchOptions configures resilient proxy-first / direct / mirror HTTP GET fetching.
type FetchOptions struct {
	URL           string
	ProxyURL      string
	GithubMirror  string
	UserAgent     string
	Timeout       time.Duration
	MaxBytes      int64
	Accept        string
	PreferProxy   bool
}

// FetchBytes downloads a resource trying proxy -> direct -> github mirror automatically.
func FetchBytes(ctx context.Context, opts FetchOptions) ([]byte, int, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 60 * time.Second
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 64 * 1024 * 1024
	}

	type attempt struct {
		targetURL string
		proxyURL  string
	}
	var attempts []attempt
	hasProxy := strings.TrimSpace(opts.ProxyURL) != ""
	if opts.PreferProxy && hasProxy {
		attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: opts.ProxyURL})
	}
	attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: ""})
	if !opts.PreferProxy && hasProxy {
		attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: opts.ProxyURL})
	}
	if mirrored := ApplyGithubMirror(opts.URL, opts.GithubMirror); mirrored != opts.URL {
		attempts = append(attempts, attempt{targetURL: mirrored, proxyURL: ""})
	}

	var lastErr error
	var lastStatus int
	for _, att := range attempts {
		if ctx.Err() != nil {
			return nil, lastStatus, ctx.Err()
		}
		client, err := NewHTTPClient(att.proxyURL, opts.Timeout)
		if err != nil {
			lastErr = err
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, att.targetURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if opts.UserAgent != "" {
			req.Header.Set("User-Agent", opts.UserAgent)
		}
		if opts.Accept != "" {
			req.Header.Set("Accept", opts.Accept)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, opts.MaxBytes+1))
		_ = resp.Body.Close()
		lastStatus = resp.StatusCode
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if int64(len(data)) > opts.MaxBytes {
			return nil, resp.StatusCode, fmt.Errorf("响应体积超过限制 (%d bytes)", opts.MaxBytes)
		}
		return data, resp.StatusCode, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("请求失败")
	}
	return nil, lastStatus, lastErr
}

// FetchStream streams an HTTP GET response into consume without buffering the entire payload in memory.
// Falls back across proxy / direct / GitHub mirror automatically.
func FetchStream(ctx context.Context, opts FetchOptions, consume func(r io.Reader) error) (int, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = 120 * time.Second
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 128 * 1024 * 1024
	}

	type attempt struct {
		targetURL string
		proxyURL  string
	}
	var attempts []attempt
	hasProxy := strings.TrimSpace(opts.ProxyURL) != ""
	if opts.PreferProxy && hasProxy {
		attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: opts.ProxyURL})
	}
	attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: ""})
	if !opts.PreferProxy && hasProxy {
		attempts = append(attempts, attempt{targetURL: opts.URL, proxyURL: opts.ProxyURL})
	}
	if mirrored := ApplyGithubMirror(opts.URL, opts.GithubMirror); mirrored != opts.URL {
		attempts = append(attempts, attempt{targetURL: mirrored, proxyURL: ""})
	}

	var lastErr error
	var lastStatus int
	for _, att := range attempts {
		if ctx.Err() != nil {
			return lastStatus, ctx.Err()
		}
		client, err := NewHTTPClient(att.proxyURL, opts.Timeout)
		if err != nil {
			lastErr = err
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, att.targetURL, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if opts.UserAgent != "" {
			req.Header.Set("User-Agent", opts.UserAgent)
		}
		if opts.Accept != "" {
			req.Header.Set("Accept", opts.Accept)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		lastStatus = resp.StatusCode
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		if resp.ContentLength > opts.MaxBytes {
			_ = resp.Body.Close()
			return resp.StatusCode, fmt.Errorf("响应体积超过限制 (%d bytes)", opts.MaxBytes)
		}
		limited := &io.LimitedReader{R: resp.Body, N: opts.MaxBytes + 1}
		consumeErr := consume(limited)
		_ = resp.Body.Close()
		if consumeErr != nil {
			lastErr = consumeErr
			continue
		}
		if limited.N <= 0 {
			return resp.StatusCode, fmt.Errorf("响应体积超过限制 (%d bytes)", opts.MaxBytes)
		}
		return resp.StatusCode, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("请求失败")
	}
	return lastStatus, lastErr
}
