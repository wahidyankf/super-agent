//go:build integration

package integration_test

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/cucumber/godog"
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

// binder registers step definitions and keeps their expressions, so the suite can find one that no step uses.
type binder struct {
	ctx   *godog.ScenarioContext
	exprs []string
}

func (b *binder) given(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Given(expr, step)
}

func (b *binder) when(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.When(expr, step)
}

func (b *binder) then(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Then(expr, step)
}

// tally is what one run of the suite did: the scenarios it started, the step texts it ran, and the expressions it
// registered. Scenarios may run at once, so a lock guards it.
type tally struct {
	mu        sync.Mutex
	scenarios int
	texts     map[string]bool
	exprs     map[string]bool
}

func (y *tally) bound(exprs []string) {
	y.mu.Lock()
	defer y.mu.Unlock()
	for _, expr := range exprs {
		y.exprs[expr] = true
	}
}

func (y *tally) started() {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.scenarios++
}

func (y *tally) ran(text string) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.texts[text] = true
}

// unused returns each registered expression that matched no step of the run, in name order.
func (y *tally) unused() []string {
	y.mu.Lock()
	defer y.mu.Unlock()
	texts := slices.Collect(maps.Keys(y.texts))
	var out []string
	for expr := range y.exprs {
		if !slices.ContainsFunc(texts, regexp.MustCompile(expr).MatchString) {
			out = append(out, expr)
		}
	}
	slices.Sort(out)
	return out
}

// corpusCount returns how many scenarios the corpus holds that do not carry the excluded tag. A scenario outline counts
// once for each of its Examples rows, because godog runs each row as its own scenario.
func corpusCount(t *testing.T, excluded string) int {
	t.Helper()
	features, err := (godog.TestSuite{Options: &godog.Options{Paths: []string{featureDir}, Strict: true}}).RetrieveFeatures()
	if err != nil {
		t.Fatalf("parse the behaviour corpus: %v", err)
	}
	count := 0
	for _, feature := range features {
		for _, pickle := range feature.Pickles {
			carries := false
			for _, tag := range pickle.Tags {
				carries = carries || tag.Name == excluded
			}
			if !carries {
				count++
			}
		}
	}
	return count
}

// runSuite runs the feature files with a fresh world for each scenario, without the scenarios tagged filtered. It then
// checks that godog ran exactly the scenarios that do not carry excused, and that no step definition went unused.
func runSuite(t *testing.T, filtered, excused string) {
	t.Helper()
	expected := corpusCount(t, excused)
	seen := &tally{texts: map[string]bool{}, exprs: map[string]bool{}}
	suite := godog.TestSuite{
		Name: "go-retriever-plugin-integration",
		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			scene := &world{t: t}
			bind := &binder{ctx: ctx}
			scene.register(bind)
			seen.bound(bind.exprs)
			ctx.Before(func(bctx context.Context, _ *godog.Scenario) (context.Context, error) {
				seen.started()
				return bctx, nil
			})
			ctx.StepContext().Before(func(sctx context.Context, step *godog.Step) (context.Context, error) {
				seen.ran(step.Text)
				return sctx, nil
			})
			ctx.After(func(actx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				return actx, scene.restore()
			})
		},
		Options: &godog.Options{
			Format:      "pretty",
			Paths:       []string{featureDir},
			Tags:        "~" + filtered,
			Strict:      true,
			TestingT:    t,
			Concurrency: 1,
			NoColors:    true,
		},
	}
	status := suite.Run()
	t.Logf("the integration level executed %d scenarios; the corpus holds %d without %q", seen.scenarios, expected, excused)
	if status != 0 {
		t.Fatalf("the integration behaviour suite failed with status %d", status)
	}
	if seen.scenarios != expected {
		t.Fatalf("the integration behaviour suite executed %d scenarios; the corpus holds %d without %q", seen.scenarios, expected, excused)
	}
	if unused := seen.unused(); len(unused) > 0 {
		t.Fatalf("these step definitions match no step of the corpus: %q", unused)
	}
}
