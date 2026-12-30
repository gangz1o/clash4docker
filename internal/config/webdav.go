package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type WebDAVProxyMode string

const (
	WebDAVProxyAuto   WebDAVProxyMode = "auto"
	WebDAVProxyDirect WebDAVProxyMode = "direct"
	WebDAVProxyLocal  WebDAVProxyMode = "local"
)

// WebDAVSyncScope controls which config modules participate in cross-platform sync.
// Portable assets default to true; host-specific settings (ports/TUN/home/secret) default to false.
type WebDAVSyncScope struct {
	Profiles        bool `yaml:"profiles" json:"profiles"`
	Overrides       bool `yaml:"overrides" json:"overrides"`
	AutoSwitch      bool `yaml:"auto_switch" json:"autoSwitch"`
	ProxyIcons      bool `yaml:"proxy_icons" json:"proxyIcons"`
	Plugins         bool `yaml:"plugins" json:"plugins"`
	DNSAndSniffer   bool `yaml:"dns_and_sniffer" json:"dnsAndSniffer"`
	Notify          bool `yaml:"notify" json:"notify"`
	GeneralAndPorts bool `yaml:"general_and_ports" json:"generalAndPorts"`
	TUNAndHome      bool `yaml:"tun_and_home" json:"tunAndHome"`
	SecurityAndMCP  bool `yaml:"security_and_mcp" json:"securityAndMcp"`
}

func (s WebDAVSyncScope) Any() bool {
	return s.Profiles ||
		s.Overrides ||
		s.AutoSwitch ||
		s.ProxyIcons ||
		s.Plugins ||
		s.DNSAndSniffer ||
		s.Notify ||
		s.GeneralAndPorts ||
		s.TUNAndHome ||
		s.SecurityAndMCP
}

func (s WebDAVSyncScope) AffectsMihomoRuntime() bool {
	return s.Profiles ||
		s.Overrides ||
		s.Plugins ||
		s.DNSAndSniffer ||
		s.GeneralAndPorts ||
		s.TUNAndHome
}

// WebDAVSyncState persists the local sync cursor and last operation telemetry across restarts.
type WebDAVSyncState struct {
	LastSyncAt          time.Time `yaml:"last_sync_at,omitempty" json:"lastSyncAt,omitzero"`
	LastSyncDirection   string    `yaml:"last_sync_direction,omitempty" json:"lastSyncDirection,omitempty"`
	LastSyncError       string    `yaml:"last_sync_error,omitempty" json:"lastSyncError,omitempty"`
	LastSyncedHash      string    `yaml:"last_synced_hash,omitempty" json:"lastSyncedHash,omitempty"`
	LastSyncedRevision  int64     `yaml:"last_synced_revision,omitempty" json:"lastSyncedRevision,omitempty"`
	LastRemoteDevice    string    `yaml:"last_remote_device,omitempty" json:"lastRemoteDevice,omitempty"`
	LastRemoteUpdatedAt time.Time `yaml:"last_remote_updated_at,omitempty" json:"lastRemoteUpdatedAt,omitzero"`
	LastBackupAt        time.Time `yaml:"last_backup_at,omitempty" json:"lastBackupAt,omitzero"`
	LastBackupFile      string    `yaml:"last_backup_file,omitempty" json:"lastBackupFile,omitempty"`
	LastBackupError     string    `yaml:"last_backup_error,omitempty" json:"lastBackupError,omitempty"`
}

type WebDAVConfig struct {
	Enabled            bool            `yaml:"enabled" json:"enabled"`
	URL                string          `yaml:"url,omitempty" json:"url"`
	Username           string          `yaml:"username,omitempty" json:"username"`
	Password           string          `yaml:"password,omitempty" json:"password"`
	RemoteDir          string          `yaml:"remote_dir,omitempty" json:"remoteDir"`
	DeviceName         string          `yaml:"device_name,omitempty" json:"deviceName"`
	ProxyMode          WebDAVProxyMode `yaml:"proxy_mode,omitempty" json:"proxyMode"`
	InsecureSkipVerify bool            `yaml:"insecure_skip_verify,omitempty" json:"insecureSkipVerify"`
	EncryptionEnabled  bool            `yaml:"encryption_enabled" json:"encryptionEnabled"`
	EncryptionPass     string          `yaml:"encryption_pass,omitempty" json:"encryptionPass"`
	Scope              WebDAVSyncScope `yaml:"scope" json:"scope"`
	AutoSyncCron       string          `yaml:"auto_sync_cron,omitempty" json:"autoSyncCron"`
	AutoPushOnChange   bool            `yaml:"auto_push_on_change" json:"autoPushOnChange"`
	AutoPushDebounce   int             `yaml:"auto_push_debounce,omitempty" json:"autoPushDebounce"`
	AutoBackupCron     string          `yaml:"auto_backup_cron,omitempty" json:"autoBackupCron"`
	MaxBackups         int             `yaml:"max_backups,omitempty" json:"maxBackups"`
	State              WebDAVSyncState `yaml:"state,omitempty" json:"state"`
}

func DefaultWebDAVSyncScope() WebDAVSyncScope {
	return WebDAVSyncScope{
		Profiles:        true,
		Overrides:       true,
		AutoSwitch:      true,
		ProxyIcons:      true,
		Plugins:         true,
		DNSAndSniffer:   false,
		Notify:          false,
		GeneralAndPorts: false,
		TUNAndHome:      false,
		SecurityAndMCP:  false,
	}
}

func DefaultDeviceName() string {
	if host, err := os.Hostname(); err == nil {
		host = strings.TrimSpace(host)
		if host != "" && host != "localhost" {
			return host
		}
	}
	return fmt.Sprintf("glash-%s-%s", runtime.GOOS, runtime.GOARCH)
}

func DefaultWebDAVConfig() WebDAVConfig {
	return WebDAVConfig{
		Enabled:          false,
		RemoteDir:        "/glash",
		DeviceName:       DefaultDeviceName(),
		ProxyMode:        WebDAVProxyAuto,
		Scope:            DefaultWebDAVSyncScope(),
		AutoPushDebounce: 20,
		MaxBackups:       10,
	}
}

func NormalizeWebDAVConfig(cfg *WebDAVConfig) {
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.RemoteDir = strings.TrimSpace(cfg.RemoteDir)
	if cfg.RemoteDir == "" {
		cfg.RemoteDir = "/glash"
	} else if !strings.HasPrefix(cfg.RemoteDir, "/") {
		cfg.RemoteDir = "/" + cfg.RemoteDir
	}
	cfg.DeviceName = strings.TrimSpace(cfg.DeviceName)
	if cfg.DeviceName == "" {
		cfg.DeviceName = DefaultDeviceName()
	}
	switch cfg.ProxyMode {
	case WebDAVProxyAuto, WebDAVProxyDirect, WebDAVProxyLocal:
	default:
		cfg.ProxyMode = WebDAVProxyAuto
	}
	cfg.AutoSyncCron = strings.TrimSpace(cfg.AutoSyncCron)
	cfg.AutoBackupCron = strings.TrimSpace(cfg.AutoBackupCron)
	if cfg.AutoPushDebounce <= 0 {
		cfg.AutoPushDebounce = 20
	} else if cfg.AutoPushDebounce < 5 {
		cfg.AutoPushDebounce = 5
	} else if cfg.AutoPushDebounce > 300 {
		cfg.AutoPushDebounce = 300
	}
	if cfg.MaxBackups <= 0 {
		cfg.MaxBackups = 10
	} else if cfg.MaxBackups > 100 {
		cfg.MaxBackups = 100
	}
}

// ValidateWebDAVConfig checks URL, remote path safety, proxy mode, and encryption requirements.
func ValidateWebDAVConfig(cfg WebDAVConfig, requireConnection bool) error {
	if requireConnection || cfg.Enabled || cfg.URL != "" {
		raw := strings.TrimSpace(cfg.URL)
		if raw == "" {
			return errors.New("WebDAV 服务器地址不能为空")
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("WebDAV 服务器地址仅支持有效的 http:// 或 https:// URL")
		}
	}
	if strings.ContainsAny(cfg.RemoteDir, "\r\n\x00\\") {
		return errors.New("远端目录包含非法字符")
	}
	for _, seg := range strings.Split(cfg.RemoteDir, "/") {
		if seg == ".." {
			return errors.New("远端目录不允许包含 ..")
		}
	}
	switch cfg.ProxyMode {
	case "", WebDAVProxyAuto, WebDAVProxyDirect, WebDAVProxyLocal:
	default:
		return fmt.Errorf("无效的 WebDAV 代理策略: %s", cfg.ProxyMode)
	}
	if cfg.EncryptionEnabled && strings.TrimSpace(cfg.EncryptionPass) == "" {
		return errors.New("启用端到端加密时必须设置加密口令")
	}
	return nil
}

func (s *Store) LoadWebDAV() (WebDAVConfig, error) {
	path := filepath.Join(s.stateDir, "webdav.yaml")
	stamp := statFileStamp(path)

	s.mu.RLock()
	if s.webdavCached && s.webdavStamp == stamp {
		cp := s.webdavCache
		s.mu.RUnlock()
		return cp, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	stamp = statFileStamp(path)
	if s.webdavCached && s.webdavStamp == stamp {
		return s.webdavCache, nil
	}

	out := DefaultWebDAVConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.webdavCache = out
		s.webdavStamp = FileStamp{Exists: false}
		s.webdavCached = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return DefaultWebDAVConfig(), fmt.Errorf("parse webdav.yaml: %w", err)
	}
	NormalizeWebDAVConfig(&out)
	s.webdavCache = out
	s.webdavStamp = statFileStamp(path)
	s.webdavCached = true
	return out, nil
}

func (s *Store) SaveWebDAV(cfg WebDAVConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readOnly {
		return errors.New("configuration directory is read-only")
	}
	NormalizeWebDAVConfig(&cfg)
	path := filepath.Join(s.stateDir, "webdav.yaml")
	if err := writeYAMLAtomic(path, cfg, 0o600); err != nil {
		return err
	}
	s.webdavCache = cfg
	s.webdavStamp = statFileStamp(path)
	s.webdavCached = true
	return nil
}
