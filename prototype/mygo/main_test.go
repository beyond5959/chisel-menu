package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNativeControls(t *testing.T) {
	a := newApp()
	view := ui.NewTester(a.controls, panelWidth, panelHeight)
	defer view.Close()
	if !view.Checked("跟随系统") {
		t.Fatal("the first panel must follow the system")
	}
	for _, mode := range []string{"浅色", "深色", "跟随系统"} {
		if err := view.Click(mode); err != nil || !view.Checked(mode) {
			t.Fatalf("select %s: %v", mode, err)
		}
	}
	for _, tc := range []struct {
		state         status
		label, action string
	}{
		{status{}, "已停止", "连接"},
		{status{loaded: true}, "未运行", "断开"},
		{status{loaded: true, pid: "123"}, "连接中", "断开"},
		{status{loaded: true, pid: "123", reachable: true, latency: time.Millisecond}, "已连接", "断开"},
		{status{}, "已停止", "连接"},
	} {
		a.state.Set(tc.state)
		view.Frame()
		if !view.HasExactText(tc.label) || !view.HasExactText(tc.action) {
			t.Fatalf("state %+v produced %q", tc.state, view.Texts())
		}
	}
}

func TestProbeRequiresFreshEcho(t *testing.T) {
	var first string
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Replay the first response even when the second request has a new nonce.
		once.Do(func() {
			first = r.URL.Query().Get("nonce")
		})
		fmt.Fprintln(w, "Chisel Menu", first)
	}))
	defer server.Close()
	addr := server.Listener.Addr().String()
	if _, err := probe(addr); err != nil {
		t.Fatal(err)
	}
	if _, err := probe(addr); err == nil {
		t.Fatal("cached echo accepted")
	}
}

func TestProbeDoesNotFollowRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			t.Error("probe followed redirect")
		}
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer server.Close()
	if _, err := probe(server.Listener.Addr().String()); err == nil {
		t.Fatal("redirect accepted")
	}
}
