package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/pinning-and-start.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/real-process.feature: *

// TestUnitBehaviours runs every scenario of the corpus through injected files, clocks, and command seams. No unit
// exemption exists, so the expected count is the whole corpus: a scenario that gained the filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@unit-exempt", "")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-plugin/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-plugin-unit",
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
