package operations

import (
	"errors"
	"slices"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestRowsOfReturnsTheRowsOfOneKind checks the kind filter of the catalog: the Kiwi kind holds exactly the six Kiwi rows, the
// Outline kind holds every other row, and a kind with no rows holds none.
func TestRowsOfReturnsTheRowsOfOneKind(t *testing.T) {
	t.Parallel()

	kiwi := RowsOf(contract.KindKiwi)
	if len(kiwi) != len(kiwiWants()) {
		t.Fatalf("RowsOf(kiwi) holds %d rows, want %d", len(kiwi), len(kiwiWants()))
	}
	for i, want := range kiwiWants() {
		if kiwi[i].ID != want.id {
			t.Errorf("RowsOf(kiwi)[%d] = %s, want %s", i, kiwi[i].ID, want.id)
		}
	}
	outline := RowsOf(contract.KindOutline)
	jira := RowsOf(contract.KindJira)
	if len(outline)+len(kiwi)+len(jira) != len(Rows()) {
		t.Fatalf("outline %d, kiwi %d, and jira %d rows do not add up to the %d catalog rows", len(outline), len(kiwi), len(jira), len(Rows()))
	}
	for _, row := range outline {
		if k, ok := row.Kind(); !ok || k != contract.KindOutline {
			t.Fatalf("RowsOf(outline) holds %s", row.ID)
		}
	}
	if got := RowsOf(contract.SourceKind{}); len(got) != 0 {
		t.Fatalf("RowsOf(zero kind) holds %d rows, want none", len(got))
	}
}

// kiwiWant is the expected shape of one Kiwi row.
type kiwiWant struct {
	id     contract.OperationID
	cli    string
	effect contract.Effect
	fields []string
}

// kiwiWants() are the six Kiwi rows, in the order of the spec table.
func kiwiWants() []kiwiWant {
	return []kiwiWant{
		{contract.OpKiwiProductsList, "kiwi products list", contract.EffectRead, []string{"id", "name"}},
		{contract.OpKiwiProductsTree, "kiwi products tree", contract.EffectRead, []string{"id", "title", "url", "parentId", "depth"}},
		{contract.OpKiwiDocumentsGet, "kiwi documents get", contract.EffectRead, []string{"id", "title", "url", "markdown", "collectionId"}},
		{contract.OpKiwiTestCasesCreate, "kiwi test-cases create", contract.EffectAdditive, []string{"id", "title", "url"}},
		{contract.OpKiwiTestCasesUpdate, "kiwi test-cases update", contract.EffectUpdate, []string{"id", "title", "url"}},
		{contract.OpKiwiPlansAddCase, "kiwi plans add-case", contract.EffectAdditive, []string{"planId", "caseId"}},
	}
}

// TestKiwiRowParameters checks the positional parameter and the required fields of the Kiwi rows.
func TestKiwiRowParameters(t *testing.T) {
	t.Parallel()

	cases := []struct {
		id       contract.OperationID
		required string
		kind     Kind
	}{
		{contract.OpKiwiProductsTree, "collectionId", KindCollectionID},
		{contract.OpKiwiDocumentsGet, "documentId", KindDocumentID},
		{contract.OpKiwiTestCasesUpdate, "documentId", KindDocumentID},
		{contract.OpKiwiPlansAddCase, "planId", KindDocumentID},
	}
	for _, testCase := range cases {
		row, _ := Lookup(testCase.id)
		if got := row.Positional(); got != testCase.required {
			t.Errorf("%s positional = %q, want %q", testCase.id, got, testCase.required)
		}
		p, ok := row.Param(testCase.required)
		if !ok || p.Kind != testCase.kind || !p.Required {
			t.Errorf("%s param %s = %+v, want a required %s", testCase.id, testCase.required, p, testCase.kind)
		}
	}
}

// TestKiwiTestCaseCreateParameters checks which parameters of the test-case create row are required, and the kind of
// its product.
func TestKiwiTestCaseCreateParameters(t *testing.T) {
	t.Parallel()

	create, _ := Lookup(contract.OpKiwiTestCasesCreate)
	for _, name := range []string{"summary", "product", "category", "priority"} {
		if p, ok := create.Param(name); !ok || !p.Required {
			t.Errorf("create param %s = %+v, want required", name, p)
		}
	}
	for _, name := range []string{"status", "text"} {
		if p, ok := create.Param(name); !ok || p.Required {
			t.Errorf("create param %s = %+v, want optional", name, p)
		}
	}
	if p, _ := create.Param("product"); p.Kind != KindCollectionID {
		t.Errorf("create product kind = %s, want CollectionID", p.Kind)
	}
}

// TestEveryRowNamesAKnownKind checks that the first word of every row's CLI path is a known kind, so Row.Kind is never
// unset for a catalog row.
func TestEveryRowNamesAKnownKind(t *testing.T) {
	t.Parallel()

	for _, row := range Rows() {
		if _, ok := row.Kind(); !ok {
			t.Errorf("%s has CLI %q, which names no known kind", row.ID, row.CLI)
		}
	}
}

// TestRowKindReadsTheFirstWordOfTheCLIPath checks Row.Kind on synthetic rows, including the ones it refuses.
func TestRowKindReadsTheFirstWordOfTheCLIPath(t *testing.T) {
	t.Parallel()

	cases := []struct {
		cli  string
		want contract.SourceKind
		ok   bool
	}{
		{"outline documents get", contract.KindOutline, true},
		{"kiwi products list", contract.KindKiwi, true},
		{"notion pages list", contract.SourceKind{}, false},
		{"", contract.SourceKind{}, false},
	}
	for _, tc := range cases {
		got, ok := Row{CLI: tc.cli}.Kind()
		if ok != tc.ok || got != tc.want {
			t.Errorf("Row{CLI: %q}.Kind() = %v, %v, want %v, %v", tc.cli, got, ok, tc.want, tc.ok)
		}
	}
}

// TestSupportsIsAnExplicitStatementPerKind checks that Outline supports every Outline row and no Kiwi row, and that
// Kiwi supports exactly the six Kiwi rows.
func TestSupportsIsAnExplicitStatementPerKind(t *testing.T) {
	t.Parallel()

	outline, kiwi := 0, 0
	for _, row := range Rows() {
		sourceKind, _ := row.Kind()
		if sourceKind == contract.KindOutline {
			outline++
			assertSupportedOnlyBy(t, row, contract.KindOutline, contract.KindKiwi)
		}
		if sourceKind == contract.KindKiwi {
			kiwi++
			assertSupportedOnlyBy(t, row, contract.KindKiwi, contract.KindOutline)
		}
	}
	if kiwi != len(kiwiWants()) || outline == 0 {
		t.Fatalf("rows by kind: outline %d, kiwi %d", outline, kiwi)
	}
	if Supports(contract.SourceKind{}, Row{ID: contract.OpKiwiProductsList}) {
		t.Fatal("the zero kind supports a row")
	}
}

// TestKiwiOperationListIsClosed checks that the closed list of Kiwi operations holds the six IDs and nothing else.
func TestKiwiOperationListIsClosed(t *testing.T) {
	t.Parallel()

	if len(kiwiOperations) != len(kiwiWants()) {
		t.Fatalf("kiwiOperations holds %d IDs, want %d", len(kiwiOperations), len(kiwiWants()))
	}
	for _, want := range kiwiWants() {
		if !slices.Contains(kiwiOperations, want.id) {
			t.Errorf("kiwiOperations misses %s", want.id)
		}
	}
}

// TestAnyOfRequiresOneOfTheListedFields checks the new binder rule. The Kiwi update must change something, so a call with
// none of its four fields is refused with ErrMissingArgument, and a call with one of them binds.
func TestAnyOfRequiresOneOfTheListedFields(t *testing.T) {
	t.Parallel()

	update, _ := Lookup(contract.OpKiwiTestCasesUpdate)
	if !slices.Equal(update.AnyOf, []string{"summary", "text", "status", "priority"}) {
		t.Fatalf("AnyOf = %v, want summary, text, status, priority", update.AnyOf)
	}
	if _, err := Bind(update, map[string]any{"documentId": "case-1"}); !errors.Is(err, contract.ErrMissingArgument) {
		t.Fatalf("update with no field error = %v, want ErrMissingArgument", err)
	}
	if _, err := Bind(update, map[string]any{"documentId": "case-1", "status": "Confirmed"}); err != nil {
		t.Fatalf("update with one field error = %v, want nil", err)
	}
	if err := Validate(update, contract.NewArgs(map[string]any{"documentId": "case-1", "priority": "P1"})); err != nil {
		t.Fatalf("Validate with one field error = %v, want nil", err)
	}
}

// TestAnyOfIsEmptyOnRowsThatDoNotNeedIt checks that a row without AnyOf keeps its old binding.
func TestAnyOfIsEmptyOnRowsThatDoNotNeedIt(t *testing.T) {
	t.Parallel()

	get, _ := Lookup(contract.OpKiwiDocumentsGet)
	if len(get.AnyOf) != 0 {
		t.Fatalf("documents.get AnyOf = %v, want none", get.AnyOf)
	}
	if _, err := Bind(get, map[string]any{"documentId": "plan-1"}); err != nil {
		t.Fatalf("Bind(documents.get) error = %v", err)
	}
}

// TestResourcesListOutlineRowsOnly checks that the --tools words come from Outline rows alone, so no Kiwi word joins
// them.
func TestResourcesListOutlineRowsOnly(t *testing.T) {
	t.Parallel()

	for _, word := range []string{"products", "test-cases", "plans"} {
		if slices.Contains(Resources(), word) {
			t.Fatalf("Resources() holds the Kiwi word %q", word)
		}
	}
	if !slices.Contains(Resources(), "collections") {
		t.Fatalf("Resources() = %v, want the Outline word collections", Resources())
	}
}

// assertSupportedOnlyBy checks that row is supported by its own kind and not by the other kind.
func assertSupportedOnlyBy(t *testing.T, row Row, own, other contract.SourceKind) {
	t.Helper()
	if !Supports(own, row) || Supports(other, row) {
		t.Errorf("%s: %s row supported by %s=%v %s=%v", row.ID, own, own, Supports(own, row), other, Supports(other, row))
	}
}
