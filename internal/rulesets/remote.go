package rulesets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	cacheTTL    = 24 * time.Hour // Disk cache TTL for remote rule catalogs
	memCacheTTL = 2 * time.Minute // Short in-memory TTL so catalogs don't pin heap RAM
)

type cachedIndex struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Items     []Entry   `json:"items"`
}

type memCachedIndex struct {
	data     cachedIndex
	loadedAt time.Time
}

type Browser struct {
	mu           sync.RWMutex
	cacheDir     string
	githubMirror string
	memCache     map[string]memCachedIndex
}

func NewBrowser(cacheDir string) *Browser {
	return &Browser{
		cacheDir: cacheDir,
		memCache: make(map[string]memCachedIndex),
	}
}

// PurgeCache releases in-memory catalog entries immediately (disk cache remains intact).
func (b *Browser) PurgeCache() {
	b.mu.Lock()
	b.memCache = make(map[string]memCachedIndex)
	b.mu.Unlock()
}

func (b *Browser) SetGithubMirror(mirror string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.githubMirror = strings.TrimSpace(mirror)
}

func (b *Browser) getGithubMirror() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.githubMirror
}

type BrowseResult struct {
	Source    string    `json:"source"`
	Synced    bool      `json:"synced"`
	FetchedAt time.Time `json:"fetchedAt,omitempty"`
	Total     int       `json:"total"`
	Items     []Entry   `json:"items"`
}

func (b *Browser) Browse(ctx context.Context, source, query string, forceRefresh bool, proxyURL string, limit int) (BrowseResult, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	if source == "" || source == "curated" {
		items := filterEntries(CuratedCatalog(), query)
		total := len(items)
		if len(items) > limit {
			items = items[:limit]
		}
		return BrowseResult{Source: "curated", Synced: true, Total: total, Items: items}, nil
	}

	if !forceRefresh {
		if idx, ok := b.loadCache(source); ok {
			items := filterEntries(idx.Items, query)
			total := len(items)
			if len(items) > limit {
				items = items[:limit]
			}
			return BrowseResult{
				Source:    source,
				Synced:    true,
				FetchedAt: idx.FetchedAt,
				Total:     total,
				Items:     items,
			}, nil
		}
		// Before remote sync, immediately serve curated subset for that source so UI is never blank.
		fallback := filterBySource(CuratedCatalog(), source)
		items := filterEntries(fallback, query)
		total := len(items)
		if len(items) > limit {
			items = items[:limit]
		}
		return BrowseResult{Source: source, Synced: false, Total: total, Items: items}, nil
	}

	fetched, err := b.fetchRemoteIndex(ctx, source, proxyURL)
	if err != nil {
		return BrowseResult{}, err
	}
	idx := cachedIndex{FetchedAt: time.Now().UTC(), Items: fetched}
	b.saveCache(source, idx)

	items := filterEntries(fetched, query)
	total := len(items)
	if len(items) > limit {
		items = items[:limit]
	}
	return BrowseResult{
		Source:    source,
		Synced:    true,
		FetchedAt: idx.FetchedAt,
		Total:     total,
		Items:     items,
	}, nil
}

func (b *Browser) Preview(ctx context.Context, rawURL, proxyURL string) (string, int, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", 0, fmt.Errorf("预览地址无效")
	}
	if err := validatePublicPreviewURL(ctx, u); err != nil {
		return "", 0, err
	}
	// For MetaCubeX binary .mrs files, preview the sibling .list plain-text file automatically.
	fetchURL := u.String()
	if strings.Contains(fetchURL, "MetaCubeX/meta-rules-dat") && strings.HasSuffix(fetchURL, ".mrs") {
		fetchURL = strings.TrimSuffix(fetchURL, ".mrs") + ".list"
	}

	body, err := httpGetPublicPreview(ctx, fetchURL, proxyURL, b.getGithubMirror(), 512*1024)
	if err != nil {
		return "", 0, err
	}
	lines := strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	totalLines := len(lines)
	if len(lines) > 120 {
		lines = append(lines[:120], fmt.Sprintf("# ... 共约 %d 行（预览仅显示前 120 行）", totalLines))
	}
	return strings.Join(lines, "\n"), totalLines, nil
}

func validatePublicPreviewURL(ctx context.Context, u *url.URL) error {
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return fmt.Errorf("预览地址缺少主机名")
	}
	lowerHost := strings.ToLower(strings.TrimSuffix(host, "."))
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return fmt.Errorf("禁止预览本地或内网地址")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isNonPublicAddr(addr) {
			return fmt.Errorf("禁止预览私网、回环或保留地址")
		}
		return nil
	}
	resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(resolveCtx, "ip", host)
	if err == nil {
		for _, ip := range ips {
			if isNonPublicAddr(ip) {
				return fmt.Errorf("预览域名解析到内网或保留地址，已拒绝访问")
			}
		}
	}
	return nil
}

func isNonPublicAddr(addr netip.Addr) bool {
	a := addr.Unmap()
	if !a.IsValid() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	// Block CGNAT 100.64.0.0/10 and benchmark/fake-ip 198.18.0.0/15
	if a.Is4() {
		b := a.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return true
		}
		if b[0] == 198 && (b[1] == 18 || b[1] == 19) {
			return true
		}
	}
	return false
}

func httpGetPublicPreview(ctx context.Context, targetURL, proxyURL, mirror string, maxBytes int64) ([]byte, error) {
	// For direct requests, also guard against DNS rebinding via a validating DialContext;
	// for proxy/mirror requests, validatePublicPreviewURL already rejected private targets.
	if proxyURL != "" {
		if body, _, err := netutil.FetchBytes(ctx, netutil.FetchOptions{
			URL:          targetURL,
			ProxyURL:     proxyURL,
			GithubMirror: mirror,
			UserAgent:    "glash/3.0",
			Timeout:      30 * time.Second,
			MaxBytes:     maxBytes,
			PreferProxy:  true,
		}); err == nil {
			return body, nil
		}
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(dctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if addr, err := netip.ParseAddr(host); err == nil {
				if isNonPublicAddr(addr) {
					return nil, fmt.Errorf("禁止访问内网或回环地址")
				}
				return dialer.DialContext(dctx, network, address)
			}
			ips, err := net.DefaultResolver.LookupNetIP(dctx, "ip", host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isNonPublicAddr(ip) {
					return nil, fmt.Errorf("禁止访问解析到内网的地址")
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("域名未解析到有效地址")
			}
			return dialer.DialContext(dctx, network, net.JoinHostPort(ips[0].String(), port))
		},
		ResponseHeaderTimeout: 25 * time.Second,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		Timeout:   35 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("重定向次数过多")
			}
			return validatePublicPreviewURL(req.Context(), req.URL)
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "glash/3.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func (b *Browser) fetchRemoteIndex(ctx context.Context, source, proxyURL string) ([]Entry, error) {
	entries := make([]Entry, 0, 256)

	mirror := b.getGithubMirror()
	switch source {
	case "metacubex":
		siteTree, err := fetchGitTree(ctx, "https://api.github.com/repos/MetaCubeX/meta-rules-dat/git/trees/meta:geo/geosite", proxyURL, mirror)
		if err != nil {
			return nil, err
		}
		for _, node := range siteTree {
			if node.Type != "blob" || !strings.HasSuffix(node.Path, ".mrs") || strings.Contains(node.Path, "/") {
				continue
			}
			slug := strings.TrimSuffix(node.Path, ".mrs")
			entries = append(entries, metaSite(slug, slug, "GeoSite 域名", "MetaCubeX 官方 GeoSite MRS", ""))
		}

		ipTree, err := fetchGitTree(ctx, "https://api.github.com/repos/MetaCubeX/meta-rules-dat/git/trees/meta:geo/geoip", proxyURL, mirror)
		if err != nil {
			return nil, err
		}
		for _, node := range ipTree {
			if node.Type != "blob" || !strings.HasSuffix(node.Path, ".mrs") || strings.Contains(node.Path, "/") {
				continue
			}
			slug := strings.TrimSuffix(node.Path, ".mrs")
			entries = append(entries, metaIP(slug, "GeoIP: "+slug, "GeoIP 网段", "MetaCubeX 官方 GeoIP MRS", ""))
		}

	case "blackmatrix7":
		tree, err := fetchGitTree(ctx, "https://api.github.com/repos/blackmatrix7/ios_rule_script/git/trees/master:rule/Clash", proxyURL, mirror)
		if err != nil {
			return nil, err
		}
		for _, node := range tree {
			if node.Type != "tree" || strings.Contains(node.Path, "/") {
				continue
			}
			entries = append(entries, bm7(node.Path, node.Path, "应用规则", "blackmatrix7 Classical 规则集", ""))
		}

	case "loyalsoldier":
		tree, err := fetchGitTree(ctx, "https://api.github.com/repos/Loyalsoldier/clash-rules/git/trees/release", proxyURL, mirror)
		if err != nil {
			return nil, err
		}
		for _, node := range tree {
			if node.Type != "blob" || !strings.HasSuffix(node.Path, ".txt") || strings.Contains(node.Path, "/") {
				continue
			}
			slug := strings.TrimSuffix(node.Path, ".txt")
			beh := "domain"
			if strings.Contains(slug, "cidr") {
				beh = "ipcidr"
			} else if slug == "applications" {
				beh = "classical"
			}
			entries = append(entries, loyal(slug, slug, "经典分流", beh, "Loyalsoldier clash-rules", ""))
		}

	default:
		return nil, fmt.Errorf("未知规则源: %s", source)
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].Title < entries[j].Title })
	return entries, nil
}

type gitTreeNode struct {
	Path string `json:"path"`
	Type string `json:"type"`
}

func fetchGitTree(ctx context.Context, apiURL, proxyURL, mirror string) ([]gitTreeNode, error) {
	raw, err := httpGetWithFallback(ctx, apiURL, proxyURL, mirror, 8*1024*1024)
	if err != nil {
		return nil, fmt.Errorf("拉取 GitHub 规则索引失败: %w", err)
	}
	var payload struct {
		Tree []gitTreeNode `json:"tree"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("解析索引失败: %w", err)
	}
	return payload.Tree, nil
}

func httpGetWithFallback(ctx context.Context, targetURL, proxyURL, mirror string, maxBytes int64) ([]byte, error) {
	body, _, err := netutil.FetchBytes(ctx, netutil.FetchOptions{
		URL:          targetURL,
		ProxyURL:     proxyURL,
		GithubMirror: mirror,
		UserAgent:    "glash/3.0",
		Timeout:      40 * time.Second,
		MaxBytes:     maxBytes,
		PreferProxy:  proxyURL != "",
	})
	return body, err
}

func (b *Browser) loadCache(source string) (cachedIndex, bool) {
	now := time.Now()
	b.mu.RLock()
	entry, ok := b.memCache[source]
	b.mu.RUnlock()
	if ok {
		if now.Sub(entry.loadedAt) < memCacheTTL && now.Sub(entry.data.FetchedAt) < cacheTTL {
			return entry.data, true
		}
		b.mu.Lock()
		delete(b.memCache, source)
		b.mu.Unlock()
	}
	if b.cacheDir == "" {
		return cachedIndex{}, false
	}
	data, err := os.ReadFile(filepath.Join(b.cacheDir, "rulesets-cache-"+source+".json"))
	if err != nil {
		return cachedIndex{}, false
	}
	var idx cachedIndex
	if err := json.Unmarshal(data, &idx); err != nil || time.Since(idx.FetchedAt) >= cacheTTL {
		return cachedIndex{}, false
	}
	b.mu.Lock()
	// Evict any stale entries from other sources before inserting.
	for k, v := range b.memCache {
		if now.Sub(v.loadedAt) >= memCacheTTL {
			delete(b.memCache, k)
		}
	}
	b.memCache[source] = memCachedIndex{data: idx, loadedAt: now}
	b.mu.Unlock()
	return idx, true
}

func (b *Browser) saveCache(source string, idx cachedIndex) {
	now := time.Now()
	b.mu.Lock()
	b.memCache[source] = memCachedIndex{data: idx, loadedAt: now}
	b.mu.Unlock()
	if b.cacheDir == "" {
		return
	}
	if data, err := json.Marshal(idx); err == nil {
		_ = config.WriteFileAtomic(filepath.Join(b.cacheDir, "rulesets-cache-"+source+".json"), data, 0o600)
	}
}

func filterBySource(items []Entry, source string) []Entry {
	out := make([]Entry, 0)
	for _, item := range items {
		if item.Source == source {
			out = append(out, item)
		}
	}
	return out
}

func filterEntries(items []Entry, query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	out := make([]Entry, 0)
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Title), q) ||
			strings.Contains(strings.ToLower(item.Name), q) ||
			strings.Contains(strings.ToLower(item.Category), q) ||
			strings.Contains(strings.ToLower(item.Description), q) {
			out = append(out, item)
		}
	}
	return out
}
