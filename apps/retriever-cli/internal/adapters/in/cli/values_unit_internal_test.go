package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/domain"
)

// flagLeaf returns a leaf with the flags the values tests need: a valued flag, a list flag, a switch, and the
// destructive confirmation.
func flagLeaf() *leaf {
	return &leaf{
		positional: []string{"documentId"},
		flags: []flag{
			{name: "--title", meta: "<value>", help: ""},
			{name: "--tags", meta: "<a|b,...>", help: ""},
			{name: "--full", meta: "", help: ""},
			{name: "--source", meta: "<id>", help: ""},
			{name: "--confirm", meta: "<value>", help: ""},
		},
	}
}

// readFrom returns a ReadFile that answers with raw.
func readFrom(raw string) func(string) ([]byte, error) {
	return func(string) ([]byte, error) { return []byte(raw), nil }
}

// TestReadValuesAcceptsOnlyAJSONObject checks the shape of a values file: one JSON object, and nothing after it.
func TestReadValuesAcceptsOnlyAJSONObject(t *testing.T) {
	t.Parallel()

	obj, err := readValues(readFrom(`{"title": "Plan", "index": 3}`), "v.json")
	if err != nil {
		t.Fatalf("readValues object = %v", err)
	}
	if n, ok := obj["index"].(json.Number); !ok || n.String() != "3" {
		t.Fatalf("index = %#v, want the number 3 kept as its text", obj["index"])
	}
	for _, raw := range []string{`[1]`, `"text"`, `{"a": 1} {"b": 2}`, `{"a": `, ``} {
		if _, err := readValues(readFrom(raw), "v.json"); !errors.Is(err, errValuesNotObject) {
			t.Errorf("readValues(%q) = %v, want errValuesNotObject", raw, err)
		}
	}
}

// TestReadValuesRefusesAFileOverOneMiB checks the size limit, which is checked before the file is parsed.
func TestReadValuesRefusesAFileOverOneMiB(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("x", maxValuesBytes+1)
	if _, err := readValues(readFrom(big), "v.json"); !errors.Is(err, errValuesTooLarge) {
		t.Fatalf("oversized values = %v, want errValuesTooLarge", err)
	}
	exact := `{"t": "` + strings.Repeat("x", maxValuesBytes-len(`{"t": ""}`)) + `"}`
	if len(exact) != maxValuesBytes {
		t.Fatalf("test file is %d bytes, want %d", len(exact), maxValuesBytes)
	}
	if _, err := readValues(readFrom(exact), "v.json"); err != nil {
		t.Fatalf("a file of exactly 1 MiB = %v, want it accepted", err)
	}
}

// TestReadValuesReportsAReadFailure checks that a missing reader and a failed read are refused, and no path is parsed.
func TestReadValuesReportsAReadFailure(t *testing.T) {
	t.Parallel()

	if _, err := readValues(nil, "v.json"); err == nil {
		t.Fatal("readValues with no reader = nil, want an error")
	}
	failing := func(string) ([]byte, error) { return nil, errors.New("no such file") }
	if _, err := readValues(failing, "v.json"); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("readValues on a failed read = %v, want a cannot-be-read error", err)
	}
}

// TestApplyValuesSetsEachFlagByItsType checks that a string, a number, a bool, and a list set a valued flag, and that a
// list is joined with commas only for a list flag.
func TestApplyValuesSetsEachFlagByItsType(t *testing.T) {
	t.Parallel()

	obj, err := readValues(readFrom(`{"title": "Plan", "tags": ["a", 2, true], "full": true, "source": 7}`), "v.json")
	if err != nil {
		t.Fatal(err)
	}
	inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
	if err := applyValues(obj, flagLeaf(), inv); err != nil {
		t.Fatalf("applyValues = %v", err)
	}
	if inv.values["--title"] != "Plan" || inv.values["--tags"] != "a,2,true" || inv.values["--source"] != "7" {
		t.Fatalf("values = %v", inv.values)
	}
	if !inv.switches["--full"] {
		t.Fatal("the switch was not set")
	}
	if got := scalarOf(t, `{"title": false}`); got != "false" {
		t.Fatalf("bool text = %q, want false", got)
	}
}

// scalarOf applies one key of a JSON object to a valued flag and returns the text it set.
func scalarOf(t *testing.T, raw string) string {
	t.Helper()
	obj, err := readValues(readFrom(raw), "v.json")
	if err != nil {
		t.Fatal(err)
	}
	inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
	if err := applyValues(obj, flagLeaf(), inv); err != nil {
		t.Fatalf("applyValues(%s) = %v", raw, err)
	}
	return inv.values["--title"]
}

// TestApplyValuesRefusesWhatAFlagCannotTake checks each wrong type: an array for a flag that takes one value, an object,
// a null, a switch given a false or a text, and a list item that is itself a list.
func TestApplyValuesRefusesWhatAFlagCannotTake(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		`{"title": ["a"]}`, `{"title": {"a": 1}}`, `{"title": null}`, `{"full": false}`, `{"full": "yes"}`,
		`{"tags": [["nested"]]}`, `{"tags": [{"a": 1}]}`,
	} {
		obj, err := readValues(readFrom(raw), "v.json")
		if err != nil {
			t.Fatal(err)
		}
		inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
		if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesValue) {
			t.Errorf("applyValues(%s) = %v, want errValuesValue", raw, err)
		}
	}
}

// TestApplyValuesRefusesAFlagGivenTwice checks that a flag on the command line and in the file is refused, whether it
// is a valued flag or a switch.
func TestApplyValuesRefusesAFlagGivenTwice(t *testing.T) {
	t.Parallel()

	obj, err := readValues(readFrom(`{"title": "Plan"}`), "v.json")
	if err != nil {
		t.Fatal(err)
	}
	inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{"--title": "Line"}, switches: map[string]bool{}}
	if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesConflict) {
		t.Fatalf("a valued flag given twice = %v, want errValuesConflict", err)
	}
	obj = mustValues(t, `{"full": true}`)
	inv = &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{"--full": true}}
	if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesConflict) {
		t.Fatalf("a switch given twice = %v, want errValuesConflict", err)
	}
}

// TestApplyValuesRefusesAnUnknownAndAReservedKey checks that a key no flag takes is refused by name, and that each
// reserved key is refused as reserved, with the flags the run already has refused the same way.
func TestApplyValuesRefusesAnUnknownAndAReservedKey(t *testing.T) {
	t.Parallel()

	obj := mustValues(t, `{"titel": "Plan"}`)
	inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
	if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesUnknownKey) {
		t.Fatalf("unknown key = %v, want errValuesUnknownKey", err)
	}
	for _, key := range []string{"dry-run", "output", "env-file", "catalog", "values", "confirm", "help"} {
		obj := mustValues(t, `{"`+key+`": "x"}`)
		inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
		if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesReserved) {
			t.Errorf("reserved key %s = %v, want errValuesReserved", key, err)
		}
	}
}

// TestApplyValuesTakesThePositionalArgumentsFromArgs checks the args key: it sets the positional arguments of the
// command, and it refuses a second set of them and an argument that is not text.
func TestApplyValuesTakesThePositionalArgumentsFromArgs(t *testing.T) {
	t.Parallel()

	obj := mustValues(t, `{"args": ["d1"]}`)
	inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
	if err := applyValues(obj, flagLeaf(), inv); err != nil || len(inv.positional) != 1 || inv.positional[0] != "d1" {
		t.Fatalf("args = %v, %v; want [d1]", inv.positional, err)
	}
	obj = mustValues(t, `{"args": ["d2"]}`)
	inv = &invocation{rt: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}, positional: []string{"d1"}}
	if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesConflict) {
		t.Fatalf("args with a positional argument on the line = %v, want errValuesConflict", err)
	}
	for _, raw := range []string{`{"args": "d1"}`, `{"args": [1]}`} {
		obj := mustValues(t, raw)
		inv := &invocation{rt: nil, positional: nil, dryRun: false, values: map[string]string{}, switches: map[string]bool{}}
		if err := applyValues(obj, flagLeaf(), inv); !errors.Is(err, errValuesValue) {
			t.Errorf("applyValues(%s) = %v, want errValuesValue", raw, err)
		}
	}
}

// TestValuesRunsAFlagGivenByTheFile checks the whole path through the command line: a required flag that only the file
// gives satisfies the arity check, and a file that is refused stops the command with its usage message.
func TestValuesRunsAFlagGivenByTheFile(t *testing.T) {
	t.Parallel()

	code, stderr := runWithValues(t, "retriever outline comments create d1 --values v.json --source s1", `{"text": "Synthetic"}`)
	if strings.Contains(stderr, "missing arguments") {
		t.Fatalf("the file's text did not satisfy the required flag: code %d, stderr %q", code, stderr)
	}
	code, stderr = runWithValues(t, "retriever outline comments create d1 --values v.json", `{"titel": "x"}`)
	if code != exitFailed || !strings.Contains(stderr, "unknown key") {
		t.Fatalf("a bad file = code %d, stderr %q; want the unknown-key usage message", code, stderr)
	}
	code, stderr = runWithValues(t, "retriever outline documents get d1 --values missing.json", "")
	if code != exitFailed || !strings.Contains(stderr, "cannot be read") {
		t.Fatalf("a missing file = code %d, stderr %q; want the cannot-be-read message", code, stderr)
	}
}

// runWithValues runs argv with one values file named v.json whose text is raw, and no catalog.
func runWithValues(t *testing.T, line, raw string) (int, string) {
	t.Helper()
	argv := strings.Fields(strings.TrimPrefix(line, "retriever "))
	var stdout, stderr strings.Builder
	deps := Deps{
		Stdout: &stdout,
		Stderr: &stderr,
		ReadFile: func(path string) ([]byte, error) {
			if path != "v.json" {
				return nil, errors.New("no such file")
			}
			return []byte(raw), nil
		},
	}
	code := Run(argv, deps)
	return code, stderr.String()
}

// TestUsageMessagesNameNoValue keeps the refusals of the values file free of the values it read.
func TestUsageMessagesNameNoValue(t *testing.T) {
	t.Parallel()

	for _, err := range []error{errValuesReserved, errValuesConflict, errValuesUnknownKey, errValuesValue, errValuesNotObject, errValuesTooLarge} {
		if strings.Contains(err.Error(), "Plan") || errors.Is(err, domain.ErrInvalidText) {
			t.Fatalf("usage message %q names a value", err)
		}
	}
}

// mustValues reads raw as a values file and fails the test when it does not read.
func mustValues(t *testing.T, raw string) map[string]any {
	t.Helper()
	obj, err := readValues(readFrom(raw), "v.json")
	if err != nil {
		t.Fatal(err)
	}
	return obj
}
