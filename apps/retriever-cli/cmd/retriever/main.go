// Command retriever is the retriever binary. It hands the command line and the environment to the composition root in
// internal/wiring, and exits with the status that the root returns.
package main

import (
	"os"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/wiring"
)

// exit ends the process, and start runs one command line. main reads both, so a test replaces them and runs main
// without ending the test process.
//
//nolint:gochecknoglobals // the exit and the start are the seams the main test replaces.
var (
	exit  = os.Exit
	start = wiring.Main
)

func main() {
	exit(start(os.Args[1:], os.Getenv))
}
