//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

const outlinePrefix = "outline stub listening on"

// outlineCommandState is the collection flag of the Outline stub command, what the command answered with it, and the
// address and client of a serving command.
type outlineCommandState struct {
	flag   string
	served bool
	name   string

	base   string
	client *http.Client
}

// outlineCollectionsList posts one collections.list request to base through client and returns the status.
func outlineCollectionsList(client *http.Client, base string) (int, error) {
	resp, err := postWithContext(client, base+"/api/collections.list", "application/json", strings.NewReader(`{"offset":0,"limit":25}`))
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, drain(resp)
}

// outlineCollectionInfo asks the running Outline stub for one collection and returns its name.
func outlineCollectionInfo(client *http.Client, base, collectionID string) (string, error) {
	body, err := json.Marshal(map[string]string{"id": collectionID})
	if err != nil {
		return "", fmt.Errorf("encode the body: %w", err)
	}
	resp, err := postWithContext(client, base+"/api/collections.info", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("call the stub: %w", err)
	}
	data, err := readReply(resp)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the stub answered %d for %s: %s", resp.StatusCode, collectionID, data)
	}
	var reply struct {
		Data struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return "", fmt.Errorf("the reply is not JSON: %w", err)
	}
	return reply.Data.Name, nil
}

// outlineCommand builds the Outline stub command.
func (w *world) outlineCommand() error { return w.build("outlinestubcmd") }

// outlineServing prepares a run of the Outline stub command with its certificate path and the more arguments.
func (w *world) outlineServing(more ...string) error {
	err := w.outlineCommand()
	w.command.args = append([]string{"-ca-file", w.command.authority}, more...)
	return err
}

// registerOutlineCommandSteps binds the steps of the Outline stub command.
func (w *world) registerOutlineCommandSteps(bind *bddsuite.Binder) {
	w.registerOutlineCommandGivens(bind)
	bind.When(`^the command reads the collection flag$`, w.readsTheCollectionFlag)
	bind.When(`^the context ends$`, w.theContextEnds)
	bind.Then(`^the result is "the collection (\S+) named (\S+)"$`, w.theCollectionIsNamed)
	bind.Then(`^the result is "an error that holds "(.+)""$`, w.theFlagIsRefused)
	bind.Then(`^the command stops listening and returns$`, w.stoppedListening)
}

func (w *world) registerOutlineCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub command with no -ca-file flag$`, w.outlineCommand)
	bind.Given(`^the Outline stub command with the -list-status (\d+) and -document-status (\d+) flags$`, func(list, document string) error {
		return w.outlineServing("-list-status", list, "-document-status", document)
	})
	bind.Given(`^the collection flag value "([^"]*)"$`, func(value string) error {
		w.outline.command.flag = value
		return w.outlineServing("-collection", value)
	})
	bind.Given(`^the Outline stub command with the -ca-file flag and a free port$`, func() error { return w.outlineServing() })
	bind.Given(`^the Outline stub command started with its context$`, w.startedWithItsContext)
	bind.Given(`^the Outline stub command with a documents file that is not JSON$`, w.aBadDocumentsFile)
}

func (w *world) aBadDocumentsFile() error {
	if err := w.outlineServing(); err != nil {
		return err
	}
	documents := filepath.Join(w.command.dir, "documents.json")
	if err := os.WriteFile(documents, []byte("not json"), 0o600); err != nil {
		return fmt.Errorf("write the documents file: %w", err)
	}
	w.command.args = append(w.command.args, "-documents-file", documents)
	return nil
}

// readsTheCollectionFlag starts the command with the flag. When the command serves, it asks for the collection that the
// flag names.
func (w *world) readsTheCollectionFlag() error {
	started, err := launch(w.command.env, w.command.bin, w.command.args...)
	if err != nil {
		return err
	}
	if started.run == nil {
		w.command.result = started.ended
		return nil
	}
	w.undo = append(w.undo, started.run.release)
	w.outline.command.served = true
	base, err := announcedURL(started.run.announce, outlinePrefix)
	if err != nil {
		return err
	}
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return err
	}
	id, _, _ := strings.Cut(w.outline.command.flag, "=")
	w.outline.command.name, err = outlineCollectionInfo(client, base, id)
	return err
}

func (w *world) theCollectionIsNamed(collectionID, name string) error {
	if !w.outline.command.served {
		return fmt.Errorf("status %d and stderr %q: the command did not serve", w.command.result.code, w.command.result.stderr)
	}
	if w.outline.command.name != name {
		return fmt.Errorf("the collection %s is named %q, want %q", collectionID, w.outline.command.name, name)
	}
	return nil
}

func (w *world) theFlagIsRefused(message string) error {
	if w.outline.command.served {
		return errors.New("the command served with a flag it must refuse")
	}
	return w.failedWith(1, message)
}

// startedWithItsContext starts the command, and checks that its stub answers before the context ends.
func (w *world) startedWithItsContext() error {
	if err := w.outlineServing(); err != nil {
		return err
	}
	run, err := w.start()
	if err != nil {
		return err
	}
	if w.outline.command.base, err = announcedURL(run.announce, outlinePrefix); err != nil {
		return err
	}
	if w.outline.command.client, err = commandCAClient(w.command.authority); err != nil {
		return err
	}
	status, err := outlineCollectionsList(w.outline.command.client, w.outline.command.base)
	if err != nil {
		return fmt.Errorf("collections.list before the stop: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("collections.list before the stop = %d, want 200", status)
	}
	return nil
}

func (w *world) theContextEnds() error { return w.stopRun() }

func (w *world) stoppedListening() error {
	if err := w.exited(0); err != nil {
		return err
	}
	command := w.outline.command
	if status, err := outlineCollectionsList(command.client, command.base); err == nil {
		return fmt.Errorf("the stub still answered %d at %s after its context ended", status, command.base)
	}
	return nil
}
