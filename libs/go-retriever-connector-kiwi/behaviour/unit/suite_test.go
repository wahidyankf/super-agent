package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/documents-and-text.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/identifiers.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/tls-connections.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: *

// TestUnitBehaviours runs every scenario of the corpus over in-memory doubles. No unit exemption exists, so the
// expected count is the whole corpus: a scenario that gained the filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@unit-exempt", "")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-connector-kiwi/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-connector-kiwi-unit",
		FeatureDir:  featureDir,
		FilteredTag: filtered,
		ExcusedTag:  excused,
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{}
			scene.register(bind)
		},
	})
}
