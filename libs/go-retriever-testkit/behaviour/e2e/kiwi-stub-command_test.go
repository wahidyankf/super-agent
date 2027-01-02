//go:build e2e

package e2e_test

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

const kiwiPrefix = "kiwi stub listening on"

// kiwiCommand builds the Kiwi stub command, with the key variable set to key, or unset when key is empty.
func (w *world) kiwiCommand(key string) error {
	w.command.env = environment(key)
	return w.build("kiwistubcmd")
}

// kiwiServing prepares a run of the Kiwi stub command that serves.
func (w *world) kiwiServing() error {
	err := w.kiwiCommand(kiwiKey)
	w.command.args = []string{"-ca-file", w.command.authority}
	return err
}

// registerKiwiCommandSteps binds the steps of the Kiwi stub command.
func (w *world) registerKiwiCommandSteps(bind *bddsuite.Binder) {
	w.registerKiwiCommandGivens(bind)
	bind.When(`^the command runs and the stop signal arrives$`, w.kiwiRunsUntilStopped)
	bind.Then(`^the command exits with status (\d+) and prints a diagnostic that names the flag and listens on no port$`, w.namesTheFlag)
	bind.Then(`^the stub is stopped, the command exits with status (\d+), and the failure is printed on standard error$`, w.stopsAndPrintsTheFailure)
	bind.Then(`^the command exits with status (\d+)$`, w.exitsCleanly)
}

func (w *world) registerKiwiCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub command with no -ca-file flag and the key set$`, func() error { return w.kiwiCommand(kiwiKey) })
	bind.Given(`^the Kiwi stub command with the -ca-file flag and no key set$`, func() error {
		err := w.kiwiCommand("")
		w.command.args = []string{"-ca-file", w.command.authority}
		return err
	})
	bind.Given(`^the Kiwi stub command with the flag "([^"]*)"$`, func(flag string) error {
		w.command.args, w.command.flag = []string{flag}, flag
		return w.kiwiCommand(kiwiKey)
	})
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set$`, w.kiwiServing)
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set that runs until its stop signal$`, w.kiwiServing)
	bind.Given(`^the Kiwi stub command whose certificate file cannot be written$`, func() error {
		err := w.kiwiCommand(kiwiKey)
		w.command.args = []string{"-ca-file", filepath.Join(w.command.dir, "missing", "ca.pem")}
		return err
	})
}

// kiwiRunsUntilStopped starts the command, and sends its stop signal.
func (w *world) kiwiRunsUntilStopped() error {
	run, err := w.start()
	if err != nil {
		return err
	}
	w.command.result.code, err = run.stop()
	return err
}

func (w *world) namesTheFlag(status int) error {
	if err := w.failedWith(status, w.command.flag); err != nil {
		return err
	}
	return w.listenedNowhere()
}

// stopsAndPrintsTheFailure checks the ended process: its stub stopped with it.
func (w *world) stopsAndPrintsTheFailure(status int) error {
	if err := w.failedWith(status, "no such file"); err != nil {
		return err
	}
	return w.listenedNowhere()
}

func (w *world) exitsCleanly(status int) error {
	if !strings.HasPrefix(w.command.run.announce, kiwiPrefix) {
		return fmt.Errorf("the announcement = %q", w.command.run.announce)
	}
	return w.exited(status)
}
