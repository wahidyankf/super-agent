package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-runtime/behaviours/catalog-loading.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/connector-spec-folder.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/export-sink.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/gateway-registry.feature: *
// @scenario specs/libs/go-retriever-runtime/behaviours/sources-use-cases.feature: *

// TestUnitBehaviours runs every scenario of the corpus over injected folders, variables, gateways, and file calls,
// several at once. No unit exemption exists, so the expected count is the whole corpus: a scenario that gained the
// filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-runtime-unit",
		FeatureDir:  "../../../../specs/libs/go-retriever-runtime/behaviours",
		FilteredTag: "@unit-exempt",
		ExcusedTag:  "",
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			newWorld().register(bind)
		},
	})
}
