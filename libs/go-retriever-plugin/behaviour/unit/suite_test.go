package unit_test

import (
	"context"
	"maps"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/cucumber/godog"
)

// The unit level runs every feature file in full, in memory, so each file's scenarios are covered at this level.
//
// @scenario specs/libs/go-retriever-plugin/behaviours/environment-and-secrets.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/exchange-and-timeouts.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/gateway-mapping.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/pinning-and-start.feature: *
// @scenario specs/libs/go-retriever-plugin/behaviours/real-process.feature: *

// TestUnitBehaviours runs every scenario of the corpus through injected files, clocks, and command seams. No unit
// exemption exists, so the expected count is the whole corpus: a scenario that gained the filtered tag fails the run.
func TestUnitBehaviours(t *testing.T) {
	t.Parallel()
	runSuite(t, "@unit-exempt", "")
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
		Name: "go-retriever-plugin-unit",
		ScenarioInitializer: func(ctx *godog.ScenarioContext) {
			scene := &world{}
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
		},
		Options: &godog.Options{
			Format:      "pretty",
			Paths:       []string{featureDir},
			Tags:        "~" + filtered,
			Strict:      true,
			TestingT:    t,
			Concurrency: runtime.GOMAXPROCS(0),
			NoColors:    true,
		},
	}
	status := suite.Run()
	t.Logf("the unit level executed %d scenarios; the corpus holds %d without %q", seen.scenarios, expected, excused)
	if status != 0 {
		t.Fatalf("the unit behaviour suite failed with status %d", status)
	}
	if seen.scenarios != expected {
		t.Fatalf("the unit behaviour suite executed %d scenarios; the corpus holds %d without %q", seen.scenarios, expected, excused)
	}
	if unused := seen.unused(); len(unused) > 0 {
		t.Fatalf("these step definitions match no step of the corpus: %q", unused)
	}
}
