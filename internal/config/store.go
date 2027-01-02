package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	maxSnapshots         = 10
	maxRuntimeCacheBytes = 256 * 1024
)

// FileStamp captures lightweight file metadata (existence, ModTime, Size) for zero-copy cache validation.
type FileStamp struct {
	Exists  bool
	ModTime time.Time
	Size    int64
}

func statFileStamp(path string) FileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return FileStamp{Exists: false}
	}
	return FileStamp{
		Exists:  true,
		ModTime: info.ModTime(),
		Size:    info.Size(),
	}
}

type Store struct {
	mu             sync.RWMutex
	configDir      string
	stateDir       string
	profilesDir    string
	snapDir        string
	logsDir        string
	readOnly       bool
	dirReadOnly    bool
	configReadOnly bool

	// Write-through in-memory caches validated with lightweight stat(ModTime+Size) checks.
	settingsCached   bool
	settingsStamp    FileStamp
	settingsCache    Settings
	profilesCached   bool
	profilesStamp    FileStamp
	profilesCache    ProfilesState
	overridesCached  bool
	overridesStamp   FileStamp
	overridesCache   Overrides
	profOvCache      map[string]Overrides
	profOvStamps     map[string]FileStamp
	autoSwitchCached bool
	autoSwitchStamp  FileStamp
	autoSwitchCache  AutoSwitchConfig
	homeCached       bool
	homeStamp        FileStamp
	homeCache        HomeGatewayConfig
	webdavCached     bool
	webdavStamp      FileStamp
	webdavCache      WebDAVConfig
	iconsCached      bool
	iconsStamp       FileStamp
	iconsCache       map[string]string
	devicesCached    bool
	devicesStamp     FileStamp
	devicesCache     []DeviceAlias
	runtimeCached    bool
	runtimeStamp     FileStamp
	runtimeCache     []byte
}

func NewStore(configDir string) *Store {
	stateDir := filepath.Join(configDir, "glash")
	return &Store{
		configDir:    configDir,
		stateDir:     stateDir,
		profilesDir:  filepath.Join(stateDir, "profiles"),
		snapDir:      filepath.Join(stateDir, "snapshots"),
		logsDir:      filepath.Join(stateDir, "logs"),
		profOvCache:  map[string]Overrides{},
		profOvStamps: map[string]FileStamp{},
	}
}

func (s *Store) ConfigDir() string       { return s.configDir }
func (s *Store) ConfigFile() string      { return filepath.Join(s.configDir, "config.yaml") }
func (s *Store) StateDir() string        { return s.stateDir }
func (s *Store) LogsDir() string         { return s.logsDir }
func (s *Store) IsReadOnly() bool        { s.mu.RLock(); defer s.mu.RUnlock(); return s.readOnly }
func (s *Store) IsDirReadOnly() bool     { s.mu.RLock(); defer s.mu.RUnlock(); return s.dirReadOnly }
func (s *Store) IsConfigReadOnly() bool  { s.mu.RLock(); defer s.mu.RUnlock(); return s.configReadOnly }

// Init probes writability and creates glash state directories when writable.
func (s *Store) Init() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.configDir, 0o755); err != nil {
		s.dirReadOnly = true
		s.configReadOnly = true
		s.readOnly = true
		return nil
	}

	probeFile := filepath.Join(s.configDir, ".glash-write-probe")
	if err := os.WriteFile(probeFile, []byte("ok"), 0o600); err != nil {
		s.dirReadOnly = true
		s.configReadOnly = true
		s.readOnly = true
		return nil
	}
	_ = os.Remove(probeFile)
	s.dirReadOnly = false

	// Also check if config.yaml itself is mounted read-only as a single file.
	cfgPath := filepath.Join(s.configDir, "config.yaml")
	if info, err := os.Stat(cfgPath); err == nil && !info.IsDir() {
		f, openErr := os.OpenFile(cfgPath, os.O_WRONLY|os.O_APPEND, 0)
		if openErr != nil {
			s.configReadOnly = true
			s.readOnly = true
			return nil
		}
		_ = f.Close()
	}

	s.configReadOnly = false
	s.readOnly = false
	for _, dir := range []string{s.stateDir, s.profilesDir, s.snapDir, s.logsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create state dir %s: %w", dir, err)
		}
	}
	return nil
}

// PurgeMemoryCache drops optional in-memory caches (e.g. cached config.yaml bytes,
// overrides/scripts, and autoswitch score caches) under memory pressure while leaving disk state untouched.
func (s *Store) PurgeMemoryCache() {
	s.mu.Lock()
	s.runtimeCached = false
	s.runtimeCache = nil
	s.overridesCached = false
	s.overridesCache = Overrides{}
	s.autoSwitchCached = false
	s.autoSwitchCache = AutoSwitchConfig{}
	s.profOvCache = map[string]Overrides{}
	s.profOvStamps = map[string]FileStamp{}
	s.mu.Unlock()
}

// InvalidateCache clears cached entries (mainly useful in tests or external file mutation).
func (s *Store) InvalidateCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settingsCached = false
	s.profilesCached = false
	s.overridesCached = false
	s.profOvCache = map[string]Overrides{}
	s.profOvStamps = map[string]FileStamp{}
	s.autoSwitchCached = false
	s.homeCached = false
	s.webdavCached = false
	s.iconsCached = false
	s.devicesCached = false
	s.runtimeCached = false
	s.runtimeCache = nil
}

func (s *Store) HasState() bool {
	_, err := os.Stat(filepath.Join(s.stateDir, "settings.yaml"))
	return err == nil
}

func (s *Store) HasRuntimeConfig() bool {
	info, err := os.Stat(s.ConfigFile())
	return err == nil && !info.IsDir() && info.Size() > 0
}

// LoadOrCreateSessionKey persists a 32-byte HMAC signing key across restarts so browser sessions survive updates.
func (s *Store) LoadOrCreateSessionKey() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.readOnly {
		keyPath := filepath.Join(s.stateDir, ".session-key")
		if raw, err := os.ReadFile(keyPath); err == nil {
			if decoded, decErr := hex.DecodeString(strings.TrimSpace(string(raw))); decErr == nil && len(decoded) == 32 {
				return decoded
			}
		}
		key := make([]byte, 32)
		_, _ = rand.Read(key)
		_ = WriteFileAtomic(keyPath, []byte(hex.EncodeToString(key)+"\n"), 0o600)
		return key
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}

// LoadSettingsSecret returns settings.Secret without deep-cloning 14 slices/maps on every HTTP auth check.
func (s *Store) LoadSettingsSecret() (string, error) {
	path := filepath.Join(s.stateDir, "settings.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.settingsCached && s.settingsStamp == stamp {
		sec := s.settingsCache.Secret
		s.mu.RUnlock()
		return sec, nil
	}
	s.mu.RUnlock()

	st, err := s.LoadSettings()
	if err != nil {
		return "", err
	}
	return st.Secret, nil
}

// LoadSettingsInitialized returns settings.Initialized without deep-cloning Settings slices.
func (s *Store) LoadSettingsInitialized() (bool, error) {
	path := filepath.Join(s.stateDir, "settings.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.settingsCached && s.settingsStamp == stamp {
		init := s.settingsCache.Initialized
		s.mu.RUnlock()
		return init, nil
	}
	s.mu.RUnlock()

	st, err := s.LoadSettings()
	if err != nil {
		return false, err
	}
	return st.Initialized, nil
}

// LoadMCPSettings returns settings.MCP without deep-cloning unrelated Settings slices.
func (s *Store) LoadMCPSettings() (MCPSettings, error) {
	path := filepath.Join(s.stateDir, "settings.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.settingsCached && s.settingsStamp == stamp {
		mcpCfg := s.settingsCache.MCP
		s.mu.RUnlock()
		return mcpCfg, nil
	}
	s.mu.RUnlock()

	st, err := s.LoadSettings()
	if err != nil {
		return DefaultMCPSettings(), err
	}
	return st.MCP, nil
}

func (s *Store) LoadSettings() (Settings, error) {
	path := filepath.Join(s.stateDir, "settings.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.settingsCached && s.settingsStamp == stamp {
		cp := cloneSettings(s.settingsCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.settingsCached && s.settingsStamp == stamp {
		return cloneSettings(s.settingsCache), nil
	}

	out := DefaultSettings()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.settingsCache = cloneSettings(out)
		s.settingsStamp = FileStamp{Exists: false}
		s.settingsCached = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse settings.yaml: %w", err)
	}
	normalizeSettings(&out)
	s.settingsCache = cloneSettings(out)
	s.settingsStamp = statFileStamp(path)
	s.settingsCached = true
	return out, nil
}

func (s *Store) SaveSettings(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	normalizeSettings(&settings)
	path := filepath.Join(s.stateDir, "settings.yaml")
	if err := writeYAMLAtomic(path, settings, 0o600); err != nil {
		return err
	}
	s.settingsCache = cloneSettings(settings)
	s.settingsStamp = statFileStamp(path)
	s.settingsCached = true
	return nil
}

// LoadActiveProfileName returns the active profile's display name without deep-cloning ProfilesState.
func (s *Store) LoadActiveProfileName() string {
	path := filepath.Join(s.stateDir, "profiles.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.profilesCached && s.profilesStamp == stamp {
		activeID := s.profilesCache.ActiveID
		name := ""
		if activeID != "" {
			for i := range s.profilesCache.Items {
				if s.profilesCache.Items[i].ID == activeID {
					name = s.profilesCache.Items[i].Name
					break
				}
			}
		}
		s.mu.RUnlock()
		return name
	}
	s.mu.RUnlock()

	ps, err := s.LoadProfiles()
	if err != nil || ps.ActiveID == "" {
		return ""
	}
	for i := range ps.Items {
		if ps.Items[i].ID == ps.ActiveID {
			return ps.Items[i].Name
		}
	}
	return ""
}

func (s *Store) LoadProfiles() (ProfilesState, error) {
	path := filepath.Join(s.stateDir, "profiles.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.profilesCached && s.profilesStamp == stamp {
		cp := cloneProfilesState(s.profilesCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.profilesCached && s.profilesStamp == stamp {
		return cloneProfilesState(s.profilesCache), nil
	}

	out := ProfilesState{Items: []Profile{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.profilesCache = cloneProfilesState(out)
		s.profilesStamp = FileStamp{Exists: false}
		s.profilesCached = true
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
	s.profilesCache = cloneProfilesState(out)
	s.profilesStamp = statFileStamp(path)
	s.profilesCached = true
	return out, nil
}

func (s *Store) SaveProfiles(state ProfilesState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if state.Items == nil {
		state.Items = []Profile{}
	}
	path := filepath.Join(s.stateDir, "profiles.yaml")
	if err := writeYAMLAtomic(path, state, 0o600); err != nil {
		return err
	}
	s.profilesCache = cloneProfilesState(state)
	s.profilesStamp = statFileStamp(path)
	s.profilesCached = true
	return nil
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

// RemoveProfileYAML removes only the profile's raw YAML file (<id>.yaml),
// leaving per-profile overrides (<id>.overrides.yaml) untouched.
func (s *Store) RemoveProfileYAML(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	path, err := s.ProfileContentPath(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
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
	_ = os.Remove(filepath.Join(s.profilesDir, id+".overrides.yaml"))
	delete(s.profOvCache, id)
	delete(s.profOvStamps, id)
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) LoadOverrides() (Overrides, error) {
	path := filepath.Join(s.stateDir, "overrides.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.overridesCached && s.overridesStamp == stamp {
		cp := CloneOverrides(s.overridesCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.overridesCached && s.overridesStamp == stamp {
		return CloneOverrides(s.overridesCache), nil
	}

	out, err := readOverridesFile(path)
	if err != nil {
		return out, err
	}
	s.overridesCache = CloneOverrides(out)
	s.overridesStamp = statFileStamp(path)
	s.overridesCached = true
	return out, nil
}

func (s *Store) SaveOverrides(overrides Overrides) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	normalizeOverrides(&overrides)
	path := filepath.Join(s.stateDir, "overrides.yaml")
	if err := writeYAMLAtomic(path, overrides, 0o600); err != nil {
		return err
	}
	s.overridesCache = CloneOverrides(overrides)
	s.overridesStamp = statFileStamp(path)
	s.overridesCached = true
	return nil
}

// LoadProfileOverrides reads per-profile isolated overrides stored at glash/profiles/<id>.overrides.yaml.
func (s *Store) LoadProfileOverrides(profileID string) (Overrides, error) {
	if !isSafeID(profileID) {
		return DefaultOverrides(), fmt.Errorf("invalid profile id: %q", profileID)
	}
	path := filepath.Join(s.profilesDir, profileID+".overrides.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if cached, ok := s.profOvCache[profileID]; ok && s.profOvStamps[profileID] == stamp {
		s.mu.RUnlock()
		return CloneOverrides(cached), nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if cached, ok := s.profOvCache[profileID]; ok && s.profOvStamps[profileID] == stamp {
		return CloneOverrides(cached), nil
	}
	out, err := readOverridesFile(path)
	if err != nil {
		return out, err
	}
	s.profOvCache[profileID] = CloneOverrides(out)
	s.profOvStamps[profileID] = statFileStamp(path)
	return out, nil
}

func (s *Store) SaveProfileOverrides(profileID string, overrides Overrides) error {
	if !isSafeID(profileID) {
		return fmt.Errorf("invalid profile id: %q", profileID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	normalizeOverrides(&overrides)
	path := filepath.Join(s.profilesDir, profileID+".overrides.yaml")
	if err := writeYAMLAtomic(path, overrides, 0o600); err != nil {
		return err
	}
	s.profOvCache[profileID] = CloneOverrides(overrides)
	s.profOvStamps[profileID] = statFileStamp(path)
	return nil
}

func (s *Store) LoadProxyIcons() (map[string]string, error) {
	path := filepath.Join(s.stateDir, "proxy-icons.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.iconsCached && s.iconsStamp == stamp {
		cp := cloneStringMap(s.iconsCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.iconsCached && s.iconsStamp == stamp {
		return cloneStringMap(s.iconsCache), nil
	}

	out := map[string]string{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.iconsCache = cloneStringMap(out)
		s.iconsStamp = FileStamp{Exists: false}
		s.iconsCached = true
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
	s.iconsCache = cloneStringMap(out)
	s.iconsStamp = statFileStamp(path)
	s.iconsCached = true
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
	path := filepath.Join(s.stateDir, "proxy-icons.yaml")
	if err := writeYAMLAtomic(path, icons, 0o600); err != nil {
		return err
	}
	s.iconsCache = cloneStringMap(icons)
	s.iconsStamp = statFileStamp(path)
	s.iconsCached = true
	return nil
}

func (s *Store) LoadDevices() ([]DeviceAlias, error) {
	path := filepath.Join(s.stateDir, "devices.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.devicesCached && s.devicesStamp == stamp {
		cp := append([]DeviceAlias{}, s.devicesCache...)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.devicesCached && s.devicesStamp == stamp {
		return append([]DeviceAlias{}, s.devicesCache...), nil
	}

	var out []DeviceAlias
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		out = []DeviceAlias{}
		s.devicesCache = []DeviceAlias{}
		s.devicesStamp = FileStamp{Exists: false}
		s.devicesCached = true
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse devices.yaml: %w", err)
	}
	if out == nil {
		out = []DeviceAlias{}
	}
	s.devicesCache = append([]DeviceAlias{}, out...)
	s.devicesStamp = statFileStamp(path)
	s.devicesCached = true
	return out, nil
}

func (s *Store) SaveDevices(devices []DeviceAlias) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if devices == nil {
		devices = []DeviceAlias{}
	}
	path := filepath.Join(s.stateDir, "devices.yaml")
	if err := writeYAMLAtomic(path, devices, 0o600); err != nil {
		return err
	}
	s.devicesCache = append([]DeviceAlias{}, devices...)
	s.devicesStamp = statFileStamp(path)
	s.devicesCached = true
	return nil
}

func (s *Store) SaveSnapshot(reason string, configBytes []byte) (SnapshotMeta, error) {
	return s.SaveSnapshotWithState(reason, configBytes, nil)
}

func (s *Store) SaveSnapshotWithState(reason string, configBytes []byte, state *SnapshotState) (SnapshotMeta, error) {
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
	if state != nil {
		_ = writeYAMLAtomic(filepath.Join(s.snapDir, id+".state.yaml"), state, 0o600)
	}
	if err := writeYAMLAtomic(filepath.Join(s.snapDir, id+".meta.yaml"), meta, 0o600); err != nil {
		return SnapshotMeta{}, err
	}
	s.pruneSnapshotsLocked()
	return meta, nil
}

// SaveSnapshotFromFileWithState streams srcPath directly into a snapshot file on disk
// without loading a multi-megabyte config.yaml into Go heap.
func (s *Store) SaveSnapshotFromFileWithState(reason, srcPath string, state *SnapshotState) (SnapshotMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return SnapshotMeta{}, errors.New("configuration directory is read-only")
	}

	src, err := os.Open(srcPath)
	if err != nil {
		return SnapshotMeta{}, err
	}
	defer src.Close()

	now := time.Now().UTC()
	id := fmt.Sprintf("%s-%s", now.Format("20060102-150405"), shortRandomHex(3))
	n, err := WriteReaderAtomic(filepath.Join(s.snapDir, id+".yaml"), src, 0o600)
	if err != nil {
		return SnapshotMeta{}, err
	}
	meta := SnapshotMeta{
		ID:        id,
		Reason:    reason,
		CreatedAt: now,
		SizeBytes: n,
	}
	if state != nil {
		_ = writeYAMLAtomic(filepath.Join(s.snapDir, id+".state.yaml"), state, 0o600)
	}
	if err := writeYAMLAtomic(filepath.Join(s.snapDir, id+".meta.yaml"), meta, 0o600); err != nil {
		return SnapshotMeta{}, err
	}
	s.pruneSnapshotsLocked()
	return meta, nil
}

// RestoreRuntimeConfigFromSnapshot streams a saved snapshot directly back onto config.yaml
// without loading the entire YAML file into heap memory.
func (s *Store) RestoreRuntimeConfigFromSnapshot(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if !isSafeID(id) {
		return fmt.Errorf("invalid snapshot id: %q", id)
	}
	src, err := os.Open(filepath.Join(s.snapDir, id+".yaml"))
	if err != nil {
		return err
	}
	defer src.Close()

	if _, err := WriteReaderAtomic(s.ConfigFile(), src, 0o600); err != nil {
		return err
	}
	s.runtimeCache = nil
	s.runtimeCached = false
	return nil
}

func (s *Store) ReadSnapshotState(id string) (*SnapshotState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !isSafeID(id) {
		return nil, fmt.Errorf("invalid snapshot id: %q", id)
	}
	data, err := os.ReadFile(filepath.Join(s.snapDir, id+".state.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st SnapshotState
	if err := yaml.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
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
		_ = os.Remove(filepath.Join(s.snapDir, stale+".state.yaml"))
	}
}

// RuntimeConfigStamp returns a lightweight stat stamp for config.yaml without reading file bytes.
func (s *Store) RuntimeConfigStamp() FileStamp {
	return statFileStamp(s.ConfigFile())
}

func (s *Store) WriteRuntimeConfig(content []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	if err := WriteFileAtomic(s.ConfigFile(), content, 0o600); err != nil {
		return err
	}
	// Avoid pinning multi-megabyte subscriptions permanently in Go heap; OS page cache handles hot reads.
	if len(content) <= maxRuntimeCacheBytes {
		cp := make([]byte, len(content))
		copy(cp, content)
		s.runtimeCache = cp
		s.runtimeStamp = statFileStamp(s.ConfigFile())
		s.runtimeCached = true
	} else {
		s.runtimeCache = nil
		s.runtimeCached = false
	}
	return nil
}

func (s *Store) ReadRuntimeConfig() ([]byte, error) {
	stamp := statFileStamp(s.ConfigFile())
	if !stamp.Exists {
		return nil, os.ErrNotExist
	}
	if stamp.Size > maxRuntimeCacheBytes {
		return os.ReadFile(s.ConfigFile())
	}

	s.mu.RLock()
	if s.runtimeCached && s.runtimeStamp == stamp {
		cp := make([]byte, len(s.runtimeCache))
		copy(cp, s.runtimeCache)
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(s.ConfigFile())
	if !stamp.Exists {
		return nil, os.ErrNotExist
	}
	if stamp.Size > maxRuntimeCacheBytes {
		s.runtimeCache = nil
		s.runtimeCached = false
		return os.ReadFile(s.ConfigFile())
	}
	if s.runtimeCached && s.runtimeStamp == stamp {
		cp := make([]byte, len(s.runtimeCache))
		copy(cp, s.runtimeCache)
		return cp, nil
	}
	data, err := os.ReadFile(s.ConfigFile())
	if err != nil {
		return nil, err
	}
	if len(data) <= maxRuntimeCacheBytes {
		cp := make([]byte, len(data))
		copy(cp, data)
		s.runtimeCache = cp
		s.runtimeStamp = statFileStamp(s.ConfigFile())
		s.runtimeCached = true
	} else {
		s.runtimeCache = nil
		s.runtimeCached = false
	}
	return data, nil
}

func readOverridesFile(path string) (Overrides, error) {
	out := DefaultOverrides()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	normalizeOverrides(&out)
	return out, nil
}

func normalizeOverrides(out *Overrides) {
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
	if out.GroupMemberAdds == nil {
		out.GroupMemberAdds = map[string][]string{}
	}
	if out.GroupMemberRemovals == nil {
		out.GroupMemberRemovals = map[string][]string{}
	}
	if out.Chains == nil {
		out.Chains = []ProxyChain{}
	} else {
		for i := range out.Chains {
			if out.Chains[i].AddToGroups == nil {
				out.Chains[i].AddToGroups = []string{}
			}
		}
	}
}

func normalizeSettings(out *Settings) {
	if out.General.CloseConnectionsOnModeSwitch == nil {
		out.General.CloseConnectionsOnModeSwitch = BoolPtr(true)
	}
	if out.DNS.NameserverPolicy == nil {
		out.DNS.NameserverPolicy = map[string]string{}
	}
	if out.DNS.FakeIPFilter == nil {
		out.DNS.FakeIPFilter = []string{}
	}
	if out.DNS.DefaultNameserver == nil {
		out.DNS.DefaultNameserver = []string{}
	}
	if out.DNS.Nameserver == nil {
		out.DNS.Nameserver = []string{}
	}
	if out.DNS.Fallback == nil {
		out.DNS.Fallback = []string{}
	}
	if out.DNS.ProxyServerNameserver == nil {
		out.DNS.ProxyServerNameserver = []string{}
	}
	if out.DNS.FallbackFilterIPCIDR == nil {
		out.DNS.FallbackFilterIPCIDR = []string{}
	}
	if out.TUN.RouteExcludeAddress == nil {
		out.TUN.RouteExcludeAddress = []string{}
	}
	if out.TUN.ExcludeInterface == nil {
		out.TUN.ExcludeInterface = []string{}
	}
	if out.Sniffer.SkipDomain == nil {
		out.Sniffer.SkipDomain = []string{}
	}
	if out.Notify.Channels == nil {
		out.Notify.Channels = []NotifyChannel{}
	}
	if out.Authentication == nil {
		out.Authentication = []string{}
	}
	if out.RemoteBackends == nil {
		out.RemoteBackends = []RemoteBackend{}
	}
	switch out.MCP.AccessMode {
	case MCPAccessReadOnly, MCPAccessStandard, MCPAccessFull:
	default:
		out.MCP.AccessMode = MCPAccessStandard
	}
	out.MCP.Token = strings.TrimSpace(out.MCP.Token)
}

func cloneSettings(src Settings) Settings {
	out := src
	if src.General.AllowLAN != nil {
		v := *src.General.AllowLAN
		out.General.AllowLAN = &v
	}
	if src.General.IPv6 != nil {
		v := *src.General.IPv6
		out.General.IPv6 = &v
	}
	if src.General.CloseConnectionsOnModeSwitch != nil {
		v := *src.General.CloseConnectionsOnModeSwitch
		out.General.CloseConnectionsOnModeSwitch = &v
	}
	out.Authentication = append([]string{}, src.Authentication...)
	out.RemoteBackends = append([]RemoteBackend{}, src.RemoteBackends...)
	out.DNS.FakeIPFilter = append([]string{}, src.DNS.FakeIPFilter...)
	out.DNS.DefaultNameserver = append([]string{}, src.DNS.DefaultNameserver...)
	out.DNS.Nameserver = append([]string{}, src.DNS.Nameserver...)
	out.DNS.Fallback = append([]string{}, src.DNS.Fallback...)
	out.DNS.ProxyServerNameserver = append([]string{}, src.DNS.ProxyServerNameserver...)
	out.DNS.FallbackFilterIPCIDR = append([]string{}, src.DNS.FallbackFilterIPCIDR...)
	out.DNS.NameserverPolicy = cloneStringMap(src.DNS.NameserverPolicy)
	out.TUN.RouteExcludeAddress = append([]string{}, src.TUN.RouteExcludeAddress...)
	out.TUN.ExcludeInterface = append([]string{}, src.TUN.ExcludeInterface...)
	out.Sniffer.SkipDomain = append([]string{}, src.Sniffer.SkipDomain...)
	out.Notify.Channels = append([]NotifyChannel{}, src.Notify.Channels...)
	normalizeSettings(&out)
	return out
}

func cloneProfilesState(src ProfilesState) ProfilesState {
	items := make([]Profile, len(src.Items))
	for i, item := range src.Items {
		cp := item
		if item.UserInfo != nil {
			ui := *item.UserInfo
			cp.UserInfo = &ui
		}
		if len(item.SourceIDs) > 0 {
			cp.SourceIDs = append([]string{}, item.SourceIDs...)
		}
		items[i] = cp
	}
	return ProfilesState{
		ActiveID: src.ActiveID,
		Items:    items,
	}
}

func CloneOverrides(src Overrides) Overrides {
	out := Overrides{
		PrependRules:        append([]CustomRule{}, src.PrependRules...),
		RuleSets:            append([]RuleSetBinding{}, src.RuleSets...),
		YAMLOverride:        src.YAMLOverride,
		ExtraYAMLOverrides:  append([]string{}, src.ExtraYAMLOverrides...),
		ScriptEnabled:       src.ScriptEnabled,
		Script:              src.Script,
		ExtraScripts:        append([]string{}, src.ExtraScripts...),
		ProxyPatches:        cloneStringMap(src.ProxyPatches),
		DeletedProxies:      append([]string{}, src.DeletedProxies...),
		GroupPatches:        cloneStringMap(src.GroupPatches),
		DeletedGroups:       append([]string{}, src.DeletedGroups...),
		GroupMemberAdds:     cloneStringSliceMap(src.GroupMemberAdds),
		GroupMemberRemovals: cloneStringSliceMap(src.GroupMemberRemovals),
		Chains:              CloneProxyChains(src.Chains),
	}
	normalizeOverrides(&out)
	return out
}

func cloneStringSliceMap(src map[string][]string) map[string][]string {
	out := make(map[string][]string, len(src))
	for k, v := range src {
		out[k] = append([]string{}, v...)
	}
	return out
}

func cloneStringMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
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
		if errors.Is(err, syscall.EBUSY) || errors.Is(err, syscall.EXDEV) {
			// Fallback for Docker single-file bind mounts where rename over a mount point returns EBUSY/EXDEV.
			if writeErr := writeInPlace(path, content, perm); writeErr != nil {
				return writeErr
			}
			return nil
		}
		return err
	}
	cleanup = false
	return nil
}

func writeInPlace(path string, content []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// WriteReaderAtomic streams data from r to a temporary file and atomically replaces path,
// falling back to in-place streaming copy on EBUSY/EXDEV (e.g. Docker bind-mounted files).
func WriteReaderAtomic(path string, r io.Reader, perm os.FileMode) (int64, error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".glash-tmp-*")
	if err != nil {
		return 0, err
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
		return 0, err
	}
	n, err := io.Copy(tmp, r)
	if err != nil {
		_ = tmp.Close()
		return n, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return n, err
	}
	if err := tmp.Close(); err != nil {
		return n, err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		if errors.Is(err, syscall.EBUSY) || errors.Is(err, syscall.EXDEV) {
			src, openErr := os.Open(tmpPath)
			if openErr != nil {
				return n, err
			}
			defer src.Close()
			dst, dstErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
			if dstErr != nil {
				return n, dstErr
			}
			copied, cpErr := io.Copy(dst, src)
			if cpErr != nil {
				_ = dst.Close()
				return copied, cpErr
			}
			if syncErr := dst.Sync(); syncErr != nil {
				_ = dst.Close()
				return copied, syncErr
			}
			return copied, dst.Close()
		}
		return n, err
	}
	cleanup = false
	return n, nil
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
