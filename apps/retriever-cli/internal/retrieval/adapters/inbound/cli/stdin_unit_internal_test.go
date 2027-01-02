package cli

import (
	"errors"
	"io"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// textLeaf returns a write leaf with two text flags, one of them named by the test.
func textLeaf(first, second bool) *leaf {
	leafNode := &leaf{flags: []flag{{name: "--title", meta: "<value>", help: ""}}}
	if first {
		leafNode.flags = append(leafNode.flags, flag{name: "--text", meta: "<value>", help: ""})
		leafNode.textFlags = append(leafNode.textFlags, "--text")
	}
	if second {
		leafNode.flags = append(leafNode.flags, flag{name: "--description", meta: "<value>", help: ""})
		leafNode.textFlags = append(leafNode.textFlags, "--description")
	}
	return leafNode
}

// TestResolveStdinReadsTheTextFlagOnce checks that a text flag whose value is "-" takes the whole standard input.
func TestResolveStdinReadsTheTextFlagOnce(t *testing.T) {
	t.Parallel()

	inv := &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "-", "--title": "Plan"}, rt: &runtime{stdin: strings.NewReader("Synthetic body\nmore")}}
	if err := resolveStdin(inv, textLeaf(true, false)); err != nil {
		t.Fatalf("resolveStdin = %v", err)
	}
	if got := inv.values["--text"]; got != "Synthetic body\nmore" {
		t.Fatalf("text = %q, want the standard input", got)
	}
	if inv.values["--title"] != "Plan" {
		t.Fatal("a flag that is not a text flag was changed")
	}
}

// TestResolveStdinIsANoOpWithoutADash checks that a text flag with any other value, or no text flag at all, reads
// nothing: the standard input is not touched.
func TestResolveStdinIsANoOpWithoutADash(t *testing.T) {
	t.Parallel()

	reader := strings.NewReader("never read")
	inv := &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "literal"}, rt: &runtime{stdin: reader}}
	if err := resolveStdin(inv, textLeaf(true, false)); err != nil || inv.values["--text"] != "literal" {
		t.Fatalf("a literal text = %q, %v; want it kept", inv.values["--text"], err)
	}
	if err := resolveStdin(&invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{}, rt: &runtime{stdin: reader}}, textLeaf(false, false)); err != nil {
		t.Fatalf("a command with no text flag = %v", err)
	}
	if reader.Len() != len("never read") {
		t.Fatal("the standard input was read without a dash")
	}
}

// TestResolveStdinRefusesTwoReaders checks that only one text flag may read the standard input.
func TestResolveStdinRefusesTwoReaders(t *testing.T) {
	t.Parallel()

	inv := &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "-", "--description": "-"}, rt: &runtime{stdin: strings.NewReader("x")}}
	if err := resolveStdin(inv, textLeaf(true, true)); !errors.Is(err, errStdinTwice) {
		t.Fatalf("two dashes = %v, want errStdinTwice", err)
	}
}

// TestResolveStdinRefusesMoreThanOneMiB checks the size limit: exactly 1 MiB is read, and one byte more is refused.
func TestResolveStdinRefusesMoreThanOneMiB(t *testing.T) {
	t.Parallel()

	over := strings.Repeat("x", maxStdinBytes+1)
	inv := &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "-"}, rt: &runtime{stdin: strings.NewReader(over)}}
	if err := resolveStdin(inv, textLeaf(true, false)); !errors.Is(err, errStdinTooLarge) {
		t.Fatalf("oversized standard input = %v, want errStdinTooLarge", err)
	}
	exact := strings.Repeat("x", maxStdinBytes)
	inv = &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "-"}, rt: &runtime{stdin: strings.NewReader(exact)}}
	if err := resolveStdin(inv, textLeaf(true, false)); err != nil || len(inv.values["--text"]) != maxStdinBytes {
		t.Fatalf("exactly 1 MiB = %v; the text is kept at %d bytes", err, len(inv.values["--text"]))
	}
}

// TestResolveStdinReportsAFailedRead checks that a standard input that cannot be read is refused.
func TestResolveStdinReportsAFailedRead(t *testing.T) {
	t.Parallel()

	inv := &invocation{switches: nil, positional: nil, dryRun: false, values: map[string]string{"--text": "-"}, rt: &runtime{stdin: failingReader{}}}
	if err := resolveStdin(inv, textLeaf(true, false)); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("a failed read = %v, want a cannot-be-read error", err)
	}
}

// failingReader is a standard input whose read always fails.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken pipe") }

// stdinInvocation returns an invocation whose text flag holds value and whose standard input is input.
func stdinInvocation(value string, input io.Reader) *invocation {
	return &invocation{rt: &runtime{stdin: input}, positional: nil, values: map[string]string{"--text": value}, switches: nil, dryRun: false}
}

// TestResolveStdinRefusesBinaryAndAcceptsUTF8 checks that the standard input must be UTF-8 text with no NUL byte, and that
// such text is read as it is.
func TestResolveStdinRefusesBinaryAndAcceptsUTF8(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"a\x00b", "\xff", "ok\xc3("} {
		inv := stdinInvocation("-", strings.NewReader(raw))
		if err := resolveStdin(inv, textLeaf(true, false)); !errors.Is(err, errStdinNotText) {
			t.Errorf("input %q = %v, want errStdinNotText", raw, err)
		}
	}
	const accented = "h\xc3\xa9llo \xe4\xb8\x96\xe7\x95\x8c"
	inv := stdinInvocation("-", strings.NewReader(accented))
	if err := resolveStdin(inv, textLeaf(true, false)); err != nil || inv.values["--text"] != accented {
		t.Fatalf("UTF-8 text = %q, %v; want it read as it is", inv.values["--text"], err)
	}
}

// TestResolveStdinNamesNoOSText checks that a standard input that fails to read is refused without the text of the error.
func TestResolveStdinNamesNoOSText(t *testing.T) {
	t.Parallel()

	inv := stdinInvocation("-", failingReader{})
	err := resolveStdin(inv, textLeaf(true, false))
	if err == nil || !errors.Is(err, errStdinUnreadable) || strings.Contains(err.Error(), "broken pipe") {
		t.Fatalf("a failed read = %v, want errStdinUnreadable with no OS text", err)
	}
}

// TestOnlyWriteRowsTakeStandardInput checks that a text flag reads standard input only on a row that changes the source. A
// read row sends its text as it is, so the dash is not a stdin marker there.
func TestOnlyWriteRowsTakeStandardInput(t *testing.T) {
	t.Parallel()

	param := operations.Param{Name: "text", Kind: operations.KindText, Help: "the text"}
	probe := func(effect contract.Effect) *leaf {
		return readLeaf(contract.KindOutline, operations.Row{CLI: "outline probe", Effect: effect, Params: []operations.Param{param}}, "outline probe")
	}
	read := probe(contract.EffectRead)
	if len(read.textFlags) != 0 || strings.Contains(read.flags[0].help, "standard input") {
		t.Fatalf("a read row takes standard input: textFlags %v, help %q", read.textFlags, read.flags[0].help)
	}
	write := probe(contract.EffectUpdate)
	if len(write.textFlags) != 1 || !strings.Contains(write.flags[0].help, "standard input") {
		t.Fatalf("a write row does not take standard input: textFlags %v, help %q", write.textFlags, write.flags[0].help)
	}
}
