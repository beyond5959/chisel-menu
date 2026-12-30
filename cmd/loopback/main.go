//go:build fixture

// Command loopback exercises the real worker and isolated launchd jobs.
package main

import (
	"fmt"
	"os"
	"syscall"

	"github.com/beyond5959/chisel-menu/internal/tunnel"
)

func main() {
	syscall.Umask(0077)
	if err := tunnel.RunFixture(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
