package main

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type flyoutPalette struct {
	cardStyle                                           s.Attr
	rowHover, rowActive, rowActiveBorder                s.Color
	emerald, sky, amber, rose, pillActiveBg, pillIdleBg s.Color
}

func newFlyoutPalette() flyoutPalette {
	cardRadius := pick[float32](runtime.GOOS == "windows", 8, 11)
	cardBg := s.LightDark(s.RGBA(255, 255, 255, 0.66), s.RGBA(255, 255, 255, 0.07))
	cardBorder := s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.10))
	return flyoutPalette{
		cardStyle:       s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Radius(cardRadius), s.Background(cardBg), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(8)),
		rowHover:        s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(255, 255, 255, 0.08)),
		rowActive:       s.LightDark(s.RGBA(16, 185, 129, 0.14), s.RGBA(16, 185, 129, 0.20)),
		rowActiveBorder: s.LightDark(s.RGBA(16, 185, 129, 0.34), s.RGBA(16, 185, 129, 0.42)),
		emerald:         s.LightDark(s.Hex("#059669"), s.Hex("#34d399")),
		sky:             s.LightDark(s.Hex("#0284c7"), s.Hex("#38bdf8")),
		amber:           s.LightDark(s.Hex("#d97706"), s.Hex("#fbbf24")),
		rose:            s.LightDark(s.Hex("#dc2626"), s.Hex("#f87171")),
		pillActiveBg:    s.LightDark(s.RGBA(16, 185, 129, 0.16), s.RGBA(16, 185, 129, 0.24)),
		pillIdleBg:      s.LightDark(s.RGBA(100, 116, 139, 0.14), s.RGBA(148, 163, 184, 0.18)),
	}
}

func (f *desktopFlyout) view() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	vibrant := c.Vibrancy()
	p := newFlyoutPalette()

	ui.Column().Style(s.Dynamic(func() s.Attr { return flyoutRootStyle(vibrant.Get()) })).Children(func() {
		f.renderHeader(p)
		f.renderHeroCard(p)
		f.renderModeSwitch()
		ui.Show(
			func() bool { return f.status.Get().Running && len(f.groupNames.Get()) > 0 },
			func() { f.renderNodeSwitcher(p) },
			func() { f.renderEmptyState(p) },
		)
		f.renderFooter()
	})
}

func (f *desktopFlyout) renderHeader(p flyoutPalette) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
		if f.brandBitmap != nil {
			ui.Image(f.brandBitmap).Style(s.Width(28), s.Height(28), s.Radius(7))
		}
		ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text("Glash").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				ui.Box().Style(s.Padding(2, 7), s.Radius(999), s.Dynamic(func() s.Attr {
					return s.Background(pick(f.status.Get().Running, p.pillActiveBg, p.pillIdleBg))
				})).Children(func() {
					ui.Text(func() string { return f.status.Get().Badge }).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
						return s.TextColor(pick(f.status.Get().Running, p.emerald, s.Palette.TextMuted))
					}))
				})
			})
			ui.Text(func() string { return f.status.Get().Sub }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		})
		ui.Button("控制台").Style(s.FontSize(12), s.Padding(5, 10)).OnClick(func() { f.Close(); f.app.showMainWindow() })
	})
}

func (f *desktopFlyout) renderHeroCard(p flyoutPalette) {
	ui.Column().Style(p.cardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text("系统代理").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				ui.Text(func() string { return f.status.Get().SysProxySub }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
			})
			ui.Switch(f.sysProxyOn, "").Label("系统代理").Disabled(!f.app.sysProxy.Supported()).OnChange(func() {
				if want := f.sysProxyOn.Peek(); want != f.app.sysProxy.Enabled() {
					go f.handleSystemProxyToggle(want)
				}
			})
		})
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				renderSpeedBadge("↓", p.emerald, f.downRate)
				renderSpeedBadge("↑", p.sky, f.upRate)
			})
			ui.Text(func() string {
				if v := f.status.Get().CoreVersion; v != "" {
					return "Mihomo " + v
				}
				return "内置内核就绪"
			}).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
		})
	})
}

func (f *desktopFlyout) renderModeSwitch() {
	ui.Segmented(f.modeIdx, "规则", "全局", "直连").FillEqually().Label("代理模式").
		Disabled(func() bool { return !f.status.Get().Running }).
		OnChange(func() {
			if mode := indexToMode(f.modeIdx.Peek()); mode != f.monitor.Snapshot().Mode {
				go f.handleModeSwitch(mode)
			}
		})
}

func (f *desktopFlyout) renderNodeSwitcher(p flyoutPalette) {
	ui.Column().Style(p.cardStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Box().Style(s.Grow(1)).Children(func() {
				ui.Select(f.selectedGroup, f.groupNames).Label("策略组").Style(s.Width(s.Fill)).OnChange(func() {
					grp := f.selectedGroup.Peek()
					f.nodeRows.Set(buildNodeRows(f.monitor.Snapshot().SelectorGroups, grp, f.monitor.DelaySnapshot()))
				})
			})
			ui.Button(func() string { return pick(f.testingSignal.Get(), "测速中…", "测速") }).
				Disabled(f.testingSignal).Style(s.FontSize(12), s.Padding(5, 10)).
				OnClick(func() { f.startDelayProbe(f.selectedGroup.Peek()) })
		})
		ui.ScrollView().Scrollbars(false).Style(s.Width(s.Fill), s.MaxHeight(220)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				ui.For(f.nodeRows, func(r flyoutNodeRow) string { return r.Group + "::" + r.Name }, func(r flyoutNodeRow) {
					f.renderNodeRow(r, p)
				})
			})
		})
	})
}

func (f *desktopFlyout) renderNodeRow(row flyoutNodeRow, p flyoutPalette) {
	delayText, delayCol := formatLatencyBadge(row.DelayMs, row.Selected, p.emerald, p.amber, p.rose)
	bg, bd := pick(row.Selected, p.rowActive, s.Transparent), pick(row.Selected, p.rowActiveBorder, s.Transparent)
	ui.ButtonBase().
		Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(7, 9), s.Radius(8),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(bd), s.Cursor(s.CursorPointer), s.Hover(s.Background(p.rowHover))).
		OnClick(func() { go f.handleNodeSelect(row.Group, row.Name) }).
		Children(func() {
			ui.Text(pick(row.Selected, "●", "○")).Style(s.FontSize(10), s.TextColor(pick(row.Selected, p.emerald, s.Palette.TextMuted)))
			ui.Text(row.Name).Style(s.Grow(1), s.FontSize(12), s.FontWeight(pick(row.Selected, s.Semibold, s.Regular)), s.TextColor(s.Palette.Text), s.MaxLines(1))
			if delayText != "" {
				ui.Text(delayText).Style(s.FontSize(11), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.TextColor(delayCol))
			}
		})
}

func (f *desktopFlyout) renderEmptyState(p flyoutPalette) {
	ui.Column().Style(s.Of(p.cardStyle, s.Align(s.Center), s.Padding(16, 14), s.Gap(8))).Children(func() {
		ui.Text(func() string {
			return pick(!f.status.Get().Initialized, "尚未导入订阅配置", "Mihomo 内核当前未运行")
		}).
			Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		ui.Text(func() string {
			return pick(!f.status.Get().Initialized, "打开控制台导入订阅或本地 YAML 后，即可在这里一键切节点与开关系统代理。", "点击下方按钮启动内核，或打开控制台查看排错日志。")
		}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Show(
			func() bool { return f.status.Get().Initialized },
			func() { ui.PrimaryButton("启动 Mihomo 内核").OnClick(func() { go f.handleCoreAction(false) }) },
			func() {
				ui.PrimaryButton("打开初始化向导").OnClick(func() { f.Close(); f.app.showMainWindow() })
			},
		)
	})
}

func (f *desktopFlyout) renderFooter() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Button(func() string { return pick(f.status.Get().Running, "重启内核", "启动内核") }).
				Style(s.FontSize(11), s.Padding(4, 8)).OnClick(func() { go f.handleCoreAction(f.status.Peek().Running) })
			ui.Button("偏好设置").Style(s.FontSize(11), s.Padding(4, 8)).OnClick(func() { f.Close(); f.app.showSettingsWindow() })
		})
		ui.Button("退出").Style(s.FontSize(11), s.Padding(4, 8)).OnClick(func() { mygo.App.Quit() })
	})
}

func renderSpeedBadge(arrow string, color s.Color, rate *ui.Signal[string]) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(arrow).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(color))
		ui.Text(rate).Style(s.FontSize(12), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text))
	})
}

func flyoutRootStyle(vibrant bool) s.Attr {
	base := s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(10))
	if vibrant {
		return base
	}
	if runtime.GOOS == "windows" {
		return s.Of(base, s.Background(s.LightDark(s.Hex("#f3f3f3"), s.Hex("#202020"))))
	}
	return s.Of(base, s.Background(s.Palette.Surface), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
}

func formatLatencyBadge(delayMs int, selected bool, goodCol, warnCol, badCol s.Color) (string, s.Color) {
	switch {
	case delayMs >= 400:
		return fmt.Sprintf("%d ms", delayMs), badCol
	case delayMs >= 150:
		return fmt.Sprintf("%d ms", delayMs), warnCol
	case delayMs > 0:
		return fmt.Sprintf("%d ms", delayMs), goodCol
	case delayMs < 0:
		return "超时", s.Palette.TextMuted
	case selected:
		return "当前", goodCol
	default:
		return "", s.Palette.TextMuted
	}
}
