package app

import (
	"strings"

	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const panelWidth = 406

func (a *app) menuWidth() int {
	if a.locale.Get() == "en" {
		return 448
	}
	return panelWidth
}

func panelSize(total, visible int, warning bool) int {
	// Header, list, space above the divider and the bottom toolbar.
	h := 68 + 13 + 1 + 43
	if visible == 0 {
		h += 85
	} else {
		h += min(visible, 5)*79 - 7
	}
	if total >= 5 {
		h += 38
	}
	if warning {
		h += 54
	}
	return h
}

var (
	row      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8))
	small    = s.Of(s.TextColor(s.Palette.Text.Alpha(0.72)), s.FontSize(11.5))
	medium   = s.Of(s.FontWeight(s.Semibold), s.FontSize(14))
	hairline = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.16))
	cardFill = s.LightDark(s.RGBA(250, 251, 254, .63), s.RGBA(255, 255, 255, .065))

	track     = s.LightDark(s.RGBA(0, 0, 0, 0.07), s.RGBA(0, 0, 0, 0.20))
	selection = s.LightDark(s.RGBA(255, 255, 255, 0.9), s.RGBA(255, 255, 255, 0.24))
)

var fill = s.Of(s.Grow(1), s.Shrink(1), s.MinWidth(0))
var mono = s.Of(s.Font("monospace"), s.FontSize(12))
var title = s.Of(s.FontWeight(s.Bold), s.FontSize(17))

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
	modes.Label(label).Style(s.Height(26), s.Radius(13), s.Background(track), s.BorderColor(hairline))
	for i := range choices {
		modes.Choice(i).Style(s.Radius(11), s.FontSize(12), s.Padding(1, 3), s.Checked(s.Background(selection), s.FontWeight(s.Semibold)))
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
		ui.Row().Style(row).Children(func() {
			ui.Text(message).Style(fill, small, s.MaxLines(3), s.Dynamic(func() s.Attr {
				if a.problem.Get() != "" {
					return s.TextColor(s.Palette.Danger)
				}
				return s.TextColor(s.Palette.Text)
			})).Tooltip(message).Selectable()
			ui.Show(func() bool { return a.problem.Get() != "" }, func() {
				ui.Button("×").Label(a.t("action.close")).OnClick(func() { a.problem.Set("") })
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
			ui.TextInput(query).Placeholder(a.t("menu.search")).Style(s.Margin(0, 15, 8), s.Height(30))
		})
		ui.Show(func() bool { return a.problem.Get() != "" || a.warnings.Get() != "" }, func() {
			ui.Column().Style(s.Height(54), s.Padding(0, 16)).Children(a.banner)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(7), s.Padding(0, 13)).Children(func() {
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
						ui.Text(a.t(key)).Style(s.TextColor(s.Palette.TextMuted))
					})
				}
			})
		})
		ui.Box().Style(s.Height(13))
		divider()
		ui.Row().Style(row, s.Padding(0, 16), s.Height(43), s.TextColor(s.Palette.Text.Alpha(.75))).Children(func() {
			plainButton(a.t("action.settings")).Tooltip(a.t("menu.settingsHelp")).OnClick(func() { a.settings(0) }).Children(func() {
				icon(gearIcon, 15)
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
	ui.Row().Style(row, s.Gap(5)).Children(func() {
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
	ui.Show(func() bool { return a.working(t.Profile.ID) }, func() {
		ui.Spinner().Label(t.Profile.Name)
	}, func() {
		glassButton(a.t(key), !t.Status.Loaded).Disabled(a.blocked).Tooltip(a.t(key+"Name", t.Profile.Name)).OnClick(a.action(t, op))
	})
}

func (a *app) tunnelRow(t tunnel.Item) {
	p := t.Profile
	ui.Row().Style(row, s.Height(72), s.Padding(0, 12), s.Radius(12), s.Background(cardFill), s.Hover(s.Background(track))).Children(func() {
		ui.Column().Style(fill, s.Gap(6)).Children(func() {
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
					icon(listIcon, 14)
				}
				text := ui.Text(t.Summary).Style(s.FontSize(12), s.Shrink(1), s.MinWidth(0), s.MaxLines(1))
				if copyable {
					text.Style(mono)
					icon(copyIcon, 14)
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
