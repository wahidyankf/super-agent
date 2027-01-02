package unit_test

import (
	"errors"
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

// room is the world of one scenario.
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

// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: A corpus whose every step is defined passes
func TestCorpusWhoseEveryStepIsDefinedPasses(t *testing.T) {
	t.Parallel()

	var worlds atomic.Int64
	suite := lampSuite(openCorpus)
	suite.Scenario = func(b *bddsuite.Binder) {
		worlds.Add(1)
		(&room{}).register(b)
	}
	bddsuite.Run(t, suite)
	if got := worlds.Load(); got != 3 {
		t.Fatalf("%d scenarios ran, want 3", got)
	}
}

// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: A run that breaks a rule of the suite is refused
func TestRunThatBreaksARuleOfTheSuiteIsRefused(t *testing.T) {
	t.Parallel()

	cases := []struct {
		fault  string
		inject func(*bddsuite.Suite)
		want   error
	}{
		{"a step that no definition matches", func(s *bddsuite.Suite) {
			*s = lampSuite(taggedCorpus + "\n  Scenario: unknown\n    Given a bright room\n")
		}, bddsuite.ErrSuiteFailed},
		{"a step that returns an error", func(s *bddsuite.Suite) {
			*s = lampSuite(taggedCorpus + "\n  Scenario: wrong\n    Given a dark room\n    Then the room is lit\n")
		}, bddsuite.ErrSuiteFailed},
		{"a teardown that returns an error", func(s *bddsuite.Suite) {
			s.Scenario = func(b *bddsuite.Binder) {
				(&room{}).register(b)
				b.Teardown(func() error { return errors.New("the teardown failed") })
			}
		}, bddsuite.ErrSuiteFailed},
		{"a tag that leaves out an expected case", func(s *bddsuite.Suite) {
			s.FilteredTag = "@away"
		}, bddsuite.ErrScenarioCount},
		{"a step definition that matches no step", func(s *bddsuite.Suite) {
			s.Scenario = func(b *bddsuite.Binder) {
				(&room{}).register(b)
				b.When(`^the sun rises$`, func() {})
			}
		}, bddsuite.ErrUnusedStep},
		{"a feature directory that does not exist", func(s *bddsuite.Suite) {
			s.FeatureDir = "nowhere"
		}, bddsuite.ErrCorpus},
	}
	for _, broken := range cases {
		t.Run(broken.fault, func(t *testing.T) {
			t.Parallel()

			suite := lampSuite(taggedCorpus)
			broken.inject(&suite)
			if err := bddsuite.Check(suite); !errors.Is(err, broken.want) {
				t.Fatalf("the check reported %v, want %v", err, broken.want)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: A scenario with the excused tag is neither run nor counted
func TestScenarioWithExcusedTagIsNeitherRunNorCounted(t *testing.T) {
	t.Parallel()

	var worlds atomic.Int64
	suite := lampSuite(taggedCorpus)
	suite.FilteredTag, suite.ExcusedTag = "@away", "@away"
	suite.Scenario = func(b *bddsuite.Binder) {
		worlds.Add(1)
		(&room{}).register(b)
	}
	if err := bddsuite.Check(suite); err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	if got := worlds.Load(); got != 3 {
		t.Fatalf("%d scenarios ran, want 3", got)
	}
}

// @scenario specs/libs/go-retriever-testkit/behaviours/behaviour-suite-runner.feature: Each scenario has its own world, which is torn down
func TestEachScenarioHasItsOwnWorldWhichIsTornDown(t *testing.T) {
	t.Parallel()

	var built, torn atomic.Int64
	suite := lampSuite(taggedCorpus)
	suite.Scenario = func(b *bddsuite.Binder) {
		built.Add(1)
		(&room{}).register(b)
		b.Teardown(func() error {
			torn.Add(1)
			return nil
		})
	}
	if err := bddsuite.Check(suite); err != nil {
		t.Fatalf("the run failed: %v", err)
	}
	if built.Load() != 4 || torn.Load() != 4 {
		t.Fatalf("built %d worlds and tore down %d, want 4 of each", built.Load(), torn.Load())
	}
}
