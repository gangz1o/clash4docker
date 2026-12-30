package main

import (
	_ "embed"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

//go:embed assets/tray.png
var trayIconPNG []byte

//go:embed assets/app.png
var appIconPNG []byte

const (
	menuBarBatteryTitleInterval = 3 * time.Second
	menuBarBatteryCacheTTL      = 30 * time.Second
	menuBarIdleSampleInterval   = 5 * time.Second
	menuBarIdlePauseThreshold   = 2 * time.Minute
)

type desktopTray struct {
	app     *desktopApp
	monitor *runtimeMonitor
	flyout  *desktopFlyout

	mu              sync.RWMutex
	tray            *mygo.Tray
	lastTitle       string
	lastTitleAt     time.Time
	cachedOnBattery bool
	batteryChecked  time.Time
	cachedIdle      time.Duration
	idleChecked     time.Time

	showSpeed     atomic.Bool
	paused        atomic.Bool
	stopped       atomic.Bool
	powerSampling atomic.Bool
	offTraffic    func()
	offSnap       func()
	stopOnce      sync.Once

	// Optional test hooks (nil in production).
	nowFn     func() time.Time
	batteryFn func() bool
	idleFn    func() time.Duration
	titleFn   func(string)
}

func newDesktopTray(a *desktopApp) (*desktopTray, error) {
	dt := &desktopTray{
		app:     a,
		monitor: a.monitor,
	}
	dt.showSpeed.Store(runtime.GOOS == "darwin" && a.settings.Get().ShowMenuBarSpeed)
	dt.flyout = newDesktopFlyout(a, a.monitor, dt.currentTray)

	opts := mygo.TrayOptions{
		ID:              "glash-desktop-tray",
		Icon:            trayIconPNG,
		IconIsTemplate:  false,
		MonospacedTitle: true,
		ToolTip:         "Glash Desktop — 左键打开快捷控制中心 · 右键打开菜单",
	}
	if runtime.GOOS == "linux" {
		opts.Menu = dt.buildMenu()
	}

	t, err := mygo.NewTray(opts)
	if err != nil {
		return nil, err
	}
	dt.mu.Lock()
	dt.tray = t
	dt.mu.Unlock()

	switch runtime.GOOS {
	case "linux":
		t.OnMenuWillOpen(func() {
			t.SetMenu(dt.buildMenu())
			dt.monitor.RequestRefresh()
		})
		// KDE / StatusNotifierItem supports primary clicks to open the native GPU flyout directly;
		// GNOME AppIndicator exposes "打开快捷控制中心" at the top of the tray menu.
		t.OnClick(func() {
			dt.flyout.Toggle()
		})
	case "darwin":
		// macOS: left-click toggles native control center flyout;
		// right-click pops up a transient menu directly without redundant SetMenu/NSMenu allocation.
		t.OnClick(func() {
			dt.flyout.Toggle()
		})
		t.OnRightClick(func() {
			dt.flyout.Close()
			dt.monitor.RequestRefresh()
			dt.buildMenu().Popup(nil)
		})
	default:
		// Windows: left-click toggles flyout; right-click uses Tray.PopUpMenu for taskbar-centered placement.
		t.OnClick(func() {
			dt.flyout.Toggle()
		})
		t.OnRightClick(func() {
			dt.flyout.Close()
			dt.monitor.RequestRefresh()
			t.SetMenu(dt.buildMenu())
			defer t.SetMenu(nil)
			t.PopUpMenu()
		})
	}

	if dt.monitor != nil {
		dt.offTraffic = dt.monitor.OnTraffic(func(down, up int64) {
			if runtime.GOOS != "darwin" {
				return
			}
			dt.handleTraffic(down, up)
		})
		dt.offSnap = dt.monitor.OnSnapshot(func(snap traySnapshot) {
			if !snap.Running {
				dt.setTitle("")
			}
		})
	}

	return dt, nil
}

func (dt *desktopTray) now() time.Time {
	if dt != nil && dt.nowFn != nil {
		return dt.nowFn()
	}
	return time.Now()
}

// cachedPowerState returns the last sampled battery/idle flags without blocking the caller
// on UI main-thread hops; when cached entries are stale, it triggers a singleflight async refresh.
func (dt *desktopTray) cachedPowerState(now time.Time) (onBattery bool, systemIdle bool) {
	if dt == nil {
		return false, false
	}
	dt.mu.RLock()
	onBattery = dt.cachedOnBattery
	systemIdle = dt.cachedIdle >= menuBarIdlePauseThreshold
	needBattery := dt.batteryChecked.IsZero() || now.Sub(dt.batteryChecked) >= menuBarBatteryCacheTTL
	needIdle := dt.idleChecked.IsZero() || now.Sub(dt.idleChecked) >= menuBarIdleSampleInterval
	dt.mu.RUnlock()

	if (needBattery || needIdle) && dt.showSpeed.Load() && !dt.paused.Load() && !dt.stopped.Load() {
		dt.triggerPowerSampleAsync(now, needBattery, needIdle)
	}
	return onBattery, systemIdle
}

func (dt *desktopTray) triggerPowerSampleAsync(sampleAt time.Time, needBattery, needIdle bool) {
	if dt == nil || (!needBattery && !needIdle) || dt.stopped.Load() {
		return
	}
	if !dt.powerSampling.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer dt.powerSampling.Store(false)
		if dt.stopped.Load() || dt.paused.Load() || !dt.showSpeed.Load() {
			return
		}
		var (
			onBattery  bool
			gotBattery bool
			idle       time.Duration
			gotIdle    bool
		)
		if needBattery {
			if dt.batteryFn != nil {
				onBattery, gotBattery = dt.batteryFn(), true
			} else if mygo.App.IsReady() && !dt.stopped.Load() {
				onBattery, gotBattery = mygo.Power.IsOnBattery(), true
			}
		}
		if needIdle {
			if dt.idleFn != nil {
				idle, gotIdle = dt.idleFn(), true
			} else if mygo.App.IsReady() && !dt.stopped.Load() {
				idle, gotIdle = mygo.Power.IdleTime(), true
			}
		}
		if !gotBattery && !gotIdle {
			return
		}
		dt.mu.Lock()
		if gotBattery {
			dt.cachedOnBattery = onBattery
			dt.batteryChecked = sampleAt
		}
		if gotIdle {
			dt.cachedIdle = idle
			dt.idleChecked = sampleAt
		}
		dt.mu.Unlock()
	}()
}

func (dt *desktopTray) handleTraffic(down, up int64) {
	if dt == nil {
		return
	}
	if dt.paused.Load() || !dt.showSpeed.Load() {
		dt.setTitle("")
		return
	}
	now := dt.now()
	onBattery, systemIdle := dt.cachedPowerState(now)
	if systemIdle {
		dt.setTitle("")
		return
	}
	title := formatMenuBarTraffic(down, up)
	if title == "" {
		dt.setTitle("")
		return
	}
	if onBattery {
		dt.mu.RLock()
		lastAt := dt.lastTitleAt
		hasTitle := dt.lastTitle != ""
		dt.mu.RUnlock()
		if hasTitle && !lastAt.IsZero() && now.Sub(lastAt) < menuBarBatteryTitleInterval {
			return
		}
	}
	dt.setTitleAt(title, now)
}

func (dt *desktopTray) SetPaused(paused bool) {
	if dt == nil {
		return
	}
	dt.paused.Store(paused)
	dt.mu.Lock()
	dt.batteryChecked = time.Time{}
	dt.idleChecked = time.Time{}
	dt.mu.Unlock()
	if paused {
		dt.setTitle("")
		return
	}
	if dt.showSpeed.Load() && !dt.stopped.Load() {
		dt.triggerPowerSampleAsync(dt.now(), true, true)
	}
}

func (dt *desktopTray) currentTray() *mygo.Tray {
	if dt == nil {
		return nil
	}
	dt.mu.RLock()
	defer dt.mu.RUnlock()
	return dt.tray
}

func (dt *desktopTray) setTitle(title string) {
	dt.setTitleAt(title, dt.now())
}

func (dt *desktopTray) setTitleAt(title string, now time.Time) {
	if dt == nil {
		return
	}
	dt.mu.Lock()
	t := dt.tray
	fn := dt.titleFn
	if (t == nil && fn == nil) || dt.lastTitle == title {
		dt.mu.Unlock()
		return
	}
	dt.lastTitle = title
	if title != "" {
		dt.lastTitleAt = now
	} else {
		dt.lastTitleAt = time.Time{}
	}
	dt.mu.Unlock()
	if fn != nil {
		fn(title)
		return
	}
	t.SetTitle(title)
}

func (dt *desktopTray) SetShowSpeed(enabled bool) {
	if dt == nil {
		return
	}
	want := runtime.GOOS == "darwin" && enabled
	dt.showSpeed.Store(want)
	if !want {
		dt.setTitle("")
		return
	}
	if !dt.paused.Load() && !dt.stopped.Load() {
		dt.triggerPowerSampleAsync(dt.now(), true, true)
	}
}

func (dt *desktopTray) Stop() {
	if dt == nil {
		return
	}
	dt.stopOnce.Do(func() {
		dt.stopped.Store(true)
		if dt.offTraffic != nil {
			dt.offTraffic()
			dt.offTraffic = nil
		}
		if dt.offSnap != nil {
			dt.offSnap()
			dt.offSnap = nil
		}
		if dt.flyout != nil {
			dt.flyout.Close()
		}

		dt.mu.Lock()
		t := dt.tray
		dt.tray = nil
		dt.lastTitle = ""
		dt.lastTitleAt = time.Time{}
		dt.mu.Unlock()

		if t != nil {
			t.SetTitle("")
			t.Destroy()
		}
	})
}
