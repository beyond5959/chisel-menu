package app

import (
	"slices"
	"strings"

	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type textField = ui.Signal[string]
type toggleField = ui.Signal[bool]

type editor struct {
	a                                                   *app
	id                                                  string
	original                                            *tunnel.Profile
	tab, selected                                       *ui.Signal[int]
	rules                                               *ui.Signal[[]*ruleFields]
	name, server, pin, user, password                   *textField
	login, connect, removeAuth                          *toggleField
	proxy, hostname, query, headers, sni, ca, cert, key *textField
	keepAlive, maxRetry, minDelay, maxDelay             *textField
	skip, unpinned, pid, verbose, tuning                *toggleField
	env                                                 map[string]*textField

	receipt      *ui.Signal[receipt]
	deployment   *ui.Signal[int]
	bind, listen *textField
}

type ruleFields struct {
	id                              string
	kind, bind, local, target, port *textField
	direction                       *ui.Signal[int]
	custom                          *toggleField
}

func newRule(r tunnel.Rule) *ruleFields {
	d := 0
	if r.Reverse {
		d = 1
	}
	return &ruleFields{id: r.ID, kind: ui.NewSignal(r.Kind), direction: ui.NewSignal(d),
		bind: ui.NewSignal(r.Bind), local: ui.NewSignal(r.Local), target: ui.NewSignal(r.Target), port: ui.NewSignal(r.Port),
		custom: ui.NewSignal(r.Local != "" && r.Local != r.Port)}
}

func (f *ruleFields) value() tunnel.Rule {
	r := tunnel.Rule{ID: f.id, Kind: f.kind.Get(), Reverse: f.direction.Get() == 1, Bind: f.bind.Get(), Local: f.local.Get(), Target: f.target.Get(), Port: f.port.Get()}
	if r.Stdio() {
		r.Reverse = false
	}
	if !r.SOCKS() && !r.Stdio() && !f.custom.Get() {
		r.Local = strings.TrimSpace(r.Port)
	}
	return r
}

func newEditor(a *app, p tunnel.Profile, original *tunnel.Profile) *editor {
	o, h := p.Options, p.HTTP
	var rules []*ruleFields
	for _, r := range p.Rules {
		rules = append(rules, newRule(r))
	}
	e := &editor{a: a, id: p.ID, original: original, tab: ui.NewSignal(0), selected: ui.NewSignal(0),
		rules: ui.NewSignalFunc(rules, slices.Equal[[]*ruleFields]),
		name:  ui.NewSignal(p.Name), server: ui.NewSignal(p.Server), pin: ui.NewSignal(p.Fingerprint),
		user: ui.NewSignal(p.User), password: ui.NewSignal(""), login: ui.NewSignal(p.Login), connect: ui.NewSignal(true), removeAuth: ui.NewSignal(false),
		proxy: ui.NewSignal(h.Proxy), hostname: ui.NewSignal(o.Hostname), headers: ui.NewSignal(h.Headers), query: ui.NewSignal(h.Query),
		sni: ui.NewSignal(o.SNI), ca: ui.NewSignal(o.CA), cert: ui.NewSignal(o.Cert), key: ui.NewSignal(o.Key),
		keepAlive: ui.NewSignal(o.KeepAlive), maxRetry: ui.NewSignal(o.MaxRetryCount), minDelay: ui.NewSignal(o.MinRetryInterval), maxDelay: ui.NewSignal(o.MaxRetryInterval),
		skip: ui.NewSignal(o.SkipVerify), unpinned: ui.NewSignal(o.AllowUnpinned), pid: ui.NewSignal(o.PID), verbose: ui.NewSignal(o.Verbose),
		tuning: ui.NewSignal(false), env: map[string]*textField{}, receipt: ui.NewSignal(receipt{}),
		bind: ui.NewSignal(""), listen: ui.NewSignal("8080"), deployment: ui.NewSignal(0),
	}
	for _, v := range tunnel.Variables {
		k := "CHISEL_" + v.Key
		e.env[k] = ui.NewSignal(o.Environment[k])
	}
	return e
}

// Build an independent value so edits can never mutate the original snapshot
// used for stale-write protection, or race a save already on the worker queue.
func (e *editor) draft() tunnel.Profile {
	o := tunnel.ClientOptions{
		KeepAlive: e.keepAlive.Get(), MaxRetryCount: e.maxRetry.Get(), MinRetryInterval: e.minDelay.Get(), MaxRetryInterval: e.maxDelay.Get(),
		Hostname: e.hostname.Get(), SNI: e.sni.Get(), CA: e.ca.Get(), Cert: e.cert.Get(), Key: e.key.Get(),
		SkipVerify: e.skip.Get(), AllowUnpinned: e.unpinned.Get(), PID: e.pid.Get(), Verbose: e.verbose.Get(), Environment: map[string]string{},
	}
	for k, field := range e.env {
		if field.Get() != "" {
			o.Environment[k] = field.Get()
		}
	}
	p := tunnel.Profile{ID: e.id, Name: e.name.Get(), Server: e.server.Get(), User: e.user.Get(), Fingerprint: e.pin.Get(), Login: e.login.Get(),
		Options: o, HTTP: tunnel.HTTPOptions{Proxy: e.proxy.Get(), Headers: e.headers.Get(), Query: e.query.Get()}}
	for _, r := range e.rules.Get() {
		p.Rules = append(p.Rules, r.value())
	}
	return p
}

func (e *editor) foreground() bool {
	for _, f := range e.rules.Get() {
		if strings.HasPrefix(f.kind.Get(), "stdio") {
			return true
		}
	}
	return false
}

func (e *editor) dropsAuth() bool {
	return e.original != nil && e.original.User != "" && strings.TrimSpace(e.user.Get()) == ""
}

func (e *editor) review() tunnel.Review {
	return e.draft().Review(e.original, e.password.Get())
}

func (e *editor) save() {
	if e.a.blocked() || (e.dropsAuth() && !e.removeAuth.Peek()) {
		return
	}
	p := e.draft()
	connect := e.original == nil && e.connect.Peek() && !p.Foreground()
	edit := tunnel.Edit{Draft: p, Password: e.password.Peek(), Connect: connect,
		Original: e.original, RemoveAuth: e.removeAuth.Peek()}
	e.a.perform(e.id, operation{run: func() error { return e.a.store.Save(edit) }, done: e.a.back, refreshSoon: true})
}

func (e *editor) view() {
	a := e.a
	ui.Row().Style(row, s.Height(50), s.Justify(s.Center)).Children(func() {
		ui.DynamicOn(func() int { return len(e.rules.Get()) }, func(n int) {
			w := 306
			if a.locale.Peek() == "en" {
				w = 394
			}
			ui.Column().Style(s.Width(w)).Children(func() {
				segments(e.tab, a.t("action.editTunnel"), a.t("editor.connection"), a.t("rule.count", n), a.t("editor.advanced")).Choice(1).Style(s.Grow(1.5))
			})
		})
	})
	divider()
	ui.DynamicOn(e.tab.Get, func(tab int) {
		scroll([]func(){e.connection, e.rulesView, e.advanced}[tab])
	})
	ui.Show(e.foreground, func() {
		ui.Text(a.t("rule.foreground")).Style(small, s.Padding(6, pageInset, 10))
	})
	a.footer("action.cancel", func() {
		ui.Dynamic(func() {
			key := "action.save"
			if e.original != nil {
				key = "action.saveChanges"
			} else if e.connect.Get() && !e.foreground() {
				key = "action.saveConnect"
			}
			glassButton(a.t(key), true).Disabled(func() bool { return a.blocked() || (e.dropsAuth() && !e.removeAuth.Get()) }).OnClick(e.save)
		})
	})
	ui.Shortcut(ui.Cmd, ui.KeyS, e.save)
	ui.Shortcut(0, ui.KeyEnter, e.save)
}

func field(label string, x *textField, prompt string) ui.Element {
	var input ui.Element
	formRow(func() {
		ui.Text(label)
		input = ui.TextInput(x).Placeholder(prompt).Label(label).Style(inputStyle, fill)
	})
	return input
}

func (e *editor) connection() {
	a := e.a
	ui.Column().Style(s.Gap(10)).Children(e.serverFields)
	section(heading(a.t("auth.title")), func() {
		field(a.t("auth.user"), e.user, a.t("auth.userHint")).OnChange(func() { e.removeAuth.Set(false) })
		divider()
		line(a.t("auth.password"), func() {
			ui.DynamicOn(func() string {
				if e.original == nil || e.original.User == "" {
					return "auth.hint"
				}
				if e.review().NeedsPassword {
					return "auth.reenter"
				}
				return "auth.keep"
			}, func(h string) {
				ui.TextInput(e.password).Password(true).Placeholder(a.t(h)).Label(a.t("auth.password")).Style(inputStyle)
			})
		})
		ui.Show(e.dropsAuth, func() { ui.Checkbox(e.removeAuth, a.t("auth.remove")).Style(s.TextColor(danger), s.MarginY(8)) })
	}, func() { hint(a.t("auth.help")) })
	ui.Show(func() bool { return !e.foreground() }, func() {
		group(func() {
			switchRow(a.t("editor.login"), e.login)
			if e.original == nil {
				divider()
				switchRow(a.t("editor.connect"), e.connect)
			}
			if e.original != nil {
				ui.Dynamic(func() {
					if t, ok := a.current(e.id); ok && t.Status.Loaded {
						if e.review().Reconnect {
							ui.Text(a.t("editor.reconnect")).Style(small, s.TextColor(caution), s.PaddingBottom(8))
						} else {
							ui.Text(a.t("editor.unchanged")).Style(small, s.PaddingBottom(8))
						}
					}
				})
			}
		})
	})
}

func (e *editor) serverFields() {
	a := e.a
	section(func() {
		ui.Text(a.t("editor.serverSection")).Style(medium)
		ui.Spacer()
		link(a.t("editor.setup"), terminalIcon).OnClick(e.showSetup)
	}, func() {
		field(a.t("editor.name"), e.name, a.t("editor.nameHint"))
		divider()
		field(a.t("editor.server"), e.server, "https://tunnel.example.com")
		divider()
		field(a.t("editor.pin"), e.pin, a.t("editor.pinHint")).Tooltip(a.t("editor.pinHelp"))
	}, nil)
	ui.Dynamic(func() {
		r, pin := e.receipt.Get(), e.pin.Get()
		legacy := strings.Contains(pin, ":")
		unpinned := pin == "" && e.unpinned.Get()
		if r.scope == "" && !legacy && !unpinned {
			return
		}
		ui.Column().Style(s.PaddingX(groupInset), s.Gap(4)).Children(func() {
			if r.scope != "" {
				if r.scope == e.review().Scope {
					hint(r.message)
				} else {
					warning(a.t("setup.changed"))
				}
			}
			if legacy {
				hint(a.t("options.legacy"))
			}
			if unpinned {
				warning(a.t("options.pinWarning"))
			}
		})
	})
	group(func() {
		plainButton(a.t("rule.count", len(e.rules.Peek()))).Style(s.Height(36), s.Padding(0)).OnClick(func() { e.tab.Set(1) }).Children(func() {
			icon(arrowsIcon, 15).Color(secondary)
			ui.Text(func() string { return a.t("rule.count", len(e.rules.Get())) })
			ui.Text(func() string { return e.rules.Get()[0].value().Summary() }).Style(fill, mono, small, s.MaxLines(1), s.TextAlign(s.End))
			icon(nextIcon, 11).Color(secondary)
		})
	})
}

func (e *editor) addRule() {
	f := newRule(tunnel.NewProfile(nil).Rules[0])
	f.port.Set("")
	e.rules.Set(append(slices.Clone(e.rules.Peek()), f))
	e.selected.Set(len(e.rules.Peek()) - 1)
}

func (e *editor) removeRule(i int) {
	items := e.rules.Peek()
	if len(items) < 2 {
		return
	}
	if i <= e.selected.Peek() {
		e.selected.Set(max(0, e.selected.Peek()-1))
	}
	e.rules.Set(slices.Delete(slices.Clone(items), i, i+1))
}

func (e *editor) rulesView() {
	a := e.a
	section(func() {
		ui.Text(func() string { return a.t("rule.count", len(e.rules.Get())) }).Style(medium)
		ui.Spacer()
		link(a.t("rule.add"), plusIcon).OnClick(e.addRule)
	}, func() {
		ui.Dynamic(func() {
			for i, f := range e.rules.Get() {
				if i > 0 {
					divider()
				}
				formRow(func() {
					summary := func() string { return f.value().Summary() }
					ui.ButtonBase().Label(summary).Style(row, fill, s.Height(34), s.Justify(s.Start)).OnClick(func() { e.selected.Set(i) }).Children(func() {
						ui.Show(func() bool { return e.selected.Get() == i }, func() {
							ui.Box().Style(s.Background(s.Palette.Accent), s.Width(14), s.Height(14), s.Radius(7), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								icon(tickIcon, 9).Color(s.Palette.AccentText)
							})
						}, func() {
							ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.TextMuted))
						})
						ui.Text(summary).Style(mono, fill, s.MaxLines(1)).Tooltip(summary)
					})
					iconButton(a.t("rule.remove"), minusIcon).Disabled(len(e.rules.Get()) == 1).OnClick(func() { e.removeRule(i) })
				})
			}
		})
	}, func() { hint(a.t("rule.shared")) })
	ui.DynamicOn(func() *ruleFields { return e.rules.Get()[e.selected.Get()] }, func(f *ruleFields) { f.view(a) })
	ui.Dynamic(func() {
		var others []tunnel.Profile
		for _, t := range a.items.Get() {
			others = append(others, t.Profile)
		}
		if len(others) == 0 {
			return
		}
		if message := e.draft().Conflict(others); message != "" {
			warning(message)
		}
	})
}

func exposed(host string) bool {
	switch strings.TrimSpace(host) {
	case "127.0.0.1", "::1", "[::1]", "localhost":
		return false
	}
	return true
}

func (f *ruleFields) view(a *app) {
	section(heading(a.t("rule.edit")), func() {
		formRow(func() {
			ui.Text(a.t("rule.kind")).Style(fill)
			ui.SelectNamed(f.kind, tunnel.Kinds, tunnel.KindTitle).Label(a.t("rule.kind")).Style(pickerStyle)
		})
		previous := f.kind.Peek()
		ui.Watch(f.kind.Get, func(k, _ string) {
			r := tunnel.Rule{Kind: k}
			if r.Stdio() {
				f.direction.Set(0)
			}
			if r.SOCKS() && !(tunnel.Rule{Kind: previous}).SOCKS() && !f.custom.Peek() {
				f.local.Set("1080")
			}
			previous = k
		})
		ui.DynamicOn(f.kind.Get, func(k string) {
			r := tunnel.Rule{Kind: k}
			if !r.Stdio() {
				divider()
				formRow(func() {
					ui.Text(a.t("rule.direction")).Style(fill)
					w := 218
					if a.locale.Peek() == "en" {
						w = 276
					}
					ui.Column().Style(s.Width(w)).Children(func() { segments(f.direction, a.t("rule.direction"), a.t("rule.forward"), a.t("rule.reverse")) })
				})
			}
			ui.DynamicOn(f.direction.Get, func(direction int) {
				if !r.SOCKS() {
					divider()
					field(a.t([]string{"rule.serverTarget", "rule.macTarget"}[direction]), f.target, "127.0.0.1")
					divider()
					field(a.t("rule.targetPort"), f.port, a.t("ports.remoteHint"))
				}
				if !r.Stdio() {
					divider()
					field(a.t([]string{"rule.macBind", "rule.serverBind"}[direction]), f.bind, "127.0.0.1")
					if !r.SOCKS() {
						divider()
						switchRow(a.t("rule.custom"), f.custom)
					}
					divider()
					ui.Show(func() bool { return f.custom.Get() || r.SOCKS() }, func() {
						prompt := a.t("ports.localHint")
						if r.SOCKS() {
							prompt = "1080"
						}
						field(a.t("rule.listenPort"), f.local, prompt)
					}, func() {
						line(a.t("rule.listenPort"), func() { ui.Text(f.port).Style(s.TextAlign(s.End), s.TextColor(secondary)) })
					})
				}
			})
		})
	}, func() {
		ui.Dynamic(func() {
			r := f.value()
			if r.Reverse {
				hint(a.t("rule.reverseHelp"))
			} else if r.SOCKS() {
				hint(a.t("rule.socksHelp"))
			}
			if r.Kind == "udpsocks" {
				hint(a.t("rule.udpHelp"))
			}
			if !r.Stdio() && exposed(r.Bind) {
				warning(a.t("rule.exposed"))
			}
		})
	})
}

func (e *editor) advanced() {
	a := e.a
	section(heading(a.t("options.network")), func() {
		field(a.t("options.proxy"), e.proxy, "http://proxy.example:8080")
		divider()
		field("Host", e.hostname, "gateway.example.com")
		divider()
		field(a.t("options.query"), e.query, "key=value")
		divider()
		ui.Column().Style(s.Gap(7), s.Padding(8, 0)).Children(func() {
			ui.Text(a.t("options.headers"))
			ui.TextArea(e.headers).Label(a.t("options.headers")).Style(mono, s.Height(78), s.MinHeight(0), s.Radius(8), s.BorderColor(hairline), s.Background(fieldFill), s.Focused(s.BorderColor(s.Palette.Accent)))
		})
	}, func() { hint(a.t("options.httpHelp")) })
	section(heading(a.t("options.identity")), func() {
		field("SNI", e.sni, "tls.example.com")
		for _, file := range []struct {
			key    string
			target *textField
		}{{"ca", e.ca}, {"cert", e.cert}, {"key", e.key}} {
			label := a.t("options." + file.key)
			divider()
			formRow(func() {
				ui.Text(label)
				ui.TextInput(file.target).Label(label).Placeholder("/path/to/file.pem").Style(fill, inputStyle)
				iconButton(a.t("options.choose"), folderIcon).OnClick(func() {
					parent := a.screen.window
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: label})
						mygo.RunOnMain(func() {
							if err != nil {
								a.problem.Set(err.Error())
							} else if len(paths) > 0 {
								file.target.Set(paths[0])
							}
						})
					}()
				})
			})
		}
	}, nil)
	section(nil, func() {
		switchRow(a.t("options.skipVerify"), e.skip)
		divider()
		switchRow(a.t("options.unpinned"), e.unpinned)
	}, func() {
		ui.Show(e.skip.Get, func() { warning(a.t("options.skipWarning")) }, func() { hint(a.t("options.tlsHelp")) })
		ui.Show(e.unpinned.Get, func() { warning(a.t("options.pinWarning")) })
	})
	section(heading(a.t("options.retry")), func() {
		field(a.t("options.keepalive"), e.keepAlive, "25s")
		divider()
		field(a.t("options.maxRetry"), e.maxRetry, a.t("options.unlimited"))
		divider()
		field(a.t("options.minDelay"), e.minDelay, "1s")
		divider()
		field(a.t("options.maxDelay"), e.maxDelay, "5m")
	}, func() { hint(a.t("options.retryHelp")) })
	section(heading(a.t("options.diagnostics")), func() {
		switchRow(a.t("options.verbose"), e.verbose)
		divider()
		switchRow(a.t("options.pid"), e.pid)
		divider()
		disclosure(a.t("options.tuning"), e.tuning, nil)
		ui.Show(e.tuning.Get, func() {
			ui.Text(a.t("options.tuningHelp")).Style(small, s.PaddingBottom(8))
			for _, v := range tunnel.Variables {
				k := "CHISEL_" + v.Key
				prompt := v.Hint
				if prompt == "" {
					prompt = a.t("options.default")
				}
				if v.Key == "PING_TIMEOUT" {
					prompt = a.t("options.keepalive")
				}
				divider()
				formRow(func() {
					ui.Text(k).Style(mono, s.Width(230)).Tooltip(a.t("options." + v.Key))
					ui.TextInput(e.env[k]).Placeholder(prompt).Label(k).Style(fill, inputStyle).Tooltip(a.t("options." + v.Key))
				})
			}
		})
	}, func() { hint(a.t("options.pidHelp")) })
}
