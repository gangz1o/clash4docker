//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winInternetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	winProxyOverrideList   = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;169.254.*;100.64.*;*.local;<local>"

	internetOptionRefresh         = 37
	internetOptionSettingsChanged = 39
)

var (
	wininetDLL             = windows.NewLazySystemDLL("wininet.dll")
	procInternetSetOptionW = wininetDLL.NewProc("InternetSetOptionW")
)

type systemProxyManager struct {
	mu      sync.Mutex
	enabled bool
}

func newSystemProxyManager() *systemProxyManager {
	return &systemProxyManager{}
}

func (m *systemProxyManager) Supported() bool { return true }

func (m *systemProxyManager) Enabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enabled
}

func (m *systemProxyManager) Enable(httpPort, socksPort int, bypass []string) error {
	return m.EnableContext(context.Background(), httpPort, socksPort, bypass)
}

func (m *systemProxyManager) EnableContext(ctx context.Context, httpPort, socksPort int, bypass []string) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if httpPort <= 0 && socksPort <= 0 {
		return errors.New("未检测到可用的本地代理端口，请先启动 Mihomo 内核")
	}

	proxyServer := formatWindowsProxyServer(httpPort, socksPort)
	overrideList := formatWindowsProxyOverride(bypass)
	key, _, err := registry.CreateKey(registry.CURRENT_USER, winInternetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Windows 系统代理注册表失败: %w", err)
	}
	defer key.Close()

	if err := key.SetStringValue("ProxyServer", proxyServer); err != nil {
		return fmt.Errorf("写入 ProxyServer 失败: %w", err)
	}
	if err := key.SetStringValue("ProxyOverride", overrideList); err != nil {
		return fmt.Errorf("写入 ProxyOverride 失败: %w", err)
	}
	if err := key.SetDWordValue("ProxyEnable", 1); err != nil {
		return fmt.Errorf("开启 ProxyEnable 失败: %w", err)
	}

	notifyWindowsProxyChanged()

	m.mu.Lock()
	m.enabled = true
	m.mu.Unlock()
	return nil
}

func (m *systemProxyManager) Disable() error {
	return m.DisableContext(context.Background())
}

func (m *systemProxyManager) DisableContext(ctx context.Context) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	m.mu.Lock()
	wasEnabled := m.enabled
	m.enabled = false
	m.mu.Unlock()

	if !wasEnabled {
		return nil
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, winInternetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开 Windows 系统代理注册表失败: %w", err)
	}
	defer key.Close()

	if err := key.SetDWordValue("ProxyEnable", 0); err != nil {
		return fmt.Errorf("关闭 ProxyEnable 失败: %w", err)
	}
	notifyWindowsProxyChanged()
	return nil
}

func formatWindowsProxyServer(httpPort, socksPort int) string {
	if httpPort > 0 && (socksPort <= 0 || socksPort == httpPort) {
		return fmt.Sprintf("127.0.0.1:%d", httpPort)
	}
	var parts []string
	if httpPort > 0 {
		parts = append(parts,
			fmt.Sprintf("http=127.0.0.1:%d", httpPort),
			fmt.Sprintf("https=127.0.0.1:%d", httpPort),
		)
	}
	if socksPort > 0 {
		parts = append(parts, fmt.Sprintf("socks=127.0.0.1:%d", socksPort))
	}
	return strings.Join(parts, ";")
}

func formatWindowsProxyOverride(bypass []string) string {
	entries := cleanBypassEntries(bypass)
	if len(entries) == 0 {
		return winProxyOverrideList
	}
	var out []string
	seen := map[string]struct{}{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		k := strings.ToLower(v)
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		out = append(out, v)
	}
	for _, e := range entries {
		switch e {
		case "127.0.0.1", "127.0.0.0/8":
			add("127.*")
		case "10.0.0.0/8":
			add("10.*")
		case "192.168.0.0/16":
			add("192.168.*")
		case "169.254.0.0/16":
			add("169.254.*")
		case "172.16.0.0/12":
			for i := 16; i <= 31; i++ {
				add(fmt.Sprintf("172.%d.*", i))
			}
		case "100.64.0.0/10":
			add("100.64.*")
		case "::1":
			// Handled implicitly by <local> on Windows WinINet.
		default:
			add(e)
		}
	}
	add("<local>")
	return strings.Join(out, ";")
}

func notifyWindowsProxyChanged() {
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionSettingsChanged, 0, 0)
	_, _, _ = procInternetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
}
