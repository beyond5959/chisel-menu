package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	panelWidth  = 382
	panelHeight = 314
)

var (
	row    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	small  = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	medium = s.Of(s.FontWeight(s.Semibold), s.FontSize(14))
)

func (a *app) view() {
	ui.Watch(a.appearance.Get, func(mode, _ int) {
		sources := [...]mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}
		mygo.Theme.SetSource(sources[mode])
	})
	hide := func() { a.panel.Close() }
	ui.Shortcut(0, ui.KeyEscape, hide)
	ui.Shortcut(ui.Cmd, ui.KeyW, hide)
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
	a.controls()
}

func (a *app) controls() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.Padding(16), s.Gap(14)).Children(func() {
		ui.Row().Style(row).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(44), s.Height(44))
			}
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Chisel Menu").Style(s.FontWeight(s.Bold), s.FontSize(18))
				ui.Text("MyGo 原型 · 内置 Chisel 客户端").Style(small)
			})
			ui.Spacer()
			ui.Row().Style(row, s.Gap(5)).Children(func() {
				ui.Column().Style(s.Height(8), s.Width(8), s.Radius(4), s.Dynamic(func() s.Attr {
					st := a.state.Get()
					if st.reachable {
						return s.Background(s.Palette.Success)
					}
					if st.loaded {
						return s.Background(s.Palette.Warning)
					}
					return s.Background(s.Palette.TextMuted)
				})).Children(func() {})
				ui.Text(func() string {
					st := a.state.Get()
					switch {
					case st.reachable:
						return "已连接"
					case st.loaded && st.pid == "":
						return "未运行"
					case st.loaded:
						return "连接中"
					default:
						return "已停止"
					}
				}).Style(s.FontSize(13), s.FontWeight(s.Medium))
			})
		})
		ui.Column().Style(s.Background(s.Palette.Surface), s.Radius(13), s.Padding(14), s.Gap(10)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text("Docker 测试隧道").Style(medium)
				ui.Spacer()
				ui.Show(func() bool { return a.state.Get().loaded }, func() {
					ui.Button("断开").Disabled(a.busy).OnClick(func() { a.refresh(stop) })
				}, func() {
					ui.PrimaryButton("连接").Disabled(a.busy).OnClick(func() { a.refresh(start) })
				})
			})
			ui.Row().Style(row).Children(func() {
				endpoint("本机监听", localAddr)
				ui.Spacer()
				ui.Text("→").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(18))
				ui.Spacer()
				endpoint("容器目标", targetAddr)
			})
			ui.Divider()
			ui.Text(a.detail).Style(small)
		})
		ui.Row().Style(row).Children(func() {
			ui.Text("外观").Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.Spacer()
			ui.Segmented(a.appearance, "跟随系统", "浅色", "深色").FillEqually().Label("外观模式").Style(s.Width(280))
		})
		ui.Row().Style(row).Children(func() {
			ui.Text("退出应用后，隧道仍会在后台运行。").Style(small)
			ui.Spacer()
			ui.Button("退出应用").OnClick(mygo.App.Quit)
		})
	})
}

func endpoint(title, addr string) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text(title).Style(small)
		ui.Text(addr).Style(s.Font("monospace"), s.FontSize(13))
	})
}

func (a *app) detail() string {
	st := a.state.Get()
	switch {
	case a.problem.Get() != "":
		return a.problem.Get()
	case a.busy.Get():
		return "正在更新后台任务…"
	case !st.loaded:
		return "连接前，请先启动 Docker 测试服务。"
	case st.pid == "":
		return "后台进程未运行，请断开后重新连接。"
	case !st.reachable:
		return "等待服务响应，请检查 Docker 测试服务。"
	default:
		return fmt.Sprintf("后台进程 %s  ·  往返时间 %.1f ms", st.pid, float64(st.latency)/float64(time.Millisecond))
	}
}
