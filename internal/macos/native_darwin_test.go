package macos

import (
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// NSRunningApplication refreshes its state on the main AppKit run loop.
// Use the real menu event loop only for the optional relaunch integration suite.
func TestMain(m *testing.M) {
	if os.Getenv("CHISEL_TEST_RELAUNCH") != "1" {
		os.Exit(m.Run())
	}
	result := make(chan int, 1)
	mygo.App.SetName("Chisel Menu Relaunch Test")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		go func() {
			result <- m.Run()
			mygo.RunOnMain(mygo.App.Quit)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	os.Exit(<-result)
}

func TestNativeDefaults(t *testing.T) {
	defer nativePool()()
	suite := ns("net.myones.chisel-menu.test." + rand.Text())
	defaults := class("NSUserDefaults").Send(sel("alloc")).Send(sel("initWithSuiteName:"), suite)
	defer defaults.Send(sel("release"))
	defer defaults.Send(sel("removePersistentDomainForName:"), suite)
	for key, values := range map[string][]string{"interfaceAppearance": {"light", "dark"}, "interfaceLanguage": {"zh-Hans", "en"}} {
		for _, value := range append(values, "system") {
			if preferenceChoice(defaults, key, value, values...) != value || preferenceChoice(defaults, key, "", values...) != value {
				t.Error(key, value)
			}
		}
		if defaults.Send(sel("objectForKey:"), ns(key)) != 0 {
			t.Error("system setting did not remove override")
		}
		defaults.Send(sel("setObject:forKey:"), ns("invalid"), ns(key))
		if preferenceChoice(defaults, key, "", values...) != "system" {
			t.Error("invalid default")
		}
	}
	items := []string{"Tunnel 10", "Tunnel 2"}
	SortByName(items, func(s string) string { return s })
	if items[0] != "Tunnel 2" {
		t.Fatal(items)
	}
}

func TestNativeAPIs(t *testing.T) {
	// Read only the counter. Clipboard contents are tested on MyGo's fake desktop.
	if ClipboardChangeCount() < 0 {
		t.Fatal("invalid pasteboard change count")
	}
	defer nativePool()()
	if !objc.Send[bool](class("NSWorkspaceOpenConfiguration"), sel("respondsToSelector:"), sel("configuration")) {
		t.Fatal("missing launch configuration")
	}
}

// Exercise the real NSWorkspace block callback with a disposable copy of a
// locally built app. Use a fresh identifier so no production job is accessible.
func TestNativeRelaunch(t *testing.T) {
	if os.Getenv("CHISEL_TEST_RELAUNCH") != "1" {
		t.Skip("requires a local app build and a macOS GUI session")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	app := filepath.Join(root, "ChiselMenu.app")
	id := ProductionID + ".mygo.restart-" + rand.Text()
	must(t, exec.Command("/usr/bin/ditto", "../../.build/ChiselMenu.app", app).Run())
	must(t, exec.Command("/usr/bin/plutil", "-replace", "CFBundleIdentifier", "-string", id, filepath.Join(app, "Contents/Info.plist")).Run())
	must(t, exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).Run())
	info := BundleAt(app)
	if info.ID != id {
		t.Fatal("unexpected test identifier")
	}
	defer nativePool()()
	running := openApplication(app, info.Version)
	if running == 0 {
		t.Fatal("NSWorkspace did not open the test app")
	}
	defer running.Send(sel("release"))
	if str(running.Send(sel("bundleIdentifier"))) != id {
		t.Fatal("unexpected app instance")
	}
	defer func() {
		running.Send(sel("terminate"))
		for range 40 {
			if objc.Send[bool](running, sel("isTerminated")) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Error("test application did not exit")
	}()
	must(t, waitForMenu(running, app, id))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
