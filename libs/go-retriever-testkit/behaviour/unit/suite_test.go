package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/in-memory-file-tree.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/source-contract-suite.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/synthetic-replies.feature: *

// TestUnitBehaviours runs every scenario of the corpus through in-memory file trees, in-process round trippers, and
// fake command hosts. No unit exemption exists, so the expected count is the whole corpus: a scenario that gained the
// filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@unit-exempt", "")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-testkit/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-testkit-unit",
		FeatureDir:  featureDir,
		FilteredTag: filtered,
		ExcusedTag:  excused,
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{t: t}
			scene.register(bind)
			bind.Teardown(scene.release)
		},
	})
}
