//go:build integration

package integration_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// world is the state of one scenario. Each scenario gets its own.
type world struct {
	t *testing.T
	// workingDirectory is the one thing that the scenarios share: the process has one working directory.
	workingDirectory *sync.Mutex
	restores         []func() error

	// err is the error that the When of the scenario got back.
	err error
	// judge reports whether err is the failure that a Then names by its message alone. A Given replaces it when the
	// message is only the start of the failure.
	judge func(err error, message string) error

	catalog catalogCase
	paths   pathsCase
	specs   specsCase
	env     envCase
	sink    sinkCase
	sources sourcesCase
}

// newWorld returns the state that a scenario starts from.
func newWorld(t *testing.T, workingDirectory *sync.Mutex) *world {
	t.Helper()
	return &world{
		t:                t,
		workingDirectory: workingDirectory,
		judge:            exactly,
		env:              envCase{process: map[string]string{}},
		sink:             sinkCase{data: "x"},
	}
}

// register binds every step of the scenarios that run at this level to this world.
func (w *world) register(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "([^"]*)"$`, func(message string) error { return w.judge(w.err, message) })
	w.registerCatalogSteps(bind)
	w.registerConfigPathSteps(bind)
	w.registerSpecFolderSteps(bind)
	w.registerEnvFileSteps(bind)
	w.registerExportSinkSteps(bind)
	w.registerSourceSteps(bind)
}

// tempDir returns a fresh folder, removed when the suite ends.
func (w *world) tempDir() string { return w.t.TempDir() }

// restore undoes the changes of the scenario to the process, the last change first.
func (w *world) restore() error {
	var failures []error
	for _, undo := range slices.Backward(w.restores) {
		failures = append(failures, undo())
	}
	return errors.Join(failures...)
}

// succeeded reports the failure of the When, so no success is read from a call that failed.
func (w *world) succeeded() error {
	if w.err != nil {
		return fmt.Errorf("error = %w, want none", w.err)
	}
	return nil
}

// exactly reports whether err reads exactly message.
func exactly(err error, message string) error {
	if err == nil {
		return fmt.Errorf("error = nil, want %q", message)
	}
	if err.Error() != message {
		return fmt.Errorf("error = %q, want %q", err.Error(), message)
	}
	return nil
}

// holds reports whether the text of err holds rule.
func holds(err error, rule string) error {
	if err == nil {
		return fmt.Errorf("error = nil, want a rule holding %q", rule)
	}
	if !strings.Contains(err.Error(), rule) {
		return fmt.Errorf("error = %q, want it to hold %q", err.Error(), rule)
	}
	return nil
}

// omits reports whether the text of err leaves out value.
func omits(err error, value string) error {
	if err == nil {
		return fmt.Errorf("error = nil, want one that leaves out %q", value)
	}
	if value == "" {
		return errors.New("the scenario gave no value for the error to leave out")
	}
	if strings.Contains(err.Error(), value) {
		return fmt.Errorf("error %q holds %q", err.Error(), value)
	}
	return nil
}
