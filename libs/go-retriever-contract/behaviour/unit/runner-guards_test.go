package unit_test

import (
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

// lampCorpus has one plain scenario and an outline of two rows, so it runs three scenarios.
const lampCorpus = `Feature: lamps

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

// awayCorpus adds one tagged scenario to lampCorpus.
const awayCorpus = lampCorpus + `
  @away
  Scenario: a lamp that is away
    Given a dark room
    Then the room is dark
`

// room is the world of one scenario of a lamp corpus. A room is entered once, so a world that two scenarios shared
// would refuse the second one.
type room struct {
	entered bool
	lamps   int
}

func (r *room) register(steps *binder) {
	steps.Given(`^a dark room$`, r.enter)
	steps.When(`^(\d+) lamps are lit$`, func(count int) { r.lamps = count })
	steps.Then(`^the room is dark$`, func() error { return r.holds(r.lamps == 0) })
	steps.Then(`^the room is lit$`, func() error { return r.holds(r.lamps > 0) })
}

func (r *room) enter() error {
	if r.entered {
		return errors.New("another scenario already used this world")
	}
	r.entered = true
	return nil
}

func (*room) holds(ok bool) error {
	if !ok {
		return errors.New("the room is not as the step says")
	}
	return nil
}

// lampSuite returns a suite over the corpus, read from a tree in memory.
func lampSuite(corpus string, extra func(*binder)) behaviourSuite {
	return behaviourSuite{
		dir:         "behaviours",
		features:    fstest.MapFS{"behaviours/lamps.feature": {Data: []byte(corpus)}},
		filteredTag: "@away",
		concurrency: 2,
		output:      io.Discard,
		scenario: func(steps *binder) {
			(&room{entered: false, lamps: 0}).register(steps)
			if extra != nil {
				extra(steps)
			}
		},
	}
}

// TestRunnerAcceptsAFullRunWithAFreshWorldForEachScenario is the green case of every guard below.
func TestRunnerAcceptsAFullRunWithAFreshWorldForEachScenario(t *testing.T) {
	t.Parallel()

	var worlds atomic.Int64
	suite := lampSuite(lampCorpus, func(*binder) { worlds.Add(1) })
	if err := checkSuite(suite); err != nil {
		t.Fatalf("run error = %v, want nil", err)
	}
	if got := worlds.Load(); got != 3 {
		t.Errorf("built %d worlds, want one for each of the 3 scenarios", got)
	}
}

// TestRunnerRefusesARunThatBreaksARule runs one broken suite for each rule.
func TestRunnerRefusesARunThatBreaksARule(t *testing.T) {
	t.Parallel()

	const dark = "Feature: lamps\n\n  Scenario: one lamp\n    Given a dark room\n    Then "
	cases := map[string]struct {
		corpus string
		extra  func(*binder)
		want   error
	}{
		"an undefined step": {corpus: dark + "the lamp sings\n", extra: nil, want: errSuiteFailed},
		"an ambiguous step": {
			corpus: dark + "the room is dark\n",
			extra:  func(steps *binder) { steps.Then(`^the room is (dark)$`, func(string) {}) },
			want:   errSuiteFailed,
		},
		"a failing step": {corpus: dark + "the room is lit\n", extra: nil, want: errSuiteFailed},
		"a step definition that matches no step": {
			corpus: lampCorpus,
			extra:  func(steps *binder) { steps.Then(`^the lamp is broken$`, func() {}) },
			want:   errUnusedStep,
		},
		"a scenario that godog leaves out": {corpus: awayCorpus, extra: nil, want: errScenarioCount},
		"a corpus with no scenario":        {corpus: "Feature: lamps\n", extra: nil, want: errNoScenario},
		"a corpus that does not parse":     {corpus: "not a feature\n", extra: nil, want: errCorpus},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := checkSuite(lampSuite(testCase.corpus, testCase.extra)); !errors.Is(err, testCase.want) {
				t.Errorf("run error = %v, want %v", err, testCase.want)
			}
		})
	}
}
