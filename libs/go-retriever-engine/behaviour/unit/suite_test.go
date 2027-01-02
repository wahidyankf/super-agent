package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-engine/behaviours/construction-and-gateway.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/converters-adf.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/converters-text-and-time.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/documents-and-built-ids.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/errors-and-exit-status.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/fallbacks-and-shapes.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/loopback-connections.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/merges-and-trees.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/paging.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/post-reads-and-query-keys.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/reads-and-fields.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/replay-stub.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/reply-safeguards-and-echo.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/request-safeguards.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/timing-and-retries.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/write-lookups.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/writes-and-outcomes.feature: *

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-engine/behaviours"

// TestUnitBehaviours runs every scenario of the corpus over in-memory doubles, with a fresh world for each scenario. No
// unit exemption exists, so the expected count is the whole corpus: a scenario that gained the filtered tag fails the
// run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-engine-unit",
		FeatureDir:  featureDir,
		FilteredTag: "@unit-exempt",
		ExcusedTag:  "",
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{}
			scene.register(bind)
		},
	})
}
