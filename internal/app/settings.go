package app

import (
	"github.com/beyond5959/chisel-menu/internal/tunnel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	chshare "github.com/jpillora/chisel/share"
)

func (a *app) settingsView() {
	panes := []string{a.t("settings.general"), a.t("settings.tunnels"), a.t("updates.title")}
	symbols := []string{gearIcon, arrowsIcon, refreshIcon}
	bar := ui.Current().TitleBar()
	ui.Row().Style(s.Align(s.Stretch), s.Height(s.Fill), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Height(s.Fill), s.Width(184), s.Background(sidebarFill), s.Padding(0, 10), s.Gap(4)).Children(func() {
			ui.Row().DragWindow().Style(row, s.Padding(0, 8, 12), s.Dynamic(func() s.Attr { return s.PaddingTop(max(40, bar.Get().Bottom+12)) })).Children(func() {
				if a.logo != nil {
					ui.Image(a.logo).Style(s.Width(36), s.Height(36))
				}
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Semibold))
					hint("v" + a.prefs.Version)
				})
			})
			for i, label := range panes {
				if i == 2 {
					ui.Divider().Style(s.Background(hairline), s.Margin(3, 8))
				}
				plainButton(label).Disabled(a.blocked).Style(s.Justify(s.Start), s.Padding(0, 10), s.Height(32), s.Gap(9), s.Radius(9), s.Dynamic(func() s.Attr {
					if a.tab.Get() == i {
						return s.Of(s.Background(s.Palette.Accent.Alpha(.16)), s.FontWeight(s.Semibold))
					}
					return s.Background(s.Transparent)
				})).OnClick(func() { a.tab.Set(i) }).Children(func() {
					icon(symbols[i], 15).Color(linkColor)
					ui.Text(label)
				})
			}
		})
		ui.Box().Style(s.Width(1), s.Background(hairline))
		ui.Column().Style(fill, s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(a.tab.Get, func(tab int) {
				ui.Row().Style(row, s.Padding(0, pageInset), s.Height(70), s.PaddingTop(42)).Children(func() {
					ui.Text(panes[tab]).DragWindow().Style(title, fill)
					if tab == 1 {
						plainButton(a.t("action.add")).Style(compactStyle).Disabled(a.blocked).OnClick(func() { a.edit(nil, false) }).Children(func() {
							icon(plusIcon, 12)
							ui.Text(a.t("action.add"))
						})
					}
				})
				scroll([]func(){a.general, a.management, a.updatesView}[tab])
			})
			a.footer("action.done", nil)
		})
	})
}

func (a *app) general() {
	section(nil, func() {
		formRow(func() {
			icon(globeIcon, 16).Color(secondary)
			label := a.t("settings.language")
			ui.Text(label).Style(fill)
			ui.SelectNamed(a.language, languages, func(k string) string {
				switch k {
				case "zh-Hans":
					return "简体中文"
				case "en":
					return "English"
				}
				return a.t("language.system")
			}).Label(label).Style(pickerStyle).OnChange(func() { a.preference("language", a.language.Peek()) })
		})
		divider()
		formRow(func() {
			icon(themeIcon, 16).Color(secondary)
			label := a.t("settings.appearance")
			ui.Text(label).Style(fill)
			ui.SelectNamed(a.appearance, themes, func(k string) string { return a.t("appearance." + k) }).Label(label).Style(pickerStyle).OnChange(func() {
				a.preference("appearance", a.appearance.Peek())
			})
		})
		divider()
		formRow(func() {
			icon(powerIcon, 16).Color(secondary)
			label := a.t("settings.login")
			ui.Text(label).Style(fill)
			ui.Switch(a.login, "").Label(label).OnChange(a.changeLogin)
		})
	}, func() { hint(a.t("settings.independent")) })
	section(heading(a.t("options.client")), func() {
		formRow(func() {
			ui.Text("Chisel " + chshare.BuildVersion).Style(mono)
			ui.Spacer()
			compactButton(a.t("options.help")).OnClick(func() { a.open("help", tunnel.Item{}) })
		})
	}, nil)
}

func (a *app) management() {
	group(func() {
		ui.Dynamic(func() {
			if len(a.items.Get()) == 0 {
				ui.Row().Style(row, s.Justify(s.Center), s.MinHeight(68)).Children(func() { hint(a.t("menu.empty")) })
			}
			for i, t := range a.items.Get() {
				if i != 0 {
					divider()
				}
				p := t.Profile
				ui.Row().Style(row, s.MinHeight(53), s.Gap(6)).Disabled(func() bool { return a.blocked() || a.working(p.ID) }).Children(func() {
					ui.Column().Style(fill, s.Gap(3)).Children(func() {
						ui.Text(p.Name).Style(s.FontWeight(s.Medium), s.MaxLines(1)).Tooltip(p.Name + " · " + p.Server)
						ui.Text(t.Summary).Style(mono, small, s.MaxLines(1)).Tooltip(t.Summary)
					})
					compactButton(a.t("action.logs")).OnClick(func() { a.open("logs", t) })
					compactButton(a.t("action.details")).OnClick(func() { a.open("details", t) })
					compactButton(a.t("action.edit")).OnClick(func() { a.edit(&p, false) })
					iconButton(a.t("action.deleteName", p.Name), trashIcon).Style(compactStyle, s.Width(32), s.Padding(0)).Tooltip(a.t("window.delete")).OnClick(func() { a.open("delete", t) })
				})
			}
		})
	})
}
