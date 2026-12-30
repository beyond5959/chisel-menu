package update

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"
)

func TestReleases(t *testing.T) {
	const cdn = "https://release-assets.githubusercontent.com/file"
	const tag = releases + "/tag/"
	check := func(location string, status int, redirect string, checksum bool) (Status, string) {
		return checkRelease("1.6", func(address string) (int, *url.URL) {
			if address == releases+"/latest" {
				u, _ := url.Parse(location)
				return status, u
			}
			if !checksum && strings.HasSuffix(address, ".sha256") {
				return 404, nil
			}
			u, _ := url.Parse(redirect)
			return 302, u
		})
	}
	for _, v := range []string{"v1.6", "1.6.0", "V1.5.9", "v1.2"} {
		if result, _ := check(tag+v, 302, cdn, true); result.State != "current" {
			t.Error(v)
		}
	}
	for _, location := range []string{"", tag + "v", tag + "1..7", tag + "v1.7-beta", tag + "1.7?bad", tag + "v2.0.1.1", "https://example.org/tag/v1.7", releases + "/other/v1.7"} {
		if result, _ := check(location, 302, cdn, true); result.State != "failed" {
			t.Error(location)
		}
	}
	for _, status := range []int{0, 200, 403, 404, 429, 503} {
		if result, _ := check(tag+"v1.10", status, cdn, true); result.State != "failed" {
			t.Error(status)
		}
	}
	for _, redirect := range []string{"", "https://release-assets.githubusercontent.com.example.org/file", "https://release-assets.githubusercontent.com@other.example/file",
		"https://user@release-assets.githubusercontent.com/file", "https://release-assets.githubusercontent.com:8443/file", "http://release-assets.githubusercontent.com/file"} {
		if result, address := check(tag+"v1.10", 302, redirect, true); result.State != "available" || result.Ready || address != "" {
			t.Error(redirect)
		}
	}
	if result, address := check(tag+"v1.10", 302, cdn, false); result.Ready || address != "" {
		t.Error("missing checksum")
	}
	if result, address := check(tag+"v1.10", 302, cdn, true); !result.Ready || address != assetURL("1.10", "v1.10") {
		t.Error(result)
	}
}

func temporaryApp(t *testing.T) updater {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	target := filepath.Join(home, "Applications", "ChiselMenu.app")
	binary := filepath.Join(target, "Contents/MacOS/ChiselMenu")
	must(t, os.MkdirAll(filepath.Dir(binary), 0700))
	must(t, os.WriteFile(binary, []byte("fixture"), 0700))
	data := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
 <key>CFBundleIdentifier</key><string>net.myones.chisel-menu</string>
 <key>CFBundleShortVersionString</key><string>0.1</string>
 <key>CFBundleExecutable</key><string>ChiselMenu</string>
 <key>LSMinimumSystemVersion</key><string>14.0</string>
 </dict></plist>`
	must(t, os.WriteFile(filepath.Join(target, "Contents/Info.plist"), []byte(data), 0600))
	return updater{target: target, current: "0.1"}
}

func TestUpdateVerification(t *testing.T) {
	address := assetURL("1.10", "v1.10")
	filename := filepath.Base(address)
	payload := []byte("abc")
	digest := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	line := digest + "  " + filename
	if !verifyImage(payload, []byte(line+"\n"), filename) {
		t.Fatal("valid checksum rejected")
	}
	for _, bad := range []string{"", digest, line + "x", line + "\n" + line, strings.ToUpper(line), "0" + line[1:]} {
		if verifyImage(payload, []byte(bad), filename) {
			t.Fatal("invalid checksum accepted")
		}
	}
	u := temporaryApp(t)
	must(t, checkBundle(u.target, "0.1"))
	for _, v := range []struct{ version, address string }{{"0.1", assetURL("0.1", "v0.1")}, {"0", assetURL("0", "v0")}, {"1.9", address}, {"1.10", "https://example.org/" + filename}} {
		if err := u.install(v.version, v.address, nil); err == nil {
			t.Error(v)
		}
	}
	for _, tamper := range []bool{false, true} {
		var phases []string
		u.download = func(request string, limit int64) ([]byte, error) {
			if !tamper {
				return nil, errors.New("offline")
			}
			if request == address {
				return []byte("altered"), nil
			}
			return []byte(line), nil
		}
		err := u.install("1.10", address, func(phase string) { phases = append(phases, phase) })
		expected := []string{"downloading"}
		if tamper {
			expected = append(expected, "verifying")
		}
		if err == nil || !slices.Equal(phases, expected) {
			t.Fatal(err, phases)
		}
		must(t, checkBundle(u.target, "0.1"))
	}
	other := filepath.Join(filepath.Dir(u.target), "spare.app")
	must(t, os.Mkdir(other, 0700))
	must(t, macos.Exchange(other, u.target))
	must(t, checkBundle(other, "0.1"))
	must(t, macos.Exchange(other, u.target))
	must(t, checkBundle(u.target, "0.1"))
}

func TestLocalDMG(t *testing.T) {
	file := os.Getenv("CHISEL_TEST_DMG")
	if file == "" {
		t.Skip("set CHISEL_TEST_DMG to a local signed disk image")
	}
	version := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), "ChiselMenu-"), "-macOS-arm64.dmg")
	address := assetURL(version, "v"+version)
	if address == "" || filepath.Base(address) != filepath.Base(file) {
		t.Fatal("unexpected installer filename")
	}
	u := temporaryApp(t)
	u.download = func(request string, limit int64) ([]byte, error) {
		if request == address {
			return os.ReadFile(file)
		}
		if request != address+".sha256" {
			t.Fatal("unexpected request")
		}
		return os.ReadFile(file + ".sha256")
	}
	home := filepath.Dir(filepath.Dir(u.target))
	s := tunnel.NewStore(home, filepath.Join(u.target, "Contents/MacOS/ChiselMenu"), macos.ProductionID)
	legacy := filepath.Join(home, "Library", "LaunchAgents", macos.ProductionID+".plist")
	must(t, os.MkdirAll(filepath.Dir(legacy), 0700))
	must(t, os.WriteFile(legacy, []byte("existing login item"), 0600))
	for i, name := range []string{"One", "Two"} {
		p := tunnel.NewProfile(nil)
		p.Name, p.Server, p.User, p.Login = name, "https://example.test", "tester", i == 0
		p.Rules[0].Local = freePort(t)
		must(t, s.Save(tunnel.Edit{Draft: p, Password: rand.Text()}))
	}
	// Compare every file under the isolated home library, including credentials
	// and both persistent and non-persistent launchd jobs.
	library := filepath.Join(home, "Library")
	before := map[string][]byte{}
	must(t, filepath.WalkDir(library, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			before[path] = mustRead(t, path)
		}
		return nil
	}))
	for _, fail := range []bool{true, false} {
		var phases []string
		u.launch = func(app, v string) error {
			if v != version || app != u.target {
				t.Fatal("wrong replacement")
			}
			must(t, checkBundle(app, version))
			if fail {
				return errors.New("test launch failure")
			}
			return nil
		}
		err := u.install(version, address, func(phase string) { phases = append(phases, phase) })
		if !slices.Equal(phases, []string{"downloading", "verifying", "restarting"}) {
			t.Fatal(phases, err)
		}
		if fail {
			if err == nil || err.Error() != locale.Text("updates.launchFailed") {
				t.Fatal(err)
			}
			must(t, checkBundle(u.target, u.current))
		} else {
			must(t, err)
			must(t, checkBundle(u.target, version))
		}
		for path, b := range before {
			if !bytes.Equal(b, mustRead(t, path)) {
				t.Fatal("profile or launch job changed")
			}
		}
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	conn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return fmt.Sprint(conn.Addr().(*net.TCPAddr).Port)
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
