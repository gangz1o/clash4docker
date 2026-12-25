package rulesets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const cacheTTL = 24 * time.Hour

type cachedIndex struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Items     []Entry   `json:"items"`
}

type Browser struct {
	mu       sync.RWMutex
	cacheDir string
	memCache map[string]cachedIndex
}

func NewBrowser(cacheDir string) *Browser {
	return &Browser{
		cacheDir: cacheDir,
		memCache: make(map[string]cachedIndex),
	}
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
	// For MetaCubeX binary .mrs files, preview the sibling .list plain-text file automatically.
	fetchURL := u.String()
	if strings.Contains(fetchURL, "MetaCubeX/meta-rules-dat") && strings.HasSuffix(fetchURL, ".mrs") {
		fetchURL = strings.TrimSuffix(fetchURL, ".mrs") + ".list"
	}

	body, err := httpGetWithFallback(ctx, fetchURL, proxyURL, 512*1024)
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

func (b *Browser) fetchRemoteIndex(ctx context.Context, source, proxyURL string) ([]Entry, error) {
	entries := make([]Entry, 0, 256)

	switch source {
	case "metacubex":
		siteTree, err := fetchGitTree(ctx, "https://api.github.com/repos/MetaCubeX/meta-rules-dat/git/trees/meta:geo/geosite", proxyURL)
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

		ipTree, err := fetchGitTree(ctx, "https://api.github.com/repos/MetaCubeX/meta-rules-dat/git/trees/meta:geo/geoip", proxyURL)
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
		tree, err := fetchGitTree(ctx, "https://api.github.com/repos/blackmatrix7/ios_rule_script/git/trees/master:rule/Clash", proxyURL)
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
		tree, err := fetchGitTree(ctx, "https://api.github.com/repos/Loyalsoldier/clash-rules/git/trees/release", proxyURL)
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

func fetchGitTree(ctx context.Context, apiURL, proxyURL string) ([]gitTreeNode, error) {
	raw, err := httpGetWithFallback(ctx, apiURL, proxyURL, 8*1024*1024)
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

func httpGetWithFallback(ctx context.Context, targetURL, proxyURL string, maxBytes int64) ([]byte, error) {
	if proxyURL != "" {
		if body, err := doHTTPGet(ctx, targetURL, proxyURL, maxBytes); err == nil {
			return body, nil
		}
	}
	return doHTTPGet(ctx, targetURL, "", maxBytes)
}

func doHTTPGet(ctx context.Context, targetURL, proxyURL string, maxBytes int64) ([]byte, error) {
	tr := &http.Transport{Proxy: nil, ResponseHeaderTimeout: 25 * time.Second}
	if proxyURL != "" {
		if pu, err := url.Parse(proxyURL); err == nil {
			tr.Proxy = http.ProxyURL(pu)
		}
	}
	client := &http.Client{Transport: tr, Timeout: 40 * time.Second}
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

func (b *Browser) loadCache(source string) (cachedIndex, bool) {
	b.mu.RLock()
	idx, ok := b.memCache[source]
	b.mu.RUnlock()
	if ok && time.Since(idx.FetchedAt) < cacheTTL {
		return idx, true
	}
	if b.cacheDir == "" {
		return cachedIndex{}, false
	}
	data, err := os.ReadFile(filepath.Join(b.cacheDir, "rulesets-cache-"+source+".json"))
	if err != nil {
		return cachedIndex{}, false
	}
	if err := json.Unmarshal(data, &idx); err != nil || time.Since(idx.FetchedAt) >= cacheTTL {
		return cachedIndex{}, false
	}
	b.mu.Lock()
	b.memCache[source] = idx
	b.mu.Unlock()
	return idx, true
}

func (b *Browser) saveCache(source string, idx cachedIndex) {
	b.mu.Lock()
	b.memCache[source] = idx
	b.mu.Unlock()
	if b.cacheDir == "" {
		return
	}
	if data, err := json.Marshal(idx); err == nil {
		_ = os.WriteFile(filepath.Join(b.cacheDir, "rulesets-cache-"+source+".json"), data, 0o600)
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
