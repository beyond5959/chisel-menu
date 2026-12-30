// Command testserver runs inside the disposable Docker fixture, never in the app.
package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	chserver "github.com/jpillora/chisel/server"
)

func main() {
	server, err := chserver.NewServer(&chserver.Config{KeepAlive: 25 * time.Second})
	if err != nil {
		log.Fatal(err)
	}
	// This test login can only reach the container's loopback echo service.
	if err := server.AddUser("menu", "demo", "^127[.]0[.]0[.]1:9000$"); err != nil {
		log.Fatal(err)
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
	log.Fatal(server.Run("0.0.0.0", "8080"))
}
