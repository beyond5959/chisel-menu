package app

import (
	"strings"
	"time"

	"github.com/beyond5959/chisel-menu/internal/tunnel"
	"github.com/beyond5959/chisel-menu/internal/update"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	chshare "github.com/jpillora/chisel/share"
)

// Each sheet owns its view. The parent stays mounted, preserving scroll
// position, editor focus and drafts when the sheet is dismissed.
type screen struct {
	kind   string
	item   tunnel.Item
	parent *screen
	window *mygo.Window
	plan   *setup
	editor *editor
	logs   *logView
}

func (a *app) settings(tab int) {
	a.refreshLogin()
	a.tab.Set(tab)
	a.open("settings", tunnel.Item{})
}

func (a *app) open(kind string, t tunnel.Item) {
	next := &screen{kind: kind, item: t}
	if kind == "logs" {
		next.logs = newLog(a.store, t.Profile.ID)
		next.logs.read()
	}
	a.show(next)
}

func (a *app) edit(p *tunnel.Profile, duplicate bool) {
	var original *tunnel.Profile
	var draft tunnel.Profile
	if p == nil || duplicate {
		draft = tunnel.NewProfile(p)
	} else {
		draft = *p
		original = p
	}
	a.show(&screen{kind: "edit", editor: newEditor(a, draft, original)})
}

func (page *screen) options() mygo.WindowOptions {
	o := mygo.WindowOptions{Vibrancy: mygo.VibrancyGlass, Hidden: true, TitleBarStyle: mygo.TitleBarHidden}
	switch page.kind {
	case "settings":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 690, 412, 650, 352
	case "edit":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 580, 662, 520, 492
	case "setup":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 570, 650, 520, 460
	case "delete":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 450, 197, 450, 197
	case "details":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 560, 492, 520, 382
	case "logs":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 780, 522, 565, 332
	case "help":
		o.Width, o.Height, o.MinWidth, o.MinHeight = 660, 492, 480, 320
	}
	if page.parent != nil {
		o.Parent = page.parent.window
		o.Modal = true
	}
	return o
}

func (a *app) show(page *screen) {
	if a.blocked() {
		return
	}
	a.problem.Set("")
	a.notice.Set("")
	if a.panel != nil {
		a.panel.Close()
	}
	page.parent = a.screen
	a.screen = page
	o := page.options()
	o.Title = page.title(a)
	o.Content = ui.View(func() { a.windowView(page) })
	w := mygo.NewWindow(o)
	page.window = w
	tintGlass(w)
	w.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting && (a.busy.Peek() || a.screen != page) {
			e.PreventDefault()
		}
	})
	w.OnClosed(func() {
		if a.screen == page {
			a.screen = page.parent
			a.problem.Set("")
		}
	})
	mygo.App.Focus()
	w.Show()
	a.refresh()
}

func (a *app) back() {
	if a.busy.Peek() || a.screen == nil {
		return
	}
	a.problem.Set("")
	if plan := a.screen.plan; plan != nil && plan.back() {
		return
	}
	a.screen.window.Close()
}

func (a *app) windowView(page *screen) {
	glassBackground()
	a.shortcuts(a.back)
	ui.Column().Disabled(a.busy).Style(s.Width(s.Fill), s.Height(s.Fill), s.FontSize(13), s.Background(formFill)).Children(func() {
		ui.DynamicOn(a.locale.Get, func(string) {
			if page.window != nil {
				page.window.SetTitle(page.title(a))
			}
			// Extend the glass behind the traffic lights. A clear, un-tinted
			// title strip loses contrast on light wallpapers in dark mode.
			if page.kind != "settings" && page.kind != "setup" {
				bar := ui.Current().TitleBar()
				ui.Row().DragWindow().Style(row, s.Dynamic(func() s.Attr {
					b := bar.Get()
					height := max(32, b.Height)
					if page.parent != nil {
						height = max(42, height)
					}
					return s.Of(s.Height(height), s.Padding(0, max(pageInset, b.Right+14), 0, max(pageInset, b.Left+14)))
				})).Children(func() {
					ui.Text(page.title(a)).Style(s.FontWeight(s.Semibold), s.MaxLines(1), fill)
				})
				divider()
			}
			switch page.kind {
			case "settings":
				ui.Shortcut(0, ui.KeyEnter, a.back)
				a.settingsView()
			case "details":
				ui.Shortcut(0, ui.KeyEnter, a.back)
				a.details(page.item)
			case "logs":
				page.logs.view(a, page.item)
			case "edit":
				page.editor.view()
			case "setup":
				page.plan.view()
			case "delete":
				a.confirmDelete(page)
			case "help":
				codeView("Chisel " + chshare.BuildVersion + "\n" + string(resource("client-help.txt")))
				a.footer("action.close", nil)
			}
		})
	})
}

func (page *screen) title(a *app) string {
	switch page.kind {
	case "edit":
		if page.editor.original == nil {
			return a.t("action.add")
		}
		return a.t("action.editTunnel")
	case "setup":
		return a.t("setup.title")
	case "help":
		return a.t("options.client")
	default:
		return a.t("window."+page.kind, page.item.Profile.Name)
	}
}

func (a *app) bottomBar(content func()) {
	ui.Show(func() bool { return a.problem.Get() != "" || a.warnings.Get() != "" || a.notice.Get() != "" }, func() {
		ui.Column().Style(s.Padding(6, pageInset, 10)).Children(a.banner)
	})
	divider()
	ui.Row().Style(row, s.MinHeight(55), s.Padding(0, pageInset)).Children(func() {
		ui.Spacer()
		content()
	})
}

func (a *app) footer(closeKey string, extra func()) {
	a.bottomBar(func() {
		glassButton(a.t(closeKey), closeKey == "action.done").Style(s.MinWidth(68)).Disabled(a.busy).OnClick(a.back)
		if extra != nil {
			extra()
		}
	})
}

func scroll(content func()) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(20), s.Padding(16, pageInset)).Children(content)
}

var codeSurface = s.Of(s.Grow(1), s.MinHeight(0), s.Radius(10), s.Background(fieldFill), s.BorderWidth(1), s.BorderColor(hairline))
var codeStyle = s.Of(codeSurface, mono, s.NoWrap(true), s.Padding(12), s.Focused(s.BorderColor(s.Palette.Accent)))

func codeView(text string) {
	ui.TextArea(ui.NewSignal(text)).ReadOnly(true).Style(codeStyle, s.Margin(16, pageInset))
}

func hint(value string)    { ui.Text(value).Style(small) }
func warning(value string) { ui.Text(value).Style(small, s.TextColor(caution)) }
func line(label string, child func()) {
	formRow(func() {
		ui.Text(label).Style(s.Width(164), s.FontSize(13))
		ui.Column().Style(fill).Children(child)
	})
}

func valueLine(key, value string) {
	detailRow(func() {
		ui.Text(key).Style(s.NoShrink(true))
		ui.Text(value).Style(fill, s.TextAlign(s.End), s.TextColor(secondary)).Selectable()
	})
}

func (a *app) current(id string) (tunnel.Item, bool) {
	for _, t := range a.items.Get() {
		if t.Profile.ID == id {
			return t, true
		}
	}
	return tunnel.Item{}, false
}

func (a *app) details(item tunnel.Item) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(14, pageInset)).Children(func() {
		ui.Dynamic(func() {
			t, ok := a.current(item.Profile.ID)
			if !ok {
				warning(a.t("error.changed"))
				return
			}
			p := t.Profile
			group(func() {
				detailRow(func() { ui.Text(a.t("details.status")); ui.Spacer(); a.status(t.Status) })
				if t.Status.Note != "" {
					ui.Text(t.Status.Note).Style(small, s.PaddingBottom(8)).Selectable()
				}
				divider()
				valueLine(a.t("editor.serverSection"), p.Server)
				divider()
				pin := p.Fingerprint
				if pin == "" {
					pin = a.t("details.unset")
				}
				valueLine(a.t("editor.pin"), pin)
			})
			section(func() {
				ui.Text(a.t("rule.count", len(p.Rules))).Style(medium)
				if !p.Foreground() {
					ui.Spacer()
					link(a.t("action.runCopy"), terminalIcon).OnClick(func() { a.copy(t.Command, true) })
				}
			}, func() {
				for i, r := range p.Rules {
					if i > 0 {
						divider()
					}
					detailRow(func() {
						ui.Text(r.Summary()).Style(mono, fill).Selectable()
						if !r.Stdio() {
							iconButton(a.t("action.copyAddress"), copyIcon).OnClick(func() { a.copy(r.Address(), false) })
						}
					})
				}
				if p.Foreground() {
					hint(a.t("rule.foreground"))
					ui.Text(t.Command).Style(mono, s.Padding(5, 0, 8)).Selectable()
				}
			}, nil)
			group(func() {
				auth, login := "details.unset", "details.off"
				if p.User != "" {
					auth = "details.configured"
				}
				if p.Login {
					login = "details.on"
				}
				valueLine(a.t("details.login"), a.t(login))
				divider()
				valueLine(a.t("details.manager"), name)
				divider()
				valueLine(a.t("auth.title"), a.t(auth))
				divider()
				formRow(func() {
					compactButton(a.t("action.configFolder")).OnClick(func() { _ = mygo.Shell.OpenPath(t.Folder) })
					compactButton(a.t("action.viewLog")).OnClick(func() { a.open("logs", t) })
					ui.Spacer()
					compactButton(a.t("action.editTunnel")).Disabled(func() bool { return a.blocked() || a.working(p.ID) }).OnClick(func() { a.edit(&p, false) })
					compactButton(a.t("action.deleteShort")).Style(s.TextColor(danger)).Disabled(func() bool { return a.blocked() || a.working(p.ID) }).OnClick(func() { a.open("delete", t) })
				})
			})
		})
	})
	a.bottomBar(func() {
		ui.Dynamic(func() {
			t, ok := a.current(item.Profile.ID)
			if !ok {
				return
			}
			if !t.Profile.Foreground() && t.Status.Loaded {
				for _, op := range []string{"retry", "stats", "restart"} {
					key := op
					if op == "restart" {
						key = "reconnect"
					}
					compactButton(a.t("action." + key)).Disabled(func() bool { return a.blocked() || a.working(t.Profile.ID) }).OnClick(a.action(t, op))
				}
			}
			a.connectionButton(t)
		})
		glassButton(a.t("action.done"), true).Style(s.MinWidth(68)).OnClick(a.back)
	})
}

func (a *app) confirmDelete(page *screen) {
	t := page.item
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(14, pageInset), s.Gap(7)).Children(func() {
		ui.Text(a.t("delete.title", t.Profile.Name)).Style(medium, s.MaxLines(1)).Tooltip(t.Profile.Name)
		ui.Text(a.t("delete.message")).Style(s.FontSize(12), s.LineHeight(1.35))
		info := t.Profile.Server + " · " + t.Summary
		ui.Text(info).Style(small, s.MaxLines(1)).Tooltip(info)
	})
	a.footer("action.cancel", func() {
		glassButton(a.t("action.delete"), false).Style(s.MinWidth(68), s.TextColor(danger)).Disabled(a.blocked).OnClick(func() {
			a.perform(t.Profile.ID, operation{run: func() error { return a.store.Delete(t.Profile) }, done: func() {
				a.back()
				if page.parent != nil && page.parent.kind == "details" && a.screen == page.parent {
					a.back()
				}
			}})
		})
	})
}

type logView struct {
	store        tunnel.Store
	id           string
	live, follow *ui.Signal[bool]
	filter, text *ui.Signal[string]
	reading      bool
}

func newLog(store tunnel.Store, id string) *logView {
	return &logView{store: store, id: id, live: ui.NewSignal(true), follow: ui.NewSignal(true), filter: ui.NewSignal(""), text: ui.NewSignal("")}
}

func (v *logView) read() {
	if v.reading {
		return
	}
	v.reading = true
	go func() {
		text, err := v.store.Log(v.id)
		mygo.RunOnMain(func() {
			v.reading = false
			if err != nil {
				text = err.Error()
			}
			v.text.Set(text)
		})
	}()
}

func filtered(text, filter string) string {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return text
	}
	needle := strings.ToLower(filter)
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func (v *logView) view(a *app, t tunnel.Item) {
	ui.Row().Style(row, s.Gap(12), s.Padding(12, pageInset)).Children(func() {
		ui.Dynamic(func() {
			if current, ok := a.current(t.Profile.ID); ok {
				a.status(current.Status)
			}
		})
		ui.SearchField(v.filter).Placeholder(a.t("logs.filter")).Label(a.t("logs.filter")).Style(fill, searchStyle)
		ui.Checkbox(v.live, a.t("logs.live")).OnChange(func() {
			if v.live.Peek() {
				v.read()
			}
		})
		ui.Checkbox(v.follow, a.t("logs.follow"))
	})
	result := ui.NewSignal("")
	ui.Watch(func() string { return filtered(v.text.Get(), v.filter.Get()) }, func(text, _ string) { result.Set(text) })
	margin := s.Margin(0, pageInset, 16)
	ui.Show(func() bool { return result.Get() == "" }, func() {
		ui.Column().Style(codeSurface, margin, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			ui.Show(func() bool { return v.text.Get() == "" }, func() {
				icon("doc.text", 24).Color(secondary)
				hint(a.t("logs.empty"))
			}, func() {
				icon("magnifyingglass", 24).Color(secondary)
				hint(a.t("logs.noResults"))
			})
		})
	}, func() {
		box := ui.TextArea(result).ReadOnly(true).Style(codeStyle, margin)
		ui.Effect(func() {
			result.Get()
			if v.follow.Get() {
				box.ScrollTo(0, 1e7)
			}
		})
	})
	a.bottomBar(func() {
		hint(a.t("logs.tail"))
		compactButton(a.t("logs.finder")).OnClick(func() { mygo.Shell.ShowItemInFolder(t.LogPath) })
		glassButton(a.t("action.close"), false).OnClick(a.back)
	})
}

func installing(u update.Status) bool {
	switch u.State {
	case "downloading", "verifying", "restarting":
		return true
	}
	return false
}

func (a *app) check(op string) {
	u := a.updates.Perform(op)
	a.update.Set(u)
	if u.State == "finished" {
		mygo.App.Quit()
		return
	}
	if u.State == "checking" || installing(u) {
		time.AfterFunc(350*time.Millisecond, func() { mygo.RunOnMain(func() { a.check("progress") }) })
	}
}

func (a *app) updatesView() {
	group(func() {
		formRow(func() {
			ui.Text(a.t("updates.version", a.prefs.Version))
			ui.Spacer()
			compactButton(a.t("updates.check")).Disabled(func() bool { return a.blocked() || a.update.Get().State == "checking" }).OnClick(func() { a.check("check") })
		})
		ui.DynamicOn(a.update.Get, func(u update.Status) {
			if u.State == "idle" || u.State == "finished" {
				return
			}
			divider()
			ui.Column().Style(s.Gap(9), s.PaddingY(12)).Children(func() {
				switch u.State {
				case "available":
					ui.Text(a.t("updates.available", u.Version)).Style(medium)
					if u.Ready {
						hint(a.t("updates.hint"))
					} else {
						hint(a.t("updates.notReady"))
					}
					ui.Row().Style(row).Children(func() {
						compactButton(a.t("updates.notes")).OnClick(func() { _ = mygo.Shell.OpenExternal(u.Notes) })
						if u.Ready {
							glassButton(a.t("updates.install"), true).Disabled(a.cannotExit).OnClick(func() { a.check("install") })
						}
					})
				case "failed":
					msg := u.Error
					if msg == "" {
						msg = a.t("updates.failed")
					}
					warning(msg)
					ui.Row().Children(func() {
						compactButton(a.t("updates.releases")).OnClick(func() { _ = mygo.Shell.OpenExternal("https://github.com/beyond5959/chisel-menu/releases/latest") })
					})
				default:
					ui.Row().Style(row).Children(func() {
						if u.State == "checking" || installing(u) {
							ui.Spinner()
						}
						hint(a.t("updates."+u.State, a.prefs.Version))
					})
				}
			})
		})
	})
}
