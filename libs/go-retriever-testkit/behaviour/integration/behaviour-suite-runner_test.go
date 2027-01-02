//go:build integration

package integration_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// diskCorpus has one plain scenario and an outline of two rows.
const diskCorpus = `Feature: lamps

  Scenario: one lamp
    Given a lamp

  Scenario Outline: many lamps
    Given a lamp
    When it is lit <times> times

    Examples:
      | times |
      | 1     |
      | 2     |
`

// runnerState is the directory of the corpus on disk, and what the run over it did.
type runnerState struct {
	dir    string
	worlds atomic.Int64
	passed bool
}

// registerRunnerSteps binds the steps of the behaviour suite runner.
func (w *world) registerRunnerSteps(bind *bddsuite.Binder) {
	bind.Given(`^a directory with a plain scenario and an outline of two rows$`, w.aDirectoryWithACorpus)
	bind.When(`^the suite runs with a definition for every step$`, w.theSuiteRuns)
	bind.Then(`^the run passes after (\d+) scenarios$`, w.theRunPassesAfter)
}

func (w *world) aDirectoryWithACorpus() error {
	w.runner.dir = w.t.TempDir()
	if err := os.WriteFile(filepath.Join(w.runner.dir, "lamps.feature"), []byte(diskCorpus), 0o600); err != nil {
		return fmt.Errorf("write the feature file: %w", err)
	}
	return nil
}

func (w *world) theSuiteRuns() {
	w.runner.passed = w.t.Run("A corpus whose every step is defined passes: the lamp suite", func(t *testing.T) {
		bddsuite.Run(t, bddsuite.Suite{
			Name:        "lamps",
			FeatureDir:  w.runner.dir,
			Features:    nil,
			FilteredTag: "",
			ExcusedTag:  "",
			Concurrency: 1,
			Output:      io.Discard,
			Scenario: func(b *bddsuite.Binder) {
				w.runner.worlds.Add(1)
				b.Given(`^a lamp$`, func() {})
				b.When(`^it is lit (\d+) times$`, func(int) {})
			},
		})
	})
}

func (w *world) theRunPassesAfter(scenarios int) error {
	if !w.runner.passed {
		return errors.New("the run failed")
	}
	if got := w.runner.worlds.Load(); got != int64(scenarios) {
		return fmt.Errorf("%d scenarios ran, want %d", got, scenarios)
	}
	return nil
}
