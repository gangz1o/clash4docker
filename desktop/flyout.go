package main

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type flyoutNodeRow struct {
	Group    string
	Name     string
	Selected bool
	DelayMs  int // 0 = untested, >0 = ms, -1 = timeout
}

type flyoutHeaderState struct {
	Running, Initialized                 bool
	Badge, Sub, SysProxySub, CoreVersion string
}

type desktopFlyout struct {
	app     *desktopApp
	monitor *runtimeMonitor
	getTray func() *mygo.Tray

	mu          sync.Mutex
	panel       *mygo.Window
	probeCancel context.CancelFunc
	probeSeq    uint64

	status                          *ui.Signal[flyoutHeaderState]
	sysProxyOn, testingSignal       *ui.Signal[bool]
	modeIdx                         *ui.Signal[int]
	downRate, upRate, selectedGroup *ui.Signal[string]
	groupNames                      *ui.Signal[[]string]
	nodeRows                        *ui.Signal[[]flyoutNodeRow]
	brandBitmap                     *ui.Bitmap
}

var proxyModes = []string{"rule", "global", "direct"}

func newDesktopFlyout(a *desktopApp, mon *runtimeMonitor, getTray func() *mygo.Tray) *desktopFlyout {
	bmp, _ := ui.DecodeBitmapScaled(appIconPNG, 64)
	return &desktopFlyout{
		app: a, monitor: mon, getTray: getTray, brandBitmap: bmp,
		status:        ui.NewSignal(flyoutHeaderState{Badge: "待机", Sub: "点击控制台完成初始化", SysProxySub: "未接管系统网络流量"}),
		sysProxyOn:    ui.NewSignal(false),
		testingSignal: ui.NewSignal(false),
		modeIdx:       ui.NewSignal(0),
		downRate:      ui.NewSignal("0 B/s"),
		upRate:        ui.NewSignal("0 B/s"),
		selectedGroup: ui.NewSignal(""),
		groupNames:    ui.NewSignalFunc([]string(nil), slices.Equal),
		nodeRows:      ui.NewSignalFunc([]flyoutNodeRow(nil), slices.Equal),
	}
}

func (f *desktopFlyout) IsOpen() bool { return f.currentPanel() != nil }

func (f *desktopFlyout) Close() {
	if win := f.currentPanel(); win != nil {
		win.Close()
	}
}

func (f *desktopFlyout) Toggle() {
	if f.app != nil {
		f.app.ensureAwake()
	}
	if existing := f.currentPanel(); existing != nil {
		existing.Close()
		return
	}
	if f.monitor == nil || f.getTray == nil {
		return
	}
	tray := f.getTray()
	if tray == nil {
		return
	}

	opts := mygo.FlyoutOptions{
		Tray: tray, Placement: mygo.PlacementBottom, Gap: 6,
		Width: 336, Height: 460, MinWidth: 336, MaxWidth: 336, MinHeight: 240, MaxHeight: 580,
		FitContent: true, Focusable: true, Shadow: true, Content: ui.View(f.view),
	}
	switch runtime.GOOS {
	case "darwin":
		opts.Popover = true
	case "windows":
		opts.Placement, opts.Gap, opts.CornerRadius, opts.Vibrancy = mygo.PlacementTop, 8, 10, mygo.VibrancyMica
	default:
		opts.CornerRadius = 12
	}

	win := mygo.NewFlyout(opts)
	f.mu.Lock()
	f.panel = win
	f.mu.Unlock()

	f.monitor.SetActiveDemand(true)
	offSnap := f.monitor.OnSnapshot(f.syncFromSnapshot)
	offTraffic := f.monitor.OnTraffic(f.updateTraffic)

	var closeOnce sync.Once
	win.OnClosed(func() {
		closeOnce.Do(func() {
			var cancel context.CancelFunc
			var stillActive bool
			f.mu.Lock()
			if f.panel == win {
				f.panel = nil
				cancel = f.probeCancel
				f.probeCancel = nil
			} else {
				stillActive = f.panel != nil && !f.panel.IsDestroyed()
			}
			f.mu.Unlock()
			if cancel != nil {
				cancel()
			}
			offSnap()
			offTraffic()
			if !stillActive {
				f.monitor.SetActiveDemand(false)
			}
		})
	})

	f.syncFromSnapshot(f.monitor.Snapshot())
	f.updateTraffic(f.monitor.LastTraffic())
	f.monitor.RequestRefresh()
}

func (f *desktopFlyout) currentPanel() *mygo.Window {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.panel != nil && !f.panel.IsDestroyed() {
		return f.panel
	}
	return nil
}

func (f *desktopFlyout) updateUI(fn func()) {
	if win := f.currentPanel(); win != nil {
		win.Update(func() {
			if !win.IsDestroyed() {
				fn()
			}
		})
	}
}

func (f *desktopFlyout) syncFromSnapshot(snap traySnapshot) {
	if f.currentPanel() == nil {
		return
	}
	sysOn := f.app.sysProxy.Enabled()
	hdr := buildFlyoutHeaderState(snap, f.app.sysProxy.Supported(), sysOn)
	delays := f.monitor.DelaySnapshot()
	f.mu.Lock()
	probing := f.probeCancel != nil
	f.mu.Unlock()
	probing = probing || f.monitor.IsProbing()

	names := make([]string, len(snap.SelectorGroups))
	for i, g := range snap.SelectorGroups {
		names[i] = g.Name
	}

	f.updateUI(func() {
		f.status.Set(hdr)
		f.sysProxyOn.Set(sysOn)
		f.modeIdx.Set(modeToIndex(snap.Mode))
		f.testingSignal.Set(probing)
		f.groupNames.Set(names)

		curGroup := f.selectedGroup.Peek()
		if !slices.Contains(names, curGroup) {
			curGroup = ""
			if len(names) > 0 {
				curGroup = names[0]
			}
			f.selectedGroup.Set(curGroup)
		}
		f.nodeRows.Set(buildNodeRows(snap.SelectorGroups, curGroup, delays))
	})
}

func (f *desktopFlyout) updateTraffic(downBytes, upBytes int64) {
	if f.currentPanel() == nil {
		return
	}
	downText, upText := formatRateWithUnit(downBytes), formatRateWithUnit(upBytes)
	f.updateUI(func() {
		f.downRate.Set(downText)
		f.upRate.Set(upText)
	})
}

func (f *desktopFlyout) handleSystemProxyToggle(enable bool) {
	if err := f.app.setSystemProxyEnabled(enable); err != nil {
		log.Printf("[glash-desktop] 切换系统代理失败: %v", err)
		f.updateUI(func() { f.sysProxyOn.Set(!enable) })
		notifyDesktop(notifyCategoryProxy, "切换系统代理失败", err.Error())
	}
}

func (f *desktopFlyout) handleModeSwitch(mode string) {
	done, ok := f.app.beginAction()
	if !ok {
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(f.app.baseContext(), 5*time.Second)
	defer cancel()
	if err := f.monitor.SwitchMode(ctx, mode); err != nil {
		log.Printf("[glash-desktop] 切换代理模式 %s 失败: %v", mode, err)
		notifyDesktop(notifyCategoryProxy, "切换代理模式失败", err.Error())
	}
}

func (f *desktopFlyout) handleNodeSelect(group, node string) {
	done, ok := f.app.beginAction()
	if !ok {
		return
	}
	defer done()
	ctx, cancel := context.WithTimeout(f.app.baseContext(), 5*time.Second)
	defer cancel()
	if err := f.monitor.SelectProxy(ctx, group, node); err != nil {
		log.Printf("[glash-desktop] 切换节点 %s -> %s 失败: %v", group, node, err)
		notifyDesktop(notifyCategoryProxy, "切换节点失败", err.Error())
	}
}

func (f *desktopFlyout) handleCoreAction(restart bool) {
	if f.app != nil && f.app.quitting.Load() {
		return
	}
	done, ok := f.app.beginAction()
	if !ok {
		return
	}
	defer done()

	ctx, cancel := context.WithTimeout(f.app.baseContext(), 45*time.Second)
	defer cancel()
	if (f.app != nil && f.app.quitting.Load()) || ctx.Err() != nil {
		return
	}
	action, failTitle, okTitle, okBody := f.monitor.StartCore, "启动 Mihomo 失败", "Mihomo 已启动", "本地代理服务已就绪"
	if restart {
		action, failTitle, okTitle, okBody = f.monitor.RestartCore, "重启 Mihomo 失败", "Mihomo 已重启", "代理内核已重新加载"
	}
	if err := action(ctx); err != nil {
		if f.app == nil || !f.app.quitting.Load() {
			notifyDesktop(notifyCategoryCore, failTitle, err.Error())
		}
		return
	}
	if f.app == nil || !f.app.quitting.Load() {
		notifyDesktop(notifyCategoryCore, okTitle, okBody)
	}
}

func (f *desktopFlyout) startDelayProbe(group string) {
	win := f.currentPanel()
	if group == "" || f.monitor == nil || win == nil {
		return
	}
	probeCtx, cancel := context.WithCancel(f.app.baseContext())
	f.mu.Lock()
	if f.panel != win {
		f.mu.Unlock()
		cancel()
		return
	}
	f.probeSeq++
	seq, prevCancel := f.probeSeq, f.probeCancel
	f.probeCancel = cancel
	f.mu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}

	f.testingSignal.Set(true)
	go func() {
		defer func() {
			cancel()
			f.mu.Lock()
			if f.probeSeq == seq {
				f.probeCancel = nil
			}
			pending := f.probeCancel != nil
			f.mu.Unlock()
			probing := pending || f.monitor.IsProbing()
			f.updateUI(func() { f.testingSignal.Set(probing) })
		}()

		f.monitor.ProbeGroupDelays(probeCtx, group, func(delays map[string]int) {
			if f.currentPanel() != win || probeCtx.Err() != nil {
				return
			}
			snap := f.monitor.Snapshot()
			win.Update(func() {
				if !win.IsDestroyed() && f.selectedGroup.Peek() == group {
					f.nodeRows.Set(buildNodeRows(snap.SelectorGroups, group, delays))
				}
			})
		})
	}()
}

func buildNodeRows(groups []trayGroup, selectedGroup string, delays map[string]int) []flyoutNodeRow {
	for i := range groups {
		if groups[i].Name != selectedGroup {
			continue
		}
		g := &groups[i]
		rows := make([]flyoutNodeRow, len(g.All))
		for j, node := range g.All {
			rows[j] = flyoutNodeRow{Group: g.Name, Name: node, Selected: node == g.Now, DelayMs: delays[node]}
		}
		return rows
	}
	return nil
}

func buildFlyoutHeaderState(snap traySnapshot, sysSupported, sysOn bool) flyoutHeaderState {
	st := flyoutHeaderState{
		Running: snap.Running, Initialized: snap.Initialized, CoreVersion: snap.CoreVersion,
		Badge: "待机", Sub: "打开控制台导入订阅后即可使用", SysProxySub: "未接管系统流量 · 仅本地端口监听",
	}
	switch {
	case snap.CoreDownloading:
		st.Badge, st.Sub = "下载中", "正在下载 Mihomo 内核..."
	case !snap.MihomoExists:
		st.Badge, st.Sub = "缺内核", "右键托盘可一键下载内核"
	case snap.Running:
		st.Badge = "运行中"
		port := effectivePrimaryPort(snap.Ports)
		st.Sub = fmt.Sprintf("127.0.0.1:%d", port)
		if snap.ActiveProfile != "" {
			st.Sub = fmt.Sprintf("%s · :%d", truncateLabel(snap.ActiveProfile, 16), port)
		}
	case snap.Initialized:
		st.Badge, st.Sub = "已停止", "Mihomo 内核未运行"
	}
	if !sysSupported {
		st.SysProxySub = "当前平台暂不支持自动设置"
	} else if sysOn {
		httpPort, socksPort := effectiveProxyPorts(snap.Ports)
		st.SysProxySub = fmt.Sprintf("HTTP :%d · SOCKS :%d", httpPort, socksPort)
		if httpPort == socksPort {
			st.SysProxySub = fmt.Sprintf("已接管 HTTP/SOCKS · 127.0.0.1:%d", httpPort)
		}
	}
	return st
}

func modeToIndex(mode string) int { return max(0, slices.Index(proxyModes, mode)) }

func indexToMode(idx int) string { return proxyModes[pick(idx >= 0 && idx < len(proxyModes), idx, 0)] }

func pick[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
