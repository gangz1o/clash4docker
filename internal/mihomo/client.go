package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/netutil"
)

type VersionInfo struct {
	Version string `json:"version"`
	Meta    bool   `json:"meta"`
}

type ProxyInfo struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Now    string   `json:"now"`
	All    []string `json:"all"`
	Alive  bool     `json:"alive"`
	Hidden bool     `json:"hidden"`
}

type DNSAnswer struct {
	Name string `json:"name"`
	Type int    `json:"type"`
	TTL  int    `json:"TTL"`
	Data string `json:"data"`
}

type DNSQueryResult struct {
	Status int         `json:"Status"`
	Answer []DNSAnswer `json:"Answer"`
}

type ConnectionMetadata struct {
	Network         string `json:"network"`
	Type            string `json:"type"`
	SourceIP        string `json:"sourceIP"`
	DestinationIP   string `json:"destinationIP"`
	SourcePort      string `json:"sourcePort"`
	DestinationPort string `json:"destinationPort"`
	Host            string `json:"host"`
	Process         string `json:"process"`
}

type ConnectionItem struct {
	ID          string             `json:"id"`
	Metadata    ConnectionMetadata `json:"metadata"`
	Upload      int64              `json:"upload"`
	Download    int64              `json:"download"`
	Start       string             `json:"start"`
	Chains      []string           `json:"chains"`
	Rule        string             `json:"rule"`
	RulePayload string             `json:"rulePayload"`
}

type ConnectionsSnapshot struct {
	DownloadTotal int64            `json:"downloadTotal"`
	UploadTotal   int64            `json:"uploadTotal"`
	Connections   []ConnectionItem `json:"connections"`
}

type Client struct {
	baseURL    string
	secret     string
	httpClient *http.Client
}

func NewClient(addr, secret string) *Client {
	base := addr
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return &Client{
		baseURL: strings.TrimRight(base, "/"),
		secret:  secret,
		httpClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: netutil.LoopbackTransport(),
		},
	}
}

func (c *Client) BaseURL() string { return c.baseURL }
func (c *Client) Secret() string  { return c.secret }

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 8192))
	_ = body.Close()
}

func (c *Client) Version(ctx context.Context) (VersionInfo, error) {
	var info VersionInfo
	req, err := c.newRequest(ctx, http.MethodGet, "/version", nil)
	if err != nil {
		return info, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return info, err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 400 {
		return info, fmt.Errorf("mihomo /version HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return info, err
	}
	return info, nil
}

func (c *Client) ReloadConfig(ctx context.Context, configPath string) error {
	payload, _ := json.Marshal(map[string]string{
		"path":    configPath,
		"payload": "",
	})
	reloadClient := &http.Client{
		Timeout:   60 * time.Second,
		Transport: c.httpClient.Transport,
	}
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		req, err := c.newRequest(ctx, http.MethodPut, "/configs?force=true", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := reloadClient.Do(req)
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			lastErr = fmt.Errorf("热加载返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		} else {
			lastErr = err
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return lastErr
}

// ReloadGeodata asks Mihomo to hot-reload GeoIP/GeoSite/MMDB databases via POST /configs/geo.
func (c *Client) ReloadGeodata(ctx context.Context) error {
	req, err := c.newRequest(ctx, http.MethodPost, "/configs/geo", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	geoClient := &http.Client{
		Timeout:   30 * time.Second,
		Transport: c.httpClient.Transport,
	}
	resp, err := geoClient.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("POST /configs/geo HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) PatchConfig(ctx context.Context, patch map[string]any) error {
	payload, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodPatch, "/configs", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("PATCH /configs HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// CloseAllConnections sends DELETE /connections to terminate existing active sessions
// so newly switched proxy modes or rules take effect immediately without stale keep-alive sockets.
func (c *Client) CloseAllConnections(ctx context.Context) error {
	req, err := c.newRequest(ctx, http.MethodDelete, "/connections", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("DELETE /connections HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) GetProxies(ctx context.Context) (map[string]ProxyInfo, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/proxies", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GET /proxies HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Proxies map[string]ProxyInfo `json:"proxies"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16*1024*1024)).Decode(&payload); err != nil {
		return nil, err
	}
	if payload.Proxies == nil {
		payload.Proxies = map[string]ProxyInfo{}
	}
	return payload.Proxies, nil
}

func (c *Client) TestProxyDelay(ctx context.Context, name, testURL string, timeoutMs int) (int, error) {
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	if testURL == "" {
		testURL = "https://www.gstatic.com/generate_204"
	}
	q := url.Values{}
	q.Set("timeout", strconv.Itoa(timeoutMs))
	q.Set("url", testURL)
	endpoint := "/proxies/" + url.PathEscape(name) + "/delay?" + q.Encode()

	req, err := c.newRequest(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, err
	}
	clientTimeout := time.Duration(timeoutMs+3000) * time.Millisecond
	httpCli := &http.Client{
		Timeout:   clientTimeout,
		Transport: c.httpClient.Transport,
	}
	resp, err := httpCli.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return 0, fmt.Errorf("delay probe HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Delay int `json:"delay"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return 0, err
	}
	if payload.Delay <= 0 {
		return 0, fmt.Errorf("delay probe returned non-positive latency")
	}
	return payload.Delay, nil
}

func (c *Client) SelectProxy(ctx context.Context, group, node string) error {
	payload, err := json.Marshal(map[string]string{"name": node})
	if err != nil {
		return err
	}
	endpoint := "/proxies/" + url.PathEscape(group)
	req, err := c.newRequest(ctx, http.MethodPut, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer drainAndClose(resp.Body)
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("PUT %s HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (c *Client) QueryDNS(ctx context.Context, name, qtype string) (DNSQueryResult, error) {
	if qtype == "" {
		qtype = "A"
	}
	q := url.Values{}
	q.Set("name", strings.TrimSpace(name))
	q.Set("type", strings.ToUpper(strings.TrimSpace(qtype)))
	req, err := c.newRequest(ctx, http.MethodGet, "/dns/query?"+q.Encode(), nil)
	if err != nil {
		return DNSQueryResult{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return DNSQueryResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return DNSQueryResult{}, fmt.Errorf("GET /dns/query HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var res DNSQueryResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&res); err != nil {
		return DNSQueryResult{}, err
	}
	return res, nil
}

// SlimConnectionMetadata decodes only fields needed by background telemetry accounting,
// cutting per-connection string allocations in half during periodic polling.
type SlimConnectionMetadata struct {
	SourceIP string `json:"sourceIP"`
}

// SlimConnectionItem is a minimal projection of Mihomo's /connections item for telemetry.
type SlimConnectionItem struct {
	ID          string                 `json:"id"`
	Metadata    SlimConnectionMetadata `json:"metadata"`
	Upload      int64                  `json:"upload"`
	Download    int64                  `json:"download"`
	Chains      []string               `json:"chains"`
	Rule        string                 `json:"rule"`
	RulePayload string                 `json:"rulePayload"`
}

func (c *Client) GetConnectionsSlim(ctx context.Context) ([]SlimConnectionItem, error) {
	var items []SlimConnectionItem
	err := c.StreamConnectionsSlim(ctx, func(item *SlimConnectionItem) {
		cp := *item
		if len(item.Chains) > 0 {
			cp.Chains = append([]string(nil), item.Chains...)
		}
		items = append(items, cp)
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// StreamConnectionsSlim decodes Mihomo's GET /connections response element-by-element
// into a single reused SlimConnectionItem struct, avoiding multi-megabyte slice allocations
// on high-concurrency gateways. The pointer passed to visit is reused across calls.
func (c *Client) StreamConnectionsSlim(ctx context.Context, visit func(item *SlimConnectionItem)) error {
	req, err := c.newRequest(ctx, http.MethodGet, "/connections", nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("GET /connections HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return decodeConnectionsSlimStream(io.LimitReader(resp.Body, 16*1024*1024), visit)
}

func decodeConnectionsSlimStream(r io.Reader, visit func(item *SlimConnectionItem)) error {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return fmt.Errorf("unexpected /connections JSON root token: %v", tok)
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := keyTok.(string)
		if key != "connections" {
			var discard json.RawMessage
			if err := dec.Decode(&discard); err != nil {
				return err
			}
			continue
		}
		valTok, err := dec.Token()
		if err != nil {
			return err
		}
		if valTok == nil {
			// "connections": null
			continue
		}
		arrDelim, ok := valTok.(json.Delim)
		if !ok || arrDelim != '[' {
			return fmt.Errorf("unexpected /connections array token: %v", valTok)
		}
		var item SlimConnectionItem
		for dec.More() {
			chains := item.Chains[:0]
			item = SlimConnectionItem{Chains: chains}
			if err := dec.Decode(&item); err != nil {
				return err
			}
			if visit != nil {
				visit(&item)
			}
		}
		// Consume closing ']'
		if _, err := dec.Token(); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) GetConnections(ctx context.Context) (ConnectionsSnapshot, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/connections", nil)
	if err != nil {
		return ConnectionsSnapshot{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ConnectionsSnapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return ConnectionsSnapshot{}, fmt.Errorf("GET /connections HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var snap ConnectionsSnapshot
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16*1024*1024)).Decode(&snap); err != nil {
		return ConnectionsSnapshot{}, err
	}
	return snap, nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
	return req, nil
}
