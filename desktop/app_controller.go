package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/gangz1o/clash4docker/internal/app"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

type desktopApp struct {
	svc        *app.Service
	monitor    *runtimeMonitor
	httpServer *http.Server
	httpMux    *desktopHTTPServer
	listenAddr string
	configDir  string
	mihomoBin  string
	settings   *desktopSettingsStore
	sysProxy   *systemProxyManager
	prefsWin   *desktopSettingsWindow
	devtools   bool

	trayMu              sync.RWMutex
	tray                *desktopTray
	winMu               sync.Mutex
	mainWin             *mygo.Window
	mainHideTimer       *time.Timer
	mainHideGen         uint64
	mainHideGrace       time.Duration
	destroyMainWinFn    func(*mygo.Window)
	shortcutMu          sync.Mutex
	registeredShortcuts []string

	powerMu        sync.Mutex
	powerSyncMu    sync.Mutex
	powerSuspended bool
	powerLocked    bool
	powerPaused    bool
	powerOffFns    []func()

	appCtx          context.Context
	appCancel       context.CancelFunc
	bootMu          sync.Mutex
	bootCancel      context.CancelFunc
	actionMu        sync.Mutex
	actionsClosed   bool
	actionWG          sync.WaitGroup
	downloadingCore   atomic.Bool
	checkingAppUpdate atomic.Bool
	sysProxyOpMu      sync.Mutex

	quitting     atomic.Bool
	uiCloseOnce  sync.Once
	shutdownOnce sync.Once
}

func (d *desktopApp) setTray(t *desktopTray) { d.trayMu.Lock(); d.tray = t; d.trayMu.Unlock() }
func (d *desktopApp) getTray() *desktopTray {
	d.trayMu.RLock()
	defer d.trayMu.RUnlock()
	return d.tray
}
func (d *desktopApp) bootURL() string {
	return fmt.Sprintf("http://%s/desktop/boot?nonce=%s", d.listenAddr, d.httpMux.bootNonce)
}

func (d *desktopApp) baseContext() context.Context {
	if d != nil && d.appCtx != nil {
		return d.appCtx
	}
	return context.Background()
}

// beginAction checks quitting state and registers an in-flight background action
// so shutdownBackend waits briefly for it before stopping Mihomo.
func (d *desktopApp) beginAction() (func(), bool) {
	if d == nil {
		return func() {}, true
	}
	d.actionMu.Lock()
	if d.quitting.Load() || d.actionsClosed {
		d.actionMu.Unlock()
		return nil, false
	}
	d.actionWG.Add(1)
	d.actionMu.Unlock()
	return d.actionWG.Done, true
}

func (d *desktopApp) cancelBootstrap() {
	if d == nil {
		return
	}
	d.bootMu.Lock()
	cancel := d.bootCancel
	d.bootCancel = nil
	d.bootMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (d *desktopApp) onReady(startHiddenFlag bool) {
	if tray, err := newDesktopTray(d); err != nil {
		log.Printf("[glash-desktop] 初始化系统托盘失败: %v", err)
	} else {
		d.setTray(tray)
	}

	cfg := d.settings.Get()
	if osLogin := mygo.App.OpenAtLogin(); osLogin != cfg.OpenAtLogin {
		if updated, err := d.settings.Update(func(s *DesktopSettings) { s.OpenAtLogin = osLogin }); err == nil {
			cfg = updated
		}
	}
	d.applyDesktopSettings(cfg)
	d.registerPowerHooks()

	if d.monitor != nil {
		d.monitor.Start(d.baseContext())
		d.monitor.RequestRefresh()
	}

	if !startHiddenFlag && !cfg.SilentStart && !mygo.App.WasOpenedAtLogin() {
		d.showMainWindow()
	}
}

func (d *desktopApp) runBootstrap(bootCtx context.Context, mihomoExists, autoDownload bool) {
	defer d.cancelBootstrap()

	done, ok := d.beginAction()
	if !ok {
		return
	}
	defer done()

	if !mihomoExists && autoDownload {
		d.downloadAndStartCore()
		return
	}
	if d.quitting.Load() || bootCtx.Err() != nil {
		return
	}
	if err := d.svc.Bootstrap(bootCtx); err != nil {
		if d.quitting.Load() || errors.Is(err, context.Canceled) {
			return
		}
		log.Printf("[glash-desktop] 启动引导提示（控制面保持在线）: %v", err)
		d.svc.Audit().Error("bootstrap", "桌面端启动引导失败（控制面保持在线）: "+err.Error())
		return
	}
	if d.quitting.Load() || bootCtx.Err() != nil {
		return
	}
	log.Printf("[glash-desktop] 启动引导完成 (mode=%s)", d.svc.AppMode())
	if d.settings.Get().AutoEnableSysProxy && d.sysProxy.Supported() && !d.sysProxy.Enabled() && d.svc.Supervisor().IsRunning() {
		if err := d.setSystemProxyEnabled(true); err != nil {
			log.Printf("[glash-desktop] 启动自动开启系统代理失败: %v", err)
		}
	}
	if d.monitor != nil && !d.quitting.Load() {
		d.monitor.RequestRefresh()
	}
}

func (d *desktopApp) downloadAndStartCore() {
	if d.quitting.Load() {
		return
	}
	if !d.downloadingCore.CompareAndSwap(false, true) {
		return
	}
	defer d.downloadingCore.Store(false)

	done, ok := d.beginAction()
	if !ok {
		return
	}
	defer done()

	if d.monitor != nil {
		d.monitor.SetCoreDownloading(true)
	}
	defer func() {
		if d.monitor != nil {
			d.monitor.SetCoreDownloading(false)
			if !d.quitting.Load() {
				d.monitor.RequestRefresh()
			}
		}
	}()

	notifyDesktop(notifyCategoryCore, "正在下载 Mihomo 内核", fmt.Sprintf("目标架构: %s/%s，请稍候...", runtime.GOOS, runtime.GOARCH))
	ctx, cancel := context.WithTimeout(d.baseContext(), 3*time.Minute)
	defer cancel()

	rel, err := downloadOfficialMihomo(ctx, d.mihomoBin)
	if err != nil {
		if d.quitting.Load() || errors.Is(err, context.Canceled) {
			return
		}
		log.Printf("[glash-desktop] 下载 Mihomo 内核失败: %v", err)
		notifyDesktop(notifyCategoryCore, "下载 Mihomo 内核失败", err.Error())
		return
	}
	if d.quitting.Load() || ctx.Err() != nil {
		return
	}
	memguard.ReleaseOSMemory()
	log.Printf("[glash-desktop] 已安装 Mihomo %s -> %s", rel.TagName, d.mihomoBin)
	notifyDesktop(notifyCategoryCore, "Mihomo 内核已就绪", fmt.Sprintf("已安装 %s，正在尝试启动...", rel.TagName))

	if err := d.svc.Bootstrap(ctx); err != nil && !d.quitting.Load() {
		log.Printf("[glash-desktop] 下载内核后引导提示: %v", err)
	}
}

func (d *desktopApp) setOpenAtLogin(enable bool) error {
	if err := mygo.App.SetOpenAtLogin(enable); err != nil {
		return err
	}
	_, _ = d.settings.Update(func(cfg *DesktopSettings) { cfg.OpenAtLogin = enable })
	if d.prefsWin != nil {
		d.prefsWin.SyncFromStore()
	}
	return nil
}

func (d *desktopApp) applyDesktopSettings(cfg DesktopSettings) {
	mygo.Theme.SetSource(themeSourceFor(cfg.Theme))
	if runtime.GOOS == "darwin" {
		policy := mygo.ActivationPolicyRegular
		if cfg.HideDockIcon {
			policy = mygo.ActivationPolicyAccessory
		}
		mygo.App.SetActivationPolicy(policy)
	}

	d.winMu.Lock()
	win := d.mainWin
	d.winMu.Unlock()
	if win != nil && !win.IsDestroyed() {
		win.SetAlwaysOnTop(cfg.AlwaysOnTop)
	}

	wantSpeed := runtime.GOOS == "darwin" && cfg.ShowMenuBarSpeed
	if d.monitor != nil {
		d.monitor.SetSpeedDemand(wantSpeed)
	}
	if tray := d.getTray(); tray != nil {
		tray.SetShowSpeed(wantSpeed)
	}

	if mygo.App.IsReady() {
		if cfg.OpenAtLogin != mygo.App.OpenAtLogin() {
			if err := mygo.App.SetOpenAtLogin(cfg.OpenAtLogin); err != nil {
				log.Printf("[glash-desktop] 同步开机自启状态失败: %v", err)
			}
		}
		d.syncGlobalShortcuts(cfg)
	}

	if d.prefsWin != nil {
		d.prefsWin.SyncFromStore()
	}
}

func (d *desktopApp) syncGlobalShortcuts(cfg DesktopSettings) {
	d.shortcutMu.Lock()
	defer d.shortcutMu.Unlock()

	for _, acc := range d.registeredShortcuts {
		mygo.GlobalShortcut.Unregister(acc)
	}
	d.registeredShortcuts = nil

	register := func(id, desc, acc string, fn func()) {
		if acc == "" {
			return
		}
		if err := mygo.GlobalShortcut.RegisterWith(acc, mygo.GlobalShortcutOptions{ID: id, Description: desc}, fn); err != nil {
			log.Printf("[glash-desktop] 注册全局快捷键 %s (%s) 失败: %v", acc, id, err)
			return
		}
		d.registeredShortcuts = append(d.registeredShortcuts, acc)
	}

	if cfg.EnableProxyShortcut {
		register("toggle-system-proxy", "开关 Glash 系统代理", cfg.ProxyShortcut, func() {
			go func() {
				if err := d.setSystemProxyEnabled(!d.sysProxy.Enabled()); err != nil {
					notifyDesktop(notifyCategoryProxy, "切换系统代理失败", err.Error())
				}
			}()
		})
	}
	if cfg.EnableWindowShortcut {
		register("toggle-main-window", "显示或隐藏 Glash 主窗口", cfg.WindowShortcut, d.toggleMainWindow)
	}
}

// closeUI performs fast, non-blocking UI teardown inside OnBeforeQuit so macOS never beachballs.
func (d *desktopApp) closeUI() {
	d.uiCloseOnce.Do(func() {
		d.quitting.Store(true)
		d.unregisterPowerHooks()
		mygo.GlobalShortcut.UnregisterAll()
		mygo.ClearNotifications()
		d.shortcutMu.Lock()
		d.registeredShortcuts = nil
		d.shortcutMu.Unlock()

		if d.prefsWin != nil {
			d.prefsWin.Close()
		}
		if tray := d.getTray(); tray != nil {
			tray.Stop()
		}

		d.winMu.Lock()
		d.stopMainHideTimerLocked()
		win := d.mainWin
		d.mainWin = nil
		d.winMu.Unlock()
		if win != nil && !win.IsDestroyed() {
			win.Hide()
			win.Destroy()
		}
	})
}

// shutdownBackend runs after App.Run exits to safely restore system proxy and stop background services.
func (d *desktopApp) shutdownBackend() {
	d.shutdownOnce.Do(func() {
		d.quitting.Store(true)
		d.actionMu.Lock()
		d.actionsClosed = true
		d.actionMu.Unlock()

		d.cancelBootstrap()
		if d.appCancel != nil {
			d.appCancel()
		}

		// Wait briefly for any in-flight core start/download/sysproxy actions to unwind before shutting down Mihomo.
		actionsDone := make(chan struct{})
		go func() {
			d.actionWG.Wait()
			close(actionsDone)
		}()
		waitTimer := time.NewTimer(4 * time.Second)
		select {
		case <-actionsDone:
			waitTimer.Stop()
		case <-waitTimer.C:
			log.Println("[glash-desktop] 等待后台任务收尾超时，继续执行安全退出")
		}

		if d.sysProxy != nil && d.settings != nil && d.settings.Get().DisableSysProxyOnQuit {
			proxyCtx, cancelProxy := context.WithTimeout(context.Background(), 3*time.Second)
			wasEnabled := d.sysProxy.Enabled()
			err := d.disableSystemProxyIfEnabled(proxyCtx)
			cancelProxy()
			if err != nil {
				log.Printf("[glash-desktop] 退出时恢复系统代理失败: %v", err)
			} else if wasEnabled {
				log.Println("[glash-desktop] 已自动关闭系统代理")
			}
		}
		if d.monitor != nil {
			d.monitor.Stop()
		}

		var wg sync.WaitGroup
		if d.httpServer != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				if err := d.httpServer.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
					_ = d.httpServer.Close()
				}
			}()
		}
		if d.svc != nil {
			wg.Add(1)
			go func() { defer wg.Done(); d.svc.Shutdown() }()
		}
		wg.Wait()
	})
}
