// Package testserver runs inside the disposable Docker fixture, never in the app.
package testserver

import (
	"fmt"
	"log"
	"net/http"
	"time"

	chserver "github.com/jpillora/chisel/server"
)

func Run() error {
	server, err := chserver.NewServer(&chserver.Config{KeepAlive: 25 * time.Second, KeySeed: "menu-loopback-fixture"})
	if err != nil {
		return err
	}
	// This test login can only reach the container's loopback echo service.
	if err := server.AddUser("menu", "demo", "^127[.]0[.]0[.]1:9000$"); err != nil {
		return err
	}
	echo := &http.Server{
		Addr: "127.0.0.1:9000", ReadHeaderTimeout: 3 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprintln(w, "Chisel Menu", r.URL.Query().Get("nonce"))
		}),
	}
	go func() { log.Fatal(echo.ListenAndServe()) }()
	return server.Run("0.0.0.0", "8080")
}
