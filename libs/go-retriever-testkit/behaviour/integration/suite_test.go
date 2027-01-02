//go:build integration

package integration_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against real loopback TLS, real files, and
// the built stub commands. A feature file with no exempt scenario is named whole. The others name their scenarios one by
// one, because a `*` would also cover the exempt ones (B06).
//
// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: The stub certificate covers the catalog hosts and loopback for a year
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A call with a wrong account or token, or no Basic header, is refused
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A path the stub does not offer is answered with HTTP 404
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A JQL search returns the page size asked for and the project of the clause
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A JQL search answers the page that its next page token names
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A JQL search with an unknown next page token answers the first page
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A JQL search reads only a JSON object body within its size cap
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: The comments list pages from startAt and falls back on a bad value
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: An issue answers each field it holds
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: An issue whose description is not JSON is sent as it is
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A comment whose body is not JSON fails the reply with HTTP 500
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A hang fault times the client out at once, a drop fault closes it
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A drop fault closes the connection with no reply
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A fault set for the next matching call answers that call only
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A cookie set on the stub is sent on every reply until it is cleared
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: The request record keeps transport facts, never the header value
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: The stub listens on the loopback and certifies the catalog hosts
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A filter method answers the lookup table of its kind from the dataset
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A wrong Bearer key is refused with HTTP 401 and its digest is recorded
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A missing or non-Bearer header is refused when any key is accepted
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A non-empty Bearer key of any value is accepted in any-key mode
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A call that names an argument the stub never accepts is refused
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A create, an update, and an add-case call write to the dataset
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: An update of a case with no case ID is refused
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A sort-key call with no plan is refused
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A fault set for every call answers with its failure until it is cleared
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A fault set for the next call answers that call only
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A method fault takes precedence over a persistent fault
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A method error answers inside HTTP 200 with a JSON-RPC error object
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A text with HTML characters is escaped unless the stub is set to raw text
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: The request record holds each request and the peak in flight
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A request to a host with its own dataset is served from that dataset
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A client made from the stub trusts the stub only
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: *
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The collections list answers one page and names the next page
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The collections info method answers one collection or not found
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The collections documents method nests each child under its parent
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The documents info method answers the shape the header asks for
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The documents export method answers one document's Markdown or 404
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The documents list method answers one page and names the next
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The documents search method finds a term in a title or body
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The documents search titles method ignores words found only in bodies
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: Only a POST reaches a replay and any other verb is refused
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: A method the stub does not offer gets the endpoint not found message
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: A set reply answers with its status and body
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: A fault for one method answers only calls of that method
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub.feature: The CA file of the stub is written with owner-only access

// TestIntegrationBehaviours runs every scenario that does not carry the integration exemption.
func TestIntegrationBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@integration-exempt", "@integration-exempt")
}

// featureDir holds the behaviour corpus of the library, relative to this package.
const featureDir = "../../../../specs/libs/go-retriever-testkit/behaviours"

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	bddsuite.Run(t, bddsuite.Suite{
		Name:        "go-retriever-testkit-integration",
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
