package unit_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/cucumber/godog"
)

// The rules a run can break. Each error of checkSuite wraps one of them.
var (
	errCorpus        = errors.New("parse the behaviour corpus")
	errNoScenario    = errors.New("the corpus holds no scenario to run")
	errSuiteFailed   = errors.New("the behaviour suite failed")
	errScenarioCount = errors.New("the run and the corpus differ in scenarios")
	errUnusedStep    = errors.New("step definitions match no step of the corpus")
)

// behaviourSuite describes one run of a corpus.
type behaviourSuite struct {
	// dir holds the feature files.
	dir string
	// features is the file system that dir is read from. Nil reads the disk, relative to this package.
	features fs.FS
	// filteredTag names the scenarios that godog leaves out. The expected count still holds them.
	filteredTag string
	// concurrency is how many scenarios run at once.
	concurrency int
	// output is where godog writes its report. Nil writes to the standard output.
	output io.Writer
	// scenario is called once for each scenario. It builds a fresh world and registers its steps.
	scenario func(*binder)
}

// binder registers the step definitions of one scenario.
type binder struct {
	ctx   *godog.ScenarioContext
	exprs []string
}

// Given defines a step that matches a Given sentence, and an And sentence that follows one.
func (b *binder) Given(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Given(expr, step)
}

// When defines a step that matches a When sentence.
func (b *binder) When(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.When(expr, step)
}

// Then defines a step that matches a Then sentence, and an And sentence that follows one.
func (b *binder) Then(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Then(expr, step)
}

// runSuite runs each scenario as a subtest of t, and fails t when the run breaks a rule.
func runSuite(t *testing.T, suite behaviourSuite) {
	t.Helper()
	if err := execute(suite, runOptions{testingT: t}); err != nil {
		t.Fatalf("the behaviour suite of %s: %v", suite.dir, err)
	}
}

// checkSuite runs the suite outside any test and returns the first rule that the run breaks. It serves the tests of a
// run that must fail.
func checkSuite(suite behaviourSuite) error {
	return execute(suite, runOptions{testingT: nil})
}

// runOptions holds the test that the scenarios of a run are subtests of. It is nil when the run has no test.
type runOptions struct{ testingT *testing.T }

// execute runs the suite and returns the first rule that the run breaks. A corpus with no scenario breaks a rule
// before godog starts. When the run has a test, each scenario is a subtest of it, and it logs the counts of the run.
func execute(suite behaviourSuite, opts runOptions) error {
	expected, err := corpusCount(suite)
	if err != nil {
		return err
	}
	if expected == 0 {
		return fmt.Errorf("%w: %s", errNoScenario, suite.dir)
	}
	seen := &tally{mu: sync.Mutex{}, scenarios: 0, texts: map[string]bool{}, exprs: map[string]bool{}}
	status := godog.TestSuite{
		Name:                "go-retriever-contract-unit",
		ScenarioInitializer: seen.initializer(suite.scenario),
		Options: &godog.Options{
			Format:      "pretty",
			Paths:       []string{suite.dir},
			FS:          suite.features,
			Tags:        "~" + suite.filteredTag,
			Strict:      true,
			TestingT:    opts.testingT,
			Output:      suite.output,
			Concurrency: suite.concurrency,
			NoColors:    true,
		},
	}.Run()
	if opts.testingT != nil {
		opts.testingT.Logf("godog ran %d scenarios; the corpus holds %d", seen.scenarios, expected)
	}
	if status != 0 {
		return fmt.Errorf("%w with status %d", errSuiteFailed, status)
	}
	if seen.scenarios != expected {
		return fmt.Errorf("%w: ran %d, and the corpus holds %d", errScenarioCount, seen.scenarios, expected)
	}
	if unused := seen.unused(); len(unused) > 0 {
		return fmt.Errorf("%w: %q", errUnusedStep, unused)
	}
	return nil
}

// corpusCount returns how many scenarios the corpus holds. A scenario outline counts once for each of its Examples
// rows, because godog runs each row as its own scenario.
func corpusCount(suite behaviourSuite) (int, error) {
	features, err := godog.TestSuite{
		Options: &godog.Options{Paths: []string{suite.dir}, FS: suite.features, Strict: true},
	}.RetrieveFeatures()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errCorpus, err)
	}
	count := 0
	for _, feature := range features {
		count += len(feature.Pickles)
	}
	return count, nil
}

// tally is what one run did: the scenarios it started, the step texts it ran, and the expressions it registered.
// Scenarios run at once, so a lock guards it until the run ends.
type tally struct {
	mu        sync.Mutex
	scenarios int
	texts     map[string]bool
	exprs     map[string]bool
}

// initializer registers the steps of each scenario through scenario, and records what the scenario registers and runs.
func (y *tally) initializer(scenario func(*binder)) func(*godog.ScenarioContext) {
	return func(ctx *godog.ScenarioContext) {
		steps := &binder{ctx: ctx, exprs: nil}
		scenario(steps)
		y.record(func() {
			for _, expr := range steps.exprs {
				y.exprs[expr] = true
			}
		})
		ctx.Before(func(before context.Context, _ *godog.Scenario) (context.Context, error) {
			y.record(func() { y.scenarios++ })
			return before, nil
		})
		ctx.StepContext().Before(func(before context.Context, step *godog.Step) (context.Context, error) {
			y.record(func() { y.texts[step.Text] = true })
			return before, nil
		})
	}
}

// record changes the tally while no other scenario does.
func (y *tally) record(change func()) {
	y.mu.Lock()
	defer y.mu.Unlock()
	change()
}

// unused returns each registered expression that matched no step of the run, in name order. It reads the tally after
// the run ended.
func (y *tally) unused() []string {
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
