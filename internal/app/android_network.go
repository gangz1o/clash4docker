package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gangz1o/clash4docker/internal/compiler"
	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

const androidNetworkReloadDebounce = 1200 * time.Millisecond

type androidNetworkState struct {
	mu             sync.RWMutex
	systemDNS      []string
	privateDNSHost string
	debounceTimer  *time.Timer
	closed         bool
}

func newAndroidNetworkState(systemDNS []string, privateDNSHost string) androidNetworkState {
	return androidNetworkState{
		systemDNS:      compiler.FilterAndroidSystemDNS(systemDNS),
		privateDNSHost: strings.TrimSpace(privateDNSHost),
	}
}

func (s *Service) androidNetworkSnapshot() ([]string, string) {
	s.androidNet.mu.RLock()
	defer s.androidNet.mu.RUnlock()
	var dnsCopy []string
	if len(s.androidNet.systemDNS) > 0 {
		dnsCopy = append([]string(nil), s.androidNet.systemDNS...)
	}
	return dnsCopy, s.androidNet.privateDNSHost
}

func (s *Service) stopAndroidNetworkWatcher() {
	s.androidNet.mu.Lock()
	s.androidNet.closed = true
	if s.androidNet.debounceTimer != nil {
		s.androidNet.debounceTimer.Stop()
		s.androidNet.debounceTimer = nil
	}
	s.androidNet.mu.Unlock()
}

// UpdateAndroidNetwork records live physical-network DNS servers and Strict Private DNS
// hostname from Android ConnectivityManager. When a new usable DNS set or Private DNS host
// arrives while Mihomo is running, it schedules a debounced, snapshot-free hot reload that
// skips reloading completely if the rendered YAML is byte-identical.
func (s *Service) UpdateAndroidNetwork(systemDNS []string, privateDNSHost string) bool {
	cleanDNS := compiler.FilterAndroidSystemDNS(systemDNS)
	cleanPriv := strings.TrimSpace(privateDNSHost)

	s.androidNet.mu.Lock()
	if s.androidNet.closed {
		s.androidNet.mu.Unlock()
		return false
	}
	privChanged := s.androidNet.privateDNSHost != cleanPriv
	dnsSame := len(s.androidNet.systemDNS) == len(cleanDNS)
	if dnsSame {
		for i := range cleanDNS {
			if s.androidNet.systemDNS[i] != cleanDNS[i] {
				dnsSame = false
				break
			}
		}
	}
	if !privChanged && dnsSame {
		s.androidNet.mu.Unlock()
		return false
	}
	s.androidNet.systemDNS = cleanDNS
	s.androidNet.privateDNSHost = cleanPriv

	// Avoid triggering a Mihomo reload during transient link loss (e.g. entering an elevator)
	// when the DNS list briefly becomes empty and Private DNS has not changed.
	meaningfulChange := privChanged || len(cleanDNS) > 0
	shouldReload := meaningfulChange &&
		s.opts.AndroidSandbox && !s.store.IsReadOnly() &&
		s.AppMode() == config.AppModeManaged &&
		s.supervisor != nil && s.supervisor.IsRunning()
	if shouldReload {
		if s.androidNet.debounceTimer != nil {
			s.androidNet.debounceTimer.Stop()
		}
		s.androidNet.debounceTimer = time.AfterFunc(androidNetworkReloadDebounce, func() {
			s.runAndroidNetworkReload()
		})
	}
	s.androidNet.mu.Unlock()
	return true
}

func (s *Service) runAndroidNetworkReload() {
	if s.baseCtx.Err() != nil {
		return
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if s.baseCtx.Err() != nil || s.supervisor == nil || !s.supervisor.IsRunning() {
		return
	}
	reloadCtx, cancel := context.WithTimeout(s.baseCtx, 25*time.Second)
	defer cancel()
	if err := s.applyAndroidNetworkReloadLocked(reloadCtx); err != nil {
		s.audit.Warn("android-net", "同步 Android 底层网络 DNS 重载失败: "+err.Error())
	}
}

// applyAndroidNetworkReloadLocked recompiles active config.yaml with updated Android DNS
// without creating user-facing rollback snapshots, and skips Mihomo reload when unchanged.
func (s *Service) applyAndroidNetworkReloadLocked(ctx context.Context) error {
	defer memguard.ReleaseOSMemory()

	settings, err := s.store.LoadSettings()
	if err != nil {
		return err
	}
	profiles, err := s.store.LoadProfiles()
	if err != nil || profiles.ActiveID == "" {
		return err
	}
	var activeProf config.Profile
	for _, item := range profiles.Items {
		if item.ID == profiles.ActiveID {
			activeProf = item
			break
		}
	}
	overrides, err := s.effectiveOverridesForProfile(activeProf)
	if err != nil {
		return err
	}
	raw, err := s.resolveProfileSourceYAML(profiles, profiles.ActiveID)
	if err != nil {
		return err
	}

	opts := s.compilerOptions(s.hasExecutableHooks(), activeProf.Name)
	opts.SkipMihomoTest = true
	res, err := s.compiler.CompileDetailed(ctx, raw, settings, overrides, opts)
	if err != nil {
		return err
	}

	// Skip disk write & Mihomo reload if rendered YAML is byte-identical.
	prevBytes, prevErr := s.store.ReadRuntimeConfig()
	if prevErr == nil && bytesEqualByHash(prevBytes, res.YAML) {
		return nil
	}

	// Keep a transient rollback file instead of polluting the user's snapshot history.
	var tmpBackup string
	if prevErr == nil && len(prevBytes) > 0 {
		if f, tErr := os.CreateTemp(filepath.Dir(s.store.ConfigFile()), ".glash-android-rb-*.yaml"); tErr == nil {
			tmpBackup = f.Name()
			if _, wErr := f.Write(prevBytes); wErr != nil {
				_ = f.Close()
				_ = os.Remove(tmpBackup)
				tmpBackup = ""
			} else {
				_ = f.Close()
				defer os.Remove(tmpBackup)
			}
		}
	}
	prevBytes = nil

	if err := s.store.WriteRuntimeConfig(res.YAML); err != nil {
		return err
	}
	s.refreshRuntimeMetaFromParsed(res.Meta)
	s.setCachedChainStatuses(res.ChainStatuses)

	if err := s.supervisor.Reload(ctx); err != nil {
		if tmpBackup != "" {
			if rb, rErr := os.ReadFile(tmpBackup); rErr == nil {
				_ = s.store.WriteRuntimeConfig(rb)
				s.invalidateRuntimeMeta()
				rbCtx, rbCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
				_ = s.supervisor.Reload(rbCtx)
				rbCancel()
			}
		}
		return fmt.Errorf("Mihomo DNS 同步热重载失败: %w", err)
	}
	return nil
}

func bytesEqualByHash(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	ha := sha256.Sum256(a)
	hb := sha256.Sum256(b)
	return bytes.Equal(ha[:], hb[:])
}
