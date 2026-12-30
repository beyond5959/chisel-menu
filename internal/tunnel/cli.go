package tunnel

import (
	"fmt"
	"os"

	"github.com/beyond5959/chisel-menu/internal/client"
	"github.com/beyond5959/chisel-menu/internal/locale"
)

func (s Store) CLI(args []string) int {
	op, id := "invalid", ""
	if len(args) == 2 && args[0] == "--worker" {
		op, id = "worker", args[1]
	} else if (len(args) == 2 || len(args) == 3) && args[0] == "--tunnel" {
		op, id = "status", args[1]
		if len(args) == 3 {
			switch args[2] {
			case "run", "start", "stop", "restart", "status", "stats", "retry":
				op = args[2]
			default:
				op = "unknown"
			}
		}
	}
	// Read saved credentials only in the process that runs the tunnel.
	var err error
	switch op {
	case "run", "worker":
		var worker client.Config
		worker, err = s.worker(id, op == "run")
		if err == nil {
			err = worker.Run()
		}
	case "status":
		var p Profile
		p, err = s.profile(id)
		if err == nil {
			state := s.snapshot(p).State
			if state == "retrying" {
				state = "connecting"
			}
			fmt.Println(p.Name + " · " + locale.Text("state."+state) + " · " + p.Summary())
			if state != "connected" {
				return 1
			}
		}
	case "unknown":
		err = locale.Error("cli.help")
	case "invalid":
		err = locale.Error("cli.invalid")
	default:
		err = s.Control(id, op)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Chisel Menu ·", err)
		return 1
	}
	return 0
}
