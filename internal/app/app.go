// Package app owns the MyGo menu, windows and UI operation queue.
package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"
	"github.com/beyond5959/chisel-menu/internal/update"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const name = "Chisel Menu"

// Run dispatches GUI, foreground client and background worker invocations.
func Run(args []string, store tunnel.Store, updates *update.Session) int {
	p, err := readPreferences("prefs", "")
	if err != nil {
		log.Print(err)
		return 1
	}
	if len(args) > 0 && strings.HasPrefix(args[0], "--") && args[0] != "--show" {
		return store.CLI(args)
	}
	// The verified replacement must be able to start before the old version
	// exits. Keep single-instance locks scoped to the bundle and version.
	mygo.App.SetName(p.Identifier + "." + p.Version)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return 0
	}
	mygo.App.SetName(name)
	a := newApp(p, store, updates)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.reopen() })
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.tray != nil {
			a.reopen()
		}
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if a.cannotExit() {
			e.PreventDefault()
		}
	})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

type app struct {
	store                     tunnel.Store
	updates                   *update.Session
	tray                      *mygo.Tray
	panel                     *mygo.Window
	logo                      *ui.Bitmap
	prefs                     preferences
	locale                    *ui.Signal[string]
	appearance, language      *ui.Signal[string]
	tab                       *ui.Signal[int]
	login                     *ui.Signal[bool]
	items                     *ui.Signal[[]tunnel.Item]
	busy                      *ui.Signal[bool]
	problem, warnings, notice *ui.Signal[string]
	update                    *ui.Signal[update.Status]
	screen                    *screen
	pending                   *ui.Signal[[]string]
	queue                     []operation
	polling                   bool
	noticeID                  int
}

var themes = []string{"system", "light", "dark"}
var languages = []string{"system", "zh-Hans", "en"}

func newApp(p preferences, store tunnel.Store, updates *update.Session) *app {
	return &app{store: store, updates: updates,
		prefs: p, locale: ui.NewSignal(p.Locale),
		appearance: ui.NewSignal(p.Appearance),
		language:   ui.NewSignal(p.Language),
		login:      ui.NewSignal(false), tab: ui.NewSignal(0),
		pending: ui.NewSignalFunc([]string(nil), slices.Equal[[]string]),
		busy:    ui.NewSignal(false), problem: ui.NewSignal(""), warnings: ui.NewSignal(""), notice: ui.NewSignal(""),
		items:  ui.NewSignalFunc([]tunnel.Item(nil), func(a, b []tunnel.Item) bool { return reflect.DeepEqual(a, b) }),
		update: ui.NewSignal(update.Status{State: "idle"}),
	}
}

func (a *app) t(k string, args ...any) string { return a.prefs.Strings.Text(k, args...) }
func resource(file string) []byte {
	dir, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return nil
	}
	data, _ := os.ReadFile(filepath.Join(dir, file))
	return data
}

func (a *app) ready() {
	if data := resource("app-icon.png"); len(data) > 0 {
		a.logo, _ = ui.DecodeBitmap(data)
	}
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{ID: a.prefs.Identifier, Icon: trayIcon(), IconIsTemplate: true, ToolTip: name})
	if err != nil {
		log.Fatal(err)
	}
	a.tray.OnClick(a.toggle)
	a.tray.SetAccessibilityLabel(a.t("menu.accessibility"))
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
	a.setTheme()
	a.refresh()
	go func() {
		for n := 1; ; n++ {
			time.Sleep(2 * time.Second)
			mygo.RunOnMain(func() {
				if a.screen != nil || a.panel != nil || n%15 == 0 {
					a.refresh()
				}
				if s := a.screen; s != nil && s.logs != nil && s.logs.live.Peek() {
					s.logs.read()
				}
				if n%15 == 0 && a.language.Peek() == "system" {
					a.preference("prefs", "")
				}
			})
		}
	}()
	if os.Getenv("CHISEL_MENU_UPDATED") == a.prefs.Version {
		a.update.Set(update.Status{State: "updated"})
		a.settings(2)
	} else if slices.Contains(os.Args, "--show") {
		time.AfterFunc(500*time.Millisecond, func() { mygo.RunOnMain(a.reopen) })
	}
}

func (a *app) setTheme() {
	mygo.Theme.SetSource([]mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}[max(0, slices.Index(themes, a.appearance.Peek()))])
}

func (a *app) preference(key, value string) {
	if a.tray == nil {
		return
	}
	p, err := readPreferences(key, value)
	if err != nil {
		a.problem.Set(err.Error())
		a.language.Set(a.prefs.Language)
		a.appearance.Set(a.prefs.Appearance)
		return
	}
	a.prefs = p
	if key == "appearance" {
		a.setTheme()
	}
	if a.prefs.Locale != a.locale.Peek() {
		a.locale.Set(a.prefs.Locale)
		a.tray.SetAccessibilityLabel(a.t("menu.accessibility"))
		a.refresh()
	}
}

func (a *app) reopen() {
	if a.screen != nil {
		a.screen.window.Show()
		a.screen.window.Focus()
		return
	}
	if a.panel == nil && a.tray != nil {
		a.toggle()
	}
}

func (a *app) toggle() {
	if a.panel != nil {
		a.panel.Close()
		return
	}
	if a.screen != nil {
		a.reopen()
		return
	}
	a.problem.Set("")
	a.refresh()
	panel := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: a.tray, Placement: mygo.PlacementBottom, Width: a.menuWidth(), Height: panelSize(len(a.items.Peek()), len(a.items.Peek()), a.warnings.Peek() != ""),
		Focusable: true, Shadow: true, CornerRadius: 26, Gap: 5, Vibrancy: mygo.VibrancyGlass,
		Content: ui.View(a.view),
	})
	tintGlass(panel)
	a.panel = panel
	panel.OnClosed(func() {
		if a.panel == panel {
			a.panel = nil
		}
	})
}

func tintGlass(w *mygo.Window) {
	if err := w.SetVibrancyTint("light-dark(rgba(250, 251, 253, 0.32), rgba(16, 17, 22, 0.62))"); err != nil {
		log.Print(err)
	}
}

type operation struct {
	run         func() error
	refreshSoon bool
	done        func()
}

func (a *app) refresh() {
	if !a.polling {
		a.request(operation{})
	}
}

func (a *app) working(id string) bool { return slices.Contains(a.pending.Get(), id) }

func (a *app) perform(id string, job operation) {
	if a.blocked() || a.working(id) {
		return
	}
	a.problem.Set("")
	a.pending.Set(append(slices.Clone(a.pending.Peek()), id))
	if job.done != nil {
		a.busy.Set(true)
	}

	if a.polling {
		a.queue = append(a.queue, job)
		return
	}
	a.request(job)
}

// The main thread owns the FIFO. An operation for another tunnel can be
// queued immediately, but file transactions and launchd probes never overlap.
func (a *app) request(job operation) {
	a.polling = true
	go func() {
		var err error
		if job.run != nil {
			err = job.run()
		}
		items, warnings := a.store.List()
		mygo.RunOnMain(func() {
			a.items.Set(items)
			a.warnings.Set(strings.Join(warnings, "\n"))
			if a.screen != nil && a.screen.kind == "settings" && a.tab.Peek() == 0 {
				a.refreshLogin()
			}
			a.trayStatus()
			if job.run != nil {
				a.pending.Set(a.pending.Peek()[1:])
				if job.done != nil {
					a.busy.Set(false)
				}
				if err != nil {
					a.problem.Set(err.Error())
				} else if job.done != nil {
					job.done()
				}
				if job.refreshSoon {
					time.AfterFunc(700*time.Millisecond, func() { mygo.RunOnMain(a.refresh) })
				}
			}
			a.polling = false
			if len(a.queue) > 0 {
				next := a.queue[0]
				a.queue = slices.Delete(a.queue, 0, 1)
				a.request(next)
			}
		})
	}()
}

func counts(items []tunnel.Item) (online int, attention bool) {
	for _, t := range items {
		switch t.Status.State {
		case "connected":
			online++
		case "retrying", "error":
			attention = true
		}
	}
	return
}

func (a *app) trayStatus() {
	items := a.items.Peek()
	n, attention := counts(items)
	a.tray.SetToolTip(a.t("menu.tooltip", n, len(items)))
	title := ""
	if attention {
		title = "!"
	} else if n == 0 {
		title = "+"
	}
	if a.prefs.Identifier != macos.ProductionID {
		title = "Go " + title
	}
	a.tray.SetTitle(title)
}

func (a *app) message(text string) {
	a.noticeID++
	id := a.noticeID
	a.notice.Set(text)
	time.AfterFunc(2500*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if a.noticeID == id {
				a.notice.Set("")
			}
		})
	})
}

func (a *app) copyText(value string) bool {
	// WriteText discards the native error. Only report success after Write.
	if err := mygo.Clipboard.Write(transfer.TextData(value)); err != nil {
		a.problem.Set(a.t("setup.copyError"))
		return false
	}
	return true
}

func (a *app) copy(value string, command bool) {
	if !a.copyText(value) {
		return
	}
	if command {
		a.message(a.t("action.runCopied"))
	} else {
		a.message(a.t("notice.copied", value))
	}
}

// Two linked capsules in a monochrome template, tinted by the menu bar.
func trayIcon() []byte {
	img := image.NewAlpha(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			u, v := float64(x)-15.5, float64(y)-15.5
			d, h := math.Abs(.8*u-.6*v), math.Abs(.6*u+.8*v)
			ring := math.Abs(math.Hypot(max(0, math.Abs(d-7.5)-2.5), h)-5) - 1.6
			bar := math.Hypot(max(0, d-5.5), h) - 1.5
			dist := min(max(ring, min(4-d, 3-h)), bar)
			img.SetAlpha(x, y, color.Alpha{A: uint8(255 * min(1, max(0, .5-dist)))})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	return buf.Bytes()
}
