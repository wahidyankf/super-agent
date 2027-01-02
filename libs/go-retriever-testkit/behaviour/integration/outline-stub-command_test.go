//go:build integration

package integration_test

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	outlinecmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/stubcmd/outline"
)

// outlineCommandHost returns the real host of the Outline command with the signal wait a step passes. Its files, clock,
// TLS server, and loopback socket are real.
func outlineCommandHost(notify commandNotify) outlinecmd.Host {
	h := outlinecmd.Real()
	h.Notify = notify
	return h
}

// outlineCollectionsList posts one collections.list request to base through client and returns the status.
func outlineCollectionsList(client *http.Client, base string) (int, error) {
	resp, err := postWithContext(client, base+"/api/collections.list", "application/json", strings.NewReader(`{"offset":0,"limit":25}`))
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, drain(resp)
}

// outlineCommandState is a serving Outline command, its address, and the client that trusts it.
type outlineCommandState struct {
	run    *commandRun
	base   string
	client *http.Client
}

// outlineCommand prepares the Outline command with a certificate path in its own directory, and the more arguments.
func (w *world) outlineCommand(dir string, more ...string) {
	w.command.authority = filepath.Join(dir, "ca.pem")
	args := append([]string{"-ca-file", w.command.authority}, more...)
	w.command.body = func(stdout, stderr io.Writer, notify commandNotify) int {
		return outlinecmd.Run(args, stdout, stderr, outlineCommandHost(notify))
	}
}

// registerOutlineCommandSteps binds the steps of the Outline stub command.
func (w *world) registerOutlineCommandSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub command with the -ca-file flag and a free port$`, func() { w.outlineCommand(w.t.TempDir()) })
	bind.Given(`^the Outline stub command started with its context$`, w.startedWithItsContext)
	bind.Given(`^the Outline stub command with a documents file that is not JSON$`, w.aBadDocumentsFile)
	bind.When(`^the context ends$`, w.theContextEnds)
	bind.Then(`^the command stops listening and returns$`, w.stoppedListening)
}

func (w *world) aBadDocumentsFile() error {
	dir := w.t.TempDir()
	documents := filepath.Join(dir, "documents.json")
	if err := os.WriteFile(documents, []byte("not json"), 0o600); err != nil {
		return fmt.Errorf("write the documents file: %w", err)
	}
	w.outlineCommand(dir, "-documents-file", documents)
	return nil
}

// startedWithItsContext starts the command, and checks that its stub answers before the context ends.
func (w *world) startedWithItsContext() error {
	w.outlineCommand(w.t.TempDir())
	run, err := w.startRun()
	if err != nil {
		return err
	}
	line, err := run.readLine()
	if err != nil {
		return err
	}
	base, found := strings.CutPrefix(line, "outline stub listening on ")
	if !found {
		return fmt.Errorf("the announcement lacks its prefix: %q", line)
	}
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return err
	}
	w.outline.command = outlineCommandState{run: run, base: base, client: client}
	status, err := outlineCollectionsList(client, base)
	if err != nil {
		return fmt.Errorf("collections.list before the stop: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("collections.list before the stop = %d, want 200", status)
	}
	return nil
}

func (w *world) theContextEnds() error {
	status, err := w.outline.command.run.finish()
	w.command.status = status
	return err
}

func (w *world) stoppedListening() error {
	if w.command.status != 0 {
		return fmt.Errorf("status %d after the stop signal, want 0", w.command.status)
	}
	command := w.outline.command
	if status, err := outlineCollectionsList(command.client, command.base); err == nil {
		return fmt.Errorf("the stub still answered %d at %s after its context ended", status, command.base)
	}
	return nil
}
