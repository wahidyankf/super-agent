//go:build integration

package integration_test

import (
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

// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: A corpus whose every step is defined passes
func TestCorpusOnDiskWhoseEveryStepIsDefinedPasses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lamps.feature"), []byte(diskCorpus), 0o600); err != nil {
		t.Fatalf("write the feature file: %v", err)
	}
	var worlds atomic.Int64
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "lamps",
		FeatureDir:  dir,
		Features:    nil,
		FilteredTag: "",
		ExcusedTag:  "",
		Concurrency: 1,
		Output:      io.Discard,
		Scenario: func(b *bddsuite.Binder) {
			worlds.Add(1)
			b.Given(`^a lamp$`, func() {})
			b.When(`^it is lit (\d+) times$`, func(int) {})
		},
	})
	if got := worlds.Load(); got != 3 {
		t.Fatalf("%d scenarios ran, want 3", got)
	}
}
