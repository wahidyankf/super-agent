//go:build integration

package integration_test

import (
	"runtime"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The integration level runs every scenario that is not exempt at this level, against real loopback TLS and real files.
// Each feature file here has exempt scenarios, so the others are named one by one, because a `*` would also cover the
// exempt ones (B06).
//
// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: A corpus whose every step is defined passes
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: A config file supplies the account and the token in place of the flags
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: A config file that cannot be read or parsed is refused with its error
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: The record file holds one JSON line for each request and never the token
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: The command writes the certificate, then announces its address
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub-command.feature: A clean run exits 0, and a failed run prints its error and exits 1
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: The stub certificate covers the catalog hosts and loopback for a year
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A hang fault times the client out at once, a drop fault closes it
// @scenario specs/libs/go-retriever-testkit/behaviours/jira-stub.feature: A drop fault closes the connection with no reply
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: The command writes the certificate and then prints its listening address
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: A failure after start stops the stub and prints to standard error
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: A clean run exits with status 0
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: The stub listens on the loopback and certifies the catalog hosts
// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub.feature: A client made from the stub trusts the stub only
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: The command announces its loopback address after it writes the certificate
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: The command stops answering when its context ends
// @scenario specs/libs/go-retriever-testkit/behaviours/outline-stub-command.feature: A documents file that is not JSON is refused with its parse error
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
