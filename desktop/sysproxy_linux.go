//go:build linux

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultSysProxyCmdTimeout = 5 * time.Second
	linuxIgnoreHostsGSettings = "['localhost', '127.0.0.0/8', '::1', '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '169.254.0.0/16', '100.64.0.0/10', '*.local']"
	linuxIgnoreHostsKDE       = "localhost,127.0.0.0/8,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16,100.64.0.0/10,*.local"
)

type systemProxyManager struct {
	mu          sync.Mutex
	enabled     bool
	usedGNOME   bool
	usedKDE     bool
	kdeWriteBin string

	detectOnce   sync.Once
	hasGSettings bool
	detectedKDE  string
	hasDBusSend  bool
}

func newSystemProxyManager() *systemProxyManager {
	return &systemProxyManager{}
}

func (m *systemProxyManager) detectTools() {
	m.detectOnce.Do(func() {
		m.hasGSettings = hasLinuxBinary("gsettings")
		m.detectedKDE = findKDEWriteConfig()
		m.hasDBusSend = hasLinuxBinary("dbus-send")
	})
}

func (m *systemProxyManager) Supported() bool {
	m.detectTools()
	return m.hasGSettings || m.detectedKDE != ""
}

func (m *systemProxyManager) Enabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enabled
}

func (m *systemProxyManager) Enable(httpPort, socksPort int, bypass []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultSysProxyCmdTimeout)
	defer cancel()
	return m.EnableContext(ctx, httpPort, socksPort, bypass)
}

func (m *systemProxyManager) EnableContext(ctx context.Context, httpPort, socksPort int, bypass []string) error {
	ctx = nonNilContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	if httpPort <= 0 && socksPort <= 0 {
		return errors.New("未检测到可用的本地代理端口，请先启动 Mihomo 内核")
	}
	m.detectTools()
	entries := cleanBypassEntries(bypass)

	var appliedGNOME, appliedKDE bool
	var kdeBin string
	var errs []string

	if m.hasGSettings {
		if err := applyGNOMEProxy(ctx, httpPort, socksPort, entries); err != nil {
			errs = append(errs, "GNOME: "+err.Error())
		} else {
			appliedGNOME = true
		}
	}

	if bin := m.detectedKDE; bin != "" {
		if err := applyKDEProxy(ctx, bin, m.hasDBusSend, httpPort, socksPort, entries); err != nil {
			errs = append(errs, "KDE: "+err.Error())
		} else {
			appliedKDE = true
			kdeBin = bin
		}
	}

	if !appliedGNOME && !appliedKDE {
		if len(errs) > 0 {
			return fmt.Errorf("设置 Linux 系统代理失败: %s", strings.Join(errs, "; "))
		}
		return errors.New("未检测到 GNOME (gsettings) 或 KDE (kwriteconfig)，请在桌面环境网络设置中手动配置代理")
	}

	m.mu.Lock()
	m.enabled = true
	m.usedGNOME = appliedGNOME
	m.usedKDE = appliedKDE
	m.kdeWriteBin = kdeBin
	m.mu.Unlock()
	return nil
}

func (m *systemProxyManager) Disable() error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultSysProxyCmdTimeout)
	defer cancel()
	return m.DisableContext(ctx)
}

func (m *systemProxyManager) DisableContext(ctx context.Context) error {
	ctx = nonNilContext(ctx)
	m.detectTools()
	m.mu.Lock()
	wasEnabled := m.enabled
	usedGNOME := m.usedGNOME
	usedKDE := m.usedKDE
	kdeBin := m.kdeWriteBin
	m.enabled = false
	m.usedGNOME = false
	m.usedKDE = false
	m.mu.Unlock()

	if !wasEnabled {
		return nil
	}

	var errs []string
	if usedGNOME && m.hasGSettings {
		if err := runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy", "mode", "none"); err != nil {
			errs = append(errs, "GNOME: "+err.Error())
		}
	}
	if usedKDE && kdeBin != "" {
		if err := runLinuxCmd(ctx, kdeBin, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "ProxyType", "0"); err != nil {
			errs = append(errs, "KDE: "+err.Error())
		}
		if m.hasDBusSend {
			notifyKDEProxyReload(ctx)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("关闭 Linux 系统代理时出现错误: %s", strings.Join(errs, "; "))
	}
	return nil
}

func applyGNOMEProxy(ctx context.Context, httpPort, socksPort int, bypass []string) error {
	if err := runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy", "mode", "manual"); err != nil {
		return err
	}
	ignoreVal := linuxIgnoreHostsGSettings
	if len(bypass) > 0 {
		quoted := make([]string, 0, len(bypass))
		for _, item := range bypass {
			safe := strings.ReplaceAll(item, "'", "")
			if safe != "" {
				quoted = append(quoted, "'"+safe+"'")
			}
		}
		if len(quoted) > 0 {
			ignoreVal = "[" + strings.Join(quoted, ", ") + "]"
		}
	}
	_ = runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy", "ignore-hosts", ignoreVal)
	if httpPort > 0 {
		p := strconv.Itoa(httpPort)
		if err := runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.http", "host", "127.0.0.1"); err != nil {
			return err
		}
		if err := runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.http", "port", p); err != nil {
			return err
		}
		_ = runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.https", "host", "127.0.0.1")
		_ = runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.https", "port", p)
	}
	if socksPort > 0 {
		p := strconv.Itoa(socksPort)
		_ = runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.socks", "host", "127.0.0.1")
		_ = runLinuxCmd(ctx, "gsettings", "set", "org.gnome.system.proxy.socks", "port", p)
	}
	return nil
}

func applyKDEProxy(ctx context.Context, bin string, hasDBus bool, httpPort, socksPort int, bypass []string) error {
	set := func(key, val string) error {
		return runLinuxCmd(ctx, bin, "--file", "kioslaverc", "--group", "Proxy Settings", "--key", key, val)
	}
	if err := set("ProxyType", "1"); err != nil {
		return err
	}
	noProxy := linuxIgnoreHostsKDE
	if len(bypass) > 0 {
		noProxy = strings.Join(bypass, ",")
	}
	_ = set("NoProxyFor", noProxy)
	if httpPort > 0 {
		u := fmt.Sprintf("http://127.0.0.1:%d", httpPort)
		if err := set("httpProxy", u); err != nil {
			return err
		}
		_ = set("httpsProxy", u)
	}
	if socksPort > 0 {
		_ = set("socksProxy", fmt.Sprintf("socks://127.0.0.1:%d", socksPort))
	}
	if hasDBus {
		notifyKDEProxyReload(ctx)
	}
	return nil
}

func notifyKDEProxyReload(ctx context.Context) {
	_ = runLinuxCmd(ctx, "dbus-send", "--type=signal", "/KIO/Scheduler", "org.kde.KIO.Scheduler.reparseSlaveConfiguration", "string:")
}

func findKDEWriteConfig() string {
	for _, bin := range []string{"kwriteconfig6", "kwriteconfig5"} {
		if hasLinuxBinary(bin) {
			return bin
		}
	}
	return ""
}

func hasLinuxBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func runLinuxCmd(ctx context.Context, name string, args ...string) error {
	cmdCtx, cancel := context.WithTimeout(nonNilContext(ctx), defaultSysProxyCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w (%s)", err, msg)
		}
		return err
	}
	return nil
}
