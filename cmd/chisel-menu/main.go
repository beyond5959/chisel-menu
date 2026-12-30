// Command chisel-menu runs the menu app and its launchd workers.
package main

import (
	"log"
	"os"
	"syscall"

	"github.com/beyond5959/chisel-menu/internal/app"
	"github.com/beyond5959/chisel-menu/internal/macos"
	"github.com/beyond5959/chisel-menu/internal/tunnel"
	"github.com/beyond5959/chisel-menu/internal/update"

	"github.com/egoist/mygo"
)

func main() {
	syscall.Umask(0077)
	exe, err := mygo.App.Path(mygo.PathExe)
	if err != nil {
		log.Fatal(err)
	}
	bundle := macos.Installed()
	store := tunnel.NewStore(macos.UserHome(), exe, bundle.ID)
	updates := update.New(store.Bundle(), bundle.Version, macos.Relaunch)
	os.Exit(app.Run(os.Args[1:], store, updates))
}
