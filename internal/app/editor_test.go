package app

import (
	"testing"

	"github.com/beyond5959/chisel-menu/internal/locale"
	"github.com/beyond5959/chisel-menu/internal/tunnel"
)

func TestNewDraft(t *testing.T) {
	p := tunnel.NewProfile(nil)
	if len(p.Rules) != 1 || p.Rules[0].Port != "9000" {
		t.Fatal("new draft")
	}
	if r := p.Review(&p, ""); r.Scope == "" || r.Reconnect {
		t.Fatal("unchanged draft")
	}
}

func TestDuplicateExcludesCredentials(t *testing.T) {
	p := tunnel.NewProfile(nil)
	p.Name = "Team"
	p.User = "example"
	p.Options.Environment["CHISEL_WS_TIMEOUT"] = "5s"
	p.HTTP = tunnel.HTTPOptions{Proxy: "http://user:secret@example.test", Headers: "Authorization: token", Query: "token=value"}
	dup := tunnel.NewProfile(&p)
	if dup.ID == p.ID || dup.HTTP != (tunnel.HTTPOptions{}) ||
		dup.User != p.User || dup.Options.Environment["CHISEL_WS_TIMEOUT"] != "5s" {
		t.Fatal("duplicate did not preserve non-secret settings")
	}
	a := testApp(t)
	e := newEditor(a, p, &p)
	e.user.Set("")
	if !e.dropsAuth() {
		t.Fatal("missing authentication removal confirmation")
	}
	if err := a.store.Save(tunnel.Edit{Original: &p, Draft: e.draft()}); err == nil || err.Error() != locale.Text("auth.remove") {
		t.Fatal("unconfirmed deletion accepted")
	}
	e.user.Set("example")
	e.server.Set("https://other.example")
	changed := e.review()
	if !changed.NeedsPassword || !changed.Reconnect {
		t.Fatal("changed endpoint must trigger reauthentication")
	}
	if p.User != "example" || p.Server != "" {
		t.Fatal("modified original profile")
	}
}
