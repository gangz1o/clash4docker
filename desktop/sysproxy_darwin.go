//go:build darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultSysProxyCmdTimeout = 5 * time.Second

var defaultBypassDomains = []string{
	"127.0.0.1",
	"localhost",
	"*.local",
	"timestamp.apple.com",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"100.64.0.0/10",
	"::1",
}

type systemProxyManager struct {
	mu       sync.Mutex
	enabled  bool
	httpPort int
	socks    int
	services []string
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
	bypassDomains := cleanBypassEntries(bypass)
	if len(bypassDomains) == 0 {
		bypassDomains = defaultBypassDomains
	}

	services, err := detectDarwinActiveServices(ctx)
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return errors.New("未找到活跃的 macOS 网络服务（如 Wi-Fi 或以太网）")
	}

	var errs []string
	var applied []string
	for _, svc := range services {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err.Error())
			break
		}
		svcOK := false
		if httpPort > 0 {
			portStr := strconv.Itoa(httpPort)
			if err := runNetworksetup(ctx, "-setwebproxy", svc, "127.0.0.1", portStr); err != nil {
				errs = append(errs, fmt.Sprintf("%s HTTP: %v", svc, err))
			} else if err := runNetworksetup(ctx, "-setwebproxystate", svc, "on"); err != nil {
				errs = append(errs, fmt.Sprintf("%s HTTP on: %v", svc, err))
			} else {
				svcOK = true
			}
			if err := runNetworksetup(ctx, "-setsecurewebproxy", svc, "127.0.0.1", portStr); err != nil {
				errs = append(errs, fmt.Sprintf("%s HTTPS: %v", svc, err))
			} else if err := runNetworksetup(ctx, "-setsecurewebproxystate", svc, "on"); err != nil {
				errs = append(errs, fmt.Sprintf("%s HTTPS on: %v", svc, err))
			} else {
				svcOK = true
			}
		}
		if socksPort > 0 {
			portStr := strconv.Itoa(socksPort)
			if err := runNetworksetup(ctx, "-setsocksfirewallproxy", svc, "127.0.0.1", portStr); err != nil {
				errs = append(errs, fmt.Sprintf("%s SOCKS: %v", svc, err))
			} else if err := runNetworksetup(ctx, "-setsocksfirewallproxystate", svc, "on"); err != nil {
				errs = append(errs, fmt.Sprintf("%s SOCKS on: %v", svc, err))
			} else {
				svcOK = true
			}
		}
		if svcOK {
			args := append([]string{"-setproxybypassdomains", svc}, bypassDomains...)
			_ = runNetworksetup(ctx, args...)
			applied = append(applied, svc)
		}
	}

	if len(applied) == 0 {
		if len(errs) > 0 {
			return fmt.Errorf("开启系统代理失败: %s", strings.Join(errs, "; "))
		}
		return errors.New("开启系统代理失败")
	}

	m.mu.Lock()
	m.enabled = true
	m.httpPort = httpPort
	m.socks = socksPort
	m.services = applied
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
	m.mu.Lock()
	services := append([]string(nil), m.services...)
	wasEnabled := m.enabled
	m.enabled = false
	m.services = nil
	m.mu.Unlock()

	if len(services) == 0 {
		if !wasEnabled {
			return nil
		}
		detected, err := detectDarwinActiveServices(ctx)
		if err != nil {
			return err
		}
		services = detected
	}

	var errs []string
	for _, svc := range services {
		for _, flag := range []string{"-setwebproxystate", "-setsecurewebproxystate", "-setsocksfirewallproxystate"} {
			if err := runNetworksetup(ctx, flag, svc, "off"); err != nil {
				errs = append(errs, fmt.Sprintf("%s %s: %v", svc, flag, err))
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("关闭系统代理时部分网络接口返回错误: %s", strings.Join(errs, "; "))
	}
	return nil
}

func runNetworksetup(ctx context.Context, args ...string) error {
	cmdCtx, cancel := context.WithTimeout(nonNilContext(ctx), defaultSysProxyCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, "/usr/sbin/networksetup", args...)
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

func detectDarwinActiveServices(ctx context.Context) ([]string, error) {
	cmdCtx, cancel := context.WithTimeout(nonNilContext(ctx), defaultSysProxyCmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "/usr/sbin/networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil, fmt.Errorf("读取 macOS 网络服务列表失败: %w", err)
	}

	var allEnabled []string
	var withIP []string
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "An asterisk") {
			continue
		}
		allEnabled = append(allEnabled, line)
		if darwinServiceHasIP(ctx, line) {
			withIP = append(withIP, line)
		}
	}
	if len(withIP) > 0 {
		return withIP, nil
	}
	return allEnabled, nil
}

func darwinServiceHasIP(ctx context.Context, service string) bool {
	cmdCtx, cancel := context.WithTimeout(nonNilContext(ctx), defaultSysProxyCmdTimeout)
	defer cancel()
	out, err := exec.CommandContext(cmdCtx, "/usr/sbin/networksetup", "-getinfo", service).Output()
	if err != nil {
		return false
	}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "IP address:") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "IP address:"))
			if ip := net.ParseIP(val); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
				return true
			}
		}
	}
	return false
}
