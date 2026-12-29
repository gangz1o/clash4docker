package plugins

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/gangz1o/clash4docker/internal/config"
	"gopkg.in/yaml.v3"
)

var (
	pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}$`)
	repoIDPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,48}$`)
)

func ValidatePluginID(id string) error {
	if !pluginIDPattern.MatchString(id) {
		return fmt.Errorf("插件 ID %q 格式无效（仅允许 2-49 位小写字母、数字和短横线）", id)
	}
	return nil
}

func ValidateRepoID(id string) error {
	if !repoIDPattern.MatchString(id) {
		return fmt.Errorf("仓库 ID %q 格式无效", id)
	}
	return nil
}

func ValidateManifest(m Manifest) error {
	if err := ValidatePluginID(m.ID); err != nil {
		return err
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("插件清单缺少 name")
	}
	if strings.TrimSpace(m.Version) == "" {
		return errors.New("插件清单缺少 version")
	}
	if strings.TrimSpace(m.Author) == "" {
		return errors.New("插件清单缺少 author")
	}
	if len(m.Capabilities) == 0 {
		return errors.New("插件清单必须至少声明一项 capabilities")
	}
	for _, capName := range m.Capabilities {
		if !IsValidCapability(capName) {
			return fmt.Errorf("未知插件能力标识: %s", capName)
		}
	}
	for _, perm := range m.Permissions {
		if !IsValidPermission(perm) {
			return fmt.Errorf("未知插件权限标识: %s", perm)
		}
	}
	seenKeys := map[string]bool{}
	for _, f := range m.ConfigSchema {
		if strings.TrimSpace(f.Key) == "" {
			return errors.New("configSchema 字段缺少 key")
		}
		if seenKeys[f.Key] {
			return fmt.Errorf("configSchema 存在重复字段 key: %s", f.Key)
		}
		seenKeys[f.Key] = true
	}
	return nil
}

func DefaultRepos() []RepoConfig {
	return []RepoConfig{
		{
			ID:          DefaultOfficialRepoID,
			Name:        DefaultOfficialRepoName,
			URL:         DefaultOfficialRepoURL,
			Branch:      DefaultOfficialRepoBranch,
			Trust:       TrustOfficial,
			Enabled:     true,
			Description: "Glash 官方精选插件仓库，所有插件均经 CI 校验与 SHA256 哈希签名",
			Author:      "gangz1o",
			AuthorURL:   "https://github.com/gangz1o",
		},
	}
}

func defaultStatsURL() string {
	if env := strings.TrimRight(strings.TrimSpace(os.Getenv("GLASH_PLUGIN_STATS_URL")), "/"); env != "" {
		return env
	}
	return DefaultPluginStatsURL
}

func DefaultState() PluginState {
	t := true
	return PluginState{
		Repos:            DefaultRepos(),
		StatsURL:         defaultStatsURL(),
		TelemetryEnabled: &t,
		Installed:        []InstalledPlugin{},
	}
}

type Store struct {
	mu           sync.RWMutex
	rootDir      string
	installedDir string
	kvDir        string
	logsDir      string
	cacheDir     string
	readOnly     bool
}

func NewStore(stateDir string, readOnly bool) *Store {
	root := ""
	if stateDir != "" {
		root = filepath.Join(stateDir, "plugins")
	}
	s := &Store{
		rootDir:      root,
		installedDir: filepath.Join(root, "installed"),
		kvDir:        filepath.Join(root, "kv"),
		logsDir:      filepath.Join(root, "logs"),
		cacheDir:     filepath.Join(root, "cache"),
		readOnly:     readOnly || stateDir == "",
	}
	if !s.readOnly {
		for _, d := range []string{s.rootDir, s.installedDir, s.kvDir, s.logsDir, s.cacheDir} {
			_ = os.MkdirAll(d, 0o755)
		}
	}
	return s
}

func (s *Store) IsReadOnly() bool { return s.readOnly }
func (s *Store) CacheDir() string { return s.cacheDir }

func (s *Store) stateFile() string {
	return filepath.Join(s.rootDir, "state.yaml")
}

func (s *Store) LoadState() (PluginState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.rootDir == "" {
		return DefaultState(), nil
	}
	raw, err := os.ReadFile(s.stateFile())
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultState(), nil
		}
		return DefaultState(), err
	}
	var st PluginState
	if err := yaml.Unmarshal(raw, &st); err != nil {
		return DefaultState(), err
	}
	st = normalizeState(st)
	return st, nil
}

func (s *Store) SaveState(st PluginState) error {
	if s.readOnly {
		return errors.New("只读模式下无法修改插件状态")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	st = normalizeState(st)
	data, err := yaml.Marshal(st)
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(s.stateFile(), data, 0o600)
}

func normalizeState(st PluginState) PluginState {
	hasOfficial := false
	cleanedRepos := make([]RepoConfig, 0, len(st.Repos)+1)
	seenRepo := map[string]bool{}
	for _, r := range st.Repos {
		r.ID = strings.TrimSpace(r.ID)
		r.URL = strings.TrimRight(strings.TrimSpace(r.URL), "/")
		r.Branch = strings.TrimSpace(r.Branch)
		if r.Branch == "" {
			r.Branch = "main"
		}
		if r.ID == "" || r.URL == "" || seenRepo[r.ID] {
			continue
		}
		if r.ID == DefaultOfficialRepoID {
			r.Trust = TrustOfficial
			hasOfficial = true
		} else if r.Trust != TrustAlliance && r.Trust != TrustCustom {
			r.Trust = TrustCustom
		}
		seenRepo[r.ID] = true
		cleanedRepos = append(cleanedRepos, r)
	}
	if !hasOfficial {
		cleanedRepos = append(DefaultRepos(), cleanedRepos...)
	}
	st.Repos = cleanedRepos
	if st.Installed == nil {
		st.Installed = []InstalledPlugin{}
	}
	sort.SliceStable(st.Installed, func(i, j int) bool {
		if st.Installed[i].Order != st.Installed[j].Order {
			return st.Installed[i].Order < st.Installed[j].Order
		}
		return st.Installed[i].ID < st.Installed[j].ID
	})
	for i := range st.Installed {
		st.Installed[i].Order = i
	}
	st.StatsURL = strings.TrimRight(strings.TrimSpace(st.StatsURL), "/")
	if st.StatsURL == "" {
		st.StatsURL = defaultStatsURL()
	}
	if st.TelemetryEnabled == nil {
		t := true
		st.TelemetryEnabled = &t
	}
	return st
}

func (s *Store) pluginDir(id string) (string, error) {
	if err := ValidatePluginID(id); err != nil {
		return "", err
	}
	return filepath.Join(s.installedDir, id), nil
}

// WritePluginBundle writes validated plugin files atomically into installed/<id>/
// and removes stale files from previous versions.
func (s *Store) WritePluginBundle(id string, files map[string][]byte) error {
	if s.readOnly {
		return errors.New("只读模式下无法写入插件文件")
	}
	dir, err := s.pluginDir(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	allowed := map[string]bool{}
	for name, content := range files {
		clean := filepath.Base(name)
		if clean == "" || clean == "." || clean == ".." || clean != name || strings.ContainsAny(name, `/\`) {
			return fmt.Errorf("非法的插件文件名: %q", name)
		}
		allowed[clean] = true
		if err := config.WriteFileAtomic(filepath.Join(dir, clean), content, 0o600); err != nil {
			return err
		}
	}
	// Remove files no longer present in the new version.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, entry := range entries {
			if !allowed[entry.Name()] {
				_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
			}
		}
	}
	return nil
}

func (s *Store) ReadPluginFile(id, name string) ([]byte, error) {
	dir, err := s.pluginDir(id)
	if err != nil {
		return nil, err
	}
	clean := filepath.Base(name)
	if clean == "" || clean == "." || clean == ".." || clean != name || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("非法的插件文件名: %q", name)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return os.ReadFile(filepath.Join(dir, clean))
}

func (s *Store) HasPluginFile(id, name string) bool {
	dir, err := s.pluginDir(id)
	if err != nil {
		return false
	}
	clean := filepath.Base(name)
	if clean == "" || clean != name {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, err := os.Stat(filepath.Join(dir, clean))
	return err == nil && !info.IsDir()
}

func (s *Store) DeletePluginData(id string) error {
	if s.readOnly {
		return errors.New("只读模式下无法删除插件文件")
	}
	dir, err := s.pluginDir(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.RemoveAll(dir)
	_ = os.Remove(filepath.Join(s.kvDir, id+".json"))
	_ = os.Remove(filepath.Join(s.logsDir, id+".jsonl"))
	return nil
}

func (s *Store) LoadKV(id string) (map[string]any, error) {
	if err := ValidatePluginID(id); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.rootDir == "" {
		return map[string]any{}, nil
	}
	raw, err := os.ReadFile(filepath.Join(s.kvDir, id+".json"))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}, nil
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func (s *Store) SaveKV(id string, data map[string]any) error {
	if s.readOnly {
		return errors.New("只读模式下无法写入插件存储")
	}
	if err := ValidatePluginID(id); err != nil {
		return err
	}
	if data == nil {
		data = map[string]any{}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if len(encoded) > MaxKVBytes {
		return fmt.Errorf("插件存储配额已超限（最大 %d KB）", MaxKVBytes/1024)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return config.WriteFileAtomic(filepath.Join(s.kvDir, id+".json"), encoded, 0o600)
}

func (s *Store) AppendLogs(id string, entries []LogEntry) error {
	if s.readOnly || len(entries) == 0 {
		return nil
	}
	if err := ValidatePluginID(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.logsDir, id+".jsonl")
	existing := readLogFileLocked(path)
	for _, e := range entries {
		if len(e.Message) > MaxLogLineBytes {
			e.Message = e.Message[:MaxLogLineBytes] + "...(truncated)"
		}
		existing = append(existing, e)
	}
	if len(existing) > MaxLogEntries {
		existing = existing[len(existing)-MaxLogEntries:]
	}
	var buf bytes.Buffer
	for _, e := range existing {
		if b, err := json.Marshal(e); err == nil {
			buf.Write(b)
			buf.WriteByte('\n')
		}
	}
	return config.WriteFileAtomic(path, buf.Bytes(), 0o600)
}

func (s *Store) LoadLogs(id string, limit int) ([]LogEntry, error) {
	if err := ValidatePluginID(id); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxLogEntries {
		limit = MaxLogEntries
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.rootDir == "" {
		return []LogEntry{}, nil
	}
	all := readLogFileLocked(filepath.Join(s.logsDir, id+".jsonl"))
	if len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

func (s *Store) ClearLogs(id string) error {
	if s.readOnly {
		return errors.New("只读模式下无法清空插件日志")
	}
	if err := ValidatePluginID(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := os.Remove(filepath.Join(s.logsDir, id+".jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func readLogFileLocked(path string) []LogEntry {
	f, err := os.Open(path)
	if err != nil {
		return []LogEntry{}
	}
	defer f.Close()
	out := make([]LogEntry, 0, 32)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 4096), 64*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var e LogEntry
		if json.Unmarshal(line, &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

// ComputeBundleSHA256 computes a deterministic SHA256 digest over plugin.json + main.js
// matching the CI script in glash-plugins.
func ComputeBundleSHA256(manifestRaw, mainJS []byte) string {
	h := sha256.New()
	h.Write([]byte("plugin.json\n"))
	h.Write(manifestRaw)
	h.Write([]byte("\nmain.js\n"))
	h.Write(mainJS)
	return hex.EncodeToString(h.Sum(nil))
}
