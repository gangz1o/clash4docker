package webdav

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	defaultTimeout   = 30 * time.Second
	maxDownloadBytes = 32 * 1024 * 1024
	userAgent        = "glash-webdav/3.9"
)

// ErrNotFound is returned when a WebDAV resource does not exist (HTTP 404).
var ErrNotFound = errors.New("远端文件或目录不存在")

// ClientOptions configures a WebDAV client instance.
type ClientOptions struct {
	BaseURL            string
	Username           string
	Password           string
	RemoteDir          string
	ProxyMode          config.WebDAVProxyMode
	LocalProxyURL      string
	InsecureSkipVerify bool
	Timeout            time.Duration
}

// Client is a zero-dependency RFC 4918 WebDAV client supporting Jianguoyun, Nextcloud, Alist, NAS, etc.
// Call Close() when finished to release any dedicated insecure TLS idle connections immediately.
type Client struct {
	baseURL    *url.URL
	remoteDir  string
	username   string
	password   string
	proxyMode  config.WebDAVProxyMode
	localProxy string
	insecure   bool
	timeout    time.Duration

	trMu        sync.Mutex
	insecureTrs map[string]*http.Transport
}

// NewClient validates opts and returns a ready-to-use WebDAV client.
func NewClient(opts ClientOptions) (*Client, error) {
	rawURL := strings.TrimSpace(opts.BaseURL)
	if rawURL == "" {
		return nil, errors.New("WebDAV 服务器地址不能为空")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("WebDAV 服务器地址仅支持有效的 http:// 或 https:// URL")
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	mode := opts.ProxyMode
	if mode == "" {
		mode = config.WebDAVProxyAuto
	}

	return &Client{
		baseURL:    u,
		remoteDir:  CleanRelPath(opts.RemoteDir),
		username:   strings.TrimSpace(opts.Username),
		password:   opts.Password,
		proxyMode:  mode,
		localProxy: strings.TrimSpace(opts.LocalProxyURL),
		insecure:   opts.InsecureSkipVerify,
		timeout:    timeout,
	}, nil
}

// Close releases idle sockets held by any dedicated InsecureSkipVerify transports owned by this Client.
func (c *Client) Close() {
	if c == nil {
		return
	}
	c.trMu.Lock()
	for _, tr := range c.insecureTrs {
		tr.CloseIdleConnections()
	}
	c.insecureTrs = nil
	c.trMu.Unlock()
}

// CleanRelPath sanitizes a relative WebDAV path, preventing traversal segments.
func CleanRelPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	parts := strings.Split(p, "/")
	safe := make([]string, 0, len(parts))
	for _, seg := range parts {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		safe = append(safe, seg)
	}
	return strings.Join(safe, "/")
}

// ValidateRelPath verifies a user-supplied relative path has no traversal or control chars.
func ValidateRelPath(p string) (string, error) {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return "", errors.New("远端路径不能为空")
	}
	if strings.ContainsAny(trimmed, "\r\n\x00\\") {
		return "", errors.New("远端路径包含非法字符")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", errors.New("远端路径不允许包含 ..")
		}
	}
	cleaned := CleanRelPath(trimmed)
	if cleaned == "" {
		return "", errors.New("远端路径无效")
	}
	return cleaned, nil
}

func (c *Client) resolveURL(rel string, trailingSlash bool) string {
	u := *c.baseURL
	segs := make([]string, 0, 8)
	if basePath := strings.Trim(u.Path, "/"); basePath != "" {
		segs = append(segs, strings.Split(basePath, "/")...)
	}
	if c.remoteDir != "" {
		segs = append(segs, strings.Split(c.remoteDir, "/")...)
	}
	if clean := CleanRelPath(rel); clean != "" {
		segs = append(segs, strings.Split(clean, "/")...)
	}
	return formatResolvedURL(u, segs, trailingSlash)
}

func (c *Client) resolveRawDirURL(dirSegs []string) string {
	u := *c.baseURL
	segs := make([]string, 0, len(dirSegs)+4)
	if basePath := strings.Trim(u.Path, "/"); basePath != "" {
		segs = append(segs, strings.Split(basePath, "/")...)
	}
	segs = append(segs, dirSegs...)
	return formatResolvedURL(u, segs, true)
}

func formatResolvedURL(u url.URL, segs []string, trailingSlash bool) string {
	if len(segs) == 0 {
		u.Path = "/"
		u.RawPath = "/"
		return u.String()
	}
	encoded := make([]string, len(segs))
	for i, s := range segs {
		encoded[i] = url.PathEscape(s)
	}
	rawPath := "/" + strings.Join(encoded, "/")
	unescaped := "/" + strings.Join(segs, "/")
	if trailingSlash {
		rawPath += "/"
		unescaped += "/"
	}
	u.RawPath = rawPath
	u.Path = unescaped
	return u.String()
}

func (c *Client) httpClientForProxy(proxyURL string) (*http.Client, error) {
	if !c.insecure {
		cl, err := netutil.NewHTTPClient(proxyURL, c.timeout)
		if err != nil {
			return nil, err
		}
		cp := *cl
		cp.CheckRedirect = checkRedirectPolicy
		return &cp, nil
	}

	key := strings.TrimSpace(proxyURL)
	c.trMu.Lock()
	if tr, ok := c.insecureTrs[key]; ok {
		c.trMu.Unlock()
		return &http.Client{Transport: tr, Timeout: c.timeout, CheckRedirect: checkRedirectPolicy}, nil
	}
	tr := &http.Transport{
		MaxIdleConns:          4,
		MaxIdleConnsPerHost:   2,
		IdleConnTimeout:       15 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // explicit opt-in for self-signed NAS WebDAV
	}
	if key != "" {
		pu, err := url.Parse(key)
		if err != nil || pu.Scheme == "" || pu.Host == "" {
			c.trMu.Unlock()
			return nil, fmt.Errorf("无效的代理地址: %s", proxyURL)
		}
		tr.Proxy = http.ProxyURL(pu)
	}
	if c.insecureTrs == nil {
		c.insecureTrs = map[string]*http.Transport{}
	}
	c.insecureTrs[key] = tr
	c.trMu.Unlock()
	return &http.Client{Transport: tr, Timeout: c.timeout, CheckRedirect: checkRedirectPolicy}, nil
}

func checkRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("WebDAV 重定向次数过多")
	}
	if len(via) > 0 && strings.EqualFold(req.URL.Host, via[0].URL.Host) {
		if auth := via[0].Header.Get("Authorization"); auth != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", auth)
		}
	}
	return nil
}

func (c *Client) proxyCandidates() ([]string, error) {
	switch c.proxyMode {
	case config.WebDAVProxyDirect:
		return []string{""}, nil
	case config.WebDAVProxyLocal:
		if c.localProxy == "" {
			return nil, errors.New("已选择仅走本地代理，但 Mihomo 内核当前未运行")
		}
		return []string{c.localProxy}, nil
	default:
		if c.localProxy != "" {
			return []string{"", c.localProxy}, nil
		}
		return []string{""}, nil
	}
}

func (c *Client) do(ctx context.Context, method, targetURL string, body []byte, headers map[string]string) (int, http.Header, []byte, error) {
	proxies, err := c.proxyCandidates()
	if err != nil {
		return 0, nil, nil, err
	}

	var lastErr error
	for _, proxyURL := range proxies {
		if ctx.Err() != nil {
			return 0, nil, nil, ctx.Err()
		}
		client, err := c.httpClientForProxy(proxyURL)
		if err != nil {
			lastErr = err
			continue
		}
		var bodyReader io.Reader
		if len(body) > 0 {
			bodyReader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
		if err != nil {
			return 0, nil, nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		if c.username != "" || c.password != "" {
			req.SetBasicAuth(c.username, c.password)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if int64(len(data)) > maxDownloadBytes {
			return resp.StatusCode, resp.Header, nil, fmt.Errorf("远端响应超过体积上限 (%d MiB)", maxDownloadBytes/(1024*1024))
		}
		return resp.StatusCode, resp.Header, data, nil
	}
	if lastErr == nil {
		lastErr = errors.New("连接 WebDAV 服务器失败")
	}
	return 0, nil, nil, fmt.Errorf("连接 WebDAV 失败: %w", lastErr)
}

func formatHTTPError(action string, status int, body []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("%s失败 (HTTP 401)：用户名或密码/应用密码不正确", action)
	case http.StatusForbidden:
		return fmt.Errorf("%s失败 (HTTP 403)：无权限访问该目录，请检查 WebDAV 权限或远端目录名", action)
	case http.StatusNotFound:
		return fmt.Errorf("%s失败 (HTTP 404)：远端路径不存在", action)
	case http.StatusConflict:
		return fmt.Errorf("%s失败 (HTTP 409)：父目录不存在或路径冲突", action)
	case http.StatusInsufficientStorage:
		return fmt.Errorf("%s失败 (HTTP 507)：远端网盘存储空间不足", action)
	default:
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 160 {
			snippet = snippet[:160] + "..."
		}
		if snippet != "" && !strings.HasPrefix(snippet, "<") {
			return fmt.Errorf("%s失败 (HTTP %d): %s", action, status, snippet)
		}
		return fmt.Errorf("%s失败 (HTTP %d)", action, status)
	}
}

// TestConnection verifies credentials, ensures remoteDir/sync and remoteDir/backups exist, and confirms list permissions.
func (c *Client) TestConnection(ctx context.Context) error {
	rootURL := c.resolveRawDirURL(nil)
	status, _, body, err := c.do(ctx, "PROPFIND", rootURL, nil, map[string]string{"Depth": "0"})
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return formatHTTPError("认证校验", status, body)
	}
	if status >= 500 {
		return formatHTTPError("连接校验", status, body)
	}
	if err := c.EnsureDir(ctx, SyncDirName); err != nil {
		return err
	}
	if err := c.EnsureDir(ctx, BackupsDirName); err != nil {
		return err
	}
	_, err = c.List(ctx, BackupsDirName)
	return err
}

// EnsureDir creates remoteDir and every nested directory segment in relDir via MKCOL.
func (c *Client) EnsureDir(ctx context.Context, relDir string) error {
	segs := make([]string, 0, 6)
	if c.remoteDir != "" {
		segs = append(segs, strings.Split(c.remoteDir, "/")...)
	}
	if clean := CleanRelPath(relDir); clean != "" {
		segs = append(segs, strings.Split(clean, "/")...)
	}
	if len(segs) == 0 {
		return nil
	}

	for i := range segs {
		dirURL := c.resolveRawDirURL(segs[:i+1])
		status, _, body, err := c.do(ctx, "MKCOL", dirURL, nil, nil)
		if err != nil {
			return err
		}
		switch status {
		case http.StatusCreated, http.StatusOK, http.StatusNoContent,
			http.StatusMethodNotAllowed,
			http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			continue
		default:
			pStatus, _, _, pErr := c.do(ctx, "PROPFIND", dirURL, nil, map[string]string{"Depth": "0"})
			if pErr == nil && (pStatus == http.StatusMultiStatus || pStatus == http.StatusOK) {
				continue
			}
			return formatHTTPError("创建远端目录", status, body)
		}
	}
	return nil
}

// Get downloads a file relative to remoteDir. Returns ErrNotFound on HTTP 404.
func (c *Client) Get(ctx context.Context, relPath string) ([]byte, error) {
	clean, err := ValidateRelPath(relPath)
	if err != nil {
		return nil, err
	}
	status, _, body, err := c.do(ctx, http.MethodGet, c.resolveURL(clean, false), nil, nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if status < 200 || status >= 300 {
		return nil, formatHTTPError("下载文件", status, body)
	}
	return body, nil
}

// Put uploads data to relPath (relative to remoteDir), creating parent directories if needed.
func (c *Client) Put(ctx context.Context, relPath string, data []byte, contentType string) error {
	clean, err := ValidateRelPath(relPath)
	if err != nil {
		return err
	}
	if dir := path.Dir(clean); dir != "." && dir != "/" {
		if err := c.EnsureDir(ctx, dir); err != nil {
			return err
		}
	} else if c.remoteDir != "" {
		if err := c.EnsureDir(ctx, ""); err != nil {
			return err
		}
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	status, _, body, err := c.do(ctx, http.MethodPut, c.resolveURL(clean, false), data, map[string]string{
		"Content-Type": contentType,
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return formatHTTPError("上传文件", status, body)
	}
	return nil
}

// Delete removes a file relative to remoteDir. HTTP 404 is treated as already removed.
func (c *Client) Delete(ctx context.Context, relPath string) error {
	clean, err := ValidateRelPath(relPath)
	if err != nil {
		return err
	}
	status, _, body, err := c.do(ctx, http.MethodDelete, c.resolveURL(clean, false), nil, nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound || (status >= 200 && status < 300) {
		return nil
	}
	return formatHTTPError("删除远端文件", status, body)
}

// DeleteDir removes a remote directory (trailing slash required by Jianguoyun and RFC 4918 servers).
func (c *Client) DeleteDir(ctx context.Context, relDir string) error {
	clean, err := ValidateRelPath(relDir)
	if err != nil {
		return err
	}
	status, _, body, err := c.do(ctx, http.MethodDelete, c.resolveURL(clean, true), nil, nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound || (status >= 200 && status < 300) {
		return nil
	}
	return formatHTTPError("删除远端目录", status, body)
}

// List performs a PROPFIND Depth:1 on relDir (relative to remoteDir). Returns empty slice on 404.
func (c *Client) List(ctx context.Context, relDir string) ([]RemoteEntry, error) {
	cleanDir := CleanRelPath(relDir)
	target := c.resolveURL(cleanDir, true)
	propBody := []byte(`<?xml version="1.0" encoding="utf-8"?><D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/><D:getcontentlength/><D:getlastmodified/><D:getetag/></D:prop></D:propfind>`)
	status, _, body, err := c.do(ctx, "PROPFIND", target, propBody, map[string]string{
		"Depth":        "1",
		"Content-Type": "application/xml; charset=utf-8",
	})
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return []RemoteEntry{}, nil
	}
	if status != http.StatusMultiStatus && (status < 200 || status >= 300) {
		return nil, formatHTTPError("列出远端目录", status, body)
	}
	reqParsed, _ := url.Parse(target)
	selfPath := ""
	if reqParsed != nil {
		selfPath = strings.TrimRight(reqParsed.Path, "/")
	}
	return parsePropfindXML(body, selfPath, cleanDir)
}
