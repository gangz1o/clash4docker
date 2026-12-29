package plugins

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// PermissionUpgradeError is returned when upgrading a plugin requires newly added permissions
// that the user has not explicitly approved yet.
type PermissionUpgradeError struct {
	PluginID       string   `json:"pluginId"`
	NewVersion     string   `json:"newVersion"`
	NewPermissions []string `json:"newPermissions"`
}

func (e *PermissionUpgradeError) Error() string {
	return fmt.Sprintf("插件 %s 新版本 v%s 新增了未授权权限（%s），请确认授权后再升级", e.PluginID, e.NewVersion, strings.Join(e.NewPermissions, ", "))
}

type Manager struct {
	store   *Store
	market  *MarketClient
	runtime *Runtime
	bridge  HostBridge

	mu              sync.Mutex
	installing      map[string]bool
	lastStatusWrite map[string]time.Time
}

func NewManager(stateDir string, readOnly bool, bridge HostBridge) *Manager {
	store := NewStore(stateDir, readOnly)
	return &Manager{
		store:           store,
		market:          NewMarketClient(store.CacheDir(), bridge),
		runtime:         NewRuntime(store, bridge),
		bridge:          bridge,
		installing:      map[string]bool{},
		lastStatusWrite: map[string]time.Time{},
	}
}

func (m *Manager) Store() *Store         { return m.store }
func (m *Manager) Market() *MarketClient { return m.market }
func (m *Manager) Runtime() *Runtime     { return m.runtime }
func (m *Manager) PurgeCache()           { m.market.PurgeCache() }

func (m *Manager) GetReposConfig() (PluginState, error) {
	return m.store.LoadState()
}

func (m *Manager) SaveReposConfig(repos []RepoConfig, statsURL string, telemetryEnabled *bool) (PluginState, error) {
	if m.store.IsReadOnly() {
		return PluginState{}, errors.New("只读模式下无法修改插件源配置")
	}
	if s := strings.TrimSpace(statsURL); s != "" {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return PluginState{}, errors.New("下载量统计服务地址无效，请输入合法的 http:// 或 https:// URL")
		}
		statsURL = strings.TrimRight(u.String(), "/")
	}
	for i := range repos {
		repos[i].ID = strings.TrimSpace(repos[i].ID)
		if repos[i].ID == "" {
			repos[i].ID = "repo-" + shortHash(repos[i].URL)
		}
		if err := ValidateRepoID(repos[i].ID); err != nil {
			return PluginState{}, err
		}
		if strings.TrimSpace(repos[i].Name) == "" {
			repos[i].Name = RepoSlug(repos[i].URL)
		}
		if _, err := ResolveRawFileURL(repos[i].URL, repos[i].Branch, "registry.json"); err != nil {
			return PluginState{}, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	st, err := m.store.LoadState()
	if err != nil {
		return PluginState{}, err
	}
	st.Repos = repos
	st.StatsURL = statsURL
	if telemetryEnabled != nil {
		st.TelemetryEnabled = telemetryEnabled
	}
	if err := m.store.SaveState(st); err != nil {
		return PluginState{}, err
	}
	m.market.PurgeCache()
	return m.store.LoadState()
}

func (m *Manager) GetAllianceRepos(ctx context.Context, forceRefresh bool) ([]AllianceRepoEntry, error) {
	st, err := m.store.LoadState()
	if err != nil {
		return nil, err
	}
	var official RepoConfig
	for _, r := range st.Repos {
		if r.ID == DefaultOfficialRepoID {
			official = r
			break
		}
	}
	if official.URL == "" {
		official = DefaultRepos()[0]
	}
	return m.market.FetchAllianceRepos(ctx, official, forceRefresh)
}

func (m *Manager) BrowseMarket(ctx context.Context, query, label, repoFilter, sortBy string, forceRefresh bool) (MarketBrowseResult, error) {
	st, err := m.store.LoadState()
	if err != nil {
		return MarketBrowseResult{}, err
	}

	installedMap := make(map[string]InstalledPlugin, len(st.Installed))
	for _, inst := range st.Installed {
		installedMap[inst.ID] = inst
	}

	statsCh := make(chan map[string]int64, 1)
	go func() {
		statsCh <- m.market.FetchStats(ctx, st.StatsURL, forceRefresh)
	}()

	type repoFetchRes struct {
		repo      RepoConfig
		doc       RegistryDocument
		fetchedAt time.Time
		err       error
	}

	activeRepos := make([]RepoConfig, 0, len(st.Repos))
	for _, r := range st.Repos {
		if !r.Enabled {
			continue
		}
		if repoFilter != "" && repoFilter != "all" && r.ID != repoFilter {
			continue
		}
		activeRepos = append(activeRepos, r)
	}

	results := make([]repoFetchRes, len(activeRepos))
	var wg sync.WaitGroup
	for i, repo := range activeRepos {
		wg.Add(1)
		go func(idx int, rc RepoConfig) {
			defer wg.Done()
			doc, fetchedAt, fErr := m.market.FetchRegistry(ctx, rc, forceRefresh)
			results[idx] = repoFetchRes{repo: rc, doc: doc, fetchedAt: fetchedAt, err: fErr}
		}(i, repo)
	}
	wg.Wait()
	statsMap := <-statsCh

	repoErrors := map[string]string{}
	labelSet := map[string]bool{}
	items := make([]MarketPluginItem, 0, 32)
	latestFetch := time.Time{}

	for _, res := range results {
		if res.err != nil {
			repoErrors[res.repo.ID] = res.err.Error()
			continue
		}
		if res.fetchedAt.After(latestFetch) {
			latestFetch = res.fetchedAt
		}
		slug := RepoSlug(res.repo.URL)
		for _, entry := range res.doc.Plugins {
			for _, lb := range entry.Labels {
				if s := strings.TrimSpace(lb); s != "" {
					labelSet[s] = true
				}
			}
			item := MarketPluginItem{
				ID:         entry.ID,
				RepoID:     res.repo.ID,
				RepoName:   res.repo.Name,
				RepoURL:    res.repo.URL,
				RepoBranch: res.repo.Branch,
				RepoTrust:  res.repo.Trust,
				Manifest:   entry.Manifest,
				IconPath:   resolveEntryIconRel(entry.ID, entry.IconPath, entry.Icon),
				MainPath:   entry.MainPath,
				ReadmePath: entry.ReadmePath,
				SHA256:     entry.SHA256,
				UpdatedAt:  entry.UpdatedAt,
				Downloads:  statsMap[slug+"/"+entry.ID],
			}
			if inst, ok := installedMap[entry.ID]; ok {
				item.Installed = true
				item.InstalledVersion = inst.Manifest.Version
				item.Enabled = inst.Enabled
				if inst.RepoID == res.repo.ID || inst.RepoURL == res.repo.URL {
					item.HasUpdate = CompareVersion(entry.Version, inst.Manifest.Version) > 0
				}
			}
			items = append(items, item)
		}
	}

	filtered := filterAndSortMarketItems(items, query, label, sortBy)
	labels := make([]string, 0, len(labelSet))
	for lb := range labelSet {
		labels = append(labels, lb)
	}
	sort.Strings(labels)

	if latestFetch.IsZero() {
		latestFetch = time.Now().UTC()
	}
	return MarketBrowseResult{
		Items:        filtered,
		Total:        len(filtered),
		Labels:       labels,
		Repos:        st.Repos,
		RepoErrors:   repoErrors,
		StatsEnabled: strings.TrimSpace(st.StatsURL) != "",
		FetchedAt:    latestFetch,
	}, nil
}

func filterAndSortMarketItems(items []MarketPluginItem, query, label, sortBy string) []MarketPluginItem {
	q := strings.ToLower(strings.TrimSpace(query))
	lbFilter := strings.TrimSpace(label)
	filtered := make([]MarketPluginItem, 0, len(items))
	for _, it := range items {
		if lbFilter != "" && lbFilter != "all" {
			matchedLabel := false
			for _, lb := range it.Manifest.Labels {
				if strings.EqualFold(lb, lbFilter) {
					matchedLabel = true
					break
				}
			}
			if !matchedLabel {
				continue
			}
		}
		if q != "" {
			hay := strings.ToLower(it.ID + " " + it.Manifest.Name + " " + it.Manifest.Description + " " + it.Manifest.Author + " " + strings.Join(it.Manifest.Labels, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		filtered = append(filtered, it)
	}

	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "updated":
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].UpdatedAt != filtered[j].UpdatedAt {
				return filtered[i].UpdatedAt > filtered[j].UpdatedAt
			}
			return filtered[i].Downloads > filtered[j].Downloads
		})
	case "name":
		sort.SliceStable(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Manifest.Name) < strings.ToLower(filtered[j].Manifest.Name)
		})
	default:
		sort.SliceStable(filtered, func(i, j int) bool {
			if filtered[i].Downloads != filtered[j].Downloads {
				return filtered[i].Downloads > filtered[j].Downloads
			}
			if filtered[i].RepoTrust != filtered[j].RepoTrust {
				return trustRank(filtered[i].RepoTrust) < trustRank(filtered[j].RepoTrust)
			}
			return filtered[i].Manifest.Name < filtered[j].Manifest.Name
		})
	}
	return filtered
}

func (m *Manager) GetMarketDetail(ctx context.Context, repoID, pluginID string) (MarketDetailResult, error) {
	if err := ValidatePluginID(pluginID); err != nil {
		return MarketDetailResult{}, err
	}
	browse, err := m.BrowseMarket(ctx, "", "", repoID, "downloads", false)
	if err != nil {
		return MarketDetailResult{}, err
	}
	var target *MarketPluginItem
	for i := range browse.Items {
		if browse.Items[i].ID == pluginID && (repoID == "" || browse.Items[i].RepoID == repoID) {
			cp := browse.Items[i]
			target = &cp
			break
		}
	}
	if target == nil {
		return MarketDetailResult{}, fmt.Errorf("未在插件商店中找到插件 %q", pluginID)
	}

	readmeRel := target.ReadmePath
	if readmeRel == "" {
		readmeRel = "plugins/" + pluginID + "/README.md"
	}
	mainRel := target.MainPath
	if mainRel == "" {
		mainRel = "plugins/" + pluginID + "/main.js"
	}

	var readme, source string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		readme, _ = m.market.FetchTextFile(ctx, target.RepoURL, target.RepoBranch, readmeRel, MaxReadmeBytes)
	}()
	go func() {
		defer wg.Done()
		source, _ = m.market.FetchTextFile(ctx, target.RepoURL, target.RepoBranch, mainRel, MaxScriptBytes)
	}()
	wg.Wait()

	return MarketDetailResult{Item: *target, Readme: readme, Source: source}, nil
}

func (m *Manager) ListInstalled(ctx context.Context, checkUpdates bool) ([]InstalledPlugin, error) {
	st, err := m.store.LoadState()
	if err != nil {
		return nil, err
	}
	out := make([]InstalledPlugin, len(st.Installed))
	copy(out, st.Installed)

	repoMap := map[string]RepoConfig{}
	for _, r := range st.Repos {
		repoMap[r.ID] = r
	}
	latestByRepo := map[string]map[string]string{}
	for _, inst := range out {
		if _, loaded := latestByRepo[inst.RepoID]; loaded {
			continue
		}
		rc, ok := repoMap[inst.RepoID]
		if !ok {
			rc = RepoConfig{ID: inst.RepoID, Name: inst.RepoName, URL: inst.RepoURL, Branch: inst.RepoBranch, Enabled: true}
		}
		if checkUpdates {
			if doc, _, err := m.market.FetchRegistry(ctx, rc, true); err == nil {
				verMap := map[string]string{}
				for _, e := range doc.Plugins {
					verMap[e.ID] = e.Version
				}
				latestByRepo[inst.RepoID] = verMap
			}
		} else if cached, ok := m.market.loadRegistryCache(shortHash(rc.URL + "@" + rc.Branch)); ok {
			verMap := map[string]string{}
			for _, e := range cached.Doc.Plugins {
				verMap[e.ID] = e.Version
			}
			latestByRepo[inst.RepoID] = verMap
		}
	}

	for i := range out {
		out[i].HasLocalIcon = m.findLocalIconFile(out[i].ID) != ""
		if verMap, ok := latestByRepo[out[i].RepoID]; ok {
			if latest, exists := verMap[out[i].ID]; exists {
				out[i].LatestVersion = latest
				out[i].HasUpdate = CompareVersion(latest, out[i].Manifest.Version) > 0
			}
		}
	}
	return out, nil
}

func (m *Manager) GetInstalledReadmeAndSource(pluginID string) (string, string, error) {
	if err := ValidatePluginID(pluginID); err != nil {
		return "", "", err
	}
	readme, _ := m.store.ReadPluginFile(pluginID, "README.md")
	src, err := m.store.ReadPluginFile(pluginID, "main.js")
	if err != nil {
		return string(readme), "", err
	}
	return string(readme), string(src), nil
}

func (m *Manager) ServeIcon(ctx context.Context, pluginID, repoURL, branch, iconPath string) ([]byte, string, error) {
	if pluginID != "" && ValidatePluginID(pluginID) == nil {
		if localFile := m.findLocalIconFile(pluginID); localFile != "" {
			if raw, err := m.store.ReadPluginFile(pluginID, localFile); err == nil && len(raw) > 0 {
				if ct := detectImageContentType(raw, localFile); ct != "" {
					return raw, ct, nil
				}
			}
		}
	}
	if strings.TrimSpace(repoURL) == "" || strings.TrimSpace(iconPath) == "" {
		return nil, "", errors.New("缺少图标路径")
	}
	return m.market.FetchIcon(ctx, repoURL, branch, iconPath)
}

func (m *Manager) findLocalIconFile(pluginID string) string {
	for _, ext := range []string{".svg", ".png", ".webp", ".jpg", ".gif"} {
		if m.store.HasPluginFile(pluginID, "icon"+ext) {
			return "icon" + ext
		}
	}
	return ""
}
