package app

import (
	"slices"
	"strconv"
	"strings"

	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type receipt struct{ message, scope string }
type setup struct {
	e                         *editor
	target, preview           *textField
	replace, copied, expanded *toggleField
}

func (e *editor) showSetup() {
	e.a.show(&screen{kind: "setup", plan: newSetup(e)})
}

func newSetup(e *editor) *setup {
	s := &setup{e: e, expanded: ui.NewSignal(false), preview: ui.NewSignal(""), replace: ui.NewSignal(false), copied: ui.NewSignal(false)}
	rules := e.draft().Rules
	if len(rules) == 1 && !rules[0].Reverse && !rules[0].SOCKS() {
		s.target = ui.NewSignal(rules[0].Port)
	}
	return s
}

func (plan *setup) back() bool {
	switch {
	case plan.replace.Peek():
		plan.replace.Set(false)
	case plan.preview.Peek() != "":
		plan.preview.Set("")
	default:
		return false
	}
	return true
}

func (plan *setup) draft() tunnel.Profile {
	p := plan.e.draft()
	if plan.target != nil {
		p.Rules[0].Port = strings.TrimSpace(plan.target.Get())
		if !plan.e.rules.Get()[0].custom.Get() && !p.Rules[0].Stdio() {
			p.Rules[0].Local = p.Rules[0].Port
		}
	}
	return p
}

func (plan *setup) apply() {
	if plan.target != nil {
		plan.e.rules.Peek()[0].port.Set(strings.TrimSpace(plan.target.Peek()))
	}
}

func (plan *setup) server() tunnel.ServerPlan {
	e := plan.e
	return tunnel.ServerPlan{Rules: plan.draft().Rules, Deployment: tunnel.Deployments[e.deployment.Get()],
		Bind: strings.TrimSpace(e.bind.Get()), Listen: strings.TrimSpace(e.listen.Get())}
}

func (plan *setup) command() (string, error) {
	return plan.server().Command(plan.e.a.prefs.Strings)
}

func (plan *setup) copy() {
	command, err := plan.command()
	if err != nil {
		plan.e.a.problem.Set(err.Error())
		return
	}
	if !plan.e.a.copyText(command) {
		return
	}
	plan.e.a.problem.Set("")
	plan.apply()
	plan.copied.Set(true)
}

// The receipt contains a password. Clear only the pasteboard item we parsed,
// even if another app has since copied exactly the same text.
func consumeClipboard(changeCount func() int, consume func(string) error) error {
	before := changeCount()
	if err := consume(mygo.Clipboard.ReadText()); err != nil {
		return err
	}
	if before == changeCount() {
		mygo.Clipboard.Clear()
	}
	return nil
}

func (plan *setup) paste() {
	e := plan.e
	if !plan.replace.Peek() && (e.user.Peek() != "" || e.password.Peek() != "" || e.pin.Peek() != "") {
		plan.replace.Set(true)
		return
	}
	plan.replace.Set(false)
	server := plan.server()
	var r tunnel.Receipt
	err := consumeClipboard(macos.ClipboardChangeCount, func(text string) error {
		var err error
		r, err = server.Parse(text)
		return err
	})
	if err != nil {
		e.a.problem.Set(err.Error())
		return
	}
	e.a.problem.Set("")
	plan.apply()
	e.user.Set(r.User)
	e.pin.Set(r.Fingerprint)
	e.password.Set(r.Password)
	e.removeAuth.Set(false)
	e.receipt.Set(receipt{message: r.Text, scope: r.Scope})
	e.a.back()
}

func (plan *setup) view() {
	e, a := plan.e, plan.e.a
	issue := ui.NewMemo(func() string {
		if err := plan.server().Validate(); err != nil {
			return err.Error()
		}
		return ""
	})
	invalid := func() bool { return issue.Get() != "" }
	ui.DynamicOn(plan.preview.Get, func(preview string) {
		ui.Row().Style(row, s.Height(48), s.PaddingX(pageInset)).Children(func() {
			icon(terminalIcon, 18).Color(linkColor)
			if preview != "" {
				ui.Text(a.t("setup.previewTitle")).Style(medium)
				hint([]string{a.t("setup.native"), "Docker", "Docker Compose"}[e.deployment.Peek()])
			} else {
				ui.Text(a.t("setup.title")).Style(medium)
			}
		})
		divider()
		if preview != "" {
			codeView(preview)
		} else {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(14, pageInset), s.Gap(16)).Children(func() { plan.form(invalid) })
		}
		ui.Column().Style(s.PaddingX(pageInset)).Children(func() {
			ui.Show(invalid, func() { ui.Text(issue.Get).Style(small, s.TextColor(danger), s.Padding(6, groupInset, 10)) })
			ui.Show(plan.copied.Get, func() { ui.Text(a.t("setup.copied")).Style(small, s.Padding(6, groupInset, 10)) })
			ui.Show(plan.replace.Get, func() {
				ui.Text(a.t("setup.replacePrompt")).Style(small, s.TextColor(caution), s.Padding(6, groupInset))
				formRow(func() {
					ui.Spacer()
					compactButton(a.t("action.cancel")).OnClick(func() { plan.replace.Set(false) })
					glassButton(a.t("setup.replace"), true).OnClick(plan.paste)
				})
			})
		})
		key := "action.close"
		if preview != "" {
			key = "action.back"
		}
		a.footer(key, func() {
			glassAction(a.t("setup.copy"), copyIcon, true).Disabled(func() bool { return invalid() || plan.replace.Get() }).OnClick(plan.copy)
		})
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if !invalid() && !plan.replace.Peek() {
			plan.copy()
		}
	})
	ui.Watch(func() [4]string {
		var port string
		if plan.target != nil {
			port = plan.target.Get()
		}
		return [4]string{e.bind.Get(), e.listen.Get(), port, tunnel.Deployments[e.deployment.Get()]}
	}, func(_, _ [4]string) { plan.copied.Set(false); plan.replace.Set(false); a.problem.Set("") })
}

func (plan *setup) form(invalid func() bool) {
	e, a := plan.e, plan.e.a
	section(heading(a.t("setup.confirm")), func() {
		formRow(func() {
			ui.Text(a.t("setup.deployment")).Style(fill)
			ui.Column().Style(s.Width(375), s.Shrink(1)).Children(func() {
				segments(e.deployment, a.t("setup.deployment"), a.t("setup.native"), "Docker", "Docker Compose")
			})
		})
		divider()
		detailRow(func() {
			ui.Text(a.t("rule.count", len(e.rules.Peek()))).Style(fill)
			link(a.t("setup.editRules"), "").OnClick(func() { plan.apply(); e.tab.Set(1); a.back() })
		})
		ui.Dynamic(func() {
			for _, r := range plan.draft().Rules {
				divider()
				detailRow(func() {
					kind := tunnel.KindTitle(r.Kind)
					ui.Text(kind).Style(small)
					ui.Text(r.Summary()).Style(fill, mono, s.TextAlign(s.End)).Selectable()
				})
			}
		})
		if plan.target != nil {
			divider()
			field(a.t("rule.targetPort"), plan.target, a.t("ports.remoteHint"))
		}
		ui.Dynamic(func() {
			flags := plan.flags()
			if len(flags) > 0 {
				divider()
				valueLine(a.t("setup.flags"), strings.Join(flags, " "))
			}
		})
		divider()
		disclosure(a.t("setup.listener"), plan.expanded, func() string {
			host := strings.TrimSpace(e.bind.Get())
			if host == "" {
				host = a.t("setup.auto")
			}
			return host + " · " + e.listen.Get()
		})
		ui.Show(plan.expanded.Get, func() {
			divider()
			field(a.t("setup.bind"), e.bind, a.t("setup.autoIPv4"))
			divider()
			field(a.t("setup.port"), e.listen, "8080")
			ui.Text(a.t("setup.example")).Style(small, s.PaddingBottom(8))
		})
	}, func() {
		ui.Dynamic(func() {
			var reverseSocks, low, public bool
			for _, r := range plan.draft().Rules {
				if r.Reverse {
					reverseSocks = reverseSocks || r.SOCKS()
					public = public || exposed(r.Bind)
					port, err := strconv.Atoi(r.Local)
					low = low || (err == nil && port < 1024)
				}
			}
			hint(a.t("setup.scope"))
			flags := plan.flags()
			if slices.Contains(flags, "--reverse") {
				hint(a.t("setup.reverseScope"))
			}
			if slices.Contains(flags, "--socks5") {
				hint(a.t("setup.socksScope"))
			}
			if reverseSocks {
				warning(a.t("setup.reverseSocks"))
			}
			if low {
				warning(a.t("setup.lowPorts"))
			}
			if public {
				warning(a.t("rule.exposed"))
			}
		})
	})
	section(heading(a.t("setup.run")), func() {
		detailRow(func() {
			icon(serverIcon, 16)
			ui.Text("Chisel " + a.prefs.ServerVersion + " · x86_64 / ARM64").Style(fill)
			compactButton(a.t("setup.preview")).Disabled(invalid).OnClick(func() {
				command, err := plan.command()
				if err != nil {
					a.problem.Set(err.Error())
					return
				}
				a.problem.Set("")
				plan.preview.Set(command)
			})
		})
		divider()
		ui.DynamicOn(e.deployment.Get, func(index int) {
			key := "setup.containerHelp"
			if index == 0 {
				key = "setup.runHelp"
			}
			ui.Text(a.t(key)).Style(small, s.Padding(7, 0))
		})
	}, func() {
		ui.DynamicOn(e.deployment.Get, func(index int) {
			hint(a.t([]string{"setup.requires", "setup.requiresDocker", "setup.requiresCompose"}[index]))
		})
	})
	section(heading(a.t("setup.copyResult")), func() {
		detailRow(func() {
			ui.Text(a.t("setup.fill")).Style(fill)
			compactButton(a.t("setup.paste")).Disabled(func() bool { return plan.replace.Get() || invalid() }).OnClick(plan.paste)
		})
	}, func() { hint(a.t("setup.sensitive")) })
}

func (plan *setup) flags() []string {
	var reverse, socks bool
	for _, r := range plan.draft().Rules {
		reverse = reverse || r.Reverse
		socks = socks || (!r.Reverse && r.SOCKS())
	}
	var flags []string
	if reverse {
		flags = append(flags, "--reverse")
	}
	if socks {
		flags = append(flags, "--socks5")
	}
	return flags
}
