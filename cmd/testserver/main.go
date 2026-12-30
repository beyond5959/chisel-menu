// Command testserver serves the Docker loopback test.
package main

import (
	"github.com/beyond5959/chisel-menu/internal/testserver"
	"log"
)

func main() {
	if err := testserver.Run(); err != nil {
		log.Fatal(err)
	}
}
