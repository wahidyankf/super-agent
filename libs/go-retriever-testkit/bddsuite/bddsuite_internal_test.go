package bddsuite

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

// sums is a small green corpus: one plain scenario, one scenario with an exemption tag, and an outline of two rows.
const sums = `Feature: sums

  Scenario: one sum
    Given the number 1
    When 1 is added
    Then the total is 2

  @exempt
  Scenario: an exempt sum
    Given the number 5
    When 5 is added
    Then the total is 10

  Scenario Outline: rows of sums
    Given the number <start>
    When <more> is added
    Then the total is <total>

    Examples:
      | start | more | total |
      | 1     | 2    | 3     |
      | 2     | 2    | 4     |
`

// adder is the world of one scenario of the corpus.
type adder struct{ total int }

func (a *adder) register(b *Binder) {
	b.Given(`^the number (\d+)$`, func(n int) { a.total = n })
	b.When(`^(\d+) is added$`, func(n int) { a.total += n })
	b.Then(`^the total is (\d+)$`, func(want int) error {
		if a.total != want {
			return fmt.Errorf("the total is %d, not %d", a.total, want)
		}
		return nil
	})
}

// sumSuite returns a suite over the sums corpus, held in memory.
func sumSuite() Suite {
	return Suite{
		Name:        "fixture",
		FeatureDir:  "behaviours",
		Features:    fstest.MapFS{"behaviours/sums.feature": {Data: []byte(sums)}},
		Concurrency: 2,
		Output:      io.Discard,
		Scenario:    func(b *Binder) { (&adder{}).register(b) },
	}
}

// quietly runs the suite outside any test, so a run that must fail does not fail this one.
func quietly(suite Suite) (result, error) {
	return execute(suite, runOptions{testingT: nil})
}

func TestExecuteCountsEveryScenarioAndEveryExamplesRow(t *testing.T) {
	t.Parallel()
	got, err := quietly(sumSuite())
	if err != nil {
		t.Fatalf("a green corpus failed: %v", err)
	}
	if want := (result{executed: 4, expected: 4}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestExecuteSaysWhyARunBreaksARule(t *testing.T) {
	t.Parallel()
	unused := sumSuite()
	unused.Scenario = func(b *Binder) {
		(&adder{}).register(b)
		b.Then(`^nothing says this$`, func() {})
	}
	filtered := sumSuite()
	filtered.FilteredTag = "@exempt"
	missing := sumSuite()
	missing.FeatureDir = "nowhere"
	cases := []struct {
		name  string
		suite Suite
		want  error
		says  string
	}{
		{"on fewer scenarios than the corpus holds", filtered, ErrScenarioCount, "executed 3, and the corpus holds 4"},
		{"on a step definition that matches no step", unused, ErrUnusedStep, "nothing says this"},
		{"on a corpus it cannot read", missing, ErrCorpus, "nowhere"},
	}
	for _, broken := range cases {
		t.Run(broken.name, func(t *testing.T) {
			t.Parallel()
			_, err := quietly(broken.suite)
			if !errors.Is(err, broken.want) {
				t.Fatalf("got error %v, want %v", err, broken.want)
			}
			if !strings.Contains(err.Error(), broken.says) {
				t.Fatalf("the error %q does not say %q", err, broken.says)
			}
		})
	}
}

// TestExecuteRefusesARunWithNoScenario holds that a suite which executes nothing fails: a vacuous pass is a skipped
// test.
func TestExecuteRefusesARunWithNoScenario(t *testing.T) {
	t.Parallel()
	const exempt = "Feature: sums\n\n  @exempt\n  Scenario: an exempt sum\n    Given the number 5\n"
	cases := []struct {
		name    string
		corpus  fstest.MapFS
		filter  string
		excused string
	}{
		{
			name:    "on a directory that holds no feature file",
			corpus:  fstest.MapFS{"behaviours/README.md": {Data: []byte("# Nothing\n")}},
			filter:  "",
			excused: "",
		},
		{
			name:    "on a feature file that holds no scenario",
			corpus:  fstest.MapFS{"behaviours/empty.feature": {Data: []byte("Feature: nothing\n")}},
			filter:  "",
			excused: "",
		},
		{
			name:    "on a corpus whose every scenario is excused",
			corpus:  fstest.MapFS{"behaviours/sums.feature": {Data: []byte(exempt)}},
			filter:  "@exempt",
			excused: "@exempt",
		},
	}
	for _, empty := range cases {
		t.Run(empty.name, func(t *testing.T) {
			t.Parallel()
			suite := sumSuite()
			suite.Features, suite.FilteredTag, suite.ExcusedTag = empty.corpus, empty.filter, empty.excused
			got, err := quietly(suite)
			if !errors.Is(err, ErrNoScenario) {
				t.Fatalf("got error %v after %d scenarios, want %v", err, got.executed, ErrNoScenario)
			}
			if check := Check(suite); !errors.Is(check, ErrNoScenario) {
				t.Fatalf("the check reported %v, want %v", check, ErrNoScenario)
			}
		})
	}
}

// recorder is a reporter that keeps what a run would tell its test.
type recorder struct{ logs, fatals []string }

func (*recorder) Helper() {}

func (r *recorder) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatalf(format string, args ...any) {
	r.fatals = append(r.fatals, fmt.Sprintf(format, args...))
}

func TestConclude(t *testing.T) {
	t.Parallel()
	suite := Suite{Name: "fixture", ExcusedTag: "@exempt"}
	const counts = `the fixture suite executed 3 scenarios; the corpus holds 4 without "@exempt"`
	t.Run("logs the counts of a green run", func(t *testing.T) {
		t.Parallel()
		got := &recorder{}
		conclude(got, suite, result{executed: 3, expected: 4}, nil)
		if len(got.logs) != 1 || got.logs[0] != counts || len(got.fatals) != 0 {
			t.Fatalf("logged %q and failed with %q", got.logs, got.fatals)
		}
	})
	t.Run("fails the test of a run with an error", func(t *testing.T) {
		t.Parallel()
		got := &recorder{}
		conclude(got, suite, result{executed: 3, expected: 4}, ErrScenarioCount)
		if len(got.fatals) != 1 || !strings.Contains(got.fatals[0], ErrScenarioCount.Error()) {
			t.Fatalf("failed with %q", got.fatals)
		}
	})
}
