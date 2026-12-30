package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

type Event struct {
	Key        string // Dedup key (e.g., "core-crash", "sub-fail:prof-123")
	Category   string // core_crash | sub_fail | sub_expire | sub_traffic | auto_switch | plugin | test
	Level      string // info | warn | error
	Title      string
	Message    string
	Cooldown   time.Duration
	FromPlugin string // Optional originating plugin ID to avoid recursive broadcast loops
}

const maxDedupEntries = 512

// Dispatcher delivers notifications to configured webhook / Telegram / Bark / WeCom / Feishu channels
// as well as optional enabled notification plugins with per-event cooldown deduplication.
type Dispatcher struct {
	getSettings       func() config.NotifySettings
	getProxyURL       func() string
	onError           func(msg string)
	pluginBroadcaster func(ctx context.Context, excludePluginID string, evt Event)
	hasPluginChannels func() bool

	mu             sync.Mutex
	baseCtx        context.Context
	lastSent       map[string]time.Time
	lastSentExpiry map[string]time.Time
}

func NewDispatcher(
	getSettings func() config.NotifySettings,
	getProxyURL func() string,
	onError func(msg string),
) *Dispatcher {
	return &Dispatcher{
		getSettings:    getSettings,
		getProxyURL:    getProxyURL,
		onError:        onError,
		lastSent:       map[string]time.Time{},
		lastSentExpiry: map[string]time.Time{},
	}
}

// SetBaseContext attaches a parent context (e.g. cancelled on Service.Shutdown) to async deliveries.
func (d *Dispatcher) SetBaseContext(ctx context.Context) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.baseCtx = ctx
	d.mu.Unlock()
}

// SetPluginBroadcaster registers a callback that fans out events to enabled notification plugins.
func (d *Dispatcher) SetPluginBroadcaster(fn func(ctx context.Context, excludePluginID string, evt Event), hasFn func() bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.pluginBroadcaster = fn
	d.hasPluginChannels = hasFn
	d.mu.Unlock()
}

// Emit sends an event asynchronously to all enabled channels and notification plugins if allowed.
func (d *Dispatcher) Emit(evt Event) {
	if d == nil || d.getSettings == nil {
		return
	}
	cfg := d.getSettings()
	d.mu.Lock()
	broadcaster := d.pluginBroadcaster
	hasPluginsFn := d.hasPluginChannels
	parentCtx := d.baseCtx
	d.mu.Unlock()
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	if parentCtx.Err() != nil {
		return
	}

	hasPlugins := broadcaster != nil && hasPluginsFn != nil && hasPluginsFn()
	if !cfg.Enabled && evt.Category != "plugin" {
		return
	}
	if len(cfg.Channels) == 0 && !hasPlugins {
		return
	}
	if !eventEnabled(cfg.Events, evt.Category) {
		return
	}
	if !d.allowSend(evt.Key, evt.Cooldown) {
		return
	}

	proxyURL := ""
	if d.getProxyURL != nil {
		proxyURL = d.getProxyURL()
	}

	for _, ch := range cfg.Channels {
		if !ch.Enabled {
			continue
		}
		channel := ch
		go func() {
			ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
			defer cancel()
			if err := SendToChannel(ctx, channel, evt, proxyURL); err != nil && d.onError != nil && parentCtx.Err() == nil {
				d.onError(fmt.Sprintf("通知通道「%s」发送失败: %v", channel.Name, err))
			}
		}()
	}
	if hasPlugins {
		broadcaster(parentCtx, evt.FromPlugin, evt)
	}
}

// TestChannel sends a synchronous test notification through one channel and returns any error.
func (d *Dispatcher) TestChannel(ctx context.Context, ch config.NotifyChannel) error {
	proxyURL := ""
	if d != nil && d.getProxyURL != nil {
		proxyURL = d.getProxyURL()
	}
	return SendToChannel(ctx, ch, Event{
		Category: "test",
		Level:    "info",
		Title:    "glash 测试通知",
		Message:  fmt.Sprintf("通知通道「%s」连通性验证成功（%s）。", ch.Name, time.Now().Format("2006-01-02 15:04:05")),
	}, proxyURL)
}

func (d *Dispatcher) allowSend(key string, cooldown time.Duration) bool {
	if key == "" || cooldown <= 0 {
		return true
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.lastSent) > 64 {
		for k, exp := range d.lastSentExpiry {
			if !now.Before(exp) {
				delete(d.lastSent, k)
				delete(d.lastSentExpiry, k)
			}
		}
	}
	if last, ok := d.lastSent[key]; ok && now.Sub(last) < cooldown {
		return false
	}
	if _, exists := d.lastSent[key]; !exists && len(d.lastSent) >= maxDedupEntries {
		// Enforce hard upper bound by evicting the entry with the earliest expiry.
		var (
			evictKey string
			oldest   time.Time
			found    bool
		)
		for k, exp := range d.lastSentExpiry {
			if !found || exp.Before(oldest) {
				evictKey = k
				oldest = exp
				found = true
			}
		}
		if found {
			delete(d.lastSent, evictKey)
			delete(d.lastSentExpiry, evictKey)
		}
	}
	d.lastSent[key] = now
	d.lastSentExpiry[key] = now.Add(cooldown)
	return true
}

func eventEnabled(ev config.NotifyEventConfig, category string) bool {
	switch category {
	case "core_crash":
		return ev.CoreCrash
	case "sub_fail":
		return ev.SubFail
	case "auto_switch":
		return ev.AutoSwitch
	case "webdav_fail":
		return ev.WebDAVFail
	case "sub_expire":
		return ev.SubExpireDays > 0
	case "sub_traffic":
		return ev.TrafficPercent > 0
	case "test":
		return true
	default:
		return true
	}
}

// SendToChannel dispatches an Event to a single configured channel.
func SendToChannel(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	typ := strings.ToLower(strings.TrimSpace(ch.Type))
	switch typ {
	case "webhook":
		return sendWebhook(ctx, ch, evt, proxyURL)
	case "telegram":
		return sendTelegram(ctx, ch, evt, proxyURL)
	case "bark":
		return sendBark(ctx, ch, evt, proxyURL)
	case "wecom":
		return sendWeCom(ctx, ch, evt, proxyURL)
	case "feishu":
		return sendFeishu(ctx, ch, evt, proxyURL)
	default:
		return fmt.Errorf("不支持的通知通道类型: %s", ch.Type)
	}
}

func sendWebhook(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	target := strings.TrimSpace(ch.URL)
	if target == "" {
		return fmt.Errorf("Webhook URL 不能为空")
	}
	payload := map[string]any{
		"source":    "glash",
		"category":  evt.Category,
		"level":     evt.Level,
		"title":     evt.Title,
		"message":   evt.Message,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	headers := map[string]string{}
	if ch.Token != "" {
		headers["Authorization"] = "Bearer " + ch.Token
	}
	return postJSONWithFallback(ctx, target, payload, headers, proxyURL, nil)
}

func sendTelegram(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	token := strings.TrimSpace(ch.Token)
	chatID := strings.TrimSpace(ch.ChatID)
	if token == "" || chatID == "" {
		return fmt.Errorf("Telegram 需要配置 Bot Token 与 Chat ID")
	}
	base := strings.TrimRight(strings.TrimSpace(ch.URL), "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", base, token)
	text := fmt.Sprintf("【%s】\n%s", evt.Title, evt.Message)
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	return postJSONWithFallback(ctx, endpoint, payload, nil, proxyURL, validateTelegramResp)
}

func sendBark(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	base := strings.TrimRight(strings.TrimSpace(ch.URL), "/")
	if base == "" {
		base = "https://api.day.app"
	}
	key := strings.TrimSpace(ch.Token)
	var endpoint string
	payload := map[string]any{
		"title": evt.Title,
		"body":  evt.Message,
		"group": "glash",
	}
	if key != "" {
		payload["device_key"] = key
		endpoint = base + "/push"
	} else {
		// Allow full URL format like https://api.day.app/<device_key>
		endpoint = base
	}
	return postJSONWithFallback(ctx, endpoint, payload, nil, proxyURL, validateBarkResp)
}

func sendWeCom(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	target := strings.TrimSpace(ch.URL)
	if target == "" {
		return fmt.Errorf("企业微信 Webhook URL 不能为空")
	}
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": fmt.Sprintf("### %s\n%s", evt.Title, evt.Message),
		},
	}
	return postJSONWithFallback(ctx, target, payload, nil, proxyURL, validateWeComResp)
}

func sendFeishu(ctx context.Context, ch config.NotifyChannel, evt Event, proxyURL string) error {
	target := strings.TrimSpace(ch.URL)
	if target == "" {
		return fmt.Errorf("飞书 Webhook URL 不能为空")
	}
	payload := map[string]any{
		"msg_type": "text",
		"content": map[string]any{
			"text": fmt.Sprintf("【%s】\n%s", evt.Title, evt.Message),
		},
	}
	if secret := strings.TrimSpace(ch.Secret); secret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(ts+"\n"+secret))
		payload["timestamp"] = ts
		payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
	}
	return postJSONWithFallback(ctx, target, payload, nil, proxyURL, validateFeishuResp)
}

func validateWeComResp(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var res struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &res); err == nil && res.ErrCode != 0 {
		return fmt.Errorf("企业微信返回错误 (%d): %s", res.ErrCode, res.ErrMsg)
	}
	return nil
}

func validateFeishuResp(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var res struct {
		Code       int    `json:"code"`
		StatusCode int    `json:"StatusCode"`
		Msg        string `json:"msg"`
		StatusMsg  string `json:"StatusMessage"`
	}
	if err := json.Unmarshal(body, &res); err == nil {
		if res.Code != 0 {
			return fmt.Errorf("飞书返回错误 (%d): %s", res.Code, res.Msg)
		}
		if res.StatusCode != 0 {
			return fmt.Errorf("飞书返回错误 (%d): %s", res.StatusCode, res.StatusMsg)
		}
	}
	return nil
}

func validateTelegramResp(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var res struct {
		OK          *bool  `json:"ok"`
		ErrorCode   int    `json:"error_code"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &res); err == nil && res.OK != nil && !*res.OK {
		return fmt.Errorf("Telegram 返回错误 (%d): %s", res.ErrorCode, res.Description)
	}
	return nil
}

func validateBarkResp(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var res struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &res); err == nil && res.Code != 0 && res.Code != 200 {
		return fmt.Errorf("Bark 返回错误 (%d): %s", res.Code, res.Message)
	}
	return nil
}

func postJSONWithFallback(ctx context.Context, targetURL string, body any, headers map[string]string, proxyURL string, validateResp func([]byte) error) error {
	u, err := url.Parse(targetURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("无效的目标 URL: %s", targetURL)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	// Try direct first for local/CN webhooks, then fall back to local proxy (e.g., Telegram API).
	proxiesToTry := []string{""}
	if strings.TrimSpace(proxyURL) != "" {
		if strings.Contains(strings.ToLower(u.Host), "telegram.org") {
			proxiesToTry = []string{proxyURL, ""}
		} else {
			proxiesToTry = []string{"", proxyURL}
		}
	}

	var lastErr error
	for _, pURL := range proxiesToTry {
		client, err := netutil.NewHTTPClient(pURL, 12*time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("User-Agent", "glash-notify/3.2")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if validateResp != nil {
				if bizErr := validateResp(respBody); bizErr != nil {
					// Business error (invalid token/signature/chat_id) will not succeed on proxy fallback.
					return bizErr
				}
			}
			return nil
		}
		lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return lastErr
}
