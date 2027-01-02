package cli

import (
	"bytes"
	_ "embed"
	"testing"
)

// rootHelpGolden is the help page of the root command, which lists the global options that the root accepts.
//
//go:embed testdata/help/root.help.golden
var rootHelpGolden []byte

// TestRootHelpMatchesItsGolden checks the root help byte for byte, so a global option that the help omits, or words
// badly, fails the suite. The --dry-run row is part of the golden.
func TestRootHelpMatchesItsGolden(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	writeHelp(&buf, []string{toolName}, commandTree())
	if buf.String() != string(rootHelpGolden) {
		t.Fatalf("the root help differs from its golden:\n%s", buf.String())
	}
}
