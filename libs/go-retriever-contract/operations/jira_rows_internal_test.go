package operations

import (
	"errors"
	"slices"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// jiraWant is the expected shape of one Jira row. Each row is a read: no write, admin, critical, or
// MCP tool.
type jiraWant struct {
	id         contract.OperationID
	cli        string
	positional string
	fields     []string
}

// jiraWants() are the five Jira rows, in the order of the spec table.
func jiraWants() []jiraWant {
	return []jiraWant{
		{contract.OpJiraWhoami, "jira whoami", "", []string{"displayName", "accountType", "active"}},
		{contract.OpJiraProjectsList, "jira projects list", "", []string{"key", "name", "type", "style"}},
		{contract.OpJiraIssuesSearch, "jira issues search", "jql", []string{"key", "summary", "status", "type", "priority", "assignee", "updated", "projectKey", "truncated"}},
		{contract.OpJiraIssuesGet, "jira issues get", "issueKey", []string{"id", "title", "url", "markdown", "collectionId"}},
		{contract.OpJiraCommentsList, "jira comments list", "issueKey", []string{"id", "author", "created", "updated", "markdown"}},
	}
}

// TestJiraRowsAreTheFiveReadRows checks the catalog filter for the Jira kind: exactly the five rows, in order,
// and no other row belongs to it.
func TestJiraRowsAreTheFiveReadRows(t *testing.T) {
	t.Parallel()

	jira := RowsOf(contract.KindJira)
	if len(jira) != len(jiraWants()) {
		t.Fatalf("RowsOf(jira) holds %d rows, want %d", len(jira), len(jiraWants()))
	}
	for i, want := range jiraWants() {
		if jira[i].ID != want.id {
			t.Errorf("RowsOf(jira)[%d] = %s, want %s", i, jira[i].ID, want.id)
		}
	}
}

// TestJiraRowParametersHaveTheExpectedKindAndBounds checks the parameters of the four rows that take any: the kind and
// bounds of each.
func TestJiraRowParametersHaveTheExpectedKindAndBounds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id   contract.OperationID
		name string
		kind Kind
		req  bool
		def  any
	}{
		{contract.OpJiraIssuesSearch, "jql", KindQuery, true, nil},
		{contract.OpJiraIssuesSearch, "limit", KindLimit, false, 50},
		{contract.OpJiraIssuesGet, "issueKey", KindIssueKey, true, nil},
		{contract.OpJiraCommentsList, "issueKey", KindIssueKey, true, nil},
		{contract.OpJiraCommentsList, "limit", KindLimit, false, 50},
		{contract.OpJiraCommentsList, "offset", KindOffset, false, 0},
		{contract.OpJiraProjectsList, "query", KindQuery, false, nil},
		{contract.OpJiraProjectsList, "limit", KindInt, false, 25},
		{contract.OpJiraProjectsList, "offset", KindOffset, false, 0},
	}
	for _, testCase := range cases {
		row, _ := Lookup(testCase.id)
		param, ok := row.Param(testCase.name)
		if !ok {
			t.Errorf("%s has no parameter %s", testCase.id, testCase.name)
			continue
		}
		if param.Kind != testCase.kind || param.Required != testCase.req {
			t.Errorf("%s.%s is %s required=%v, want %s required=%v", testCase.id, testCase.name, param.Kind, param.Required, testCase.kind, testCase.req)
		}
		if testCase.def != nil && param.Default != testCase.def {
			t.Errorf("%s.%s default = %v, want %v", testCase.id, testCase.name, param.Default, testCase.def)
		}
	}
	projects, _ := Lookup(contract.OpJiraProjectsList)
	limit, _ := projects.Param("limit")
	if limit.Min != 1 || limit.Max != 50 {
		t.Errorf("projects limit bounds = %d to %d, want 1 to 50", limit.Min, limit.Max)
	}
}

// TestSupportsJiraRunsOnlyItsFiveRows checks the closed list of the Jira kind: each Jira row is supported by the Jira
// kind, and no Outline or Kiwi row is, and no other kind runs a Jira row.
func TestSupportsJiraRunsOnlyItsFiveRows(t *testing.T) {
	t.Parallel()

	for _, row := range Rows() {
		want := slices.ContainsFunc(jiraWants(), func(w jiraWant) bool { return w.id == row.ID })
		if got := Supports(contract.KindJira, row); got != want {
			t.Errorf("Supports(jira, %s) = %v, want %v", row.ID, got, want)
		}
	}
	for _, want := range jiraWants() {
		row, _ := Lookup(want.id)
		if Supports(contract.KindOutline, row) || Supports(contract.KindKiwi, row) {
			t.Errorf("an Outline or Kiwi kind runs %s", want.id)
		}
	}
	if Supports(contract.SourceKind{}, jiraWants()[0].rowOrFail(t)) {
		t.Error("a zero kind runs a Jira row")
	}
}

// rowOrFail returns the catalog row of the Jira want, and fails the test when the catalog has none.
func (w jiraWant) rowOrFail(t *testing.T) Row {
	t.Helper()
	row, ok := Lookup(w.id)
	if !ok {
		t.Fatalf("Lookup(%s) found no row", w.id)
	}
	return row
}

// TestJiraRowsRefuseNonIssueKeyForIssueKeyParameter checks the KindIssueKey validator: a strict upper-case issue key of
// The issue-key form passes, and any other text is refused with ErrInvalidDocumentID before a request.
func TestJiraRowsRefuseNonIssueKeyForIssueKeyParameter(t *testing.T) {
	t.Parallel()

	row, _ := Lookup(contract.OpJiraIssuesGet)
	for _, good := range []string{"EXAMPLE-12", "OPS-3", "AB-1", "EXAMPLE-999999999"} {
		if _, err := Bind(row, map[string]any{"issueKey": good}); err != nil {
			t.Errorf("Bind(issueKey %q) error = %v, want none", good, err)
		}
	}
	bad := []any{
		"example-12", "EXAMPLE-0", "EXAMPLE-012", "EXAMPLE12", "EXAMPLE-1/x", "project-EXAMPLE",
		"A-1", "EXAMPLE-1000000000", "ABCDEFGHIJKLMNOPQRSTU-1", "EXAMPLE-12 ", 12, nil,
	}
	for _, value := range bad {
		_, err := Bind(row, map[string]any{"issueKey": value})
		if value == nil {
			if !errors.Is(err, contract.ErrMissingArgument) {
				t.Errorf("Bind(issueKey nil) error = %v, want ErrMissingArgument", err)
			}
			continue
		}
		if !errors.Is(err, contract.ErrInvalidDocumentID) {
			t.Errorf("Bind(issueKey %v) error = %v, want ErrInvalidDocumentID", value, err)
		}
	}
}

// TestValidateChecksAnIssueKeyAgainTheSameWay checks that the use case's second check (Validate) applies the same
// KindIssueKey rule, so a value that reaches the Jira adapter has passed it.
func TestValidateChecksAnIssueKeyAgainTheSameWay(t *testing.T) {
	t.Parallel()

	row, _ := Lookup(contract.OpJiraCommentsList)
	args := contract.NewArgs(map[string]any{"issueKey": "EXAMPLE-12"})
	if err := Validate(row, args); err != nil {
		t.Fatalf("Validate(EXAMPLE-12) error = %v", err)
	}
	args = contract.NewArgs(map[string]any{"issueKey": "example-12"})
	if err := Validate(row, args); !errors.Is(err, contract.ErrInvalidDocumentID) {
		t.Fatalf("Validate(example-12) error = %v, want ErrInvalidDocumentID", err)
	}
}
