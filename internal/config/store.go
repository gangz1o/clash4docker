package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

const maxSnapshots = 10

type Store struct {
	mu          sync.RWMutex
	configDir   string
	stateDir    string
	profilesDir string
	snapDir     string
	logsDir     string
	readOnly    bool
}

func NewStore(configDir string) *Store {
	stateDir := filepath.Join(configDir, "glash")
	return &Store{
		configDir:   configDir,
		stateDir:    stateDir,
		profilesDir: filepath.Join(stateDir, "profiles"),
		snapDir:     filepath.Join(stateDir, "snapshots"),
		logsDir:     filepath.Join(stateDir, "logs"),
	}
}

func (s *Store) ConfigDir() string  { return s.configDir }
func (s *Store) ConfigFile() string { return filepath.Join(s.configDir, "config.yaml") }
func (s *Store) StateDir() string   { return s.stateDir }
func (s *Store) LogsDir() string    { return s.logsDir }
func (s *Store) IsReadOnly() bool   { s.mu.RLock(); defer s.mu.RUnlock(); return s.readOnly }

// Init probes writability and creates glash state directories when writable.
func (s *Store) Init() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.configDir, 0o755); err != nil {
		s.readOnly = true
		return nil
	}

	probeFile := filepath.Join(s.configDir, ".glash-write-probe")
	if err := os.WriteFile(probeFile, []byte("ok"), 0o600); err != nil {
		s.readOnly = true
		return nil
	}
	_ = os.Remove(probeFile)

	// Also check if config.yaml itself is mounted read-only as a single file.
	cfgPath := filepath.Join(s.configDir, "config.yaml")
	if info, err := os.Stat(cfgPath); err == nil && !info.IsDir() {
		f, openErr := os.OpenFile(cfgPath, os.O_WRONLY|os.O_APPEND, 0)
		if openErr != nil {
			s.readOnly = true
			return nil
		}
		_ = f.Close()
	}

	s.readOnly = false
	for _, dir := range []string{s.stateDir, s.profilesDir, s.snapDir, s.logsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create state dir %s: %w", dir, err)
		}
	}
	return nil
}

func (s *Store) HasState() bool {
	_, err := os.Stat(filepath.Join(s.stateDir, "settings.yaml"))
	return err == nil
}

func (s *Store) HasRuntimeConfig() bool {
	info, err := os.Stat(s.ConfigFile())
	return err == nil && !info.IsDir() && info.Size() > 0
}

func (s *Store) LoadSettings() (Settings, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := DefaultSettings()
	path := filepath.Join(s.stateDir, "settings.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse settings.yaml: %w", err)
	}
	if out.DNS.NameserverPolicy == nil {
		out.DNS.NameserverPolicy = map[string]string{}
	}
	if out.Authentication == nil {
		out.Authentication = []string{}
	}
	if out.RemoteBackends == nil {
		out.RemoteBackends = []RemoteBackend{}
	}
	return out, nil
}

func (s *Store) SaveSettings(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	return writeYAMLAtomic(filepath.Join(s.stateDir, "settings.yaml"), settings, 0o600)
}

func (s *Store) LoadProfiles() (ProfilesState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := ProfilesState{Items: []Profile{}}
	path := filepath.Join(s.stateDir, "profiles.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse profiles.yaml: %w", err)
	}
	if out.Items == nil {
		out.Items = []Profile{}
	}
	return out, nil
}

func (s *Store) SaveProfiles(state ProfilesState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	return writeYAMLAtomic(filepath.Join(s.stateDir, "profiles.yaml"), state, 0o600)
}

func (s *Store) ProfileContentPath(id string) (string, error) {
	if !isSafeID(id) {
		return "", fmt.Errorf("invalid profile id: %q", id)
	}
	return filepath.Join(s.profilesDir, id+".yaml"), nil
}

func (s *Store) ReadProfileContent(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	path, err := s.ProfileContentPath(id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (s *Store) WriteProfileContent(id string, content []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	path, err := s.ProfileContentPath(id)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, content, 0o600)
}

func (s *Store) DeleteProfileContent(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	path, err := s.ProfileContentPath(id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) LoadOverrides() (Overrides, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := DefaultOverrides()
	path := filepath.Join(s.stateDir, "overrides.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse overrides.yaml: %w", err)
	}
	if out.PrependRules == nil {
		out.PrependRules = []CustomRule{}
	}
	if out.RuleSets == nil {
		out.RuleSets = []RuleSetBinding{}
	}
	if out.ProxyPatches == nil {
		out.ProxyPatches = map[string]string{}
	}
	if out.DeletedProxies == nil {
		out.DeletedProxies = []string{}
	}
	if out.GroupPatches == nil {
		out.GroupPatches = map[string]string{}
	}
	if out.DeletedGroups == nil {
		out.DeletedGroups = []string{}
	}
	return out, nil
}

func (s *Store) SaveOverrides(overrides Overrides) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	return writeYAMLAtomic(filepath.Join(s.stateDir, "overrides.yaml"), overrides, 0o600)
}

func (s *Store) LoadProxyIcons() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := map[string]string{}
	path := filepath.Join(s.stateDir, "proxy-icons.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return map[string]string{}, fmt.Errorf("parse proxy-icons.yaml: %w", err)
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

func (s *Store) SaveProxyIcons(icons map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if icons == nil {
		icons = map[string]string{}
	}
	return writeYAMLAtomic(filepath.Join(s.stateDir, "proxy-icons.yaml"), icons, 0o600)
}

func (s *Store) SaveSnapshot(reason string, configBytes []byte) (SnapshotMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return SnapshotMeta{}, errors.New("configuration directory is read-only")
	}

	now := time.Now().UTC()
	id := fmt.Sprintf("%s-%s", now.Format("20060102-150405"), shortRandomHex(3))
	meta := SnapshotMeta{
		ID:        id,
		Reason:    reason,
		CreatedAt: now,
		SizeBytes: int64(len(configBytes)),
	}
	if err := WriteFileAtomic(filepath.Join(s.snapDir, id+".yaml"), configBytes, 0o600); err != nil {
		return SnapshotMeta{}, err
	}
	if err := writeYAMLAtomic(filepath.Join(s.snapDir, id+".meta.yaml"), meta, 0o600); err != nil {
		return SnapshotMeta{}, err
	}
	s.pruneSnapshotsLocked()
	return meta, nil
}

func (s *Store) ListSnapshots() ([]SnapshotMeta, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.snapDir)
	if errors.Is(err, os.ErrNotExist) {
		return []SnapshotMeta{}, nil
	}
	if err != nil {
		return nil, err
	}

	items := make([]SnapshotMeta, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".meta.yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.snapDir, entry.Name()))
		if err != nil {
			continue
		}
		var meta SnapshotMeta
		if err := yaml.Unmarshal(data, &meta); err == nil && meta.ID != "" {
			items = append(items, meta)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
}

func (s *Store) ReadSnapshot(id string) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !isSafeID(id) {
		return nil, fmt.Errorf("invalid snapshot id: %q", id)
	}
	return os.ReadFile(filepath.Join(s.snapDir, id+".yaml"))
}

func (s *Store) pruneSnapshotsLocked() {
	entries, err := os.ReadDir(s.snapDir)
	if err != nil {
		return
	}
	var ids []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".meta.yaml") {
			ids = append(ids, strings.TrimSuffix(entry.Name(), ".meta.yaml"))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	if len(ids) <= maxSnapshots {
		return
	}
	for _, stale := range ids[maxSnapshots:] {
		_ = os.Remove(filepath.Join(s.snapDir, stale+".yaml"))
		_ = os.Remove(filepath.Join(s.snapDir, stale+".meta.yaml"))
	}
}

func (s *Store) WriteRuntimeConfig(content []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	return WriteFileAtomic(s.ConfigFile(), content, 0o600)
}

func (s *Store) ReadRuntimeConfig() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return os.ReadFile(s.ConfigFile())
}

func WriteFileAtomic(path string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".glash-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeYAMLAtomic(path string, value any, perm os.FileMode) error {
	data, err := yaml.Marshal(value)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, data, perm)
}

func NewID(prefix string) string {
	return prefix + "-" + shortRandomHex(6)
}

func shortRandomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func isSafeID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}
