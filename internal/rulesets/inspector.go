package rulesets

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/memguard"
	"gopkg.in/yaml.v3"
)

const (
	maxCachedProviders = 6
	maxCacheBytes      = 4 * 1024 * 1024 // Hard cap on decoded ruleset cache RAM
	maxSingleCacheItem = 2 * 1024 * 1024 // Oversized rulesets stream on demand instead of pinning heap
	localCacheTTL      = 2 * time.Minute
	remoteCacheTTL     = 3 * time.Minute
	maxRuleFileBytes      = 32 * 1024 * 1024
	tightMaxRuleFileBytes = 8 * 1024 * 1024
)

func effectiveMaxRuleFileBytes() int64 {
	if memguard.IsTightMemory() {
		return tightMaxRuleFileBytes
	}
	return maxRuleFileBytes
}

var zstdMagic = []byte{0x28, 0xB5, 0x2F, 0xFD}

type ProviderSpec struct {
	Type     string   `yaml:"type"`
	Behavior string   `yaml:"behavior"`
	Format   string   `yaml:"format"`
	URL      string   `yaml:"url"`
	Path     string   `yaml:"path"`
	Payload  []string `yaml:"payload"`
}

type RuleItem struct {
	Line  int    `json:"line"`
	Value string `json:"value"`
}

type ProviderInspectResult struct {
	Name     string     `json:"name"`
	Type     string     `json:"type"`
	Behavior string     `json:"behavior"`
	Format   string     `json:"format"`
	URL      string     `json:"url,omitempty"`
	Path     string     `json:"path,omitempty"`
	Source   string     `json:"source"` // inline | file | cache | remote
	Total    int        `json:"total"`
	Matched  int        `json:"matched"`
	Offset   int        `json:"offset"`
	Limit    int        `json:"limit"`
	Items    []RuleItem `json:"items"`
}

type ProviderSearchHit struct {
	Name     string   `json:"name"`
	Behavior string   `json:"behavior"`
	Format   string   `json:"format"`
	Total    int      `json:"total"`
	Matched  int      `json:"matched"`
	Samples  []string `json:"samples"`
}

type ProviderSearchResult struct {
	Query        string              `json:"query"`
	Scanned      int                 `json:"scanned"`
	Skipped      int                 `json:"skipped"`
	TotalMatches int                 `json:"totalMatches"`
	Results      []ProviderSearchHit `json:"results"`
}

type cachedProviderEntries struct {
	modTime     time.Time
	size        int64
	fetchedAt   time.Time
	source      string
	entries     []string
	approxBytes int64
	lastUsed    time.Time
}

type ProviderInspector struct {
	configDir    string
	safePaths    []string
	mihomoBin    string
	githubMirror string

	mu         sync.Mutex
	cache      map[string]cachedProviderEntries
	cacheBytes int64
}

// RuleMatchInput describes the target query for full-list rule-provider matching.
type RuleMatchInput struct {
	Host    string
	IP      string
	Port    int
	SrcPort int
	SrcIP   string
	Process string
}

func NewProviderInspector(configDir, mihomoBin string, safePaths []string) *ProviderInspector {
	cleaned := make([]string, 0, len(safePaths))
	for _, p := range safePaths {
		if t := strings.TrimSpace(p); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	return &ProviderInspector{
		configDir: configDir,
		safePaths: cleaned,
		mihomoBin: mihomoBin,
		cache:     make(map[string]cachedProviderEntries),
	}
}

func (pi *ProviderInspector) SetMihomoBin(path string) {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	pi.mihomoBin = path
}

func (pi *ProviderInspector) getMihomoBin() string {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	return pi.mihomoBin
}

func (pi *ProviderInspector) SetGithubMirror(mirror string) {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	pi.githubMirror = strings.TrimSpace(mirror)
}

func (pi *ProviderInspector) getGithubMirror() string {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	return pi.githubMirror
}

// PurgeCache drops all cached decoded ruleset entries to immediately reclaim Go heap RAM.
func (pi *ProviderInspector) PurgeCache() {
	pi.mu.Lock()
	pi.cache = make(map[string]cachedProviderEntries)
	pi.cacheBytes = 0
	pi.mu.Unlock()
}

// ParseRuleProviders parses the `rule-providers` section from runtime YAML once so callers
// such as SimulateRuleMatch can query multiple RULE-SET providers without re-parsing config.yaml.
func ParseRuleProviders(runtimeYAML []byte) (map[string]ProviderSpec, error) {
	return parseRuleProviders(runtimeYAML)
}

// MatchRule scans all entries of a named rule-provider without any pagination limit
// (unlike Inspect which caps UI responses at 500 items).
func (pi *ProviderInspector) MatchRule(
	ctx context.Context,
	runtimeYAML []byte,
	providerName string,
	input RuleMatchInput,
	proxyURL string,
) (bool, string, error) {
	providers, err := parseRuleProviders(runtimeYAML)
	if err != nil {
		return false, "", err
	}
	return pi.MatchRuleFromMap(ctx, providers, providerName, input, proxyURL)
}

// MatchRuleFromMap matches against an already-parsed rule-providers map using streaming scan + early exit,
// avoiding both repeated YAML unmarshaling and full-slice memory allocations.
func (pi *ProviderInspector) MatchRuleFromMap(
	ctx context.Context,
	providers map[string]ProviderSpec,
	providerName string,
	input RuleMatchInput,
	proxyURL string,
) (bool, string, error) {
	providerName = strings.TrimSpace(providerName)
	if providerName == "" {
		return false, "", errors.New("规则集名称不能为空")
	}
	spec, ok := providers[providerName]
	if !ok {
		return false, "", fmt.Errorf("未在当前运行配置中找到规则集 %q", providerName)
	}
	behavior := normalizeBehavior(spec.Behavior)
	var matchedEntry string
	found := false
	err := pi.scanProviderEntries(ctx, providerName, spec, proxyURL, true, func(entry string) bool {
		if matchProviderEntry(behavior, entry, input) {
			matchedEntry = entry
			found = true
			return false // early exit on first match
		}
		return true
	})
	if err != nil {
		return false, "", err
	}
	return found, matchedEntry, nil
}

func matchProviderEntry(behavior, entry string, in RuleMatchInput) bool {
	e := strings.TrimSpace(entry)
	if e == "" || strings.HasPrefix(e, "#") {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(in.Host), "."))
	switch behavior {
	case "domain":
		if host == "" {
			return false
		}
		if strings.HasPrefix(e, "+.") {
			sfx := strings.ToLower(strings.TrimPrefix(e, "+."))
			return host == sfx || strings.HasSuffix(host, "."+sfx)
		}
		if strings.HasPrefix(e, ".") {
			sfx := strings.ToLower(strings.TrimPrefix(e, "."))
			return strings.HasSuffix(host, "."+sfx)
		}
		return strings.EqualFold(host, e)
	case "ipcidr":
		if in.IP == "" {
			return false
		}
		addr, err1 := netip.ParseAddr(in.IP)
		pfx, err2 := netip.ParsePrefix(e)
		return err1 == nil && err2 == nil && pfx.Contains(addr.Unmap())
	default: // classical
		parts := strings.Split(e, ",")
		if len(parts) < 2 {
			return false
		}
		typ := strings.ToUpper(strings.TrimSpace(parts[0]))
		payload := strings.TrimSpace(parts[1])
		if (typ == "DOMAIN-REGEX" || typ == "PROCESS-NAME-REGEX" || typ == "PROCESS-PATH-REGEX") && len(parts) > 2 {
			payload = strings.TrimSpace(strings.Join(parts[1:], ","))
		}
		switch typ {
		case "DOMAIN":
			return host != "" && strings.EqualFold(host, payload)
		case "DOMAIN-SUFFIX":
			sfx := strings.ToLower(strings.TrimPrefix(payload, "."))
			return host != "" && (host == sfx || strings.HasSuffix(host, "."+sfx))
		case "DOMAIN-KEYWORD":
			return host != "" && strings.Contains(host, strings.ToLower(payload))
		case "DOMAIN-REGEX":
			if host != "" {
				if re, err := regexp.Compile(payload); err == nil {
					return re.MatchString(host)
				}
			}
			return false
		case "IP-CIDR", "IP-CIDR6":
			if in.IP == "" {
				return false
			}
			addr, err1 := netip.ParseAddr(in.IP)
			pfx, err2 := netip.ParsePrefix(payload)
			return err1 == nil && err2 == nil && pfx.Contains(addr.Unmap())
		case "SRC-IP-CIDR":
			if in.SrcIP == "" {
				return false
			}
			addr, err1 := netip.ParseAddr(in.SrcIP)
			pfx, err2 := netip.ParsePrefix(payload)
			return err1 == nil && err2 == nil && pfx.Contains(addr.Unmap())
		case "DST-PORT":
			return in.Port > 0 && matchProviderPortExpr(in.Port, payload)
		case "SRC-PORT":
			return in.SrcPort > 0 && matchProviderPortExpr(in.SrcPort, payload)
		case "PROCESS-NAME":
			return in.Process != "" && strings.EqualFold(strings.TrimSpace(in.Process), payload)
		}
		return false
	}
}

func matchProviderPortExpr(port int, expr string) bool {
	for _, seg := range strings.Split(expr, "/") {
		seg = strings.TrimSpace(seg)
		if a, b, ok := strings.Cut(seg, "-"); ok {
			lo, err1 := strconv.Atoi(strings.TrimSpace(a))
			hi, err2 := strconv.Atoi(strings.TrimSpace(b))
			if err1 == nil && err2 == nil && port >= lo && port <= hi {
				return true
			}
			continue
		}
		if p, err := strconv.Atoi(seg); err == nil && p == port {
			return true
		}
	}
	return false
}

func (pi *ProviderInspector) Inspect(
	ctx context.Context,
	runtimeYAML []byte,
	name string,
	query string,
	offset int,
	limit int,
	proxyURL string,
) (ProviderInspectResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ProviderInspectResult{}, errors.New("规则集名称不能为空")
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	providers, err := parseRuleProviders(runtimeYAML)
	if err != nil {
		return ProviderInspectResult{}, err
	}
	spec, ok := providers[name]
	if !ok {
		return ProviderInspectResult{}, fmt.Errorf("未在当前运行配置中找到规则集 %q", name)
	}

	q := strings.ToLower(strings.TrimSpace(query))
	items := make([]RuleItem, 0, min(limit, 128))
	total := 0
	matched := 0
	source, err := pi.scanProviderEntriesWithSource(ctx, name, spec, proxyURL, true, func(val string) bool {
		total++
		if q != "" && !strings.Contains(strings.ToLower(val), q) {
			return true
		}
		if matched >= offset && len(items) < limit {
			items = append(items, RuleItem{Line: total, Value: val})
		}
		matched++
		return true
	})
	if err != nil {
		return ProviderInspectResult{}, err
	}

	return ProviderInspectResult{
		Name:     name,
		Type:     normalizeProviderType(spec.Type),
		Behavior: normalizeBehavior(spec.Behavior),
		Format:   normalizeFormat(spec.Format, spec.Path, spec.URL),
		URL:      strings.TrimSpace(spec.URL),
		Path:     strings.TrimSpace(spec.Path),
		Source:   source,
		Total:    total,
		Matched:  matched,
		Offset:   offset,
		Limit:    limit,
		Items:    items,
	}, nil
}

func (pi *ProviderInspector) SearchAll(
	ctx context.Context,
	runtimeYAML []byte,
	query string,
	maxSamples int,
) (ProviderSearchResult, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ProviderSearchResult{}, errors.New("请输入要搜索的域名、IP 或关键词")
	}
	if maxSamples <= 0 || maxSamples > 20 {
		maxSamples = 5
	}

	providers, err := parseRuleProviders(runtimeYAML)
	if err != nil {
		return ProviderSearchResult{}, err
	}

	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	sort.Strings(names)

	type scanOutcome struct {
		hit     *ProviderSearchHit
		skipped bool
	}

	outcomes := make([]scanOutcome, len(names))
	workers := 4
	if memguard.IsTightMemory() {
		workers = 2
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for i, name := range names {
		i, name := i, name
		spec := providers[name]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			total := 0
			matched := 0
			samples := make([]string, 0, maxSamples)
			scanErr := pi.scanProviderEntries(ctx, name, spec, "", false, func(val string) bool {
				total++
				if strings.Contains(strings.ToLower(val), q) {
					matched++
					if len(samples) < maxSamples {
						samples = append(samples, val)
					}
				}
				return true
			})
			if scanErr != nil {
				outcomes[i] = scanOutcome{skipped: true}
				return
			}
			if matched > 0 {
				outcomes[i] = scanOutcome{
					hit: &ProviderSearchHit{
						Name:     name,
						Behavior: normalizeBehavior(spec.Behavior),
						Format:   normalizeFormat(spec.Format, spec.Path, spec.URL),
						Total:    total,
						Matched:  matched,
						Samples:  samples,
					},
				}
			}
		}()
	}
	wg.Wait()
	if len(names) >= 4 {
		memguard.ReleaseOSMemory()
	}

	res := ProviderSearchResult{
		Query:   strings.TrimSpace(query),
		Results: make([]ProviderSearchHit, 0),
	}
	for _, out := range outcomes {
		if out.skipped {
			res.Skipped++
			continue
		}
		res.Scanned++
		if out.hit != nil {
			res.TotalMatches += out.hit.Matched
			res.Results = append(res.Results, *out.hit)
		}
	}

	sort.Slice(res.Results, func(i, j int) bool {
		if res.Results[i].Matched != res.Results[j].Matched {
			return res.Results[i].Matched > res.Results[j].Matched
		}
		return res.Results[i].Name < res.Results[j].Name
	})
	return res, nil
}

func (pi *ProviderInspector) resolveLocalPath(pType string, spec ProviderSpec) (string, error) {
	rawPath := strings.TrimSpace(spec.Path)
	switch pType {
	case "file":
		if rawPath == "" {
			return "", errors.New("file 类型规则集未配置 path")
		}
		resolved := pi.resolveRelative(rawPath)
		if !pi.isSafePath(resolved) {
			return "", errors.New("规则集文件路径超出允许的安全目录范围")
		}
		return resolved, nil
	case "http":
		var resolved string
		if rawPath != "" {
			resolved = pi.resolveRelative(rawPath)
			if !pi.isSafePath(resolved) {
				return "", errors.New("规则集缓存路径超出允许的安全目录范围")
			}
		} else if strings.TrimSpace(spec.URL) != "" {
			// Matches Mihomo C.Path.GetPathByHash("rules", schema.URL): <HomeDir>/rules/<md5(url)>
			sum := md5.Sum([]byte(spec.URL))
			resolved = filepath.Join(pi.configDir, "rules", hex.EncodeToString(sum[:]))
		}
		return resolved, nil
	default:
		return "", nil
	}
}

func (pi *ProviderInspector) resolveRelative(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(pi.configDir, p))
}

func (pi *ProviderInspector) isSafePath(target string) bool {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	roots := append([]string{pi.configDir}, pi.safePaths...)
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if isSubPath(absRoot, absTarget) {
			// Also verify resolved symlinks when target exists on disk.
			realRoot, errR := filepath.EvalSymlinks(absRoot)
			realTarget, errT := filepath.EvalSymlinks(absTarget)
			if errR == nil && errT == nil {
				if isSubPath(realRoot, realTarget) {
					return true
				}
				continue
			}
			return true
		}
	}
	return false
}

func isSubPath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// scanProviderEntries streams entries through visit without inflating the decoded-slice cache.
// Returning false from visit stops scanning immediately (early exit).
func (pi *ProviderInspector) scanProviderEntries(
	ctx context.Context,
	name string,
	spec ProviderSpec,
	proxyURL string,
	allowRemoteFallback bool,
	visit func(entry string) bool,
) error {
	_, err := pi.scanProviderEntriesWithSource(ctx, name, spec, proxyURL, allowRemoteFallback, visit)
	return err
}

func (pi *ProviderInspector) scanProviderEntriesWithSource(
	ctx context.Context,
	name string,
	spec ProviderSpec,
	proxyURL string,
	allowRemoteFallback bool,
	visit func(entry string) bool,
) (string, error) {
	pType := normalizeProviderType(spec.Type)
	behavior := normalizeBehavior(spec.Behavior)
	format := normalizeFormat(spec.Format, spec.Path, spec.URL)

	if pType == "inline" {
		for _, s := range spec.Payload {
			if t := strings.TrimSpace(s); t != "" {
				if !visit(t) {
					return "inline", nil
				}
			}
		}
		return "inline", nil
	}

	localPath, err := pi.resolveLocalPath(pType, spec)
	if err == nil && localPath != "" {
		if info, statErr := os.Stat(localPath); statErr == nil && !info.IsDir() {
			if info.Size() > effectiveMaxRuleFileBytes() {
				return "", fmt.Errorf("规则集文件体积超过限制 (%d MB)", info.Size()/(1024*1024))
			}
			localSrc := "cache"
			if pType == "file" {
				localSrc = "file"
			}
			cacheKey := "file:" + localPath + ":" + behavior + ":" + format
			if entries, src, ok := pi.getCachedFile(cacheKey, info.ModTime(), info.Size()); ok {
				for _, e := range entries {
					if !visit(e) {
						return src, nil
					}
				}
				return src, nil
			}
			scanErr := pi.streamDecodeFile(ctx, localPath, behavior, format, visit)
			if scanErr == nil {
				return localSrc, nil
			}
			if !(allowRemoteFallback && pType == "http" && spec.URL != "") {
				return "", scanErr
			}
		}
	}

	if allowRemoteFallback && pType == "http" && strings.TrimSpace(spec.URL) != "" {
		entries, src, fetchErr := pi.fetchRemoteProviderEntries(ctx, name, spec, behavior, format, proxyURL)
		if fetchErr != nil {
			return "", fetchErr
		}
		for _, e := range entries {
			if !visit(e) {
				return src, nil
			}
		}
		return src, nil
	}
	if len(spec.Payload) > 0 {
		for _, s := range spec.Payload {
			if t := strings.TrimSpace(s); t != "" {
				if !visit(t) {
					return "inline", nil
				}
			}
		}
		return "inline", nil
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("未找到规则集 %q 的本地缓存文件，请先点击「更新」拉取", name)
}

func (pi *ProviderInspector) streamDecodeFile(ctx context.Context, path, behavior, format string, visit func(string) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	var head [4]byte
	n, _ := io.ReadFull(f, head[:])
	isZstd := n == 4 && bytes.Equal(head[:], zstdMagic)
	if format == "mrs" || isZstd {
		_ = f.Close()
		return pi.streamDecodeMrsFile(ctx, path, behavior, visit)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return err
	}
	defer f.Close()

	if format == "text" {
		scanTextRulesReader(f, visit)
		return nil
	}
	if ok := scanYAMLRulesReader(f, visit); ok {
		return nil
	}
	// Fallback for flow-style YAML payload arrays.
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, e := range parseYAMLRulesFallback(raw) {
		if !visit(e) {
			return nil
		}
	}
	return nil
}

func (pi *ProviderInspector) streamDecodeMrsFile(ctx context.Context, path, behavior string, visit func(string) bool) error {
	if behavior != "domain" && behavior != "ipcidr" {
		return fmt.Errorf("MRS 二进制格式仅支持 domain 或 ipcidr，当前为 %q", behavior)
	}
	mihomoBin := pi.getMihomoBin()
	if mihomoBin == "" {
		return errors.New("无法解码 MRS 二进制规则集：未配置本地 mihomo 可执行文件")
	}
	if _, err := os.Stat(mihomoBin); err != nil {
		return errors.New("无法解码 MRS 二进制规则集：未找到本地 mihomo 可执行文件")
	}

	tmp, err := os.CreateTemp("", "glash-mrs-*.txt")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)

	cmdCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	// Serialize mihomo convert-ruleset globally so concurrent SearchAll scans never spawn
	// multiple Mihomo helper processes simultaneously in tight containers.
	release, err := memguard.AcquireHelperSlot(cmdCtx)
	if err != nil {
		return fmt.Errorf("等待 MRS 解码槽位超时: %w", err)
	}
	cmd := exec.CommandContext(cmdCtx, mihomoBin, "convert-ruleset", behavior, "mrs", path, tmpPath)
	cmd.Env = memguard.HelperEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	release()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("解码 MRS 规则集失败: %s", msg)
		}
		return fmt.Errorf("解码 MRS 规则集失败: %w", err)
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer f.Close()
	scanTextRulesReader(f, visit)
	return nil
}

func (pi *ProviderInspector) decodeMrsFile(ctx context.Context, path, behavior string) ([]string, error) {
	entries := make([]string, 0, 256)
	if err := pi.streamDecodeMrsFile(ctx, path, behavior, func(s string) bool {
		entries = append(entries, s)
		return true
	}); err != nil {
		return nil, err
	}
	return entries, nil
}

func (pi *ProviderInspector) fetchRemoteProviderEntries(
	ctx context.Context,
	name string,
	spec ProviderSpec,
	behavior string,
	format string,
	proxyURL string,
) ([]string, string, error) {
	fetchURL := strings.TrimSpace(spec.URL)
	cacheKey := "remote:" + fetchURL + ":" + behavior + ":" + format
	if entries, ok := pi.getCachedRemote(cacheKey); ok {
		return entries, "remote", nil
	}

	// For MetaCubeX .mrs URLs when mihomo binary is absent, gracefully read sibling .list.
	fetchFormat := format
	if format == "mrs" {
		if _, err := os.Stat(pi.getMihomoBin()); err != nil && strings.Contains(fetchURL, "MetaCubeX/meta-rules-dat") && strings.HasSuffix(fetchURL, ".mrs") {
			fetchURL = strings.TrimSuffix(fetchURL, ".mrs") + ".list"
			fetchFormat = "text"
		}
	}

	body, err := httpGetWithFallback(ctx, fetchURL, proxyURL, pi.getGithubMirror(), effectiveMaxRuleFileBytes())
	if err != nil {
		return nil, "", fmt.Errorf("未找到本地缓存且拉取远端规则集 %q 失败: %w", name, err)
	}

	var entries []string
	if fetchFormat == "mrs" || (len(body) >= 4 && bytes.Equal(body[:4], zstdMagic)) {
		tmpIn, err := os.CreateTemp("", "glash-mrs-in-*.mrs")
		if err != nil {
			return nil, "", err
		}
		tmpInPath := tmpIn.Name()
		_, writeErr := tmpIn.Write(body)
		_ = tmpIn.Close()
		defer os.Remove(tmpInPath)
		if writeErr != nil {
			return nil, "", writeErr
		}
		entries, err = pi.decodeMrsFile(ctx, tmpInPath, behavior)
		if err != nil {
			return nil, "", err
		}
	} else if fetchFormat == "text" {
		entries = parseTextRules(body)
	} else {
		entries = parseYAMLRules(body)
	}

	pi.putCachedRemote(cacheKey, entries)
	return entries, "remote", nil
}

func (pi *ProviderInspector) getCachedFile(key string, modTime time.Time, size int64) ([]string, string, bool) {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	item, ok := pi.cache[key]
	if !ok {
		return nil, "", false
	}
	if !item.modTime.Equal(modTime) || item.size != size || time.Since(item.lastUsed) >= localCacheTTL {
		pi.deleteCacheLocked(key)
		return nil, "", false
	}
	item.lastUsed = time.Now()
	pi.cache[key] = item
	return item.entries, item.source, true
}

func (pi *ProviderInspector) getCachedRemote(key string) ([]string, bool) {
	pi.mu.Lock()
	defer pi.mu.Unlock()
	item, ok := pi.cache[key]
	if !ok {
		return nil, false
	}
	if time.Since(item.fetchedAt) >= remoteCacheTTL {
		pi.deleteCacheLocked(key)
		return nil, false
	}
	item.lastUsed = time.Now()
	pi.cache[key] = item
	return item.entries, true
}

func (pi *ProviderInspector) putCachedRemote(key string, entries []string) {
	approx := estimateEntriesBytes(entries)
	if approx > maxSingleCacheItem {
		return
	}
	pi.mu.Lock()
	defer pi.mu.Unlock()
	pi.deleteCacheLocked(key)
	pi.evictForBudgetLocked(approx)
	now := time.Now()
	pi.cache[key] = cachedProviderEntries{
		fetchedAt:   now,
		source:      "remote",
		entries:     entries,
		approxBytes: approx,
		lastUsed:    now,
	}
	pi.cacheBytes += approx
}

func (pi *ProviderInspector) deleteCacheLocked(key string) {
	if old, ok := pi.cache[key]; ok {
		pi.cacheBytes -= old.approxBytes
		if pi.cacheBytes < 0 {
			pi.cacheBytes = 0
		}
		delete(pi.cache, key)
	}
}

func (pi *ProviderInspector) evictForBudgetLocked(incomingBytes int64) {
	now := time.Now()
	for k, v := range pi.cache {
		if (!v.fetchedAt.IsZero() && now.Sub(v.fetchedAt) >= remoteCacheTTL) ||
			(v.fetchedAt.IsZero() && now.Sub(v.lastUsed) >= localCacheTTL) {
			pi.deleteCacheLocked(k)
		}
	}
	for len(pi.cache) >= maxCachedProviders || (pi.cacheBytes+incomingBytes > maxCacheBytes && len(pi.cache) > 0) {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range pi.cache {
			if oldestKey == "" || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
			}
		}
		if oldestKey == "" {
			break
		}
		pi.deleteCacheLocked(oldestKey)
	}
}

func estimateEntriesBytes(entries []string) int64 {
	total := int64(len(entries)) * 16 // Go string header overhead
	for _, s := range entries {
		total += int64(len(s))
	}
	return total
}

func parseRuleProviders(runtimeYAML []byte) (map[string]ProviderSpec, error) {
	if len(bytes.TrimSpace(runtimeYAML)) == 0 {
		return nil, errors.New("当前尚未生成运行配置 config.yaml")
	}
	target := runtimeYAML
	if sliced, ok := compiler.ExtractTopLevelYAML(runtimeYAML, "rule-providers"); ok {
		if len(sliced) == 0 {
			return map[string]ProviderSpec{}, nil
		}
		target = sliced
	}
	var doc struct {
		RuleProviders map[string]ProviderSpec `yaml:"rule-providers"`
	}
	if err := yaml.Unmarshal(target, &doc); err != nil {
		// Retry full document on sliced parse error for maximum compatibility.
		if len(target) != len(runtimeYAML) {
			if fullErr := yaml.Unmarshal(runtimeYAML, &doc); fullErr == nil {
				if doc.RuleProviders == nil {
					return map[string]ProviderSpec{}, nil
				}
				return doc.RuleProviders, nil
			}
		}
		return nil, fmt.Errorf("解析运行配置中的 rule-providers 失败: %w", err)
	}
	if doc.RuleProviders == nil {
		return map[string]ProviderSpec{}, nil
	}
	return doc.RuleProviders, nil
}

func scanTextRulesReader(r io.Reader, visit func(string) bool) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 32*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") || strings.HasPrefix(line, ";") {
			continue
		}
		if !visit(line) {
			return
		}
	}
}

func parseTextRules(raw []byte) []string {
	out := make([]string, 0, 256)
	scanTextRulesReader(bytes.NewReader(raw), func(s string) bool {
		out = append(out, s)
		return true
	})
	return out
}

// scanYAMLRulesReader streams standard Clash/Mihomo `payload:` block lists with constant memory.
// Returns false if the file appears to use flow syntax or yielded zero items so caller can use YAML fallback.
func scanYAMLRulesReader(r io.Reader, visit func(string) bool) bool {
	inPayload := false
	hasPayloadKey := false
	seenAny := false

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 32*1024), 1024*1024)
	for scanner.Scan() {
		rawLine := scanner.Text()
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "payload:") {
			hasPayloadKey = true
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "payload:"))
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return false
			}
			inPayload = true
			continue
		}
		if inPayload && !strings.HasPrefix(rawLine, " ") && !strings.HasPrefix(rawLine, "\t") && !strings.HasPrefix(trimmed, "-") {
			inPayload = false
			continue
		}
		if (inPayload || !hasPayloadKey) && strings.HasPrefix(trimmed, "-") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
			if val == "" {
				continue
			}
			val = stripYAMLInlineValue(val)
			if val != "" {
				seenAny = true
				if !visit(val) {
					return true
				}
			}
		}
	}
	return seenAny
}

func parseYAMLRules(raw []byte) []string {
	entries := make([]string, 0, 256)
	if scanYAMLRulesReader(bytes.NewReader(raw), func(s string) bool {
		entries = append(entries, s)
		return true
	}) {
		return entries
	}
	return parseYAMLRulesFallback(raw)
}

func parseYAMLRulesFallback(raw []byte) []string {
	var obj struct {
		Payload []string `yaml:"payload"`
	}
	if err := yaml.Unmarshal(raw, &obj); err == nil && len(obj.Payload) > 0 {
		return cleanRuleSlice(obj.Payload)
	}
	var list []string
	if err := yaml.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		return cleanRuleSlice(list)
	}
	return parseTextRules(raw)
}

func stripYAMLInlineValue(val string) string {
	if len(val) >= 2 && val[0] == '\'' {
		if end := strings.IndexByte(val[1:], '\''); end >= 0 {
			return strings.TrimSpace(val[1 : 1+end])
		}
	}
	if len(val) >= 2 && val[0] == '"' {
		if end := strings.IndexByte(val[1:], '"'); end >= 0 {
			return strings.TrimSpace(val[1 : 1+end])
		}
	}
	if idx := strings.Index(val, " #"); idx >= 0 {
		val = val[:idx]
	}
	return strings.TrimSpace(val)
}

func cleanRuleSlice(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func normalizeProviderType(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "http"
	}
	return s
}

func normalizeBehavior(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return "classical"
	}
	return s
}

func normalizeFormat(raw, filePath, rawURL string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s != "" {
		return s
	}
	for _, candidate := range []string{filePath, rawURL} {
		lower := strings.ToLower(strings.TrimSpace(candidate))
		switch {
		case strings.HasSuffix(lower, ".mrs"):
			return "mrs"
		case strings.HasSuffix(lower, ".list"), strings.HasSuffix(lower, ".txt"):
			return "text"
		}
	}
	return "yaml"
}
