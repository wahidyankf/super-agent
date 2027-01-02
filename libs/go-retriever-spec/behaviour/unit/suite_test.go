package unit_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The unit level runs every feature file in full, with each document held in memory, so each file's scenarios are
// covered at this level.
//
// @scenario specs/libs/go-retriever-spec/behaviours/access-and-post-reads.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/bundled-specs.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/configuration.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/document-layouts.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/document-reading.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/fallbacks.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/hand-built-models.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/key-echo.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/pagination.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/parameters-and-keys.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/record-fields.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/refusals-and-findings.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/response-shapes.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/review-text.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/schema-shape.feature: *
// @scenario specs/libs/go-retriever-spec/behaviours/semantic-rules.feature: *

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-spec/behaviours"

// TestUnitBehaviours runs every scenario of the corpus against the exported API, with a fresh world for each one. No
// unit exemption exists, so the expected count is the whole corpus: a scenario that gained the filtered tag fails the
// run. It also fails on a step definition that no scenario uses.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-spec-unit",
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
