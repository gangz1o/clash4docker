package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

const (
	notifyCategoryApp   = "glash-app"
	notifyCategoryCore  = "glash-core"
	notifyCategoryProxy = "glash-proxy"
)

var notifySem = make(chan struct{}, 4)

func (d *desktopApp) registerPowerHooks() {
	if d == nil {
		return
	}
	offs := []func(){
		mygo.Power.OnSuspend(func() { d.onPowerEvent("suspend") }),
		mygo.Power.OnLockScreen(func() { d.onPowerEvent("lock-screen") }),
		mygo.Power.OnResume(func() { d.onPowerEvent("resume") }),
		mygo.Power.OnUnlockScreen(func() { d.onPowerEvent("unlock-screen") }),
	}
	d.powerMu.Lock()
	d.powerOffFns = append(d.powerOffFns, offs...)
	d.powerMu.Unlock()
}

func (d *desktopApp) unregisterPowerHooks() {
	if d == nil {
		return
	}
	d.powerMu.Lock()
	offs := d.powerOffFns
	d.powerOffFns = nil
	d.powerMu.Unlock()
	for _, off := range offs {
		if off != nil {
			off()
		}
	}
}

func (d *desktopApp) isPowerPaused() bool {
	if d == nil {
		return false
	}
	d.powerMu.Lock()
	paused := d.powerPaused
	d.powerMu.Unlock()
	return paused
}

func (d *desktopApp) onPowerEvent(event string) {
	if d == nil || d.quitting.Load() {
		return
	}
	d.powerMu.Lock()
	switch event {
	case "suspend":
		d.powerSuspended = true
	case "lock-screen":
		d.powerLocked = true
	case "resume":
		d.powerSuspended = false
	case "unlock-screen":
		d.powerLocked = false
	default:
		d.powerMu.Unlock()
		return
	}
	wantPaused := d.powerSuspended || d.powerLocked
	changed := wantPaused != d.powerPaused
	d.powerPaused = wantPaused
	d.powerMu.Unlock()

	if !changed {
		return
	}
	if wantPaused {
		d.enterPowerSave(event)
	} else {
		d.exitPowerSave(event)
	}
}

func (d *desktopApp) ensureAwake() {
	if d == nil || d.quitting.Load() {
		return
	}
	d.powerMu.Lock()
	wasPaused := d.powerPaused
	d.powerSuspended = false
	d.powerLocked = false
	d.powerPaused = false
	d.powerMu.Unlock()
	if wasPaused {
		d.exitPowerSave("user-activate")
	}
}

func (d *desktopApp) enterPowerSave(reason string) {
	log.Printf("[glash-desktop] 系统进入节能状态 (%s)，暂停后台轮询与实时流量流", reason)
	if d.monitor != nil {
		d.monitor.SetPaused(true)
	}
	if tray := d.getTray(); tray != nil {
		tray.SetPaused(true)
		if tray.flyout != nil {
			tray.flyout.Close()
		}
	}
	d.schedulePowerSaveSync(true)
}

func (d *desktopApp) exitPowerSave(reason string) {
	log.Printf("[glash-desktop] 系统恢复活跃 (%s)，恢复状态同步", reason)
	d.schedulePowerSaveSync(false)
	if tray := d.getTray(); tray != nil {
		tray.SetPaused(false)
	}
	if d.monitor != nil {
		d.monitor.SetPaused(false)
		d.monitor.RequestRefresh()
	}
}

// schedulePowerSaveSync updates app.Service power-save state and releases OS memory off the UI main thread,
// serialized by powerSyncMu so rapid lock/unlock transitions always converge to the latest state.
func (d *desktopApp) schedulePowerSaveSync(releaseMemory bool) {
	if d == nil {
		return
	}
	done, ok := d.beginAction()
	if !ok {
		return
	}
	go func() {
		defer done()
		d.powerSyncMu.Lock()
		paused := d.isPowerPaused()
		if d.svc != nil {
			d.svc.SetPowerSaveMode(paused)
		}
		d.powerSyncMu.Unlock()
		if releaseMemory && paused && !d.quitting.Load() {
			memguard.ReleaseOSMemory()
		}
	}()
}

func (d *desktopApp) setSystemProxyEnabled(enable bool) error {
	done, ok := d.beginAction()
	if !ok {
		return errors.New("应用正在退出")
	}
	defer done()

	d.sysProxyOpMu.Lock()
	defer d.sysProxyOpMu.Unlock()

	ctx, cancel := context.WithTimeout(d.baseContext(), 5*time.Second)
	defer cancel()

	if enable {
		lite := d.svc.GetLiteStatus()
		if !lite.Running {
			return errors.New("Mihomo 内核尚未运行，请先激活配置并启动内核")
		}
		httpPort, socksPort := effectiveProxyPorts(app.EffectivePorts{
			HTTP:  lite.HTTPPort,
			Socks: lite.SocksPort,
			Mixed: lite.MixedPort,
		})
		if err := d.sysProxy.EnableContext(ctx, httpPort, socksPort, d.settings.Get().SystemProxyBypass); err != nil {
			return err
		}
		if d.monitor != nil {
			d.monitor.RequestRefresh()
		}
		notifyDesktop(notifyCategoryProxy, "系统代理已开启", fmt.Sprintf("HTTP/HTTPS: 127.0.0.1:%d · SOCKS: 127.0.0.1:%d", httpPort, socksPort))
		return nil
	}

	if err := d.sysProxy.DisableContext(ctx); err != nil {
		return err
	}
	if d.monitor != nil {
		d.monitor.RequestRefresh()
	}
	notifyDesktop(notifyCategoryProxy, "系统代理已关闭", "已恢复系统默认网络设置")
	return nil
}

func (d *desktopApp) reapplySystemProxy(bypass []string) error {
	done, ok := d.beginAction()
	if !ok {
		return nil
	}
	defer done()

	d.sysProxyOpMu.Lock()
	defer d.sysProxyOpMu.Unlock()

	if !d.sysProxy.Enabled() {
		return nil
	}
	ctx, cancel := context.WithTimeout(d.baseContext(), 5*time.Second)
	defer cancel()
	lite := d.svc.GetLiteStatus()
	if !lite.Running {
		return nil
	}
	httpPort, socksPort := effectiveProxyPorts(app.EffectivePorts{
		HTTP:  lite.HTTPPort,
		Socks: lite.SocksPort,
		Mixed: lite.MixedPort,
	})
	return d.sysProxy.EnableContext(ctx, httpPort, socksPort, bypass)
}

func (d *desktopApp) disableSystemProxyIfEnabled(ctx context.Context) error {
	if d == nil || d.sysProxy == nil {
		return nil
	}
	d.sysProxyOpMu.Lock()
	defer d.sysProxyOpMu.Unlock()
	if !d.sysProxy.Enabled() {
		return nil
	}
	return d.sysProxy.DisableContext(ctx)
}

func notifyDesktop(category, title, body string) {
	if !mygo.App.IsReady() {
		return
	}
	id := strings.TrimSpace(category)
	if id == "" {
		id = notifyCategoryApp
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    id,
		Title: title,
		Body:  body,
	})
	if n == nil {
		return
	}
	select {
	case notifySem <- struct{}{}:
		go func() {
			defer func() { <-notifySem }()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = n.ShowContext(ctx)
		}()
	default:
	}
}
