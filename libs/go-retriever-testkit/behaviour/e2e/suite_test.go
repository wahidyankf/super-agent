//go:build e2e

package e2e_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The end-to-end level runs every scenario that is not exempt at this level, against the built stub commands. The
// command feature files carry no end-to-end exemption, so each is named whole, and every other file is exempt.
//
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: *

// TestEndToEndBehaviours runs every scenario that does not carry the end-to-end exemption.
func TestEndToEndBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@e2e-exempt", "@e2e-exempt")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-testkit/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-testkit-e2e",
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
