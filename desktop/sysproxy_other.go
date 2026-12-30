//go:build !darwin && !windows && !linux

package main

import (
	"context"
	"fmt"
	"runtime"
)

type systemProxyManager struct{}

func newSystemProxyManager() *systemProxyManager {
	return &systemProxyManager{}
}

func (m *systemProxyManager) Supported() bool { return false }

func (m *systemProxyManager) Enabled() bool { return false }

func (m *systemProxyManager) Enable(httpPort, socksPort int, bypass []string) error {
	return m.EnableContext(context.Background(), httpPort, socksPort, bypass)
}

func (m *systemProxyManager) EnableContext(_ context.Context, _, _ int, _ []string) error {
	return fmt.Errorf("当前平台 (%s) 的系统代理自动开关尚未适配，请先在系统网络设置中手动配置代理端口", runtime.GOOS)
}

func (m *systemProxyManager) Disable() error { return nil }

func (m *systemProxyManager) DisableContext(_ context.Context) error { return nil }
