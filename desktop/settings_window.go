package main

import (
	"fmt"
	"log"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type desktopSettingsWindow struct {
	app *desktopApp

	mu               sync.Mutex
	win              *mygo.Window
	lastSyncedBypass string // accessed only on UI main thread

	openAtLogin, silentStart, closeToTray, alwaysOnTop, hideDockIcon *ui.Signal[bool]
	autoEnableSysProxy, disableSysProxyOnQuit, showMenuBarSpeed      *ui.Signal[bool]
	enableProxyShortcut, enableWindowShortcut                        *ui.Signal[bool]
	themeIdx                                                         *ui.Signal[int]
	bypassText                                                       *ui.Signal[string]
}

type prefsTheme struct {
	cardStyle, sectionTitle s.Attr
	pillBg                  s.Color
}

var themeOrder = []string{"system", "light", "dark"}

func newDesktopSettingsWindow(a *desktopApp) *desktopSettingsWindow {
	return &desktopSettingsWindow{
		app: a, openAtLogin: ui.NewSignal(false), silentStart: ui.NewSignal(false),
		closeToTray: ui.NewSignal(true), alwaysOnTop: ui.NewSignal(false), hideDockIcon: ui.NewSignal(false),
		autoEnableSysProxy: ui.NewSignal(false), disableSysProxyOnQuit: ui.NewSignal(true),
		themeIdx: ui.NewSignal(0), showMenuBarSpeed: ui.NewSignal(false),
		enableProxyShortcut: ui.NewSignal(false), enableWindowShortcut: ui.NewSignal(false),
		bypassText: ui.NewSignal(""),
	}
}

func (sw *desktopSettingsWindow) Show() {
	if existing := sw.currentWin(); existing != nil {
		sw.syncStore(true)
		if existing.IsMinimized() {
			existing.Restore()
		}
		existing.Show()
		existing.Focus()
		mygo.App.Focus()
		return
	}

	opts := mygo.WindowOptions{
		Title: "Glash 桌面偏好设置", Width: 520, Height: 640, MinWidth: 460, MinHeight: 500,
		BackgroundColor: nativeWindowBackground(), AutoHideMenuBar: runtime.GOOS != "darwin",
		StateKey: "glash-desktop-settings", Content: ui.View(sw.view),
	}
	if runtime.GOOS == "darwin" {
		opts.Vibrancy = mygo.VibrancyUnderWindow
	} else if runtime.GOOS == "windows" {
		opts.Vibrancy = mygo.VibrancyMica
	}

	w := mygo.NewWindow(opts)
	_ = w.SetIcon(appIconPNG)
	sw.mu.Lock()
	sw.win = w
	sw.mu.Unlock()

	w.OnClosed(func() {
		sw.mu.Lock()
		if sw.win == w {
			sw.win = nil
		}
		sw.mu.Unlock()
	})

	sw.syncStore(true)
	w.Show()
	w.Focus()
	mygo.App.Focus()
}

func (sw *desktopSettingsWindow) Close() {
	if w := sw.currentWin(); w != nil {
		w.Close()
	}
}

// SyncFromStore pushes the latest persisted settings into the open preferences window.
func (sw *desktopSettingsWindow) SyncFromStore() { sw.syncStore(false) }

func (sw *desktopSettingsWindow) currentWin() *mygo.Window {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.win != nil && !sw.win.IsDestroyed() {
		return sw.win
	}
	return nil
}

func (sw *desktopSettingsWindow) syncStore(forceBypass bool) {
	w := sw.currentWin()
	if w == nil {
		return
	}
	cfg := sw.app.settings.Get()
	nextBypass := formatBypassText(cfg.SystemProxyBypass)

	w.Update(func() {
		if w.IsDestroyed() {
			return
		}
		sw.openAtLogin.Set(mygo.App.OpenAtLogin())
		sw.silentStart.Set(cfg.SilentStart)
		sw.closeToTray.Set(cfg.CloseToTray)
		sw.alwaysOnTop.Set(cfg.AlwaysOnTop)
		sw.hideDockIcon.Set(cfg.HideDockIcon)
		sw.autoEnableSysProxy.Set(cfg.AutoEnableSysProxy)
		sw.disableSysProxyOnQuit.Set(cfg.DisableSysProxyOnQuit)
		sw.themeIdx.Set(max(0, slices.Index(themeOrder, cfg.Theme)))
		sw.showMenuBarSpeed.Set(cfg.ShowMenuBarSpeed)
		sw.enableProxyShortcut.Set(cfg.EnableProxyShortcut)
		sw.enableWindowShortcut.Set(cfg.EnableWindowShortcut)
		if forceBypass || nextBypass != sw.lastSyncedBypass {
			sw.bypassText.Set(nextBypass)
			sw.lastSyncedBypass = nextBypass
		}
	})
}

func newPrefsTheme() prefsTheme {
	cardRadius := pick[float32](runtime.GOOS == "windows", 8, 12)
	cardBg := s.LightDark(s.RGBA(255, 255, 255, 0.78), s.RGBA(255, 255, 255, 0.06))
	cardBorder := s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.09))
	return prefsTheme{
		cardStyle:    s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Radius(cardRadius), s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(10)),
		sectionTitle: s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.Padding(0, 4)),
		pillBg:       s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(255, 255, 255, 0.10)),
	}
}

func (t prefsTheme) section(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(title).Style(t.sectionTitle)
		ui.Column().Style(t.cardStyle).Children(body)
	})
}

func (t prefsTheme) switchRow(title, desc string, sig *ui.Signal[bool], badge string, disabled bool, onToggle func(bool)) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				if badge != "" {
					ui.Box().Style(s.Padding(2, 6), s.Radius(5), s.Background(t.pillBg)).Children(func() {
						ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
					})
				}
			})
			ui.Text(desc).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		ui.Switch(sig, "").Label(title).Disabled(disabled).OnChange(func() { onToggle(sig.Peek()) })
	})
}

func (sw *desktopSettingsWindow) settingSwitch(t prefsTheme, title, desc string, sig *ui.Signal[bool], badge string, disabled bool, set func(*DesktopSettings, bool)) {
	t.switchRow(title, desc, sig, badge, disabled, func(v bool) {
		sw.updateSetting(func(cfg *DesktopSettings) { set(cfg, v) })
	})
}

func (sw *desktopSettingsWindow) view() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	vibrant := c.Vibrancy()
	t := newPrefsTheme()

	ui.Box().Style(s.Dynamic(func() s.Attr { return prefsRootStyle(vibrant.Get()) })).Children(func() {
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(18, 20), s.Gap(14)).Children(func() {
				sw.renderHeader()
				sw.renderStartupSection(c, t)
				sw.renderProxySection(c, t)
				sw.renderAppearanceSection(t)
				sw.renderDataSection(c, t)
			})
		})
	})
}

func (sw *desktopSettingsWindow) renderHeader() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("桌面偏好设置").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Text(fmt.Sprintf("Glash Desktop %s · %s/%s", desktopVersion, runtime.GOOS, runtime.GOARCH)).
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		ui.Button("打开控制台").Style(s.FontSize(12), s.Padding(5, 10)).OnClick(func() { sw.app.showMainWindow() })
	})
}

func (sw *desktopSettingsWindow) renderStartupSection(c *ui.Context, t prefsTheme) {
	t.section("启动与窗口行为", func() {
		t.switchRow("开机自动启动", "登录系统后自动在后台拉起 Glash 客户端", sw.openAtLogin, "", false, func(v bool) {
			if v == mygo.App.OpenAtLogin() {
				return
			}
			if err := sw.app.setOpenAtLogin(v); err != nil {
				log.Printf("[glash-desktop] 设置开机自启失败: %v", err)
				sw.openAtLogin.Set(!v)
				c.Toast("开机自启设置失败：" + err.Error())
				return
			}
			c.Toast(pick(v, "已开启「开机自动启动」", "已关闭「开机自动启动」"))
		})
		ui.Divider()
		sw.settingSwitch(t, "静默启动到托盘", "启动客户端时不自动弹出主窗口，仅常驻状态栏 / 托盘", sw.silentStart, "", false, func(cfg *DesktopSettings, v bool) { cfg.SilentStart = v })
		ui.Divider()
		sw.settingSwitch(t, "关闭窗口时最小化到托盘", "点击关闭按钮时隐藏到状态栏保活；关闭此选项后点 × 将直接退出程序", sw.closeToTray, "", false, func(cfg *DesktopSettings, v bool) { cfg.CloseToTray = v })
		ui.Divider()
		sw.settingSwitch(t, "主窗口始终置顶", "保持 Glash 控制台悬浮在其他应用窗口之上", sw.alwaysOnTop, "", false, func(cfg *DesktopSettings, v bool) { cfg.AlwaysOnTop = v })
		if runtime.GOOS == "darwin" {
			ui.Divider()
			sw.settingSwitch(t, "隐藏程序坞 (Dock) 图标", "仅在顶部菜单栏显示 Glash 图标，更清爽地后台常驻", sw.hideDockIcon, "macOS", false, func(cfg *DesktopSettings, v bool) { cfg.HideDockIcon = v })
		}
	})
}

func (sw *desktopSettingsWindow) renderProxySection(c *ui.Context, t prefsTheme) {
	unsupported := !sw.app.sysProxy.Supported()
	t.section("系统代理与网络", func() {
		sw.settingSwitch(t, "启动后自动开启系统代理", "Mihomo 内核就绪后自动接管本机 HTTP / HTTPS / SOCKS 代理", sw.autoEnableSysProxy, "", unsupported, func(cfg *DesktopSettings, v bool) { cfg.AutoEnableSysProxy = v })
		ui.Divider()
		sw.settingSwitch(t, "退出时自动关闭系统代理", "退出 Glash 时自动还原系统网络设置，避免残留代理导致断网", sw.disableSysProxyOnQuit, "", unsupported, func(cfg *DesktopSettings, v bool) { cfg.DisableSysProxyOnQuit = v })
		ui.Divider()
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("系统代理绕过列表 (Bypass)").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				ui.Text("每行或用逗号分隔不走系统代理的域名与内网段（如 localhost、*.local、192.168.0.0/16）").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			ui.TextArea(sw.bypassText).Lines(4, 6).Placeholder("localhost\n127.0.0.1\n192.168.0.0/16").Style(s.Width(s.Fill), s.FontSize(12))
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button("恢复默认列表").Style(s.FontSize(12), s.Padding(5, 10)).OnClick(func() { sw.saveBypassList(defaultDesktopBypassList(), c) })
				ui.PrimaryButton("保存并应用").Style(s.FontSize(12), s.Padding(5, 12)).OnClick(func() { sw.saveBypassList(parseBypassText(sw.bypassText.Peek()), c) })
			})
		})
	})
}

func (sw *desktopSettingsWindow) renderAppearanceSection(t prefsTheme) {
	t.section("外观与全局快捷键", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("外观主题").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				ui.Text("控制原生浮窗、设置窗口与控制台默认深浅色").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			ui.Box().Style(s.Width(186)).Children(func() {
				ui.Segmented(sw.themeIdx, "跟随系统", "浅色", "深色").FillEqually().Label("外观主题").OnChange(func() {
					idx := sw.themeIdx.Peek()
					next := themeOrder[pick(idx >= 0 && idx < len(themeOrder), idx, 0)]
					if next != sw.app.settings.Get().Theme {
						sw.updateSetting(func(cfg *DesktopSettings) { cfg.Theme = next })
					}
				})
			})
		})
		if runtime.GOOS == "darwin" {
			ui.Divider()
			sw.settingSwitch(t, "菜单栏显示实时网速", "在顶部状态栏图标右侧用等宽数字显示当前上下行速率", sw.showMenuBarSpeed, "macOS", false, func(cfg *DesktopSettings, v bool) { cfg.ShowMenuBarSpeed = v })
		}
		ui.Divider()
		sw.settingSwitch(t, "全局快捷键：开关系统代理", "在任意应用中一键开启或关闭系统代理", sw.enableProxyShortcut, shortcutDisplayBadge(defaultProxyShortcut), false, func(cfg *DesktopSettings, v bool) { cfg.EnableProxyShortcut = v })
		ui.Divider()
		sw.settingSwitch(t, "全局快捷键：唤出 / 隐藏控制台", "随时呼出 Glash 主控制台窗口，再按一次收回到托盘", sw.enableWindowShortcut, shortcutDisplayBadge(defaultWindowShortcut), false, func(cfg *DesktopSettings, v bool) { cfg.EnableWindowShortcut = v })
	})
}

func (sw *desktopSettingsWindow) renderDataSection(c *ui.Context, t prefsTheme) {
	t.section("数据与重置", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text("本地数据目录").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				ui.Text(sw.app.configDir).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			})
			ui.Button(openFolderLabel()).Style(s.FontSize(12), s.Padding(5, 10)).OnClick(func() { _ = mygo.Shell.OpenPath(sw.app.configDir) })
		})
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("将所有桌面客户端偏好重置为出厂默认值").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Button("恢复默认设置").Style(s.FontSize(12), s.Padding(5, 10)).OnClick(func() {
				saved, err := sw.app.settings.Save(defaultDesktopSettings())
				if err != nil {
					c.Toast("重置失败：" + err.Error())
					return
				}
				_ = sw.app.setOpenAtLogin(false)
				sw.app.applyDesktopSettings(saved)
				sw.syncStore(true)
				c.Toast("已恢复默认桌面设置")
			})
		})
	})
}

func (sw *desktopSettingsWindow) updateSetting(mutate func(*DesktopSettings)) {
	saved, err := sw.app.settings.Update(mutate)
	if err != nil {
		log.Printf("[glash-desktop] 保存桌面设置失败: %v", err)
		return
	}
	sw.app.applyDesktopSettings(saved)
}

func (sw *desktopSettingsWindow) saveBypassList(entries []string, c *ui.Context) {
	formatted := formatBypassText(entries)
	sw.bypassText.Set(formatted)
	sw.lastSyncedBypass = formatted

	saved, err := sw.app.settings.Update(func(cfg *DesktopSettings) { cfg.SystemProxyBypass = entries })
	if err != nil {
		c.Toast("保存绕过列表失败：" + err.Error())
		return
	}
	if sw.app.sysProxy.Enabled() {
		go func() {
			if err := sw.app.reapplySystemProxy(saved.SystemProxyBypass); err != nil {
				log.Printf("[glash-desktop] 重新应用绕过列表失败: %v", err)
			}
		}()
		c.Toast("绕过列表已保存并即时生效")
		return
	}
	c.Toast("绕过列表已保存")
}

func prefsRootStyle(vibrant bool) s.Attr {
	base := s.Of(s.Width(s.Fill), s.Height(s.Fill))
	if vibrant {
		return base
	}
	return s.Of(base, s.Background(pick(runtime.GOOS == "windows", s.LightDark(s.Hex("#f3f3f3"), s.Hex("#202020")), s.Palette.Background)))
}

func shortcutDisplayBadge(acc string) string {
	switch acc {
	case defaultProxyShortcut:
		return pick(runtime.GOOS == "darwin", "⌘⇧P", "Ctrl+Shift+P")
	case defaultWindowShortcut:
		return pick(runtime.GOOS == "darwin", "⌘⇧G", "Ctrl+Shift+G")
	default:
		return acc
	}
}

func openFolderLabel() string {
	return pick(runtime.GOOS == "darwin", "在访达中打开", pick(runtime.GOOS == "windows", "在资源管理器打开", "打开目录"))
}
