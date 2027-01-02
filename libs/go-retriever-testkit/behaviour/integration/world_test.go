//go:build integration

package integration_test

import (
	"errors"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	// t is the suite's test. It gives each scenario its own temporary directories, and it is the test that a step
	// hands to the code under test.
	t *testing.T

	// The state of each area of the corpus. A scenario uses the area of its own feature file.
	runner  runnerState
	command commandState
	jira    jiraState
	kiwi    kiwiState
	outline outlineState

	// undo holds what the scenario must release, such as a server it started or a command it left running.
	undo []func() error
}

// register binds every step that runs at this level to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerRunnerSteps(bind)
	w.registerCommandSteps(bind)
	w.registerJiraCommandSteps(bind)
	w.registerKiwiCommandSteps(bind)
	w.registerOutlineCommandSteps(bind)
	w.registerJiraSteps(bind)
	w.registerKiwiSteps(bind)
	w.registerOutlineSteps(bind)
}

// release runs after the scenario, and frees what the scenario held.
func (w *world) release() error {
	errs := make([]error, 0, len(w.undo))
	for _, undo := range w.undo {
		errs = append(errs, undo())
	}
	return errors.Join(errs...)
}
