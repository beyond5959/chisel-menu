package app

import (
	"strings"
	"testing"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"
	"github.com/beyond5959/chisel-menu/internal/update"

	"github.com/egoist/mygo/ui"
)

func testApp(t *testing.T) *app {
	t.Helper()
	return localizedTestApp(t, "zh-Hans")
}

func localizedTestApp(t *testing.T, language string) *app {
	t.Helper()
	table, err := locale.Load(language)
	if err != nil {
		t.Fatal(err)
	}
	p := preferences{Locale: language, Appearance: "system", Language: language, Strings: table}
	store := tunnel.NewStore(t.TempDir(), "/tmp/ChiselMenu.app/Contents/MacOS/ChiselMenu", macos.ProductionID)
	return newApp(p, store, update.New(store.Bundle(), "0.1", func(string, string) error { t.Fatal("unexpected relaunch"); return nil }))
}

func TestNativeControls(t *testing.T) {
	a := testApp(t)
	view := ui.NewTester(a.controls, panelWidth, float32(panelSize(1, 1, false)))
	defer view.Close()
	if view.HasExactText("跟随系统") || !view.HasExactText("添加第一条 Chisel 隧道") {
		t.Fatal(view.Texts())
	}
	p := tunnel.NewProfile(nil)
	p.Name = "Loopback"
	for _, tc := range []struct {
		state         tunnel.Snapshot
		label, action string
	}{
		{tunnel.Snapshot{State: "stopped"}, "已停止", "连接"},
		{tunnel.Snapshot{State: "retrying", Loaded: true}, "连接中", "断开"},
		{tunnel.Snapshot{State: "error", Loaded: true}, "需检查", "断开"},
		{tunnel.Snapshot{State: "connected", Loaded: true}, "已连接", "断开"},
		{tunnel.Snapshot{State: "stopped"}, "已停止", "连接"},
	} {
		a.items.Set([]tunnel.Item{{Profile: p, Status: tc.state, Summary: p.Name}})
		view.Frame()
		if !view.HasExactText(tc.label) || !view.HasExactText(tc.action) {
			t.Fatal(view.Texts())
		}
	}
}

func TestEditor(t *testing.T) {
	a := testApp(t)
	e := newEditor(a, tunnel.NewProfile(nil), nil)
	page := &screen{kind: "edit", editor: e}
	v := ui.NewTester(func() { a.windowView(page) }, 580, 662)
	defer v.Close()
	click := func(text string) {
		t.Helper()
		if err := v.Click(text); err != nil {
			t.Fatalf("%s: %v %v", text, err, v.Texts())
		}
		v.Frame()
	}
	if !v.HasExactText("保存并连接") {
		t.Fatal(v.Texts())
	}
	if !v.HasExactText("一键配置服务器…") {
		t.Fatal(v.Texts())
	}
	click("保存后立即连接")
	if e.connect.Peek() {
		t.Fatal("connect toggle did not turn off")
	}
	click("保存后立即连接")
	click("转发规则（1）")
	click("添加规则")
	if len(e.rules.Peek()) != 2 {
		t.Fatal("new rule missing")
	}
	f := e.rules.Peek()[1]
	f.kind.Set("udpsocks")
	v.Frame()
	if e.draft().Rules[1].Local != "1080" {
		t.Fatal("SOCKS default")
	}
	f.direction.Set(1)
	v.Frame()
	f.kind.Set("stdio")
	v.Frame()
	if e.draft().Rules[1].Reverse || !v.HasExactText("保存") {
		t.Fatal(v.Texts())
	}
	e.removeRule(1)
	v.Frame()
	if e.draft().Rules[0].Local != "9000" {
		t.Fatal("linked local port lost")
	}
	click("高级")
	if b, ok := v.Find(a.t("options.key")); !ok || b.Y+b.H > 606 {
		t.Fatalf("client key outside visible form: %+v", b)
	}
	e.tuning.Set(true)
	v.Frame()
	if !v.HasExactText("CHISEL_UDP_MAX_CONNS") {
		t.Fatal(v.Texts())
	}
}

func TestWindows(t *testing.T) {
	a := testApp(t)
	p := tunnel.NewProfile(nil)
	p.Name = "Demo"
	p.Server = "https://example.test"
	it := tunnel.Item{Profile: p, Status: tunnel.Snapshot{State: "connected", Loaded: true}, Summary: "Demo"}
	a.items.Set([]tunnel.Item{it})
	for _, tc := range []struct {
		kind, label string
		w, h        int
	}{
		{"settings", "通用", 690, 412}, {"details", "连接状态", 560, 492}, {"logs", "跟随末尾", 780, 522}, {"delete", "删除", 450, 197}, {"help", "关闭", 660, 492},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			page := &screen{kind: tc.kind, item: it, logs: newLog(a.store, p.ID)}
			o := page.options()
			if o.Width != tc.w || o.Height != tc.h {
				t.Fatalf("size %dx%d", o.Width, o.Height)
			}
			v := ui.NewTester(func() { a.windowView(page) }, float32(tc.w), float32(tc.h))
			defer v.Close()
			if !v.HasExactText(tc.label) || (tc.kind != "settings" && !v.HasExactText(page.title(a))) {
				t.Fatal(tc.kind, v.Texts())
			}
			if tc.kind != "settings" {
				return
			}
			for _, tab := range []string{"通用", "隧道管理", "软件更新"} {
				b, ok := v.Find(tab)
				if !ok || b.X >= 184 {
					t.Fatalf("sidebar %s %+v", tab, b)
				}
				if err := v.Click(tab); err != nil {
					t.Fatal(err)
				}
				v.Frame()
				if tab == "隧道管理" && (!v.HasExactText("Demo") || v.HasExactText("断开")) {
					t.Fatal(v.Texts())
				}
				if b, ok := v.Find("完成"); !ok || b.Y < 340 {
					t.Fatalf("footer %s %+v", tab, b)
				}
			}
			a.update.Set(update.Status{State: "available", Ready: true, Version: "2.0"})
			v.Frame()
			if !v.HasExactText(a.t("updates.install")) {
				t.Fatal(v.Texts())
			}
		})
	}
	if !matches(p, "EXAMPLE") || !matches(p, "9000") || filtered("Aa\nBb", "b") != "Bb" {
		t.Fatal("search")
	}
	if strings.Contains(a.t("delete.title", "demo %@ 100%"), "MISSING") {
		t.Fatal("unsafe interpolation")
	}
}

func TestGlassBackground(t *testing.T) {
	view := ui.NewTester(testApp(t).controls, panelWidth, float32(panelSize(1, 1, false)))
	defer view.Close()
	// Sample the empty top margin. AppKit can only show through a clear surface.
	check := func(want uint8) {
		t.Helper()
		if got := view.Image().RGBAAt(panelWidth/2, 8).A; got != want {
			t.Fatalf("background alpha = %d, want %d", got, want)
		}
	}
	check(255)
	view.SetVibrancy(true)
	check(0)
	view.SetDark(true)
	check(0)
	view.SetPreferences(ui.Preferences{ReduceTransparency: true})
	check(255)
	view.SetPreferences(ui.Preferences{HighContrast: true})
	check(255)
	view.SetPreferences(ui.Preferences{})
	check(0)
	view.SetVibrancy(false)
	check(255)
}

func TestMenuActions(t *testing.T) {
	a := testApp(t)
	p := tunnel.NewProfile(nil)
	p.Name = "Sample"
	a.items.Set([]tunnel.Item{{Profile: p, Status: tunnel.Snapshot{State: "connected", Loaded: true}}})
	v := ui.NewTester(a.controls, panelWidth, float32(panelSize(1, 1, false)))
	defer v.Close()
	v.SetSystemMenus(true)
	if err := v.Click(a.t("action.moreName", p.Name)); err != nil {
		t.Fatal(err)
	}
	menu := strings.Join(v.Menu(), "\n")
	for _, key := range []string{"detailsMenu", "logsMenu", "runCopy", "reconnect", "retry", "stats", "editMenu", "duplicate", "deleteMenu"} {
		if !strings.Contains(menu, a.t("action."+key)) {
			t.Fatalf("%s missing from %v", key, menu)
		}
	}
	v.CloseMenu()
}

func TestSetupRules(t *testing.T) {
	a := testApp(t)
	e := newEditor(a, tunnel.NewProfile(nil), nil)
	plan := newSetup(e)
	plan.target.Set("9001")
	if p := plan.draft(); p.Rules[0].Local != "9001" || p.Rules[0].Port != "9001" {
		t.Fatal("plan target must follow linked port")
	}
	plan.apply()
	receiptScope := e.review().Scope
	e.rules.Peek()[0].custom.Set(true)
	e.rules.Peek()[0].local.Set("19999")
	if e.review().Scope != receiptScope {
		t.Fatal("local-only change altered server permissions")
	}
	e.addRule()
	e.rules.Peek()[1].kind.Set("udpsocks")
	if e.review().Scope == receiptScope {
		t.Fatal("stale server receipt")
	}
}

func TestAppearancePicker(t *testing.T) {
	a := testApp(t)
	page := &screen{kind: "settings"}
	v := ui.NewTester(func() { a.windowView(page) }, 690, 412)
	defer v.Close()
	for _, key := range []string{"light", "dark", "system"} {
		if err := v.Click(a.t("settings.appearance")); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		if err := v.Click(a.t("appearance." + key)); err != nil {
			t.Fatal(err)
		}
		v.Frame()
		if a.appearance.Peek() != key {
			t.Fatalf("appearance = %s, want %s", a.appearance.Peek(), key)
		}
	}
}

func TestSetupSheet(t *testing.T) {
	a := testApp(t)
	e := newEditor(a, tunnel.NewProfile(nil), nil)
	e.name.Set("untouched")
	plan := newSetup(e)
	page := &screen{kind: "setup", parent: &screen{kind: "edit", editor: e}, plan: plan}
	o := page.options()
	if !o.Modal || o.Width != 570 || o.Height != 650 {
		t.Fatal("setup should be an editor sheet")
	}
	v := ui.NewTester(func() { a.windowView(page) }, 570, 650)
	defer v.Close()
	for _, label := range []string{"Docker Compose", "Chisel 监听设置"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}
	if !v.Checked("Docker Compose") || !v.HasExactText("Chisel 监听端口") {
		t.Fatal(v.Texts())
	}
	plan.preview.Set("example")
	v.Frame()
	if !v.HasExactText(a.t("setup.previewTitle")) || !plan.back() || plan.back() {
		t.Fatal("preview did not return to setup")
	}
	if e.name.Peek() != "untouched" || e.deployment.Peek() != 2 {
		t.Fatal("lost editor draft")
	}
}

func TestMenuLayout(t *testing.T) {
	a := testApp(t)
	if a.menuWidth() != 406 || panelSize(3, 3, false) != 355 || panelSize(7, 7, false) != panelSize(5, 5, false) {
		t.Fatal("unexpected panel dimensions")
	}
	a.locale.Set("en")
	if a.menuWidth() != 448 {
		t.Fatal("English needs a wider panel")
	}
}

func TestCompactRows(t *testing.T) {
	a := testApp(t)
	items := make([]tunnel.Item, 5)
	for i, name := range []string{"Local", "Docs", "Preview", "Proxy", "Search"} {
		p := tunnel.NewProfile(nil)
		p.Name = name
		items[i] = tunnel.Item{Profile: p, Status: tunnel.Snapshot{State: "stopped"}, Summary: "127.0.0.1:9000 · TCP"}
	}
	a.items.Set(items)
	v := ui.NewTester(a.controls, panelWidth, float32(panelSize(5, 5, false)))
	defer v.Close()
	name, ok := v.Find("Local")
	status, hasStatus := v.Find("已停止")
	summary, hasSummary := v.Find(items[0].Summary)
	if !ok || !hasStatus || !hasSummary || status.X <= name.X || status.Y >= name.Y+name.H || summary.Y <= name.Y {
		t.Fatalf("expected name and status above address: %+v %+v %+v", name, status, summary)
	}
	if err := v.Click(a.t("menu.search")); err != nil {
		t.Fatal(err)
	}
	v.Type("proxy")
	v.Frame()
	if !v.HasExactText("Proxy") || v.HasExactText("Docs") {
		t.Fatal(v.Texts())
	}
}

func bounds(t *testing.T, v *ui.Tester, label string) ui.Rect {
	t.Helper()
	b, ok := v.Find(label)
	if !ok || b.W <= 0 || b.H <= 0 {
		t.Fatalf("missing %q: %+v", label, b)
	}
	return b
}

func TestLongTunnelName(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			a := localizedTestApp(t, lang)
			p := tunnel.NewProfile(nil)
			p.Name = "Demo"
			setItems := func() {
				a.items.Set([]tunnel.Item{
					{Profile: p, Status: tunnel.Snapshot{State: "connected", Loaded: true, Latency: "123 ms"}},
					{Profile: tunnel.NewProfile(nil), Status: tunnel.Snapshot{State: "stopped"}},
				})
			}
			setItems()
			v := ui.NewTester(a.controls, float32(a.menuWidth()), float32(panelSize(2, 2, false)))
			defer v.Close()
			status := a.t("state.connected") + "  123 ms"
			before := bounds(t, v, status)
			p.Name = strings.Repeat("开发环境 · Development ", 4)
			setItems()
			v.Frame()
			after := bounds(t, v, status)
			stop := bounds(t, v, a.t("action.disconnect"))
			start := bounds(t, v, a.t("action.connect"))
			if after.W < before.W || after.X+after.W > stop.X || stop.X != start.X || stop.W != start.W {
				t.Fatalf("status %+v -> %+v, buttons %+v %+v", before, after, stop, start)
			}
		})
	}
}

func TestLogFilterEmptyState(t *testing.T) {
	a := testApp(t)
	logs := newLog(a.store, "demo")
	v := ui.NewTester(func() { logs.view(a, tunnel.Item{}) }, 565, 332)
	defer v.Close()
	empty := bounds(t, v, a.t("logs.empty"))
	logs.text.Set("Connected")
	v.Frame()
	if v.HasExactText(a.t("logs.empty")) {
		t.Fatal("empty state still visible after logs arrived")
	}
	logs.filter.Set("timeout")
	v.Frame()
	if b := bounds(t, v, a.t("logs.noResults")); b.Y != empty.Y {
		t.Fatalf("filter moved empty state from %+v to %+v", empty, b)
	}
	logs.text.Set("Connected\nTimeout")
	v.Frame()
	if v.HasExactText(a.t("logs.noResults")) {
		t.Fatal("empty state still visible after a match arrived")
	}
}

func TestLocalizedWindowLayout(t *testing.T) {
	for _, lang := range []string{"zh-Hans", "en"} {
		t.Run(lang, func(t *testing.T) {
			a := localizedTestApp(t, lang)
			p := tunnel.NewProfile(nil)
			p.Name, p.Server = "Demo", "https://example.test"
			r := p.Rules[0]
			r.Kind, r.Local, r.Port = "udp", "9001", "9001"
			p.Rules = append(p.Rules, r)
			it := tunnel.Item{Profile: p, Status: tunnel.Snapshot{State: "connected", Loaded: true}}
			a.items.Set([]tunnel.Item{it})
			e := newEditor(a, p, nil)
			e.deployment.Set(2)
			for _, page := range []*screen{{kind: "edit", editor: e}, {kind: "details", item: it}, {kind: "setup", plan: newSetup(e)}} {
				t.Run(page.kind, func(t *testing.T) {
					o := page.options()
					v := ui.NewTester(func() { a.windowView(page) }, float32(o.MinWidth), float32(o.Height))
					defer v.Close()
					find := func(key string) ui.Rect { return bounds(t, v, a.t(key)) }
					switch page.kind {
					case "edit":
						label := find("editor.name")
						for _, key := range []string{"editor.serverSection", "auth.title", "auth.help", "editor.login"} {
							if b := find(key); b.X != label.X {
								t.Errorf("%s at %v, want left edge %v", key, b.X, label.X)
							}
						}
					case "details":
						for _, key := range []string{"action.configFolder", "action.deleteShort"} {
							b := find(key)
							if b.Y+b.H > float32(o.Height)-56 || b.X < pageInset || b.X+b.W > float32(o.MinWidth)-pageInset {
								t.Errorf("%s outside details content: %+v", key, b)
							}
						}
					case "setup":
						if b := find("setup.sensitive"); b.Y+b.H > float32(o.Height)-56-8 {
							t.Errorf("missing space above footer: %+v", b)
						}
					}
				})
			}
		})
	}
}
