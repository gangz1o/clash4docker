package main

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

func (dt *desktopTray) buildMenu() *mygo.Menu {
	var snap traySnapshot
	if dt.monitor != nil {
		snap = dt.monitor.Snapshot()
	}

	items := []*mygo.MenuItem{dt.buildStatusItem(snap)}
	if runtime.GOOS == "linux" {
		items = append(items, &mygo.MenuItem{
			ID:    "open-flyout",
			Label: "打开快捷控制中心",
			Click: func(*mygo.MenuItem, *mygo.Window) { dt.flyout.Toggle() },
		})
	}
	items = append(items,
		&mygo.MenuItem{
			ID: "open-console", Label: "打开控制台", Accelerator: "CmdOrCtrl+O",
			Click: func(*mygo.MenuItem, *mygo.Window) { dt.app.showMainWindow() },
		},
		mygo.Separator(),
		dt.buildSysProxyItem(snap),
		&mygo.MenuItem{
			ID: "proxy-mode", Label: "代理模式", Badge: strings.ToUpper(snap.Mode), Disabled: !snap.Running,
			Submenu: []*mygo.MenuItem{
				dt.modeMenuItem("rule", "规则模式 (Rule)", snap.Mode == "rule", !snap.Running),
				dt.modeMenuItem("global", "全局模式 (Global)", snap.Mode == "global", !snap.Running),
				dt.modeMenuItem("direct", "直连模式 (Direct)", snap.Mode == "direct", !snap.Running),
			},
		},
	)
	if snap.Running && len(snap.SelectorGroups) > 0 {
		items = append(items, dt.buildProxyGroupsMenu(snap.SelectorGroups))
	}
	items = append(items,
		mygo.Separator(),
		dt.buildCoreMenu(snap),
		dt.buildPrefsMenu(),
		&mygo.MenuItem{
			ID:    "check-app-update",
			Label: "检查应用更新…",
			Click: func(*mygo.MenuItem, *mygo.Window) { go dt.app.checkAppUpdateInteractive() },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			ID: "quit", Label: "退出 Glash", Accelerator: "CmdOrCtrl+Q",
			Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
		},
	)
	return mygo.NewMenu(items)
}

func (dt *desktopTray) buildStatusItem(snap traySnapshot) *mygo.MenuItem {
	sub, badge, color := "待机模式 · 点击打开控制台初始化", "待机", "#64748b"
	switch {
	case snap.CoreDownloading:
		sub, badge, color = "正在下载 Mihomo 内核...", "下载中", "#0284c7"
	case !snap.MihomoExists:
		sub, badge, color = "未检测到 Mihomo 内核，可在下方一键下载", "缺内核", "#d97706"
	case snap.Running:
		port := effectivePrimaryPort(snap.Ports)
		if snap.ActiveProfile != "" {
			sub = fmt.Sprintf("%s · 127.0.0.1:%d", snap.ActiveProfile, port)
		} else {
			sub = fmt.Sprintf("本地代理 127.0.0.1:%d", port)
		}
		badge, color = strings.ToUpper(snap.Mode), "#10b981"
	}
	return &mygo.MenuItem{
		ID: "status", Label: "Glash Desktop", Subtitle: sub,
		Badge: badge, BadgeShape: mygo.BadgeShapePill, BadgeColor: color, BadgeTextColor: "#ffffff",
		Disabled: true,
	}
}

func (dt *desktopTray) buildSysProxyItem(snap traySnapshot) *mygo.MenuItem {
	enabled := dt.app.sysProxy.Enabled()
	subtitle := ""
	if enabled {
		httpPort, socksPort := effectiveProxyPorts(snap.Ports)
		subtitle = fmt.Sprintf("127.0.0.1:%d (SOCKS :%d)", httpPort, socksPort)
	} else if !dt.app.sysProxy.Supported() {
		subtitle = "当前平台暂未适配自动设置"
	}
	return &mygo.MenuItem{
		ID: "system-proxy", Label: "设为系统代理", Subtitle: subtitle,
		Type: mygo.MenuItemCheckbox, Checked: enabled, Disabled: !dt.app.sysProxy.Supported(), KeepOpen: true,
		Click: func(item *mygo.MenuItem, _ *mygo.Window) {
			go dt.toggleSystemProxy(item.IsChecked(), item)
		},
	}
}

func (dt *desktopTray) buildProxyGroupsMenu(groups []trayGroup) *mygo.MenuItem {
	groupMenus := make([]*mygo.MenuItem, 0, len(groups))
	for _, grp := range groups {
		g := grp
		nodes := make([]*mygo.MenuItem, 0, len(g.All))
		for _, nodeName := range g.All {
			n := nodeName
			nodes = append(nodes, &mygo.MenuItem{
				ID: "node:" + g.Name + ":" + n, Label: n,
				Type: mygo.MenuItemRadio, Checked: n == g.Now, KeepOpen: true,
				Click: func(*mygo.MenuItem, *mygo.Window) { go dt.selectProxyNode(g.Name, n) },
			})
		}
		groupMenus = append(groupMenus, &mygo.MenuItem{
			ID: "group:" + g.Name, Label: g.Name,
			Badge: truncateLabel(g.Now, 18), BadgeShape: mygo.BadgeShapeRounded, Submenu: nodes,
		})
	}
	return &mygo.MenuItem{ID: "proxy-groups", Label: "节点快速切换", Badge: fmt.Sprintf("%d 组", len(groupMenus)), Submenu: groupMenus}
}

func (dt *desktopTray) buildCoreMenu(snap traySnapshot) *mygo.MenuItem {
	var sub []*mygo.MenuItem
	switch {
	case !snap.MihomoExists:
		sub = append(sub, &mygo.MenuItem{
			ID: "download-core", Label: fmt.Sprintf("一键下载 Mihomo 内核 (%s/%s)", runtime.GOOS, runtime.GOARCH),
			Disabled: snap.CoreDownloading,
			Click:    func(*mygo.MenuItem, *mygo.Window) { go dt.app.downloadAndStartCore() },
		})
	case snap.Running:
		sub = append(sub,
			&mygo.MenuItem{ID: "core-restart", Label: "重启 Mihomo 内核", Click: func(*mygo.MenuItem, *mygo.Window) { go dt.restartCore() }},
			&mygo.MenuItem{ID: "core-stop", Label: "停止 Mihomo 内核", Click: func(*mygo.MenuItem, *mygo.Window) { go dt.stopCore() }},
		)
	default:
		sub = append(sub, &mygo.MenuItem{ID: "core-start", Label: "启动 Mihomo 内核", Click: func(*mygo.MenuItem, *mygo.Window) { go dt.startCore() }})
	}
	sub = append(sub,
		mygo.Separator(),
		&mygo.MenuItem{ID: "open-config-dir", Label: "打开配置目录", Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenPath(dt.app.configDir) }},
		&mygo.MenuItem{ID: "open-in-browser", Label: "在系统浏览器中打开面板", Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenExternal(dt.app.bootURL()) }},
	)
	return &mygo.MenuItem{ID: "core-menu", Label: "内核与数据", Badge: snap.CoreVersion, Submenu: sub}
}

func (dt *desktopTray) buildPrefsMenu() *mygo.MenuItem {
	cfg := dt.app.settings.Get()
	toggle := func(id, label string, checked, disabled bool, apply func(*DesktopSettings, bool)) *mygo.MenuItem {
		return &mygo.MenuItem{
			ID: id, Label: label, Type: mygo.MenuItemCheckbox, Checked: checked, Disabled: disabled, KeepOpen: true,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				want := item.IsChecked()
				dt.updateSetting(func(s *DesktopSettings) { apply(s, want) })
			},
		}
	}

	sub := []*mygo.MenuItem{
		{
			ID: "open-desktop-settings", Label: "打开桌面偏好设置…", Accelerator: "CmdOrCtrl+,",
			Click: func(*mygo.MenuItem, *mygo.Window) { dt.app.showSettingsWindow() },
		},
		mygo.Separator(),
		{
			ID: "open-at-login", Label: "开机自动启动", Type: mygo.MenuItemCheckbox, Checked: mygo.App.OpenAtLogin(), KeepOpen: true,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				want := item.IsChecked()
				if err := dt.app.setOpenAtLogin(want); err != nil {
					log.Printf("[glash-desktop] 设置开机自启失败: %v", err)
					item.SetChecked(!want)
					notifyDesktop(notifyCategoryApp, "设置开机自启失败", err.Error())
				}
			},
		},
		toggle("silent-start", "静默启动到托盘", cfg.SilentStart, false, func(s *DesktopSettings, v bool) { s.SilentStart = v }),
		toggle("close-to-tray", "关闭窗口缩小到托盘", cfg.CloseToTray, false, func(s *DesktopSettings, v bool) { s.CloseToTray = v }),
		toggle("auto-sys-proxy", "启动自动开启系统代理", cfg.AutoEnableSysProxy, !dt.app.sysProxy.Supported(), func(s *DesktopSettings, v bool) { s.AutoEnableSysProxy = v }),
	}
	if runtime.GOOS == "darwin" {
		sub = append(sub,
			mygo.Separator(),
			toggle("toggle-speed", "菜单栏显示实时网速", dt.showSpeed.Load(), false, func(s *DesktopSettings, v bool) { s.ShowMenuBarSpeed = v }),
			toggle("hide-dock-icon", "隐藏程序坞 (Dock) 图标", cfg.HideDockIcon, false, func(s *DesktopSettings, v bool) { s.HideDockIcon = v }),
		)
	}
	return &mygo.MenuItem{ID: "desktop-prefs", Label: "桌面偏好", Submenu: sub}
}

func (dt *desktopTray) modeMenuItem(mode, label string, checked, disabled bool) *mygo.MenuItem {
	return &mygo.MenuItem{
		ID: "mode:" + mode, Label: label, Type: mygo.MenuItemRadio, Checked: checked, Disabled: disabled, KeepOpen: true,
		Click: func(*mygo.MenuItem, *mygo.Window) { go dt.switchMode(mode) },
	}
}

func (dt *desktopTray) updateSetting(mutate func(*DesktopSettings)) {
	if saved, err := dt.app.settings.Update(mutate); err == nil {
		dt.app.applyDesktopSettings(saved)
	}
}

func (dt *desktopTray) toggleSystemProxy(enable bool, item *mygo.MenuItem) {
	if err := dt.app.setSystemProxyEnabled(enable); err != nil {
		log.Printf("[glash-desktop] 切换系统代理失败: %v", err)
		item.SetChecked(!enable)
		notifyDesktop(notifyCategoryProxy, "切换系统代理失败", err.Error())
	}
}

func (dt *desktopTray) switchMode(mode string) {
	if dt.monitor == nil {
		return
	}
	done, ok := dt.app.beginAction()
	if !ok {
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(dt.app.baseContext(), 5*time.Second)
	defer cancel()
	if err := dt.monitor.SwitchMode(ctx, mode); err != nil {
		log.Printf("[glash-desktop] 切换代理模式 %s 失败: %v", mode, err)
		notifyDesktop(notifyCategoryProxy, "切换代理模式失败", err.Error())
	}
}

func (dt *desktopTray) selectProxyNode(group, node string) {
	if dt.monitor == nil {
		return
	}
	done, ok := dt.app.beginAction()
	if !ok {
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(dt.app.baseContext(), 5*time.Second)
	defer cancel()
	if err := dt.monitor.SelectProxy(ctx, group, node); err != nil {
		log.Printf("[glash-desktop] 切换节点 %s -> %s 失败: %v", group, node, err)
		notifyDesktop(notifyCategoryProxy, "切换节点失败", err.Error())
	}
}

func (dt *desktopTray) runCoreAction(failTitle, okTitle, okBody string, fn func(context.Context) error) {
	if dt.monitor == nil || dt.app.quitting.Load() {
		return
	}
	done, ok := dt.app.beginAction()
	if !ok {
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(dt.app.baseContext(), 45*time.Second)
	defer cancel()
	if dt.app.quitting.Load() || ctx.Err() != nil {
		return
	}
	if err := fn(ctx); err != nil {
		if !dt.app.quitting.Load() {
			notifyDesktop(notifyCategoryCore, failTitle, err.Error())
		}
		return
	}
	if !dt.app.quitting.Load() {
		notifyDesktop(notifyCategoryCore, okTitle, okBody)
	}
}

func (dt *desktopTray) startCore() {
	if dt.monitor == nil {
		return
	}
	dt.runCoreAction("启动 Mihomo 失败", "Mihomo 已启动", "本地代理服务已就绪", dt.monitor.StartCore)
}

func (dt *desktopTray) restartCore() {
	if dt.monitor == nil {
		return
	}
	dt.runCoreAction("重启 Mihomo 失败", "Mihomo 已重启", "代理内核已重新加载", dt.monitor.RestartCore)
}

func (dt *desktopTray) stopCore() {
	if dt.monitor == nil || dt.app.quitting.Load() {
		return
	}
	done, ok := dt.app.beginAction()
	if !ok {
		return
	}
	defer done()
	err := dt.monitor.StopCore(func() error {
		ctx, cancel := context.WithTimeout(dt.app.baseContext(), 5*time.Second)
		defer cancel()
		return dt.app.disableSystemProxyIfEnabled(ctx)
	})
	if err != nil {
		if !dt.app.quitting.Load() {
			notifyDesktop(notifyCategoryCore, "停止 Mihomo 失败", err.Error())
		}
		return
	}
	dt.setTitle("")
	if !dt.app.quitting.Load() {
		notifyDesktop(notifyCategoryCore, "Mihomo 已停止", "已同时关闭系统代理")
	}
}
