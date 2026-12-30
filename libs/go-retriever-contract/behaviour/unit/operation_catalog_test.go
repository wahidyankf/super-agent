package unit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A row is found by its ID with its command path and effect class
func TestOperationCatalogFindsRowByIDWithPathAndEffect(t *testing.T) {
	t.Parallel()

	cases := []struct{ id, cli, effect string }{
		{"documents.get", "outline documents get", "read"},
		{"documents.create", "outline documents create", "additive"},
		{"documents.move", "outline documents move", "update"},
		{"documents.archive", "outline documents archive", "destructive"},
		{"kiwi.test-cases.update", "kiwi test-cases update", "update"},
		{"jira.issues.get", "jira issues get", "read"},
	}
	for _, testCase := range cases {
		t.Run(testCase.id, func(t *testing.T) {
			t.Parallel()

			row := rowByID(t, testCase.id)
			if row.CLI != testCase.cli {
				t.Errorf("command path = %q, want %q", row.CLI, testCase.cli)
			}
			if row.Effect != domain.Effect(testCase.effect) {
				t.Errorf("effect = %q, want %q", row.Effect, testCase.effect)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: An ID that the catalog does not hold is not found
func TestOperationCatalogDoesNotFindUnknownID(t *testing.T) {
	t.Parallel()

	if _, ok := operations.Lookup(domain.OperationID("documents.vanish")); ok {
		t.Errorf("found a row for %q, want none", "documents.vanish")
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A kind runs its own rows and the rows of its closed list only
func TestOperationCatalogKindRunsItsOwnRowsAndClosedListOnly(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind, id string
		runs     bool
	}{
		{"outline", "documents.get", true},
		{"outline", "kiwi.test-cases.update", false},
		{"kiwi", "kiwi.test-cases.update", true},
		{"kiwi", "documents.get", false},
		{"jira", "jira.issues.get", true},
		{"jira", "kiwi.test-cases.update", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.kind+" "+testCase.id, func(t *testing.T) {
			t.Parallel()

			kind, err := domain.BuiltinKinds().Kind(testCase.kind)
			noError(t, err)
			if got := operations.Supports(kind, rowByID(t, testCase.id)); got != testCase.runs {
				t.Errorf("%s runs %s = %v, want %v", testCase.kind, testCase.id, got, testCase.runs)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A catalog refuses a row that has no operation ID
func TestOperationCatalogRefusesRowWithNoOperationID(t *testing.T) {
	t.Parallel()

	catalog, err := operations.NewCatalog(domain.BuiltinKinds(), []operations.Row{{CLI: "outline documents get"}})
	wantText(t, err, "an operation row needs an operation ID")
	if n := len(catalog.Rows()); n != 0 {
		t.Errorf("returned a catalog of %d rows, want none", n)
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A catalog refuses two rows with one operation ID
func TestOperationCatalogRefusesTwoRowsWithOneOperationID(t *testing.T) {
	t.Parallel()

	row := rowByID(t, "documents.get")
	catalog, err := operations.NewCatalog(domain.BuiltinKinds(), []operations.Row{row, row})
	wantText(t, err, "duplicate operation row")
	if n := len(catalog.Rows()); n != 0 {
		t.Errorf("returned a catalog of %d rows, want none", n)
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A catalog refuses a row whose path starts with an unregistered kind
func TestOperationCatalogRefusesRowWhosePathStartsWithUnregisteredKind(t *testing.T) {
	t.Parallel()

	row := operations.Row{ID: "github.list", CLI: "github list"}
	catalog, err := operations.NewCatalog(domain.BuiltinKinds(), []operations.Row{row})
	wantText(t, err, "a row's command path must start with a registered kind")
	if n := len(catalog.Rows()); n != 0 {
		t.Errorf("returned a catalog of %d rows, want none", n)
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: The Outline resource words are listed sorted, with no Kiwi or Jira word
func TestOperationCatalogListsOutlineResourceWordsSortedWithNoKiwiOrJiraWord(t *testing.T) {
	t.Parallel()

	words := operations.Resources()
	if len(words) == 0 || words[0] != "access-requests" {
		t.Fatalf("resource words start with %v, want %q first", words, "access-requests")
	}
	if !slices.IsSorted(words) {
		t.Errorf("resource words %v are not sorted", words)
	}
	assertNoWordOfOtherKinds(t, words)
	for _, word := range words {
		if word == "kiwi" || word == "jira" {
			t.Errorf("resource words list the kind name %q", word)
		}
	}
}

// assertNoWordOfOtherKinds checks that words lists no word that only Kiwi or Jira rows carry. A word that an Outline
// row also carries, such as comments, is an Outline word and stays listed.
func assertNoWordOfOtherKinds(t *testing.T, words []string) {
	t.Helper()
	outlineWords := map[string]bool{}
	for _, row := range operations.Rows() {
		if kind, ok := row.Kind(); ok && kind == domain.KindOutline {
			outlineWords[row.Resource()] = true
		}
	}
	for _, row := range operations.Rows() {
		kind, ok := row.Kind()
		if !ok || kind == domain.KindOutline {
			continue
		}
		if word := row.Resource(); word != "" && !outlineWords[word] && slices.Contains(words, word) {
			t.Errorf("resource words list %q, which only a %s row carries", word, kind)
		}
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A tools value is parsed into resource words, each one kept once
func TestOperationCatalogParsesToolsValueIntoResourceWordsKeptOnce(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw  string
		want []string
	}{
		{"documents,comments", []string{"documents", "comments"}},
		{"documents,documents", []string{"documents"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			words, err := operations.ParseResources(testCase.raw)
			noError(t, err)
			if !sameStrings(words, testCase.want) {
				t.Errorf("words = %v, want %v", words, testCase.want)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: A tools value that is empty, has an empty entry, or is unknown is refused
func TestOperationCatalogRefusesToolsValueThatIsEmptyOrHasEmptyOrUnknownEntry(t *testing.T) {
	t.Parallel()

	cases := []struct{ raw, message string }{
		{"", "the value is empty"},
		{"documents,", "an entry is empty"},
		{"Documents", `unknown resource "Documents"`},
		{"kiwi", `unknown resource "kiwi"`},
	}
	for _, testCase := range cases {
		t.Run(testCase.raw, func(t *testing.T) {
			t.Parallel()

			words, err := operations.ParseResources(testCase.raw)
			// The scenario states the leading words of the error. The full text adds the list of valid words.
			if err == nil || !strings.HasPrefix(err.Error(), testCase.message) {
				t.Fatalf("error = %v, want an error that begins %q", err, testCase.message)
			}
			if len(words) != 0 {
				t.Errorf("returned words %v, want none", words)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: The Outline write rows have the effect class of what they change
func TestOperationCatalogOutlineWriteRowsHaveEffectOfWhatTheyChange(t *testing.T) {
	t.Parallel()

	cases := []struct{ id, effect string }{
		{"documents.create", "additive"},
		{"documents.duplicate", "additive"},
		{"documents.update", "update"},
		{"documents.unpublish", "update"},
		{"documents.delete", "destructive"},
		{"documents.empty-trash", "destructive"},
		{"shares.create", "additive"},
		{"shares.revoke", "destructive"},
		{"oauth-clients.rotate-secret", "update"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()

			if got := rowByID(t, tc.id).Effect; got != domain.Effect(tc.effect) {
				t.Errorf("effect = %q, want %q", got, tc.effect)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: Every Jira row is a read
func TestOperationCatalogEveryJiraRowIsARead(t *testing.T) {
	t.Parallel()

	for _, ident := range []string{
		"jira.whoami",
		"jira.projects.list",
		"jira.issues.search",
		"jira.issues.get",
		"jira.comments.list",
	} {
		t.Run(ident, func(t *testing.T) {
			t.Parallel()

			if got := rowByID(t, ident).Effect; got != domain.EffectRead {
				t.Errorf("effect = %q, want %q", got, domain.EffectRead)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/operation-catalog.feature: Each Kiwi row of the closed list has the effect of its change
func TestOperationCatalogEachKiwiRowOfClosedListHasEffectOfItsChange(t *testing.T) {
	t.Parallel()

	cases := []struct{ id, effect string }{
		{"kiwi.test-cases.create", "additive"},
		{"kiwi.test-cases.update", "update"},
		{"kiwi.plans.add-case", "additive"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()

			if got := rowByID(t, tc.id).Effect; got != domain.Effect(tc.effect) {
				t.Errorf("effect = %q, want %q", got, tc.effect)
			}
		})
	}
}
