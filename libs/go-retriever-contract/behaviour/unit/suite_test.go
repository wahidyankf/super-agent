// Package unit_test holds the hermetic unit suite of the go-retriever-contract scenarios. godog runs every feature file,
// and the step definitions call only the exported API of the library, with no file, clock, environment, process,
// network, or randomness.
package unit_test

import (
	"runtime"
	"testing"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-contract/behaviours/arguments-and-binding.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/contract-version.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/endpoints.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/identifiers.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/identity-and-credentials.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/plugin-pins.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/public-errors.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/source-kinds.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/sources-and-catalog.feature: *
// @scenario specs/libs/go-retriever-contract/behaviours/text-values.feature: *

// TestUnitBehaviours runs every scenario of the corpus. No unit exemption exists, so the expected count is the whole
// corpus: a scenario that gained the filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, behaviourSuite{
		dir:         "../../../../specs/libs/go-retriever-contract/behaviours",
		features:    nil,
		filteredTag: "@unit-exempt",
		concurrency: runtime.GOMAXPROCS(0),
		output:      nil,
		scenario:    func(steps *binder) { newWorld().register(steps) },
	})
}
