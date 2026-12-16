package cli

import (
	"errors"
	"strings"
	"testing"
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
