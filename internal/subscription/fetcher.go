package subscription

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
)

const (
	maxSubscriptionBytes = 32 * 1024 * 1024
	defaultUserAgent     = "clash.meta"
)

type FetchOptions struct {
	URL       string
	UserAgent string
	ProxyURL  string
	Retries   int
}

type FetchResult struct {
	Body     []byte
	UserInfo *config.SubscriptionUserInfo
}

func Fetch(ctx context.Context, opts FetchOptions) (FetchResult, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(opts.URL))
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return FetchResult{}, fmt.Errorf("订阅地址仅支持有效的 http:// 或 https:// URL")
	}

	transport := &http.Transport{
		Proxy:                 nil,
		ResponseHeaderTimeout: 45 * time.Second,
	}
	if strings.TrimSpace(opts.ProxyURL) != "" {
		proxyParsed, err := url.Parse(strings.TrimSpace(opts.ProxyURL))
		if err != nil || proxyParsed.Scheme == "" || proxyParsed.Host == "" {
			return FetchResult{}, fmt.Errorf("无效的代理地址: %s", opts.ProxyURL)
		}
		transport.Proxy = http.ProxyURL(proxyParsed)
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   90 * time.Second,
	}

	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = defaultUserAgent
	}
	retries := opts.Retries
	if retries <= 0 {
		retries = 3
	}

	var lastErr error
	for attempt := 1; attempt <= retries; attempt++ {
		res, err := fetchOnce(ctx, client, parsedURL.String(), ua)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if attempt < retries {
			select {
			case <-ctx.Done():
				return FetchResult{}, ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
	return FetchResult{}, fmt.Errorf("订阅下载失败（已重试 %d 次）: %w", retries, lastErr)
}

func fetchOnce(ctx context.Context, client *http.Client, targetURL, ua string) (FetchResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return FetchResult{}, err
	}
	req.Header.Set("User-Agent", ua)

	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FetchResult{}, fmt.Errorf("HTTP 状态码 %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBytes+1))
	if err != nil {
		return FetchResult{}, err
	}
	if len(body) > maxSubscriptionBytes {
		return FetchResult{}, fmt.Errorf("订阅内容超过 32MB 大小限制")
	}
	if err := compiler.ValidateSource(body); err != nil {
		return FetchResult{}, err
	}
	return FetchResult{
		Body:     body,
		UserInfo: ParseUserInfo(resp.Header.Get("Subscription-Userinfo")),
	}, nil
}
