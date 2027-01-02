package engine

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestSinkWritePastAnExactlyFullSinkWritesNothing checks the bounded-buffer edge: a write that starts where the room
// ends is cut to nothing, marks the sink full, and leaves the bytes alone.
func TestSinkWritePastAnExactlyFullSinkWritesNothing(t *testing.T) {
	t.Parallel()

	out := &sink{limit: 3, b: strings.Builder{}, full: false, last: 0, wrote: false}
	out.write("abc")
	out.write("d")
	if !out.full {
		t.Fatal("a write past an exactly full sink leaves it unmarked")
	}
	if got := out.b.String(); got != "abc" {
		t.Fatalf("bytes = %q, want %q", got, "abc")
	}
}

// TestRenderADFRefusesABrokenString checks that a JSON string that does not parse fails as an unexpected response,
// with no partial Markdown.
func TestRenderADFRefusesABrokenString(t *testing.T) {
	t.Parallel()

	if _, err := RenderADF(json.RawMessage(`"abc`)); !errors.Is(err, contract.ErrUnexpectedResponse) {
		t.Fatalf("err = %v, want ErrUnexpectedResponse", err)
	}
}

// TestRenderADFCaptureOverflowTruncates checks that a captured render that does not fit marks the result truncated: a
// blockquote holding an oversized code block ends with the marker and leaves no fence open.
func TestRenderADFCaptureOverflowTruncates(t *testing.T) {
	t.Parallel()

	code := strings.Repeat("x", MaxTextBytes)
	in := adfDoc(`{"type":"blockquote","content":[{"type":"codeBlock","content":[{"type":"text","text":` + jsonString(code) + `}]}]}`)
	got, err := RenderADF(in)
	if err != nil {
		t.Fatalf("RenderADF: %v", err)
	}
	if strings.Contains(got, "```") {
		t.Fatalf("a captured oversized code block left a fence open (tail %q)", tail(got))
	}
	if !strings.HasSuffix(got, "[truncated]") {
		t.Fatalf("a captured overflow has no marker (tail %q)", tail(got))
	}
}

// TestRenderADFNodeCapAcrossListsTablesAndInlines checks that a node count exhausted inside a bullet list stops every
// later construct too: the task list, the table, and the trailing paragraph render nothing, the output ends with the
// marker, and nothing panics.
func TestRenderADFNodeCapAcrossListsTablesAndInlines(t *testing.T) {
	t.Parallel()

	var builder strings.Builder
	builder.WriteString(`{"type":"doc","content":[`)
	builder.WriteString(`{"type":"bulletList","content":[`)
	for i := range maxADFNodes + 10 {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(`{"type":"listItem","content":[{"type":"rule"}]}`)
	}
	builder.WriteString(`]},`)
	builder.WriteString(`{"type":"taskList","content":[{"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"done"}]}]},`)
	builder.WriteString(`{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[` + para("cell") + `]}]}]},`)
	builder.WriteString(para("after"))
	builder.WriteString(`]}`)
	got, err := RenderADF(json.RawMessage(builder.String()))
	if err != nil {
		t.Fatalf("RenderADF: %v", err)
	}
	for _, hidden := range []string{"done", "cell", "after"} {
		if strings.Contains(got, hidden) {
			t.Fatalf("text past the node cap is shown: %q", hidden)
		}
	}
	if !strings.HasSuffix(got, "[truncated]") {
		t.Fatalf("a tree over the node limit has no marker (tail %q)", tail(got))
	}
}

// TestRenderADFNodeCapEndsEveryRepeatingConstruct checks that a node count exhausted inside each repeating construct
// stops that construct: a task list, a table, and a paragraph of inline nodes each render what fits and end with the
// marker, and nothing panics.
func TestRenderADFNodeCapEndsEveryRepeatingConstruct(t *testing.T) {
	t.Parallel()

	build := func(open, item, closing string) json.RawMessage {
		var builder strings.Builder
		builder.WriteString(`{"type":"doc","content":[` + open)
		for i := range maxADFNodes + 10 {
			if i > 0 {
				builder.WriteByte(',')
			}
			builder.WriteString(item)
		}
		builder.WriteString(closing + `]}`)
		return json.RawMessage(builder.String())
	}
	docs := map[string]json.RawMessage{
		"task list": build(`{"type":"taskList","content":[`,
			`{"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"done"}]}`,
			`]}`), "table": build(`{"type":"table","content":[`,
			`{"type":"tableRow","content":[{"type":"tableCell","content":[`+para("cell")+`]}]}`,
			`]}`),
		"paragraph": build(`{"type":"paragraph","content":[`,
			`{"type":"text","text":"after"}`,
			`]}`),
	}
	names := []string{"task list", "table", "paragraph"}
	for _, name := range names {
		got, err := RenderADF(docs[name])
		if err != nil {
			t.Fatalf("%s: RenderADF: %v", name, err)
		}
		if !strings.HasSuffix(got, "[truncated]") {
			t.Fatalf("%s over the node limit has no marker (tail %q)", name, tail(got))
		}
		if len(got) > MaxTextBytes {
			t.Fatalf("%s output %d bytes is over the cap", name, len(got))
		}
	}
}

// TestRenderADFDateWithANonScalarTimestamp checks that a date whose timestamp is neither text nor a number renders the
// unsupported marker instead of a date.
func TestRenderADFDateWithANonScalarTimestamp(t *testing.T) {
	t.Parallel()

	in := adfDoc(`{"type":"paragraph","content":[{"type":"date","attrs":{"timestamp":true}}]}`)
	got, err := RenderADF(in)
	if err != nil {
		t.Fatalf("RenderADF: %v", err)
	}
	if got != "[unsupported content]" {
		t.Fatalf("got = %q, want the unsupported marker", got)
	}
}

// TestADFConvertRefusesAnUnmarshalableValue checks that a reply value with no JSON shape fails as an unexpected
// response instead of reaching the renderer.
func TestADFConvertRefusesAnUnmarshalableValue(t *testing.T) {
	t.Parallel()

	budget := 100
	if _, err := adfConvert(math.NaN(), &budget); !errors.Is(err, contract.ErrUnexpectedResponse) {
		t.Fatalf("err = %v, want ErrUnexpectedResponse", err)
	}
}

// TestADFConvertBudgetExceeded checks that Markdown longer than the remaining output budget fails instead of growing
// past the reply cap.
func TestADFConvertBudgetExceeded(t *testing.T) {
	t.Parallel()

	var raw any
	if err := json.Unmarshal(adfDoc(para("Hello")), &raw); err != nil {
		t.Fatalf("decode the fixture: %v", err)
	}
	budget := 2
	if _, err := adfConvert(raw, &budget); !errors.Is(err, contract.ErrReplyTooLarge) {
		t.Fatalf("err = %v, want ErrReplyTooLarge", err)
	}
}

// TestStripControlsRemovesTheRemainingHiddenClasses checks the two hidden classes the converter tables do not reach:
// C1 controls and isolate controls.
func TestStripControlsRemovesTheRemainingHiddenClasses(t *testing.T) {
	t.Parallel()

	if got := stripControls("a\u0080b\u009fc"); got != "abc" {
		t.Fatalf("C1 controls stay: %q", got)
	}
	if got := stripControls("a\u2066b\u2069c"); got != "abc" {
		t.Fatalf("isolate controls stay: %q", got)
	}
}

// TestSafeURLRefusesEmptyAndHiddenCharacters checks that an empty address and an address with a hidden character are
// never written as links.
func TestSafeURLRefusesEmptyAndHiddenCharacters(t *testing.T) {
	t.Parallel()

	if safeURL("") {
		t.Fatal("an empty address is a safe URL")
	}
	if safeURL("https://e.x/\u200bok") {
		t.Fatal("an address with a hidden character is a safe URL")
	}
}
