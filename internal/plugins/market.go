package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/netutil"
)

const (
	registryDiskTTL     = 24 * time.Hour
	registryMemTTL      = 2 * time.Minute
	statsMemTTL         = 5 * time.Minute
	iconDiskTTL         = 7 * 24 * time.Hour
	maxRegCacheEntries  = 8
	maxDiskCacheEntries = 64
	diskPruneInterval   = 30 * time.Minute
)

type cachedRegistry struct {
	FetchedAt time.Time        `json:"fetchedAt"`
	Doc       RegistryDocument `json:"doc"`
}

type memRegistry struct {
	data     cachedRegistry
	loadedAt time.Time
}

type cachedStats struct {
	FetchedAt time.Time        `json:"fetchedAt"`
	Stats     map[string]int64 `json:"stats"`
}

type MarketClient struct {
	mu                   sync.RWMutex
	cacheDir             string
	bridge               HostBridge
	regCache             map[string]memRegistry
	statsCache           cachedStats
	statsURLKey          string
	allianceCache        []AllianceRepoEntry
	allianceAt           time.Time
	lastDiskPrune        time.Time
	allowPrivateTestURLs bool
}

func NewMarketClient(cacheDir string, bridge HostBridge) *MarketClient {
	return &MarketClient{
		cacheDir: cacheDir,
		bridge:   bridge,
		regCache: map[string]memRegistry{},
	}
}

func (m *MarketClient) PurgeCache() {
	m.mu.Lock()
	m.regCache = map[string]memRegistry{}
	m.statsCache = cachedStats{}
	m.allianceCache = nil
	m.allianceAt = time.Time{}
	m.mu.Unlock()
}

func (m *MarketClient) mirrorAndProxy() (string, string) {
	if m.bridge == nil {
		return "", ""
	}
	return strings.TrimSpace(m.bridge.GithubMirror()), strings.TrimSpace(m.bridge.LocalProxyURL())
}

func (m *MarketClient) FetchRegistry(ctx context.Context, repo RepoConfig, forceRefresh bool) (RegistryDocument, time.Time, error) {
	cacheKey := shortHash(repo.URL + "@" + repo.Branch)
	if !forceRefresh {
		if cached, ok := m.loadRegistryCache(cacheKey); ok {
			return cached.Doc, cached.FetchedAt, nil
		}
	}

	regURL, err := ResolveRawFileURL(repo.URL, repo.Branch, "registry.json")
	if err != nil {
		return RegistryDocument{}, time.Time{}, err
	}
	raw, err := m.fetchPublicBytes(ctx, regURL, 4*1024*1024, 30*time.Second)
	if err != nil {
		return RegistryDocument{}, time.Time{}, fmt.Errorf("拉取仓库 %q 索引失败: %w", repo.Name, err)
	}
	var doc RegistryDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return RegistryDocument{}, time.Time{}, fmt.Errorf("解析仓库 %q 的 registry.json 失败: %w", repo.Name, err)
	}
	validPlugins := make([]RegistryEntry, 0, len(doc.Plugins))
	for _, entry := range doc.Plugins {
		if err := ValidateManifest(entry.Manifest); err != nil {
			continue
		}
		validPlugins = append(validPlugins, entry)
	}
	doc.Plugins = validPlugins
	now := time.Now().UTC()
	m.saveRegistryCache(cacheKey, cachedRegistry{FetchedAt: now, Doc: doc})
	return doc, now, nil
}

func (m *MarketClient) FetchAllianceRepos(ctx context.Context, officialRepo RepoConfig, forceRefresh bool) ([]AllianceRepoEntry, error) {
	m.mu.RLock()
	if !forceRefresh && len(m.allianceCache) > 0 && time.Since(m.allianceAt) < 10*time.Minute {
		cp := append([]AllianceRepoEntry(nil), m.allianceCache...)
		m.mu.RUnlock()
		return cp, nil
	}
	m.mu.RUnlock()

	allianceURL, err := ResolveRawFileURL(officialRepo.URL, officialRepo.Branch, "alliance.json")
	if err != nil {
		return []AllianceRepoEntry{}, nil
	}
	raw, err := m.fetchPublicBytes(ctx, allianceURL, 512*1024, 20*time.Second)
	if err != nil {
		return []AllianceRepoEntry{}, err
	}
	var doc AllianceDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return []AllianceRepoEntry{}, err
	}
	m.mu.Lock()
	m.allianceCache = doc.Repos
	m.allianceAt = time.Now()
	m.mu.Unlock()
	return doc.Repos, nil
}

func (m *MarketClient) FetchStats(ctx context.Context, statsURL string, forceRefresh bool) map[string]int64 {
	statsURL = strings.TrimRight(strings.TrimSpace(statsURL), "/")
	if statsURL == "" {
		return map[string]int64{}
	}
	m.mu.RLock()
	if !forceRefresh && m.statsURLKey == statsURL && time.Since(m.statsCache.FetchedAt) < statsMemTTL && m.statsCache.Stats != nil {
		cp := cloneInt64Map(m.statsCache.Stats)
		m.mu.RUnlock()
		return cp
	}
	m.mu.RUnlock()

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	raw, err := m.fetchPublicBytes(reqCtx, statsURL+"/api/v1/stats", 2*1024*1024, 5*time.Second)
	if err != nil {
		m.mu.RLock()
		cp := cloneInt64Map(m.statsCache.Stats)
		m.mu.RUnlock()
		return cp
	}
	var payload struct {
		Stats map[string]int64 `json:"stats"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Stats == nil {
		return map[string]int64{}
	}
	m.mu.Lock()
	m.statsURLKey = statsURL
	m.statsCache = cachedStats{FetchedAt: time.Now(), Stats: payload.Stats}
	m.mu.Unlock()
	return cloneInt64Map(payload.Stats)
}

func (m *MarketClient) ReportInstallAsync(statsURL, repoURL, pluginID, version string) {
	statsURL = strings.TrimRight(strings.TrimSpace(statsURL), "/")
	if statsURL == "" {
		return
	}
	repoSlug := RepoSlug(repoURL)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		body, err := json.Marshal(map[string]string{
			"repo":     repoSlug,
			"pluginId": pluginID,
			"version":  version,
		})
		if err != nil {
			return
		}
		endpoint := statsURL + "/api/v1/stats/install"
		u, err := url.Parse(endpoint)
		if err != nil || (!m.allowPrivateTestURLs && validateMarketURL(u) != nil) {
			return
		}
		_, proxyURL := m.mirrorAndProxy()
		client, err := netutil.NewHTTPClient(proxyURL, 6*time.Second)
		if err != nil {
			client = &http.Client{Timeout: 6 * time.Second}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "glash-plugin-market/1.0")
		resp, err := client.Do(req)
		if err == nil && resp != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
		}
	}()
}

// FetchPluginBundle downloads plugin.json, main.js, and optional icon/README and verifies SHA256.
func (m *MarketClient) FetchPluginBundle(ctx context.Context, repo RepoConfig, entry RegistryEntry) (Manifest, map[string][]byte, string, error) {
	baseRel := "plugins/" + entry.ID
	manifestRel := baseRel + "/plugin.json"
	mainRel := entry.MainPath
	if strings.TrimSpace(mainRel) == "" {
		mainRel = baseRel + "/main.js"
	}

	manifestURL, err := ResolveRawFileURL(repo.URL, repo.Branch, manifestRel)
	if err != nil {
		return Manifest{}, nil, "", err
	}
	manifestRaw, err := m.fetchPublicBytes(ctx, manifestURL, MaxManifestBytes, 25*time.Second)
	if err != nil {
		return Manifest{}, nil, "", fmt.Errorf("下载 plugin.json 失败: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return Manifest{}, nil, "", fmt.Errorf("解析 plugin.json 失败: %w", err)
	}
	if err := ValidateManifest(manifest); err != nil {
		return Manifest{}, nil, "", err
	}
	if manifest.ID != entry.ID {
		return Manifest{}, nil, "", fmt.Errorf("插件清单 ID (%s) 与索引 (%s) 不一致", manifest.ID, entry.ID)
	}

	mainURL, err := ResolveRawFileURL(repo.URL, repo.Branch, mainRel)
	if err != nil {
		return Manifest{}, nil, "", err
	}
	mainJS, err := m.fetchPublicBytes(ctx, mainURL, MaxScriptBytes, 30*time.Second)
	if err != nil {
		return Manifest{}, nil, "", fmt.Errorf("下载 main.js 失败: %w", err)
	}

	actualSHA := ComputeBundleSHA256(manifestRaw, mainJS)
	if expected := strings.TrimSpace(entry.SHA256); expected != "" && !strings.EqualFold(expected, actualSHA) {
		return Manifest{}, nil, "", fmt.Errorf("插件包 SHA256 校验失败（期望 %s，实际 %s），已中止安装", expected[:min(12, len(expected))], actualSHA[:12])
	}

	files := map[string][]byte{
		"plugin.json": manifestRaw,
		"main.js":     mainJS,
	}

	readmeRel := entry.ReadmePath
	if strings.TrimSpace(readmeRel) == "" {
		readmeRel = baseRel + "/README.md"
	}
	if readmeURL, err := ResolveRawFileURL(repo.URL, repo.Branch, readmeRel); err == nil {
		if readmeRaw, err := m.fetchPublicBytes(ctx, readmeURL, MaxReadmeBytes, 15*time.Second); err == nil && len(readmeRaw) > 0 {
			files["README.md"] = readmeRaw
		}
	}

	if iconRel := resolveEntryIconRel(entry.ID, entry.IconPath, manifest.Icon); iconRel != "" {
		if iconBytes, contentType, err := m.FetchIcon(ctx, repo.URL, repo.Branch, iconRel); err == nil && len(iconBytes) > 0 {
			files["icon"+extFromContentType(contentType, iconRel)] = iconBytes
		}
	}

	return manifest, files, actualSHA, nil
}

func (m *MarketClient) FetchTextFile(ctx context.Context, repoURL, branch, relPath string, maxBytes int64) (string, error) {
	fileURL, err := ResolveRawFileURL(repoURL, branch, relPath)
	if err != nil {
		return "", err
	}
	raw, err := m.fetchPublicBytes(ctx, fileURL, maxBytes, 20*time.Second)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (m *MarketClient) FetchIcon(ctx context.Context, repoURL, branch, iconPath string) ([]byte, string, error) {
	iconURL, err := ResolveRawFileURL(repoURL, branch, iconPath)
	if err != nil {
		return nil, "", err
	}
	key := shortHash(iconURL)
	if m.cacheDir != "" {
		diskPath := filepath.Join(m.cacheDir, "icon-"+key)
		metaPath := diskPath + ".ct"
		if info, err := os.Stat(diskPath); err == nil && time.Since(info.ModTime()) < iconDiskTTL {
			if raw, err := os.ReadFile(diskPath); err == nil && len(raw) > 0 {
				ctRaw, _ := os.ReadFile(metaPath)
				ct := strings.TrimSpace(string(ctRaw))
				if ct == "" {
					ct = detectImageContentType(raw, iconPath)
				}
				return raw, ct, nil
			}
		}
	}

	raw, err := m.fetchPublicBytes(ctx, iconURL, MaxIconBytes, 15*time.Second)
	if err != nil {
		return nil, "", err
	}
	ct := detectImageContentType(raw, iconPath)
	if ct == "" {
		return nil, "", fmt.Errorf("不支持的插件图标格式")
	}
	if m.cacheDir != "" {
		diskPath := filepath.Join(m.cacheDir, "icon-"+key)
		_ = config.WriteFileAtomic(diskPath, raw, 0o600)
		_ = config.WriteFileAtomic(diskPath+".ct", []byte(ct), 0o600)
		m.pruneDiskCacheIfDue()
	}
	return raw, ct, nil
}

func (m *MarketClient) fetchPublicBytes(ctx context.Context, targetURL string, maxBytes int64, timeout time.Duration) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("无效的远程地址")
	}
	if !m.allowPrivateTestURLs {
		if err := validateMarketURL(u); err != nil {
			return nil, err
		}
	}
	mirror, proxyURL := m.mirrorAndProxy()
	body, _, err := netutil.FetchBytes(ctx, netutil.FetchOptions{
		URL:          u.String(),
		ProxyURL:     proxyURL,
		GithubMirror: mirror,
		UserAgent:    "glash-plugin-market/1.0",
		Timeout:      timeout,
		MaxBytes:     maxBytes,
		PreferProxy:  proxyURL != "",
	})
	return body, err
}

func (m *MarketClient) loadRegistryCache(key string) (cachedRegistry, bool) {
	now := time.Now()
	m.mu.RLock()
	entry, ok := m.regCache[key]
	m.mu.RUnlock()
	if ok && now.Sub(entry.loadedAt) < registryMemTTL && now.Sub(entry.data.FetchedAt) < registryDiskTTL {
		return entry.data, true
	}
	if m.cacheDir == "" {
		return cachedRegistry{}, false
	}
	raw, err := os.ReadFile(filepath.Join(m.cacheDir, "registry-"+key+".json"))
	if err != nil {
		return cachedRegistry{}, false
	}
	var cached cachedRegistry
	if err := json.Unmarshal(raw, &cached); err != nil || time.Since(cached.FetchedAt) >= registryDiskTTL {
		return cachedRegistry{}, false
	}
	m.mu.Lock()
	m.putRegCacheLocked(key, memRegistry{data: cached, loadedAt: now})
	m.mu.Unlock()
	return cached, true
}

func (m *MarketClient) saveRegistryCache(key string, cached cachedRegistry) {
	m.mu.Lock()
	m.putRegCacheLocked(key, memRegistry{data: cached, loadedAt: time.Now()})
	m.mu.Unlock()
	if m.cacheDir == "" {
		return
	}
	if raw, err := json.Marshal(cached); err == nil {
		_ = config.WriteFileAtomic(filepath.Join(m.cacheDir, "registry-"+key+".json"), raw, 0o600)
		m.pruneDiskCacheIfDue()
	}
}

func (m *MarketClient) putRegCacheLocked(key string, entry memRegistry) {
	if _, exists := m.regCache[key]; !exists && len(m.regCache) >= maxRegCacheEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range m.regCache {
			if oldestKey == "" || v.loadedAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.loadedAt
			}
		}
		if oldestKey != "" {
			delete(m.regCache, oldestKey)
		}
	}
	m.regCache[key] = entry
}

func (m *MarketClient) pruneDiskCacheIfDue() {
	if m.cacheDir == "" {
		return
	}
	now := time.Now()
	m.mu.Lock()
	if !m.lastDiskPrune.IsZero() && now.Sub(m.lastDiskPrune) < diskPruneInterval {
		m.mu.Unlock()
		return
	}
	m.lastDiskPrune = now
	m.mu.Unlock()

	entries, err := os.ReadDir(m.cacheDir)
	if err != nil {
		return
	}
	type diskItem struct {
		path    string
		modTime time.Time
	}
	var kept []diskItem
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		isReg := strings.HasPrefix(name, "registry-") && strings.HasSuffix(name, ".json")
		isIcon := strings.HasPrefix(name, "icon-") && !strings.HasSuffix(name, ".ct")
		if !isReg && !isIcon {
			continue
		}
		fullPath := filepath.Join(m.cacheDir, name)
		info, err := entry.Info()
		if err != nil {
			continue
		}
		ttl := iconDiskTTL
		if isReg {
			ttl = registryDiskTTL
		}
		if now.Sub(info.ModTime()) >= ttl {
			_ = os.Remove(fullPath)
			if isIcon {
				_ = os.Remove(fullPath + ".ct")
			}
			continue
		}
		kept = append(kept, diskItem{path: fullPath, modTime: info.ModTime()})
	}
	for len(kept) > maxDiskCacheEntries {
		oldestIdx := 0
		for i := 1; i < len(kept); i++ {
			if kept[i].modTime.Before(kept[oldestIdx].modTime) {
				oldestIdx = i
			}
		}
		victim := kept[oldestIdx].path
		_ = os.Remove(victim)
		if strings.HasPrefix(filepath.Base(victim), "icon-") {
			_ = os.Remove(victim + ".ct")
		}
		kept = append(kept[:oldestIdx], kept[oldestIdx+1:]...)
	}
}
