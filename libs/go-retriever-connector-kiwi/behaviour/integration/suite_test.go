//go:build integration

package integration_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against the Kiwi stub behind a real TLS
// listener of the loopback address. A feature file with no integration exemption is named whole. The others have their
// non-exempt scenarios named one by one, because a `*` would also cover the exempt ones (B06). Every scenario of
// documents-and-text.feature and identifiers.feature is exempt, so neither file is named.
//
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: A method outside the allowed list never reaches the network
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: An argument that Kiwi refuses is refused by the adapter at any depth before the request leaves
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: A value that JSON cannot hold is refused before any request
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: Every request that the adapter sends passes the argument guard
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: An HTTP status of <status> on a <call> call fails with <error>
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: A JSON-RPC error code and its message map to one error each
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: No error text carries the key, even when the reply echoes it
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: A missing key is named by its variable and nothing is sent
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/methods-and-errors.feature: Every failure the adapter returns names Kiwi as its kind
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: The product list returns every product in one request
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: The collection tree of a product lists each plan, then its cases, then its child plans
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A product with no plans has an empty collection tree and no error
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A product that does not exist is named as not found
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A collection tree with more than 200 plans is refused before any case is read
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: Plans whose parent links form a loop are each listed once
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: Two cases with the same sort key are listed in ID order whatever order the server sent them in
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: The document of a plan holds its ID, title, collection, and the cases it lists
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: The document of a case names its status, priority, and category by name
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A document read for a missing <kind> is named as not found
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: The lookup tables of the case documents are read once for the whole gateway
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A reply that names a plan or case ID outside the ID range fails the read as unexpected
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A fault in any reply that a read needs is returned and the read goes no further
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: A reply that is not an object of case IDs to whole numbers fails the read as unexpected
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/reads-and-documents.feature: An unknown field in a row of the reply is ignored and a null where text is expected keeps the zero value
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/test-seam.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/tls-connections.feature: *
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: Every call is one POST to the endpoint with the Bearer key on the request
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A redirect in a reply is read as a refusal and the client makes one request
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A cookie in a reply is never sent back on the next request
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A read that times out is a timed-out read and a write that times out is an unknown outcome
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A read whose reply is over 10 MiB is refused as too large
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A write whose reply is over 10 MiB has an unknown outcome and is not retried
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: Two calls are never in flight at the same time
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: The second request waits the full 100 ms pacing delay after the first
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A rate-limited call with a short Retry-After is sent again after the wait
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A source that keeps answering 429 stops after one request and three retries with the rate-limit error
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A Retry-After longer than 60 seconds is refused without a retry
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A 429 with a missing or unusable Retry-After is not retried
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A write is retried for a 429 reply and for no other status
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A wait that is cancelled before the retry stops the call with that fault
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A body that fails after a status is unreachable for a read
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/transport-and-retries.feature: A TLS handshake that fails sends no request, so a write over it has a known outcome
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Creating a case resolves its names to IDs and sends one create
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Creating a case sends the optional status and text when the caller gives them
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: A create whose name matches <matches> sends no write
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Updating a case sends only the field the caller names
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Updating a case with a status and a priority resolves both names to IDs
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Updating a case that does not exist sends no update
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Adding a case to a plan sends one add that links the plan and the case
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: Adding a case to a plan that does not exist is named as not found
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: A create whose name lookup fails stops before the write is sent
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: An update whose <step> fails stops before the write is sent
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: A create whose reply does not name the new case is an unknown outcome and is not sent again
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: An add-case whose exchange fails is an unknown outcome and is not sent again
// @scenario specs/libs/go-retriever-connector-kiwi/behaviours/writes.feature: A write whose body breaks after Kiwi answered its status is an unknown outcome

// TestIntegrationBehaviours runs the scenarios that reach a connection or a file.
func TestIntegrationBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@integration-exempt", "@integration-exempt")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-connector-kiwi/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-connector-kiwi-integration",
		FeatureDir:  featureDir,
		FilteredTag: filtered,
		ExcusedTag:  excused,
		Concurrency: runtime.GOMAXPROCS(0),
		Scenario: func(bind *bddsuite.Binder) {
			scene := &world{}
			scene.register(bind)
			bind.Teardown(scene.close)
		},
	})
}
