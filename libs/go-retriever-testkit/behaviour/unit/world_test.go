package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	// t is the suite's test. A step that hands a *testing.T to the code under test runs a subtest of it, and a stub
	// that ties its cleanup to a test registers it there.
	t *testing.T

	// The replies a scenario read: the status of the last one, the statuses of several calls in order, and what else
	// the Given or the When expects of the last reply.
	status   int
	statuses []int
	expect   []func() error

	// The state of each area of the corpus. A scenario uses the area of its own feature file.
	runner   runnerState
	tree     treeState
	command  commandState
	jira     jiraState
	kiwi     kiwiState
	outline  outlineState
	contract contractState
	replies  replyState

	// undo holds what the scenario must release, such as a command it left running.
	undo []func() error
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerSharedSteps(bind)
	w.registerRunnerSteps(bind)
	w.registerTreeSteps(bind)
	w.registerCommandSteps(bind)
	w.registerJiraCommandSteps(bind)
	w.registerKiwiCommandSteps(bind)
	w.registerOutlineCommandSteps(bind)
	w.registerJiraSteps(bind)
	w.registerKiwiSteps(bind)
	w.registerOutlineSteps(bind)
	w.registerContractSteps(bind)
	w.registerReplySteps(bind)
}

// release runs after the scenario, and frees what the scenario held.
func (w *world) release() error {
	errs := make([]error, 0, len(w.undo))
	for _, undo := range w.undo {
		errs = append(errs, undo())
	}
	return errors.Join(errs...)
}

// registerSharedSteps binds the outcomes that several feature files share.
func (w *world) registerSharedSteps(bind *bddsuite.Binder) {
	bind.Then(`^the stub answers with the status "?(\d+)"?$`, w.answersWithStatus)
	bind.Then(`^the first call is answered with the status (\d+) and the second is answered normally$`, w.firstFailsSecondSucceeds)
}

func (w *world) answersWithStatus(want int) error {
	if w.status != want {
		return fmt.Errorf("status = %d, want %d", w.status, want)
	}
	for _, expectation := range w.expect {
		if err := expectation(); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) firstFailsSecondSucceeds(want int) error {
	if len(w.statuses) != 2 || w.statuses[0] != want || w.statuses[1] != http.StatusOK {
		return fmt.Errorf("statuses %v, want %d then 200", w.statuses, want)
	}
	return nil
}
