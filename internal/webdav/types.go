package webdav

import (
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

const (
	SyncDirName        = "sync"
	BackupsDirName     = "backups"
	ManifestFileName   = "manifest.json"
	SyncPlainFileName  = "latest.glash.gz"
	SyncCryptoFileName = "latest.glash.enc"
	BackupFilePrefix   = "glash-backup-"
)

// BundleSummary gives lightweight counts so users can compare local vs remote configs before syncing.
type BundleSummary struct {
	ProfileCount    int `json:"profileCount"`
	RuleCount       int `json:"ruleCount"`
	RuleSetCount    int `json:"ruleSetCount"`
	ChainCount      int `json:"chainCount"`
	AutoSwitchCount int `json:"autoSwitchCount"`
	PluginCount     int `json:"pluginCount"`
}

// SyncManifest is stored alongside the shared sync bundle so devices can detect updates & conflicts cheaply.
type SyncManifest struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Revision      int64                  `json:"revision"`
	ContentHash   string                 `json:"contentHash"`
	PayloadFile   string                 `json:"payloadFile"`
	Encrypted     bool                   `json:"encrypted"`
	UpdatedAt     time.Time              `json:"updatedAt,omitzero"`
	SourceDevice  string                 `json:"sourceDevice"`
	SourceOS      string                 `json:"sourceOs"`
	AppVersion    string                 `json:"appVersion"`
	Scope         config.WebDAVSyncScope `json:"scope"`
	Summary       BundleSummary          `json:"summary"`
}

// RemoteEntry represents a single file or directory returned by WebDAV PROPFIND.
type RemoteEntry struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	IsDir        bool      `json:"isDir"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"lastModified,omitzero"`
	ETag         string    `json:"etag,omitempty"`
}

// RemoteBackupItem describes a downloadable backup snapshot in the WebDAV backups/ directory.
type RemoteBackupItem struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"lastModified,omitzero"`
	Encrypted    bool      `json:"encrypted"`
	DeviceName   string    `json:"deviceName,omitempty"`
}
