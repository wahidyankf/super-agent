package cli

import (
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/operations"
)

// isPrivateHostWord reports whether word is one of the words the public-safety release screen reads as a private host
// suffix. A binary joins one string to the next, so a help text that starts with one of them can follow a message that ends
// in a full stop, and the two form a host-like name that the screen blocks.
func isPrivateHostWord(word string) bool {
	switch word {
	case "local", "internal", "lan", "intranet":
		return true
	}
	return false
}

// TestNoHelpTextStartsWithAPrivateHostWord checks every help text the CLI prints, and every catalog description, so that
// none begins with one of the private host words. Each text is compared by its first word, in any letter case.
func TestNoHelpTextStartsWithAPrivateHostWord(t *testing.T) {
	t.Parallel()

	texts := helpTextsOf(commandTree(), nil)
	for _, row := range globalOptionRows() {
		texts = append(texts, row[1])
	}
	for _, row := range operations.Rows() {
		texts = append(texts, row.Description)
	}
	if len(texts) == 0 {
		t.Fatal("no help text is registered, so the test checks nothing")
	}
	for _, text := range texts {
		if word := leadingWord(text); isPrivateHostWord(word) {
			t.Errorf("help text starts with the private host word %q: %q", word, text)
		}
	}
}

// helpTextsOf appends the help text of cmd, of its leaf, and of its descendants to texts.
func helpTextsOf(cmd *command, texts []string) []string {
	texts = append(texts, cmd.summary)
	if cmd.leaf != nil {
		texts = append(texts, cmd.leaf.usage)
		for _, f := range cmd.leaf.flags {
			texts = append(texts, f.help)
		}
		for _, row := range exitRows(cmd) {
			texts = append(texts, row[1])
		}
	}
	for _, child := range cmd.children {
		texts = helpTextsOf(child, texts)
	}
	return texts
}

// leadingWord returns the ASCII letters that text begins with, in lower case.
func leadingWord(text string) string {
	text = strings.TrimLeft(text, " ")
	end := 0
	for end < len(text) && (text[end] >= 'a' && text[end] <= 'z' || text[end] >= 'A' && text[end] <= 'Z') {
		end++
	}
	return strings.ToLower(text[:end])
}
