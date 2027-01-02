// Package bddsuite runs one behaviour suite, one level of one module, with godog. It holds the strictness every suite
// of the repository shares: an undefined, pending, or ambiguous step fails the run, godog must run exactly the
// scenarios the corpus holds, a corpus with no scenario to run fails, and every step definition must match a step. A
// suite test names its feature files in "@scenario" comments, fills a Suite, and calls Run.
package bddsuite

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

// The rules a run can break. Each error of Check wraps one of them.
var (
	// ErrCorpus reports a feature directory that cannot be read or parsed.
	ErrCorpus = errors.New("parse the behaviour corpus")
	// ErrNoScenario reports a run that has no scenario to run. A suite that executes nothing proves nothing.
	ErrNoScenario = errors.New("the corpus holds no scenario to run")
	// ErrSuiteFailed reports a scenario that failed: a step or a teardown returned an error, or a step was undefined,
	// pending, or ambiguous.
	ErrSuiteFailed = errors.New("the behaviour suite failed")
	// ErrScenarioCount reports that godog did not run exactly the scenarios that are expected.
	ErrScenarioCount = errors.New("the run and the corpus differ in scenarios")
	// ErrUnusedStep reports a step definition that matched no step of the run.
	ErrUnusedStep = errors.New("step definitions match no step of the corpus")
)

// Suite describes one behaviour suite.
type Suite struct {
	// Name is the suite name that godog and the run's messages use.
	Name string
	// FeatureDir holds the feature files.
	FeatureDir string
	// Features is the file system that FeatureDir is read from. Nil reads the host's disk, relative to the package
	// under test; a unit test of this package passes a tree in memory.
	Features fs.FS
	// FilteredTag names the scenarios that are not run. Empty runs every scenario.
	FilteredTag string
	// ExcusedTag names the scenarios that the expected count leaves out. Empty expects the whole corpus, so a
	// scenario that FilteredTag leaves out then fails the run.
	ExcusedTag string
	// Concurrency is how many scenarios run at once. Below one means one.
	Concurrency int
	// Output is where godog writes its report. Nil writes to the standard output.
	Output io.Writer
	// Scenario is called once for each scenario. It builds a fresh world and registers its steps on the binder.
	Scenario func(*Binder)
}

// Binder registers the step definitions and the teardown of one scenario. Run makes it.
type Binder struct {
	ctx   *godog.ScenarioContext
	exprs []string
}

// Given defines a step that matches a Given sentence, and an And or But sentence that follows one.
func (b *Binder) Given(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Given(expr, step)
}

// When defines a step that matches a When sentence, and an And or But sentence that follows one.
func (b *Binder) When(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.When(expr, step)
}

// Then defines a step that matches a Then sentence, and an And or But sentence that follows one.
func (b *Binder) Then(expr string, step any) {
	b.exprs = append(b.exprs, expr)
	b.ctx.Then(expr, step)
}

// Teardown runs undo after the scenario, whether it passed or not. An error fails the run.
func (b *Binder) Teardown(undo func() error) {
	b.ctx.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		return ctx, undo()
	})
}

// Run runs each scenario as a subtest of t, and fails t when the run breaks a rule: see Check. It logs how many
// scenarios ran.
func Run(t *testing.T, suite Suite) {
	t.Helper()
	got, err := execute(suite, runOptions{testingT: t})
	conclude(t, suite, got, err)
}

// Check runs the suite outside any test and returns the first rule that the run breaks: a corpus with no scenario to
// run (ErrNoScenario), a scenario that fails or has an undefined step (ErrSuiteFailed), a run that differs from the
// corpus (ErrScenarioCount), or a step definition that matched no step (ErrUnusedStep). A suite test calls Run; Check
// serves a test of a run that must fail.
func Check(suite Suite) error {
	_, err := execute(suite, runOptions{testingT: nil})
	return err
}

// runOptions holds the test that the scenarios of a run are subtests of. It is nil when the run has no test.
type runOptions struct{ testingT *testing.T }

// result is the scenario count of one run: those godog started, and those the corpus holds.
type result struct{ executed, expected int }

// reporter is the part of testing.TB that reports the outcome of a run.
type reporter interface {
	Helper()
	Logf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// conclude logs the counts of a run and fails its test when the run has an error.
func conclude(t reporter, suite Suite, got result, err error) {
	t.Helper()
	t.Logf("the %s suite executed %d scenarios; the corpus holds %d without %q",
		suite.Name, got.executed, got.expected, suite.ExcusedTag)
	if err != nil {
		t.Fatalf("the %s suite: %v", suite.Name, err)
	}
}

// execute runs the suite and returns the first rule that the run breaks. A corpus with no scenario to run breaks a
// rule before godog starts.
func execute(suite Suite, opts runOptions) (result, error) {
	expected, err := corpusCount(suite)
	if err != nil {
		return result{executed: 0, expected: 0}, err
	}
	if expected == 0 {
		return result{executed: 0, expected: 0}, fmt.Errorf("%w: %s holds none without %q",
			ErrNoScenario, suite.FeatureDir, suite.ExcusedTag)
	}
	seen := &tally{mu: sync.Mutex{}, scenarios: 0, texts: map[string]bool{}, exprs: map[string]bool{}}
	tags := ""
	if suite.FilteredTag != "" {
		tags = "~" + suite.FilteredTag
	}
	status := godog.TestSuite{
		Name:                suite.Name,
		ScenarioInitializer: seen.initializer(suite.Scenario),
		Options: &godog.Options{
			Format:      "pretty",
			Paths:       []string{suite.FeatureDir},
			FS:          suite.Features,
			Tags:        tags,
			Strict:      true,
			TestingT:    opts.testingT,
			Output:      suite.Output,
			Concurrency: suite.Concurrency,
			NoColors:    true,
		},
	}.Run()
	got := result{executed: seen.count(), expected: expected}
	if status != 0 {
		return got, fmt.Errorf("%w with status %d", ErrSuiteFailed, status)
	}
	if got.executed != got.expected {
		return got, fmt.Errorf("%w: executed %d, and the corpus holds %d without %q",
			ErrScenarioCount, got.executed, got.expected, suite.ExcusedTag)
	}
	if unused := seen.unused(); len(unused) > 0 {
		return got, fmt.Errorf("%w: %q", ErrUnusedStep, unused)
	}
	return got, nil
}

// corpusCount returns how many scenarios the corpus holds that do not carry the excused tag. A scenario outline counts
// once for each of its Examples rows, because godog runs each row as its own scenario.
func corpusCount(suite Suite) (int, error) {
	features, err := godog.TestSuite{
		Options: &godog.Options{Paths: []string{suite.FeatureDir}, FS: suite.Features, Strict: true},
	}.RetrieveFeatures()
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrCorpus, err)
	}
	count := 0
	for _, feature := range features {
		for _, pickle := range feature.Pickles {
			carries := false
			for _, tag := range pickle.Tags {
				carries = carries || tag.Name == suite.ExcusedTag
			}
			if !carries {
				count++
			}
		}
	}
	return count, nil
}

// tally is what one run of the suite did: the scenarios it started, the step texts it ran, and the expressions it
// registered. Scenarios may run at once, so a lock guards it.
type tally struct {
	mu        sync.Mutex
	scenarios int
	texts     map[string]bool
	exprs     map[string]bool
}

// initializer builds the world of each scenario through scenario, and records what the scenario registers and runs.
func (y *tally) initializer(scenario func(*Binder)) func(*godog.ScenarioContext) {
	return func(ctx *godog.ScenarioContext) {
		binder := &Binder{ctx: ctx, exprs: nil}
		scenario(binder)
		y.bound(binder.exprs)
		ctx.Before(func(bctx context.Context, _ *godog.Scenario) (context.Context, error) {
			y.started()
			return bctx, nil
		})
		ctx.StepContext().Before(func(sctx context.Context, step *godog.Step) (context.Context, error) {
			y.ran(step.Text)
			return sctx, nil
		})
	}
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

func (y *tally) count() int {
	y.mu.Lock()
	defer y.mu.Unlock()
	return y.scenarios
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
