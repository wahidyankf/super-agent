package unit_test

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// openCorpus has one plain scenario and an outline of two rows.
const openCorpus = `Feature: lamps

  Scenario: one lamp
    Given a dark room
    Then the room is dark

  Scenario Outline: many lamps
    Given a dark room
    When <count> lamps are lit
    Then the room is lit

    Examples:
      | count |
      | 1     |
      | 2     |
`

// taggedCorpus adds one tagged scenario to openCorpus.
const taggedCorpus = openCorpus + `
  @away
  Scenario: a lamp that is away
    Given a dark room
    Then the room is dark
`

// room is the world of one scenario of a lamp corpus.
type room struct{ lamps int }

func (r *room) register(b *bddsuite.Binder) {
	b.Given(`^a dark room$`, func() { r.lamps = 0 })
	b.When(`^(\d+) lamps are lit$`, func(count int) { r.lamps = count })
	b.Then(`^the room is dark$`, func() error { return r.holds(r.lamps == 0) })
	b.Then(`^the room is lit$`, func() error { return r.holds(r.lamps > 0) })
}

func (*room) holds(ok bool) error {
	if !ok {
		return errors.New("the room is not as the step says")
	}
	return nil
}

// lampSuite returns a suite over the corpus, read from a tree in memory.
func lampSuite(corpus string) bddsuite.Suite {
	return bddsuite.Suite{
		Name:        "lamps",
		FeatureDir:  "behaviours",
		Features:    fstest.MapFS{"behaviours/lamps.feature": {Data: []byte(corpus)}},
		FilteredTag: "",
		ExcusedTag:  "",
		Concurrency: 2,
		Output:      io.Discard,
		Scenario:    func(b *bddsuite.Binder) { (&room{}).register(b) },
	}
}

// runnerState is the suite under test, what it built and tore down, and what its run reported.
type runnerState struct {
	suite       bddsuite.Suite
	declared    int
	built, torn atomic.Int64
	passed      bool
	err         error
}

// registerRunnerSteps binds the steps of the behaviour suite runner.
func (w *world) registerRunnerSteps(bind *bddsuite.Binder) {
	bind.Given(`^a directory with a plain scenario and an outline of two rows$`, w.aCorpusOfThreeScenarios)
	bind.Given(`^a suite with "([^"]*)"$`, w.aSuiteWithTheFault)
	bind.Given(`^a corpus with one scenario that carries the excused tag$`, w.aCorpusWithAnExcusedScenario)
	bind.Given(`^a suite of (\d+) scenarios that counts its worlds and teardowns$`, w.aSuiteThatCounts)
	bind.When(`^the suite runs with a definition for every step$`, w.theSuiteRunsAsASubtest)
	bind.When(`^the suite is checked$`, w.theSuiteIsChecked)
	bind.When(`^the suite runs with that tag filtered and excused$`, w.theSuiteRunsWithTheTagExcused)
	bind.When(`^the suite runs$`, w.theSuiteIsChecked)
	bind.Then(`^the run passes after (\d+) scenarios$`, w.theRunPassesAfter)
	bind.Then(`^the check reports "([^"]*)"$`, w.theCheckReports)
	bind.Then(`^the run passes and the tagged scenario did not run$`, w.theTaggedScenarioDidNotRun)
	bind.Then(`^(\d+) worlds are built and (\d+) are torn down$`, w.worldsAreBuiltAndTornDown)
}

// countingSuite makes the suite under test build a lamp world that counts itself for each scenario.
func (w *world) countingSuite(corpus string) {
	w.runner.suite = lampSuite(corpus)
	w.runner.suite.Scenario = func(b *bddsuite.Binder) {
		w.runner.built.Add(1)
		(&room{}).register(b)
	}
}

func (w *world) aCorpusOfThreeScenarios() { w.countingSuite(openCorpus) }

func (w *world) aCorpusWithAnExcusedScenario() { w.countingSuite(taggedCorpus) }

func (w *world) aSuiteThatCounts(scenarios int) {
	w.countingSuite(taggedCorpus)
	counted := w.runner.suite.Scenario
	w.runner.suite.Scenario = func(b *bddsuite.Binder) {
		counted(b)
		b.Teardown(func() error {
			w.runner.torn.Add(1)
			return nil
		})
	}
	w.runner.declared = scenarios
}

// suiteFaults returns how each fault of the corpus breaks a green suite.
func suiteFaults() map[string]func(*bddsuite.Suite) {
	return map[string]func(*bddsuite.Suite){
		"a step that no definition matches": func(s *bddsuite.Suite) {
			*s = lampSuite(taggedCorpus + "\n  Scenario: unknown\n    Given a bright room\n")
		},
		"a step that returns an error": func(s *bddsuite.Suite) {
			*s = lampSuite(taggedCorpus + "\n  Scenario: wrong\n    Given a dark room\n    Then the room is lit\n")
		},
		"a teardown that returns an error": func(s *bddsuite.Suite) {
			s.Scenario = func(b *bddsuite.Binder) {
				(&room{}).register(b)
				b.Teardown(func() error { return errors.New("the teardown failed") })
			}
		},
		"a tag that leaves out an expected case": func(s *bddsuite.Suite) { s.FilteredTag = "@away" },
		"a step definition that matches no step": func(s *bddsuite.Suite) {
			s.Scenario = func(b *bddsuite.Binder) {
				(&room{}).register(b)
				b.When(`^the sun rises$`, func() {})
			}
		},
		"a feature directory that does not exist": func(s *bddsuite.Suite) { s.FeatureDir = "nowhere" },
	}
}

func (w *world) aSuiteWithTheFault(fault string) error {
	inject, known := suiteFaults()[fault]
	if !known {
		return fmt.Errorf("no suite fault is called %q", fault)
	}
	w.runner.suite = lampSuite(taggedCorpus)
	inject(&w.runner.suite)
	return nil
}

func (w *world) theSuiteRunsAsASubtest() {
	w.runner.passed = w.t.Run("A corpus whose every step is defined passes: the lamp suite", func(t *testing.T) { bddsuite.Run(t, w.runner.suite) })
}

func (w *world) theSuiteIsChecked() { w.runner.err = bddsuite.Check(w.runner.suite) }

func (w *world) theSuiteRunsWithTheTagExcused() {
	w.runner.suite.FilteredTag, w.runner.suite.ExcusedTag = "@away", "@away"
	w.theSuiteIsChecked()
}

func (w *world) theRunPassesAfter(scenarios int) error {
	if !w.runner.passed {
		return errors.New("the run failed")
	}
	if got := w.runner.built.Load(); got != int64(scenarios) {
		return fmt.Errorf("%d scenarios ran, want %d", got, scenarios)
	}
	return nil
}

func (w *world) theCheckReports(failure string) error {
	want, known := map[string]error{
		"a failed suite":       bddsuite.ErrSuiteFailed,
		"a wrong count":        bddsuite.ErrScenarioCount,
		"an unused step":       bddsuite.ErrUnusedStep,
		"an unreadable corpus": bddsuite.ErrCorpus,
	}[failure]
	if !known {
		return fmt.Errorf("no failure of a check is called %q", failure)
	}
	if !errors.Is(w.runner.err, want) {
		return fmt.Errorf("the check reported %s, want %q", errorText(w.runner.err), want.Error())
	}
	return nil
}

func (w *world) theTaggedScenarioDidNotRun() error {
	if w.runner.err != nil {
		return fmt.Errorf("the run failed: %w", w.runner.err)
	}
	if got := w.runner.built.Load(); got != 3 {
		return fmt.Errorf("%d scenarios ran, want 3", got)
	}
	return nil
}

func (w *world) worldsAreBuiltAndTornDown(built, torn int) error {
	if w.runner.err != nil {
		return fmt.Errorf("the run failed: %w", w.runner.err)
	}
	if w.runner.declared != built {
		return fmt.Errorf("the suite was set up with %d scenarios, not %d", w.runner.declared, built)
	}
	if gotBuilt, gotTorn := w.runner.built.Load(), w.runner.torn.Load(); gotBuilt != int64(built) || gotTorn != int64(torn) {
		return fmt.Errorf("built %d worlds and tore down %d, want %d and %d", gotBuilt, gotTorn, built, torn)
	}
	return nil
}
