package mcp

import (
	"testing"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/tests/hostword"
)

// TestNoHandWrittenToolDescriptionStartsWithAPrivateHostWord checks the description of every hand-written tool, the
// table that the catalog does not generate, by its first word in any letter case. The untrusted-data sentence is
// appended after the description, so the description alone is checked.
func TestNoHandWrittenToolDescriptionStartsWithAPrivateHostWord(t *testing.T) {
	t.Parallel()

	if len(handWrittenTools) == 0 {
		t.Fatal("no hand-written tool is registered, so the test checks nothing")
	}
	for _, tdef := range handWrittenTools {
		if word := hostword.LeadingWord(tdef.description); hostword.IsPrivateHostWord(word) {
			t.Errorf("tool %s description starts with the private host word %q", tdef.name, word)
		}
	}
}
