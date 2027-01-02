package cli

import (
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/connectorspec"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/tests/hostword"
)

// TestNoHelpTextStartsWithAPrivateHostWord checks the strings of the command-line surface that this guard covers.
// They are the summary, usage line, option help, and exit-status text of every command; the global options; and, for
// the operation catalog of the built-in and the bundled spec rows, the summary, description, notice, and parameter help
// of each row. Each text is compared by its first word, in any letter case, so none begins with local, internal, lan,
// or intranet. The GraphQL message, the env-file errors, and the hand-written MCP descriptions are checked by their
// owning packages. Other strings are covered only by the public-safety release screen.
func TestNoHelpTextStartsWithAPrivateHostWord(t *testing.T) {
	t.Parallel()

	set, err := connectorspec.LoadBundled()
	if err != nil {
		t.Fatalf("LoadBundled: %v", err)
	}
	texts := helpTextsOf(commandTreeWith(set.Operations, set.CLIRows), nil)
	for _, row := range globalOptionRows() {
		texts = append(texts, row[1])
	}
	texts = operationTextsOf(set.Operations.Rows(), texts)
	if len(texts) == 0 {
		t.Fatal("no help text is registered, so the test checks nothing")
	}
	for _, text := range texts {
		if word := hostword.LeadingWord(text); hostword.IsPrivateHostWord(word) {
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

// operationTextsOf appends the summary, description, notice, and parameter help of each row to texts.
func operationTextsOf(rows []operations.Row, texts []string) []string {
	for _, row := range rows {
		texts = append(texts, row.Summary, row.Description, row.Notice)
		for _, param := range row.Params {
			texts = append(texts, param.Help)
		}
	}
	return texts
}
