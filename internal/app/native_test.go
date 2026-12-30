package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

// Exercise MyGo's public APIs without modifying the real pasteboard, login
// items, or the user's MyGo language settings.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "chisel-menu-app-test-")
	if err != nil {
		panic(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	code := apptest.Run(m)
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestSetupClipboard(t *testing.T) {
	a := testApp(t)
	defer mygo.Clipboard.Clear()
	revision := 1
	changeCount := func() int { return revision }
	parse := func(value string) error {
		if value != "receipt" {
			return errors.New("invalid receipt")
		}
		return nil
	}
	if !a.copyText("无效的安装结果") || consumeClipboard(changeCount, parse) == nil || mygo.Clipboard.ReadText() != "无效的安装结果" {
		t.Fatal("invalid import modified clipboard")
	}
	if !a.copyText("receipt") || consumeClipboard(changeCount, parse) != nil || mygo.Clipboard.ReadText() != "" {
		t.Fatal("successful import did not consume clipboard")
	}
	for _, newer := range []string{"other", "receipt"} {
		mygo.Clipboard.WriteText("receipt")
		err := consumeClipboard(changeCount, func(value string) error {
			mygo.Clipboard.WriteText(newer)
			revision++
			return parse(value)
		})
		if err != nil || mygo.Clipboard.ReadText() != newer {
			t.Fatal("newer clipboard item removed")
		}
	}
}

func TestAppLogin(t *testing.T) {
	a := testApp(t)
	home := t.TempDir()
	a.store = tunnel.NewStore(home, "/tmp/ChiselMenu.app/Contents/MacOS/ChiselMenu", macos.ProductionID)
	agents := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(agents, 0700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(agents, macos.ProductionID+".plist")
	if err := os.WriteFile(legacy, []byte("existing login item"), 0600); err != nil {
		t.Fatal(err)
	}
	defer mygo.App.SetOpenAtLogin(false)
	a.refreshLogin()
	if !a.login.Peek() || mygo.App.OpenAtLogin() {
		t.Fatal("legacy login item was ignored or duplicated")
	}
	for _, enabled := range []bool{false, true, false} {
		a.login.Set(enabled)
		a.changeLogin()
		if a.store.HasLegacyAppLogin() || a.login.Peek() != enabled || mygo.App.OpenAtLogin() != enabled {
			t.Fatalf("set login to %v: %s", enabled, a.problem.Peek())
		}
	}
}

func TestResources(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathResources, dir)
	defer mygo.App.SetPath(mygo.PathResources, "")
	if err := os.WriteFile(filepath.Join(dir, "client-help.txt"), []byte("test help"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := string(resource("client-help.txt")); got != "test help" {
		t.Fatalf("resource = %q", got)
	}
}

func TestInterfaceLocale(t *testing.T) {
	defer mygo.App.SetLocale(mygo.App.ChosenLocale())
	mygo.App.SetLocale("")
	if got := interfaceLocale("system", nil); got != "en" {
		t.Fatalf("fake desktop's preferred language = %s", got)
	}
	mygo.App.SetLocale("zh-Hans-CN")
	if got := interfaceLocale("system", nil); got != "zh-Hans" {
		t.Fatalf("per-app language = %s", got)
	}
	if got := interfaceLocale("system", []string{"en-US"}); got != "en" {
		t.Fatalf("launch override = %s", got)
	}
	if got := interfaceLocale("zh-Hans", []string{"en-US"}); got != "zh-Hans" {
		t.Fatalf("explicit user choice = %s", got)
	}
}
