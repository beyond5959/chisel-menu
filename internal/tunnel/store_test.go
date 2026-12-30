package tunnel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/macos"
)

func testStore(t *testing.T) Store {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return NewStore(t.TempDir(), exe, macos.ProductionID)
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

func TestStoreLifecycle(t *testing.T) {
	s := testStore(t)
	p := exampleProfile()
	p.Rules[0].Local = freePort(t)
	p.User = "alice"
	p.HTTP = HTTPOptions{"http://user:private@example.org", "Authorization: private", "token=private"}
	secret := "secret:with:colons"
	must(t, s.save(p, secret, false, nil))
	if s.label(p) != "net.myones.chisel.tunnel."+p.ID || s.folder(p) != filepath.Join(s.home, "Library/Application Support/ChiselMenu/Tunnels", p.ID) {
		t.Fatal("incompatible production paths")
	}
	for _, name := range []string{"client.auth", "client.http", "client.log", "profile.json"} {
		st, err := os.Stat(s.file(p, name))
		must(t, err)
		if st.Mode().Perm() != 0600 {
			t.Errorf("%s mode = %v", name, st.Mode())
		}
	}
	for _, path := range []string{s.file(p, "profile.json"), s.plist(p)} {
		b := mustRead(t, path)
		if bytes.Contains(b, []byte(secret)) || bytes.Contains(b, []byte("private")) {
			t.Fatal("secret in metadata or job")
		}
	}
	job, err := exec.Command("/usr/bin/plutil", "-convert", "json", "-o", "-", s.plist(p)).Output()
	must(t, err)
	var plist struct {
		Label, StandardErrorPath string
		ProgramArguments         []string
		KeepAlive                bool
	}
	must(t, json.Unmarshal(job, &plist))
	if plist.Label != s.label(p) || !plist.KeepAlive || plist.StandardErrorPath != s.file(p, "client.log") || !reflect.DeepEqual(plist.ProgramArguments, []string{s.exe, "--worker", p.ID}) {
		t.Fatal("invalid launchd plist")
	}
	w, err := s.worker(p.ID, false)
	must(t, err)
	if w.Auth != p.User+":"+secret {
		t.Fatal("credential not passed to worker")
	}
	old, err := s.profile(p.ID)
	must(t, err)
	if !reflect.DeepEqual(p, old) {
		t.Fatal("profile not preserved")
	}
	p.Login = false
	p.Name = "Renamed"
	if p.reconnect(old, "") {
		t.Fatal("metadata-only edit reconnects")
	}
	must(t, s.save(p, "", false, &old))
	if exists(s.plist(old)) || !exists(s.plist(p)) {
		t.Fatal("login job not moved")
	}
	if s.Delete(old) == nil || s.save(old, "", false, &old) == nil {
		t.Fatal("stale snapshot accepted")
	}
	edited := p
	edited.Server = "https://second.example.test"
	edited.HTTP.Query = "replacement"
	if s.save(edited, "", false, &p) == nil {
		t.Fatal("server change reused password")
	}
	if err := s.save(edited, "replacement", true, &p); err == nil || err.Error() != locale.Text("error.sandbox") {
		t.Fatal("isolated launch was not rejected", err)
	}
	restored, err := s.profile(p.ID)
	must(t, err)
	auth, err := s.credential(restored)
	must(t, err)
	if !reflect.DeepEqual(restored, p) || auth != p.User+":"+secret {
		t.Fatal("failed restart did not roll back")
	}
	edited.Rules = []Rule{testRule("stdio", "", "host.test", "22", false)}
	edited.HTTP = HTTPOptions{}
	if s.save(edited, "replacement", true, &p) == nil {
		t.Fatal("automatic stdio launch accepted")
	}
	must(t, s.save(edited, "replacement", false, &p))
	if exists(s.plist(p)) || exists(s.file(p, "client.http")) || s.start(edited) == nil {
		t.Fatal("job or HTTP file for stdio")
	}
	if _, err := s.worker(p.ID, false); err == nil {
		t.Fatal("stdio worker launched as background job")
	}
	if w, err := s.worker(p.ID, true); err != nil || w.Arguments[len(w.Arguments)-1] != "stdio:host.test:22" {
		t.Fatal("foreground worker", err)
	}
	extra := s.file(p, "my-notes")
	must(t, writeFile(extra, []byte("keep")))
	must(t, s.Delete(edited))
	if !exists(extra) || exists(s.file(p, "client.auth")) || exists(s.file(p, "profile.json")) {
		t.Fatal("unsafe delete")
	}
	must(t, mkdir(s.agents))
	must(t, writeFile(s.appLogin(), plistDocument(s.id, []string{"/usr/bin/open", "-gj", s.Bundle()}, "")))
	if !s.HasLegacyAppLogin() {
		t.Fatal("missing app login file")
	}
	must(t, s.RemoveLegacyAppLogin())
	if s.HasLegacyAppLogin() {
		t.Fatal("stale app login file")
	}
}

func TestOldRecords(t *testing.T) {
	s := testStore(t)
	p := exampleProfile()
	p.User = "alice"
	p.Rules[0].Local = freePort(t)
	must(t, mkdir(s.folder(p)))
	original := []byte(fmt.Sprintf(`{"id":"%s","name":"Example","server":"https://example.test","local":"%s","target":"127.0.0.1","port":"9000","user":"alice","fingerprint":"","login":true}`, p.ID, p.Rules[0].Local))
	metadata := s.file(p, "profile.json")
	must(t, writeFile(metadata, original))
	must(t, writeFile(s.file(p, "client.auth"), []byte("alice:fixture\n")))
	items, warnings := s.load()
	if len(warnings) > 0 || len(items) != 1 || !reflect.DeepEqual(items[0], p) || !bytes.Equal(original, mustRead(t, metadata)) {
		t.Fatal("legacy read modified old profile", warnings)
	}
	upgraded := p
	upgraded.HTTP.Headers = "Authorization: local"
	upgraded.Rules = append([]Rule{p.Rules[0]}, testRule("udp", "42000", "::1", "53", true))
	must(t, s.save(upgraded, "", false, &p))
	loaded, err := s.profile(p.ID)
	must(t, err)
	if !reflect.DeepEqual(upgraded, loaded) || !bytes.Contains(mustRead(t, metadata), []byte("rules")) {
		t.Fatal("legacy edit lost settings")
	}
	must(t, os.Chmod(s.file(p, "client.http"), 0644))
	if _, err := s.profile(p.ID); err == nil {
		t.Fatal("world-readable HTTP credentials accepted")
	}
	must(t, os.Chmod(s.file(p, "client.http"), 0600))
	must(t, os.Chmod(s.file(p, "client.auth"), 0640))
	if _, err := s.worker(p.ID, false); err == nil {
		t.Fatal("shared credentials accepted")
	}
	for _, v := range []string{"alice:", "alice:bad\nvalue", "other:secret", "no colon"} {
		must(t, writeFile(s.file(p, "client.auth"), []byte(v)))
		if _, err := s.worker(p.ID, false); err == nil {
			t.Fatal("malformed credentials accepted")
		}
	}
}

func TestIsolation(t *testing.T) {
	s := testStore(t)
	p := exampleProfile()
	for _, id := range []string{"", "../outside", "site-name", strings.ToUpper(p.ID)} {
		bad := p
		bad.ID = id
		if _, err := s.profile(id); err == nil || s.Delete(bad) == nil || s.save(bad, "", false, nil) == nil {
			t.Error("unsafe id accepted")
		}
	}
	must(t, mkdir(s.root))
	must(t, os.Symlink(t.TempDir(), s.folder(p)))
	if _, err := s.profile(p.ID); err == nil {
		t.Fatal("symlink followed")
	}
	if items, warnings := s.load(); len(items) != 0 || len(warnings) != 1 {
		t.Fatal("bad record not reported")
	}
	if _, err := decodeProfile([]byte(`{"rules":[],"id":"invalid"}`)); err == nil {
		t.Fatal("partial record accepted")
	}
	if err := s.save(exampleProfile(), "", true, nil); err == nil {
		t.Fatal("isolated job connected")
	}
	if dirs, err := os.ReadDir(s.root); err != nil || len(dirs) != 1 {
		t.Fatal("failed save left a profile behind")
	}
	if cmd := s.foregroundCommand(p); !strings.Contains(cmd, " --tunnel "+p.ID+" run") {
		t.Fatal(cmd)
	}
}
