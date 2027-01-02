// Package main is a test-only command. It serves the scripted Kiwi stub over TLS on a loopback port, as a process, so a
// test can reach the stub from outside its own process. The testkit integration suite builds and runs it. The command
// logic lives in the stubcmd/kiwi library, which a unit test runs with fakes. This shell only passes the process to it.
package main

import (
	"os"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/internal/stubcmd/kiwi"
)

// exit ends the process, and host is the process's own effects. main reads both, so a test replaces them and runs main
// with fakes.
//
//nolint:gochecknoglobals // the exit and the host are the seams the main test replaces
var (
	exit = os.Exit
	host = kiwi.Real()
)

func main() {
	exit(kiwi.Run(os.Args[1:], os.Stdout, os.Stderr, host))
}
