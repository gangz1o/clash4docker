package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gangz1o/clash4docker/internal/config"
)

const (
	EnvSelfExec            = "GLASH_SELF_EXEC"
	EnvBundledVersion      = "GLASH_BUNDLED_VERSION"
	EnvBundledBin          = "GLASH_BUNDLED_BIN"
	DefaultMaxBootAttempts = 2
)

// ManagedMeta records metadata for an in-panel upgraded glashd binary.
type ManagedMeta struct {
	Version      string    `json:"version"`
	InstalledAt  time.Time `json:"installedAt"`
	AssetName    string    `json:"assetName,omitempty"`
	ImageVersion string    `json:"imageVersion,omitempty"`
}

// PendingBoot tracks an unconfirmed self-update so repeated startup crashes trigger automatic rollback.
type PendingBoot struct {
	TargetVersion   string    `json:"targetVersion"`
	PreviousVersion string    `json:"previousVersion"`
	TargetPath      string    `json:"targetPath"`
	BackupPath      string    `json:"backupPath,omitempty"`
	Attempts        int       `json:"attempts"`
	MaxAttempts     int       `json:"maxAttempts"`
	StartedAt       time.Time `json:"startedAt"`
}

// RollbackNotice records an automatic rollback event to surface in audit logs and alerts after recovery.
type RollbackNotice struct {
	FailedVersion   string    `json:"failedVersion"`
	RestoredVersion string    `json:"restoredVersion"`
	Reason          string    `json:"reason"`
	RolledBackAt    time.Time `json:"rolledBackAt"`
}

// HandoffDecision tells main.go whether to exec into a newer managed glashd binary at startup.
type HandoffDecision struct {
	ShouldExec     bool
	BinaryPath     string
	TargetVersion  string
	BundledVersion string
	RolledBack     *RollbackNotice
}

func BinDir(configDir string) string {
	return filepath.Join(configDir, "glash", "bin")
}

func ManagedBinaryPath(configDir string) string {
	return filepath.Join(BinDir(configDir), "glashd")
}

func MetaPath(configDir string) string {
	return filepath.Join(BinDir(configDir), "glashd.meta.json")
}

func PendingPath(configDir string) string {
	return filepath.Join(BinDir(configDir), "glashd.pending.json")
}

func RollbackNoticePath(configDir string) string {
	return filepath.Join(BinDir(configDir), "glashd.rollback.json")
}

// ProbeGlashdVersion runs `<binPath> --version` and extracts a normalized version token.
func ProbeGlashdVersion(ctx context.Context, binPath string) string {
	if strings.TrimSpace(binPath) == "" {
		return ""
	}
	info, err := os.Stat(binPath)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return ""
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(runCtx, binPath, "--version").CombinedOutput()
	if err != nil {
		return ""
	}
	ver := NormalizeVersion(string(out))
	if ver == "" || !strings.HasPrefix(ver, "v") {
		return ""
	}
	return ver
}

func ReadMeta(configDir string) (ManagedMeta, bool) {
	raw, err := os.ReadFile(MetaPath(configDir))
	if err != nil {
		return ManagedMeta{}, false
	}
	var m ManagedMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return ManagedMeta{}, false
	}
	return m, true
}

func WriteMeta(configDir string, meta ManagedMeta) error {
	if err := os.MkdirAll(BinDir(configDir), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(MetaPath(configDir), raw, 0o644)
}

func ReadPendingBoot(configDir string) (PendingBoot, bool) {
	raw, err := os.ReadFile(PendingPath(configDir))
	if err != nil {
		return PendingBoot{}, false
	}
	var p PendingBoot
	if err := json.Unmarshal(raw, &p); err != nil {
		return PendingBoot{}, false
	}
	return p, true
}

func WritePendingBoot(configDir string, pending PendingBoot) error {
	if err := os.MkdirAll(BinDir(configDir), 0o755); err != nil {
		return err
	}
	if pending.MaxAttempts <= 0 {
		pending.MaxAttempts = DefaultMaxBootAttempts
	}
	raw, err := json.MarshalIndent(pending, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(PendingPath(configDir), raw, 0o644)
}

func ClearPendingBoot(configDir string) {
	_ = os.Remove(PendingPath(configDir))
}

func WriteRollbackNotice(configDir string, notice RollbackNotice) error {
	if err := os.MkdirAll(BinDir(configDir), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(notice, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFileAtomic(RollbackNoticePath(configDir), raw, 0o644)
}

// ConsumeRollbackNotice reads and deletes any pending automatic rollback notice.
func ConsumeRollbackNotice(configDir string) (*RollbackNotice, bool) {
	path := RollbackNoticePath(configDir)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	_ = os.Remove(path)
	var n RollbackNotice
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, false
	}
	return &n, true
}

// ConfirmBootHealthy marks the running self-updated glashd version as healthy and removes backup artifacts.
// Returns the confirmed PendingBoot if this startup finalized an upgrade.
func ConfirmBootHealthy(configDir, runningVersion string) (*PendingBoot, bool) {
	pending, ok := ReadPendingBoot(configDir)
	if !ok {
		return nil, false
	}
	if NormalizeVersion(runningVersion) != NormalizeVersion(pending.TargetVersion) {
		return nil, false
	}
	ClearPendingBoot(configDir)
	if pending.BackupPath != "" {
		_ = os.Remove(pending.BackupPath)
	}
	return &pending, true
}

// PrepareManagedExec evaluates whether the binary at startup should exec into a newer
// managed binary in <configDir>/glash/bin/glashd, and performs automatic rollback if a pending
// upgrade exceeded MaxAttempts without becoming healthy (supporting both managed-dir and in-place noexec fallback).
func PrepareManagedExec(ctx context.Context, configDir, bundledVersion string) HandoffDecision {
	normBundled := NormalizeVersion(bundledVersion)
	decision := HandoffDecision{BundledVersion: normBundled}

	if os.Getenv(EnvSelfExec) == "1" {
		return decision
	}
	if strings.TrimSpace(configDir) == "" {
		return decision
	}

	managedPath := ManagedBinaryPath(configDir)
	managedVer := ProbeGlashdVersion(ctx, managedPath)

	// Check crash-guard first.
	if pending, ok := ReadPendingBoot(configDir); ok {
		maxAtt := pending.MaxAttempts
		if maxAtt <= 0 {
			maxAtt = DefaultMaxBootAttempts
		}
		isInPlaceFallback := pending.TargetPath != "" && filepath.Clean(pending.TargetPath) != filepath.Clean(managedPath)

		if isInPlaceFallback {
			// In noexec fallback mode, UpgradeApp replaced pending.TargetPath directly (e.g. /app/glashd).
			// Only roll back when the same target version repeatedly failed to become healthy.
			if pending.TargetVersion != "" && NormalizeVersion(pending.TargetVersion) == normBundled {
				if pending.Attempts >= maxAtt {
					notice, restoredPath := performInPlaceRollback(ctx, configDir, normBundled, pending)
					decision.RolledBack = &notice
					if restoredPath != "" {
						decision.ShouldExec = true
						decision.BinaryPath = restoredPath
						decision.TargetVersion = notice.RestoredVersion
						return decision
					}
				} else {
					pending.Attempts++
					_ = WritePendingBoot(configDir, pending)
				}
			}
		} else {
			broken := managedVer == "" || (pending.TargetVersion != "" && NormalizeVersion(pending.TargetVersion) == managedVer && pending.Attempts >= maxAtt)
			if broken {
				notice := performRollback(ctx, configDir, managedPath, normBundled, pending)
				decision.RolledBack = &notice
				// Re-probe in case rollback restored a previous newer managed binary.
				managedVer = ProbeGlashdVersion(ctx, managedPath)
			}
		}
	}

	if managedVer == "" {
		return decision
	}

	cmp, ok := CompareVersions(managedVer, normBundled)
	if !ok || cmp <= 0 {
		// Bundled Docker image is equal or newer than the persisted managed binary:
		// run the image's bundled binary and clean up obsolete managed artifacts.
		_ = os.Remove(managedPath)
		_ = os.Remove(managedPath + ".bak")
		_ = os.Remove(MetaPath(configDir))
		ClearPendingBoot(configDir)
		return decision
	}

	// If an unconfirmed upgrade is still within retry budget, record this attempt before exec.
	if pending, ok := ReadPendingBoot(configDir); ok && NormalizeVersion(pending.TargetVersion) == managedVer {
		pending.Attempts++
		_ = WritePendingBoot(configDir, pending)
	}

	decision.ShouldExec = true
	decision.BinaryPath = managedPath
	decision.TargetVersion = managedVer
	return decision
}

func performInPlaceRollback(ctx context.Context, configDir, failedVer string, pending PendingBoot) (RollbackNotice, string) {
	restoredVer := NormalizeVersion(pending.PreviousVersion)
	restoredPath := ""
	if pending.BackupPath != "" && pending.TargetPath != "" {
		if bakVer := ProbeGlashdVersion(ctx, pending.BackupPath); bakVer != "" {
			if err := os.Rename(pending.BackupPath, pending.TargetPath); err == nil {
				restoredVer = bakVer
				restoredPath = pending.TargetPath
			}
		}
	}
	ClearPendingBoot(configDir)

	notice := RollbackNotice{
		FailedVersion:   failedVer,
		RestoredVersion: restoredVer,
		Reason:          fmt.Sprintf("新版本 %s 连续 %d 次未能正常就绪，已自动回滚至 %s", failedVer, pending.Attempts, restoredVer),
		RolledBackAt:    time.Now().UTC(),
	}
	_ = WriteRollbackNotice(configDir, notice)
	return notice, restoredPath
}

func performRollback(ctx context.Context, configDir, managedPath, bundledVer string, pending PendingBoot) RollbackNotice {
	restoredVer := bundledVer
	restored := false
	if pending.BackupPath != "" {
		if bakVer := ProbeGlashdVersion(ctx, pending.BackupPath); bakVer != "" {
			if err := os.Rename(pending.BackupPath, managedPath); err == nil {
				restoredVer = bakVer
				restored = true
				_ = WriteMeta(configDir, ManagedMeta{
					Version:      bakVer,
					InstalledAt:  time.Now().UTC(),
					ImageVersion: bundledVer,
				})
			}
		}
	}
	if !restored {
		_ = os.Remove(managedPath)
		_ = os.Remove(MetaPath(configDir))
		if pending.BackupPath != "" {
			_ = os.Remove(pending.BackupPath)
		}
	}
	ClearPendingBoot(configDir)

	notice := RollbackNotice{
		FailedVersion:   NormalizeVersion(pending.TargetVersion),
		RestoredVersion: restoredVer,
		Reason:          fmt.Sprintf("新版本 %s 连续 %d 次未能正常就绪，已自动回滚至 %s", NormalizeVersion(pending.TargetVersion), pending.Attempts, restoredVer),
		RolledBackAt:    time.Now().UTC(),
	}
	_ = WriteRollbackNotice(configDir, notice)
	return notice
}

// WithSelfExecEnv returns an environment slice with self-exec handoff markers cleanly set.
func WithSelfExecEnv(base []string, bundledVersion, bundledBin string) []string {
	overrides := map[string]string{
		EnvSelfExec: "1",
	}
	if strings.TrimSpace(bundledVersion) != "" {
		overrides[EnvBundledVersion] = NormalizeVersion(bundledVersion)
	}
	if strings.TrimSpace(bundledBin) != "" {
		overrides[EnvBundledBin] = bundledBin
	}

	out := make([]string, 0, len(base)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, entry := range base {
		k, _, hasEq := strings.Cut(entry, "=")
		if hasEq {
			if val, ok := overrides[k]; ok {
				out = append(out, k+"="+val)
				seen[k] = true
				continue
			}
		}
		out = append(out, entry)
	}
	for k, v := range overrides {
		if !seen[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// BundledVersionFromEnv returns the underlying image/bundled version if handed off, else fallback.
func BundledVersionFromEnv(fallback string) string {
	if v := strings.TrimSpace(os.Getenv(EnvBundledVersion)); v != "" {
		return NormalizeVersion(v)
	}
	return NormalizeVersion(fallback)
}
