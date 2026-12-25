// Command relay is launched by Chrome. Stdout is reserved for native messages.
package main

import (
	"fmt"
	"os"

	"github.com/local/circle/internal/bridge"
	"github.com/local/circle/internal/workspace"
)

func main() {
	var origin string
	if len(os.Args) > 1 {
		origin = os.Args[1]
	}
	if origin != bridge.Origin {
		os.Exit(1)
	}
	cfg, err := workspace.DesktopConfig()
	if err == nil {
		if cfg != nil {
			err = cfg.Native(origin, os.Stdin, os.Stdout)
		} else {
			err = bridge.Relay(origin, os.Stdin, os.Stdout)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Circle:", err)
		os.Exit(1)
	}
}
