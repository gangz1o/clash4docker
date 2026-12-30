package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultProxyShortcut  = "CmdOrCtrl+Shift+P"
	defaultWindowShortcut = "CmdOrCtrl+Shift+G"
)

// DesktopSettings stores cross-platform desktop client preferences independently from Mihomo YAML.
type DesktopSettings struct {
	// Startup & Window lifecycle
	OpenAtLogin  bool `json:"openAtLogin"`
	SilentStart  bool `json:"silentStart"`
	CloseToTray  bool `json:"closeToTray"`
	AlwaysOnTop  bool `json:"alwaysOnTop"`
	HideDockIcon bool `json:"hideDockIcon"` // macOS only: hide Dock icon (ActivationPolicyAccessory)

	// System Proxy & Network
	AutoEnableSysProxy    bool     `json:"autoEnableSysProxy"`
	DisableSysProxyOnQuit bool     `json:"disableSysProxyOnQuit"`
	SystemProxyBypass     []string `json:"systemProxyBypass"`

	// Appearance & Menu Bar
	Theme            string `json:"theme"`            // "system" | "light" | "dark"
	ShowMenuBarSpeed bool   `json:"showMenuBarSpeed"` // macOS menu bar monospaced traffic rate

	// Global Shortcuts
	EnableProxyShortcut  bool   `json:"enableProxyShortcut"`
	ProxyShortcut        string `json:"proxyShortcut"`
	EnableWindowShortcut bool   `json:"enableWindowShortcut"`
	WindowShortcut       string `json:"windowShortcut"`
}

func defaultDesktopBypassList() []string {
	return []string{
		"localhost",
		"127.0.0.1",
		"::1",
		"*.local",
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"169.254.0.0/16",
		"100.64.0.0/10",
		"timestamp.apple.com",
	}
}

func defaultDesktopSettings() DesktopSettings {
	return DesktopSettings{
		OpenAtLogin:           false,
		SilentStart:           false,
		CloseToTray:           true,
		AlwaysOnTop:           false,
		HideDockIcon:          false,
		AutoEnableSysProxy:    false,
		DisableSysProxyOnQuit: true,
		SystemProxyBypass:     defaultDesktopBypassList(),
		Theme:                 "system",
		ShowMenuBarSpeed:      false,
		EnableProxyShortcut:   false,
		ProxyShortcut:         defaultProxyShortcut,
		EnableWindowShortcut:  false,
		WindowShortcut:        defaultWindowShortcut,
	}
}

func normalizeDesktopSettings(s DesktopSettings) DesktopSettings {
	switch strings.ToLower(strings.TrimSpace(s.Theme)) {
	case "light":
		s.Theme = "light"
	case "dark":
		s.Theme = "dark"
	default:
		s.Theme = "system"
	}

	s.SystemProxyBypass = cleanBypassEntries(s.SystemProxyBypass)
	if len(s.SystemProxyBypass) == 0 {
		s.SystemProxyBypass = defaultDesktopBypassList()
	}

	if strings.TrimSpace(s.ProxyShortcut) == "" {
		s.ProxyShortcut = defaultProxyShortcut
	}
	if strings.TrimSpace(s.WindowShortcut) == "" {
		s.WindowShortcut = defaultWindowShortcut
	}
	return s
}

func cleanBypassEntries(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t'
		}) {
			entry := strings.TrimSpace(part)
			if entry == "" {
				continue
			}
			key := strings.ToLower(entry)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, entry)
		}
	}
	return out
}

func parseBypassText(text string) []string {
	entries := cleanBypassEntries([]string{text})
	if len(entries) == 0 {
		return defaultDesktopBypassList()
	}
	return entries
}

func formatBypassText(items []string) string {
	return strings.Join(cleanBypassEntries(items), "\n")
}

type desktopSettingsStore struct {
	path string
	mu   sync.RWMutex
	cur  DesktopSettings
}

func newDesktopSettingsStore(userDataDir string) *desktopSettingsStore {
	st := &desktopSettingsStore{
		path: filepath.Join(userDataDir, "desktop-settings.json"),
		cur:  defaultDesktopSettings(),
	}
	st.load()
	return st
}

func (st *desktopSettingsStore) Path() string {
	return st.path
}

func (st *desktopSettingsStore) Get() DesktopSettings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	cp := st.cur
	cp.SystemProxyBypass = append([]string(nil), st.cur.SystemProxyBypass...)
	return cp
}

func (st *desktopSettingsStore) Update(fn func(*DesktopSettings)) (DesktopSettings, error) {
	st.mu.Lock()
	next := st.cur
	next.SystemProxyBypass = append([]string(nil), st.cur.SystemProxyBypass...)
	fn(&next)
	next = normalizeDesktopSettings(next)
	st.cur = next
	err := st.writeLocked(next)
	st.mu.Unlock()
	cp := next
	cp.SystemProxyBypass = append([]string(nil), next.SystemProxyBypass...)
	return cp, err
}

func (st *desktopSettingsStore) Save(next DesktopSettings) (DesktopSettings, error) {
	return st.Update(func(cur *DesktopSettings) {
		*cur = next
	})
}

func (st *desktopSettingsStore) load() {
	raw, err := os.ReadFile(st.path)
	if err != nil || len(raw) == 0 {
		return
	}
	merged := defaultDesktopSettings()
	if err := json.Unmarshal(raw, &merged); err != nil {
		return
	}
	st.mu.Lock()
	st.cur = normalizeDesktopSettings(merged)
	st.mu.Unlock()
}

func (st *desktopSettingsStore) writeLocked(s DesktopSettings) error {
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(st.path), ".desktop-settings-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, st.path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
