//go:build integration

package integration_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against real loopback servers and real
// sockets. A feature file with no integration exemption is named whole. The others have their non-exempt scenarios named
// one by one, because a `*` would also cover the exempt ones (B06).
//
// @scenario specs/libs/go-retriever-engine/behaviours/loopback-connections.feature: *
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: A host that is an IP address is refused before any lookup or dial, with or without the catalog setting
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: A local name is never connected to, with or without the catalog setting
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: The catalog setting allows a loopback address and still refuses an unspecified or a multicast address
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: An address without a port is refused before the resolver is asked
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: A connection that drops while the reply body is read is reported as unreachable with no key in the text
// @scenario specs/libs/go-retriever-engine/behaviours/network-guard.feature: A loopback address is never dialed without the catalog setting and is dialed with it
// @scenario specs/libs/go-retriever-engine/behaviours/request-safeguards.feature: A redirect in the reply is refused and only one request is sent
// @scenario specs/libs/go-retriever-engine/behaviours/timing-and-retries.feature: A stalled read stops at its time limit with the timeout exit status and sends no second request
// @scenario specs/libs/go-retriever-engine/behaviours/writes-and-outcomes.feature: A failure before the request leaves is a known failure and sends nothing
// @scenario specs/libs/go-retriever-engine/behaviours/writes-and-outcomes.feature: A write whose source answers with a redirect is refused after one request

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-engine/behaviours"

// TestIntegrationBehaviours runs the scenarios at this level with a fresh world for each, which closes its servers when
// the scenario ends.
func TestIntegrationBehaviours(t *testing.T) {
	t.Parallel()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-engine-integration",
		FeatureDir:  featureDir,
		FilteredTag: "@integration-exempt",
		ExcusedTag:  "@integration-exempt",
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{}
			scene.register(bind)
			bind.Teardown(scene.close)
		},
	})
}
