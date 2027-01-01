package main

import (
	"image/color"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/gangz1o/clash4docker/internal/memguard"
)

const mainWindowHideGrace = 45 * time.Second

func (d *desktopApp) mainWindowGraceDuration() time.Duration {
	if d != nil && d.mainHideGrace > 0 {
		return d.mainHideGrace
	}
	return mainWindowHideGrace
}

func (d *desktopApp) stopMainHideTimerLocked() {
	d.mainHideGen++
	if d.mainHideTimer != nil {
		d.mainHideTimer.Stop()
		d.mainHideTimer = nil
	}
}

func (d *desktopApp) cancelMainHideTimer() {
	if d == nil {
		return
	}
	d.winMu.Lock()
	d.stopMainHideTimerLocked()
	d.winMu.Unlock()
}

func (d *desktopApp) scheduleMainWindowDestroy(win *mygo.Window) {
	if d == nil || win == nil {
		return
	}
	d.winMu.Lock()
	d.stopMainHideTimerLocked()
	if d.quitting.Load() || d.mainWin != win {
		d.winMu.Unlock()
		return
	}
	gen := d.mainHideGen
	grace := d.mainWindowGraceDuration()
	d.mainHideTimer = time.AfterFunc(grace, func() {
		d.destroyHiddenMainWindow(win, gen)
	})
	d.winMu.Unlock()
}

func (d *desktopApp) destroyHiddenMainWindow(win *mygo.Window, gen uint64) {
	if d == nil {
		return
	}
	if d.destroyMainWinFn != nil {
		d.winMu.Lock()
		if d.quitting.Load() || d.mainHideGen != gen || d.mainWin != win {
			d.winMu.Unlock()
			return
		}
		d.mainHideTimer = nil
		d.mainWin = nil
		d.winMu.Unlock()
		d.destroyMainWinFn(win)
		memguard.ReleaseOSMemory()
		return
	}

	d.winMu.Lock()
	if d.quitting.Load() || d.mainHideGen != gen || d.mainWin != win {
		d.winMu.Unlock()
		return
	}
	d.winMu.Unlock()

	mygo.RunOnMain(func() {
		d.winMu.Lock()
		if d.quitting.Load() || d.mainHideGen != gen || d.mainWin != win {
			d.winMu.Unlock()
			return
		}
		d.mainHideTimer = nil
		d.winMu.Unlock()

		if win == nil || win.IsDestroyed() {
			d.winMu.Lock()
			if d.mainWin == win {
				d.mainWin = nil
			}
			d.winMu.Unlock()
			return
		}
		if win.IsVisible() {
			return
		}

		d.winMu.Lock()
		if d.quitting.Load() || d.mainHideGen != gen || d.mainWin != win {
			d.winMu.Unlock()
			return
		}
		d.mainWin = nil
		d.winMu.Unlock()

		log.Println("[glash-desktop] 主窗口隐藏超时，已销毁 WebView 释放后台内存")
		win.Destroy()
		go memguard.ReleaseOSMemory()
	})
}

func (d *desktopApp) hideMainWindowToTray(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	win.Hide()
	if p := win.Page(); p != nil {
		if runtime.GOOS == "windows" {
			p.Suspend(nil)
		}
		p.SetMemoryTarget(mygo.MemoryLow)
	}
	d.scheduleMainWindowDestroy(win)
}

func resumeMainWindowPage(win *mygo.Window) {
	if win == nil || win.IsDestroyed() {
		return
	}
	if p := win.Page(); p != nil {
		if runtime.GOOS == "windows" {
			p.Resume()
		}
		p.SetMemoryTarget(mygo.MemoryNormal)
	}
}

func (d *desktopApp) buildAppMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "Glash",
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				{
					Label: "检查更新…",
					Click: func(*mygo.MenuItem, *mygo.Window) { go d.checkAppUpdateInteractive() },
				},
				mygo.Separator(),
				{
					Label:       "桌面偏好设置…",
					Accelerator: "CmdOrCtrl+,",
					Click:       func(*mygo.MenuItem, *mygo.Window) { d.showSettingsWindow() },
				},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleViewMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

func (d *desktopApp) showMainWindow() {
	d.ensureAwake()

	d.winMu.Lock()
	d.stopMainHideTimerLocked()
	win := d.mainWin
	d.winMu.Unlock()

	if win != nil && !win.IsDestroyed() {
		resumeMainWindowPage(win)
		if win.IsMinimized() {
			win.Restore()
		}
		win.Show()
		win.Focus()
		mygo.App.Focus()
		return
	}

	dtMode := mygo.DevToolsAuto
	if d.devtools {
		dtMode = mygo.DevToolsEnabled
	}
	winOpts := mygo.WindowOptions{
		Title:           "Glash",
		URL:             d.bootURL(),
		Width:           1280,
		Height:          840,
		MinWidth:        960,
		MinHeight:       640,
		Hidden:          true,
		AlwaysOnTop:     d.settings.Get().AlwaysOnTop,
		BackgroundColor: nativeWindowBackground(),
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  48,
		AutoHideMenuBar: runtime.GOOS != "darwin",
		StateKey:        "glash-main-window",
		Page: mygo.PageOptions{
			DevTools:      dtMode,
			PreloadScript: desktopChromePreloadScript(d.devtools),
		},
	}
	if runtime.GOOS == "darwin" {
		winOpts.TitleBarStyle = mygo.TitleBarHiddenInset
		winOpts.TitleBarHeight = 52
		winOpts.TrafficLightPosition = &mygo.Point{X: 16, Y: 16}
	}

	win = mygo.NewWindow(winOpts)
	_ = win.SetIcon(appIconPNG)
	configureMainPage(win)

	// Show once initial frame is ready, with a cancellable fallback timer so closing or hiding
	// within 1.2s never pops the window back up.
	var (
		showMu       sync.Mutex
		showDone     bool
		fallbackShow *time.Timer
	)
	cancelFallback := func() {
		showMu.Lock()
		showDone = true
		if fallbackShow != nil {
			fallbackShow.Stop()
			fallbackShow = nil
		}
		showMu.Unlock()
	}
	showNow := func() {
		showMu.Lock()
		if showDone {
			showMu.Unlock()
			return
		}
		showDone = true
		if fallbackShow != nil {
			fallbackShow.Stop()
			fallbackShow = nil
		}
		showMu.Unlock()
		if !win.IsDestroyed() {
			win.Show()
			win.Focus()
			mygo.App.Focus()
		}
	}

	win.OnReadyToShow(showNow)
	win.OnShow(func() {
		d.cancelMainHideTimer()
		resumeMainWindowPage(win)
	})
	win.OnHide(cancelFallback)
	win.OnMinimize(func() {
		if p := win.Page(); p != nil {
			p.SetMemoryTarget(mygo.MemoryLow)
		}
	})
	win.OnRestore(func() {
		d.cancelMainHideTimer()
		resumeMainWindowPage(win)
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		cancelFallback()
		if !e.Quitting && !d.quitting.Load() {
			if d.settings.Get().CloseToTray {
				e.PreventDefault()
				d.hideMainWindowToTray(win)
			} else {
				go mygo.App.Quit()
			}
		}
	})
	win.OnClosed(func() {
		cancelFallback()
		var wasMain bool
		d.winMu.Lock()
		if d.mainWin == win {
			d.mainWin = nil
			d.stopMainHideTimerLocked()
			wasMain = true
		}
		d.winMu.Unlock()
		if wasMain && !d.quitting.Load() {
			go memguard.ReleaseOSMemory()
		}
	})

	showMu.Lock()
	if !showDone {
		fallbackShow = time.AfterFunc(1200*time.Millisecond, showNow)
	}
	showMu.Unlock()

	d.winMu.Lock()
	d.mainWin = win
	d.winMu.Unlock()
}

func (d *desktopApp) toggleMainWindow() {
	d.winMu.Lock()
	win := d.mainWin
	d.winMu.Unlock()

	if win != nil && !win.IsDestroyed() && win.IsVisible() && !win.IsMinimized() {
		d.hideMainWindowToTray(win)
		return
	}
	d.showMainWindow()
}

func (d *desktopApp) showSettingsWindow() {
	if d.prefsWin != nil {
		d.prefsWin.Show()
	}
}

func configureMainPage(win *mygo.Window) {
	if win == nil {
		return
	}
	page := win.Page()
	if page == nil {
		return
	}
	syncWindowButtonsTheme := func(c color.NRGBA, ok bool) {
		if !win.IsDestroyed() {
			win.SetWindowButtonsTheme(windowButtonsThemeForColor(c, ok))
		}
	}
	page.OnThemeColorChanged(syncWindowButtonsTheme)
	if c, ok := page.ThemeColor(); ok {
		syncWindowButtonsTheme(c, true)
	}
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if strings.HasPrefix(req.URL, "http://") || strings.HasPrefix(req.URL, "https://") {
			_ = mygo.Shell.OpenExternal(req.URL)
		}
		return nil
	})
	page.OnDidFailLoad(func(err *mygo.LoadError) {
		if err != nil {
			log.Printf("[glash-desktop] 页面加载失败 (code=%d, url=%s): %s", err.Code, err.URL, err.Description)
		}
	})
	page.OnDidFinishLoad(func() {
		log.Printf("[glash-desktop] 控制台页面加载完成: %s", page.URL())
	})
	page.OnConsoleMessage(func(m mygo.ConsoleMessage) {
		if m.Level == mygo.ConsoleError {
			log.Printf("[glash-desktop][webview:error] %s (%s:%d)", m.Text, m.URL, m.Line)
		}
	})
}

func windowButtonsThemeForColor(c color.NRGBA, ok bool) mygo.ThemeSource {
	if !ok || c.A == 0 {
		return mygo.ThemeSystem
	}
	// Perceived sRGB luminance (Rec. 709): dark surface needs white glyphs (ThemeDark),
	// light surface needs dark glyphs (ThemeLight).
	luma := 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
	if luma < 128 {
		return mygo.ThemeDark
	}
	return mygo.ThemeLight
}

func themeSourceFor(t string) mygo.ThemeSource {
	switch t {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func nativeWindowBackground() string {
	switch runtime.GOOS {
	case "windows":
		return "light-dark(#f3f3f3, #202020)"
	case "linux":
		return "light-dark(#fafafa, #242424)"
	default:
		return "light-dark(#f8fafc, #0f172a)"
	}
}
