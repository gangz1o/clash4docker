package subscription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
	"github.com/gangz1o/clash4docker/internal/subparser"
)

const (
	maxSubscriptionBytes = 32 * 1024 * 1024
	defaultUserAgent     = "clash.meta"
)

type nonRetryableError struct {
	err error
}

func (e nonRetryableError) Error() string { return e.err.Error() }
func (e nonRetryableError) Unwrap() error { return e.err }

type FetchOptions struct {
	URL       string
	UserAgent string
	ProxyURL  string
	Retries   int
}

type FetchResult struct {
	Body           []byte
	UserInfo       *config.SubscriptionUserInfo
	Converted      bool
	WebPageURL     string
	UpdateInterval int
}

func Fetch(ctx context.Context, opts FetchOptions) (FetchResult, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(opts.URL))
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return FetchResult{}, fmt.Errorf("订阅地址仅支持有效的 http:// 或 https:// URL")
	}

	client, err := netutil.NewHTTPClient(opts.ProxyURL, 90*time.Second)
	if err != nil {
		return FetchResult{}, err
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
		var noRetry nonRetryableError
		if errors.As(err, &noRetry) {
			return FetchResult{}, noRetry.err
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
		return FetchResult{}, nonRetryableError{err: err}
	}
	req.Header.Set("User-Agent", ua)

	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpErr := fmt.Errorf("HTTP 状态码 %d", resp.StatusCode)
		// Do not blindly retry permanent 4xx errors (except 408 Request Timeout and 429 Too Many Requests).
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
			return FetchResult{}, nonRetryableError{err: httpErr}
		}
		return FetchResult{}, httpErr
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBytes+1))
	if err != nil {
		return FetchResult{}, err
	}
	if len(body) > maxSubscriptionBytes {
		return FetchResult{}, nonRetryableError{err: fmt.Errorf("订阅内容超过 32MB 大小限制")}
	}

	converted := false
	if err := compiler.ValidateSource(body); err != nil {
		// Automatically fall back to built-in Base64 / share-URI / Sing-box parser before failing.
		if parsedYAML, didConvert, _, parseErr := subparser.ParseToClashYAML(body); parseErr == nil && didConvert {
			body = parsedYAML
			converted = true
		} else {
			// HTML pages / invalid YAML are non-transient errors; fail fast without retrying 3x.
			return FetchResult{}, nonRetryableError{err: err}
		}
	}
	if converted {
		if err := compiler.ValidateSource(body); err != nil {
			return FetchResult{}, nonRetryableError{err: err}
		}
	}

	var updateInterval int
	if rawInterval := strings.TrimSpace(resp.Header.Get("Profile-Update-Interval")); rawInterval != "" {
		if h, convErr := strconv.Atoi(rawInterval); convErr == nil && h > 0 {
			updateInterval = h
		}
	}
	webPageURL := ""
	if rawPage := strings.TrimSpace(resp.Header.Get("Profile-Web-Page-Url")); rawPage != "" {
		if pu, parseErr := url.Parse(rawPage); parseErr == nil && (pu.Scheme == "http" || pu.Scheme == "https") && pu.Host != "" {
			webPageURL = pu.String()
		}
	}

	return FetchResult{
		Body:           body,
		UserInfo:       ParseUserInfo(resp.Header.Get("Subscription-Userinfo")),
		Converted:      converted,
		WebPageURL:     webPageURL,
		UpdateInterval: updateInterval,
	}, nil
}
