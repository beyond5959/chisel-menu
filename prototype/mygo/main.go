package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const name = "Chisel Menu · MyGo"

func main() {
	// Dispatch before creating a tray or taking the GUI's single-instance lock.
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--worker":
			if err := worker(); err != nil {
				log.Fatal(err)
			}
			return
		case "--stop":
			if err := stop(); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
	mygo.App.SetName(name)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := newApp()
	mygo.App.OnWindowAllClosed(func() {}) // The tray owns the application lifetime.
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

type app struct {
	tray       *mygo.Tray
	panel      *mygo.Window
	logo       *ui.Bitmap
	appearance *ui.Signal[int]
	state      *ui.Signal[status]
	busy       *ui.Signal[bool]
	problem    *ui.Signal[string]
	revision   int
}

func newApp() *app {
	return &app{
		appearance: ui.NewSignal(0), state: ui.NewSignal(status{}),
		busy: ui.NewSignal(false), problem: ui.NewSignal(""),
	}
}

func (a *app) ready() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "../Resources/app-icon.png")); err == nil {
		a.logo, _ = ui.DecodeBitmap(data)
	}
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		ID: label, Icon: trayIcon(), IconIsTemplate: true,
		Title: "Go", ToolTip: name,
	})
	if err != nil {
		log.Fatal(err)
	}
	a.tray.SetAccessibilityLabel(name)
	a.tray.OnClick(a.toggle)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
}

func (a *app) toggle() {
	if a.panel != nil {
		a.panel.Close()
		return
	}
	panel := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: a.tray, Placement: mygo.PlacementBottom,
		Width: panelWidth, Height: panelHeight,
		Focusable: true, Shadow: true, CornerRadius: 16, Gap: 5,
		Content: ui.View(a.view),
	})
	a.panel = panel
	// Only poll while the panel is on screen.
	var tick func()
	var timer *time.Timer
	tick = func() {
		if a.panel != panel {
			return
		}
		a.refresh(nil)
		timer = time.AfterFunc(3*time.Second, func() { mygo.RunOnMain(tick) })
	}
	panel.OnClosed(func() {
		timer.Stop()
		a.panel = nil
	})
	tick()
}

// The UI thread owns signals. A user action supersedes any pending probe.
func (a *app) refresh(action func() error) {
	if a.busy.Peek() {
		return
	}
	a.revision++
	revision := a.revision
	if action != nil {
		a.busy.Set(true)
		a.problem.Set("")
	}
	go func() {
		var err error
		if action != nil {
			err = action()
		}
		state := inspect()
		mygo.RunOnMain(func() {
			if revision != a.revision {
				return // A newer request has already superseded this probe.
			}
			a.busy.Set(false)
			if err != nil {
				log.Print(err)
				switch {
				case errors.Is(err, syscall.EADDRINUSE):
					a.problem.Set("本机端口 19090 已被占用")
				case state.loaded:
					a.problem.Set("未能断开隧道，请重试。")
				default:
					a.problem.Set("未能启动后台进程，请重试。")
				}
			}
			a.state.Set(state)
		})
	}()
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
