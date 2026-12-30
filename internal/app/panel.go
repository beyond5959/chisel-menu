package app

import (
	"strings"

	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	panelWidth     = 406
	panelInset     = 13
	panelRowHeight = 72
	panelGap       = 7
	bannerHeight   = 62
)

func (a *app) menuWidth() int {
	if a.locale.Get() == "en" {
		return 448
	}
	return panelWidth
}

func panelSize(total, visible int, warning bool) int {
	// Header, list, space above the divider and the bottom toolbar.
	h := 68 + panelInset + 1 + 43
	if visible == 0 {
		h += 85
	} else {
		h += min(visible, 5)*(panelRowHeight+panelGap) - panelGap
	}
	if total >= 5 {
		h += 38
	}
	if warning {
		h += bannerHeight
	}
	return h
}

func glassBackground() {
	c := ui.Current()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() && !c.Preferences().ReduceTransparency && !c.Preferences().HighContrast {
			return s.Background(s.Transparent)
		}
		return s.Background(s.Palette.Background)
	}))
}

func segments(selected *ui.Signal[int], label string, choices ...string) *ui.ChoiceElement {
	modes := ui.Segmented(selected, choices...).FillEqually()
	modes.Label(label).Style(s.Height(26), s.Radius(13), s.Padding(2), s.Background(track), s.BorderWidth(0))
	for i := range choices {
		modes.Choice(i).Style(s.Radius(11), s.FontSize(12), s.Padding(1, 3), s.Checked(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), s.FontWeight(s.Semibold)))
	}
	return modes
}

func (a *app) shortcuts(close func()) {
	ui.Shortcut(0, ui.KeyEscape, close)
	ui.Shortcut(ui.Cmd, ui.KeyW, close)
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)
}

func (a *app) view() {
	a.shortcuts(func() {
		if a.panel != nil {
			a.panel.Close()
		}
	})
	ui.DynamicOn(a.locale.Get, func(string) { a.controls() })
}

func (a *app) banner() {
	message := func() string {
		if p := a.problem.Get(); p != "" {
			return p
		}
		if n := a.notice.Get(); n != "" && a.warnings.Get() == "" {
			return n
		}
		return a.warnings.Get()
	}
	ui.Show(func() bool { return message() != "" }, func() {
		ui.Row().Style(row, s.MinHeight(36), s.Padding(4, 9), s.Radius(9), s.Background(cardFill)).Children(func() {
			ui.Show(func() bool { return a.problem.Get() != "" }, func() {
				icon("exclamationmark.circle.fill", 14).Color(danger)
			})
			ui.Text(message).Style(fill, small, s.MaxLines(3), s.Dynamic(func() s.Attr {
				if a.problem.Get() != "" {
					return s.TextColor(danger)
				}
				return s.TextColor(s.Palette.Text)
			})).Tooltip(message).Selectable()
			ui.Show(func() bool { return a.problem.Get() != "" }, func() {
				iconButton(a.t("action.close"), "xmark.circle.fill").OnClick(func() { a.problem.Set("") })
			})
		})
	})
}

func (a *app) controls() {
	glassBackground()
	query := ui.NewSignal("")
	filteredItems := func() []tunnel.Item {
		items := a.items.Get()
		if len(items) < 5 || query.Get() == "" {
			return items
		}
		var result []tunnel.Item
		for _, t := range items {
			if matches(t.Profile, query.Get()) {
				result = append(result, t)
			}
		}
		return result
	}
	ui.Watch(func() mygo.Size {
		return mygo.Size{Width: a.menuWidth(), Height: panelSize(len(a.items.Get()), len(filteredItems()), a.problem.Get() != "" || a.warnings.Get() != "")}
	}, func(size, _ mygo.Size) {
		if a.panel != nil {
			a.panel.SetSize(size.Width, size.Height)
		}
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(row, s.Gap(10), s.Height(68), s.Padding(0, 17)).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(40), s.Height(40))
			}
			ui.Column().Style(fill, s.Gap(2)).Children(func() {
				ui.Text("Chisel").Style(title)
				ui.Text(func() string {
					items := a.items.Get()
					n, _ := counts(items)
					return a.t("menu.summary", n, len(items))
				}).Style(small)
			})
			glassAction(a.t("action.add"), plusIcon, true).Style(s.Height(29), s.Radius(15)).Disabled(a.blocked).OnClick(func() { a.edit(nil, false) })
		})
		ui.Show(func() bool { return len(a.items.Get()) >= 5 }, func() {
			ui.SearchField(query).Placeholder(a.t("menu.search")).Label(a.t("menu.search")).Style(searchStyle, s.Margin(0, panelInset, 8))
		})
		ui.Show(func() bool { return a.problem.Get() != "" || a.warnings.Get() != "" }, func() {
			ui.Column().Style(s.Height(bannerHeight), s.Padding(0, panelInset, panelGap), s.Justify(s.Center)).Children(a.banner)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(panelGap), s.Padding(0, panelInset)).Children(func() {
			ui.Dynamic(func() {
				items := filteredItems()
				for _, t := range items {
					a.tunnelRow(t)
				}
				if len(items) == 0 {
					key := "menu.empty"
					if len(a.items.Get()) > 0 {
						key = "menu.noResults"
					}
					ui.Column().Style(s.Height(85), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(a.t(key)).Style(s.TextColor(secondary), s.FontSize(13))
					})
				}
			})
		})
		ui.Box().Style(s.Height(panelInset))
		divider()
		ui.Row().Style(row, s.Padding(0, 16), s.Height(43), s.TextColor(s.Palette.Text.Alpha(.75))).Children(func() {
			plainButton(a.t("action.settings")).Tooltip(a.t("menu.settingsHelp")).OnClick(func() { a.settings(0) }).Children(func() {
				icon(gearIcon, 15).Color(secondary)
				ui.Text(a.t("action.settings"))
			})
			iconButton(a.t("menu.refresh"), refreshIcon).OnClick(func() { a.refresh(); a.message(a.t("notice.refreshed")) })
			ui.Text(a.notice).Style(small, fill, s.TextAlign(s.End), s.MaxLines(1)).Tooltip(a.notice.Get)
			iconButton(a.t("menu.quitLabel"), powerIcon).Disabled(a.cannotExit).Tooltip(a.t("menu.quitHelp")).OnClick(mygo.App.Quit)
		})
	})
}

func matches(p tunnel.Profile, q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	if strings.Contains(strings.ToLower(p.Name+" "+p.Server), q) {
		return true
	}
	for _, r := range p.Rules {
		if strings.Contains(strings.ToLower(r.Summary()+" "+r.Kind), q) {
			return true
		}
	}
	return false
}

func (a *app) status(st tunnel.Snapshot) {
	color := s.Palette.TextMuted
	key := st.State
	switch key {
	case "connected":
		color = s.Palette.Success
	case "retrying":
		color = s.Palette.Warning
		key = "connecting"
	case "error":
		color = s.Palette.Danger
	}
	ui.Row().Style(row, s.Gap(5), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(color))
		text := a.t("state." + key)
		if st.Latency != "" {
			text += "  " + st.Latency
		}
		hint := st.Note
		if hint == "" {
			hint = a.t("state.latency")
		}
		ui.Text(text).Style(small, s.MaxLines(1)).Tooltip(hint)
	})
}

func (a *app) cannotExit() bool { return len(a.pending.Get()) > 0 || installing(a.update.Get()) }
func (a *app) blocked() bool    { return a.busy.Get() || installing(a.update.Get()) }
func (a *app) action(t tunnel.Item, op string) func() {
	return func() {
		id := t.Profile.ID
		a.perform(id, operation{run: func() error { return a.store.Control(id, op) }, refreshSoon: op == "start" || op == "restart"})
	}
}

func (a *app) connectionButton(t tunnel.Item) {
	if t.Profile.Foreground() {
		glassButton(a.t("action.runCopy"), false).OnClick(func() { a.copy(t.Command, true) })
		return
	}
	key, op := "action.connect", "start"
	if t.Status.Loaded {
		key, op = "action.disconnect", "stop"
	}
	width := 60
	if a.locale.Get() == "en" {
		width = 96
	}
	ui.Show(func() bool { return a.working(t.Profile.ID) }, func() {
		ui.Row().Style(s.Width(width), s.Justify(s.Center)).Children(func() { ui.Spinner().Label(t.Profile.Name) })
	}, func() {
		button := glassButton(a.t(key), false).Style(s.Width(width), s.PaddingX(8), s.Height(26), s.Radius(13))
		if !t.Status.Loaded {
			button.Style(s.TextColor(linkColor))
		}
		button.Disabled(a.blocked).Tooltip(a.t(key+"Name", t.Profile.Name)).OnClick(a.action(t, op))
	})
}

func (a *app) tunnelRow(t tunnel.Item) {
	p := t.Profile
	ui.Row().Style(row, cardStyle, s.Height(panelRowHeight), s.Padding(0, 9, 0, 11), s.Hover(s.Background(cardHover))).Children(func() {
		ui.Column().Style(fill, s.Gap(7)).Children(func() {
			ui.Row().Style(row).Children(func() {
				ui.Text(p.Name).Style(medium, s.Shrink(1), s.MinWidth(0), s.MaxLines(1)).Tooltip(p.Name + " · " + p.Server)
				a.status(t.Status)
			})
			copyable := len(p.Rules) == 1 && !p.Foreground()
			help := a.t("action.details")
			if copyable {
				help = a.t("action.copyAddress")
			}
			plainButton(t.Summary).Tooltip(help).Style(s.Padding(0), s.MinHeight(17), s.Justify(s.Start), s.TextColor(s.Palette.Text.Alpha(.7))).OnClick(func() {
				if copyable {
					a.copy(p.Rules[0].Address(), false)
				} else {
					a.open("details", t)
				}
			}).Children(func() {
				if !copyable {
					icon(listIcon, 13).Color(secondary)
				}
				text := ui.Text(t.Summary).Style(s.FontSize(12), s.Shrink(1), s.MinWidth(0), s.MaxLines(1))
				if copyable {
					text.Style(mono)
					icon(copyIcon, 13).Color(secondary)
				}
			})
		})
		a.connectionButton(t)
		iconButton(a.t("action.moreName", p.Name), moreIcon).Tooltip(a.t("action.more")).Menu(func(m *ui.Menu) { a.more(m, t) }).Disabled(func() bool { return a.blocked() || a.working(p.ID) })
	})
}

func (a *app) more(m *ui.Menu, t tunnel.Item) {
	m.Item(a.t("action.detailsMenu")).OnClick(func() { a.open("details", t) })
	m.Item(a.t("action.logsMenu")).OnClick(func() { a.open("logs", t) })
	m.Separator()
	for _, r := range t.Profile.Rules {
		if !r.Stdio() {
			m.Item(a.t("action.copy") + " " + r.Summary()).OnClick(func() { a.copy(r.Address(), false) })
		}
	}
	m.Item(a.t("action.runCopy")).OnClick(func() { a.copy(t.Command, true) })
	if !t.Profile.Foreground() {
		m.Separator()
		m.Item(a.t("action.reconnect")).OnClick(a.action(t, "restart"))
		if t.Status.Loaded {
			m.Item(a.t("action.retry")).OnClick(a.action(t, "retry"))
			m.Item(a.t("action.stats")).OnClick(a.action(t, "stats"))
		}
	}
	m.Separator()
	m.Item(a.t("action.editMenu")).OnClick(func() { a.edit(&t.Profile, false) })
	m.Item(a.t("action.duplicate")).OnClick(func() { a.edit(&t.Profile, true) })
	m.Item(a.t("action.deleteMenu")).Danger().OnClick(func() { a.open("delete", t) })
}
