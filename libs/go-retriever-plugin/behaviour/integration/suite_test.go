//go:build integration

package integration_test

import (
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against real child processes and real
// files. A feature file with no integration exemption is named whole. The others have their non-exempt scenarios named
// one by one, because a `*` would also cover the exempt ones (B06).
//
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: The plugin process receives exactly its own credential variable and nothing of the caller
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: A source with an identity passes its identity variable as well as its credential variable
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: A source with no identity passes only its credential variable
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: The host reads the source credential for each call
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: A missing credential or a bad identity fails the call before any process starts
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: One call sends one request and reads one reply, passes the error output through, and removes the private folder
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A reply that breaks the one-object rule is refused with a protocol error
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A reply with an object result passes through
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A reply with a null result is refused by the gateway as a missing object
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A frame over 1 MiB fails the call
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: The error output of a plugin is kept to its first 64 KiB however it is chunked
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A plugin that never answers is killed at the time limit and the call fails with exit status 124
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A cancelled caller ends the plugin and the call fails with the caller's own error
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: A protocol failure from the exchange passes through unchanged, and any other failure maps onto the fixed rules
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: A read or write sends its operation and bound arguments in the request and maps the reply fields in name order
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: A failure of the plugin call reaches the caller unchanged from every gateway method
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: A timeout of the plugin call surfaces through the gateway with exit status 124
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: A source with an identity resolves its address and passes both variables to the plugin
// @scenario specs/libs/go-retriever-plugin/behaviours/pinning-and-start.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/real-process.feature: *

// TestIntegrationBehaviours runs the scenarios one at a time.
//
//nolint:paralleltest // it runs freshly written plugin copies, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationBehaviours(t *testing.T) {
	runSuite(t, "@integration-exempt", "@integration-exempt")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-plugin/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-plugin-integration",
		FeatureDir:  featureDir,
		FilteredTag: filtered,
		ExcusedTag:  excused,
		Concurrency: 1,
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{t: t}
			scene.register(bind)
			bind.Teardown(scene.restore)
		},
	})
}
