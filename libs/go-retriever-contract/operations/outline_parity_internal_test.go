package operations

import (
	"errors"
	"slices"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

const (
	parityDocUUID    = "11111111-1111-4111-8111-111111111111"
	parityParentUUID = "22222222-2222-4222-8222-222222222222"
)

// TestDocumentsListFiltersAreTheCatalogParams checks that documents.list takes the plain filters: a backlink, a sort,
// and a direction. The list filters that need a conditional entry of the filters list are not here (ADR 002, D8).
func TestDocumentsListFiltersAreTheCatalogParams(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsList)
	for name, kind := range map[string]Kind{"backlinkDocumentId": KindUUID, "sort": KindEnum, "direction": KindDirection} {
		param, ok := row.Param(name)
		if !ok {
			t.Fatalf("documents.list has no %s parameter", name)
		}
		if param.Kind != kind {
			t.Errorf("documents.list %s kind = %s, want %s", name, param.Kind, kind)
		}
	}
	sort, _ := row.Param("sort")
	want := []string{"createdAt", "updatedAt", "publishedAt", "index", "title", "popularityScore"}
	if !slices.Equal(sort.Values, want) {
		t.Errorf("sort values = %v, want %v", sort.Values, want)
	}
}

// TestDirectionIsSentAsOutlineSpells checks that asc and desc are the flag values, and that Outline reads ASC and DESC.
func TestDirectionIsSentAsOutlineSpells(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsList)
	cases := map[string]string{"asc": "ASC", "desc": "DESC", "ASC": "ASC", "Desc": "DESC"}
	for typed, want := range cases {
		args, err := Bind(row, map[string]any{"direction": typed})
		if err != nil {
			t.Fatalf("Bind direction %q: %v", typed, err)
		}
		if got := args.Values()["direction"]; got != want {
			t.Errorf("direction %q sent as %v, want %s", typed, got, want)
		}
	}
	if _, err := Bind(row, map[string]any{"direction": "sideways"}); !errors.Is(err, contract.ErrInvalidEnum) {
		t.Fatalf("direction sideways = %v, want ErrInvalidEnum", err)
	}
}

// TestBacklinkIsALocalUUID checks the backlink filter: a canonical UUID, and nothing else.
func TestBacklinkIsALocalUUID(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsList)
	if _, err := Bind(row, map[string]any{"backlinkDocumentId": parityDocUUID}); err != nil {
		t.Fatalf("Bind backlink UUID: %v", err)
	}
	for _, bad := range []string{"", "a-url-id", "11111111-1111-4111-8111-11111111111"} {
		if _, err := Bind(row, map[string]any{"backlinkDocumentId": bad}); !errors.Is(err, contract.ErrInvalidUUID) {
			t.Errorf("Bind backlink %q = %v, want ErrInvalidUUID", bad, err)
		}
	}
}

// TestDocumentsListFieldsCarryTheTimes checks that each document a list, a get, or a search answers has its creation
// time, its update time, and its publication time, as Outline sends them.
func TestDocumentsListFieldsCarryTheTimes(t *testing.T) {
	t.Parallel()

	for _, opID := range []contract.OperationID{
		contract.OpDocumentsList, contract.OpDocumentsGet, contract.OpDocumentsSearch,
		contract.OpDocumentsCreate, contract.OpDocumentsUpdate,
	} {
		fields := rowOf(t, opID).Fields
		for _, want := range []string{"createdAt", "updatedAt", "publishedAt"} {
			if !slices.Contains(fields, want) {
				t.Errorf("%s fields = %v, want %s", opID, fields, want)
			}
		}
	}
}

// TestCollectionsInfoAnswersTheDescription checks that a collection read carries its Markdown description.
func TestCollectionsInfoAnswersTheDescription(t *testing.T) {
	t.Parallel()

	if fields := rowOf(t, contract.OpCollectionsInfo).Fields; !slices.Contains(fields, "description") {
		t.Fatalf("collections.info fields = %v, want description", fields)
	}
}

// TestDocumentsCreateTakesFullWidth checks the full-width switch of a create: a bool that is sent only when given.
func TestDocumentsCreateTakesFullWidth(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsCreate)
	param, ok := row.Param("fullWidth")
	if !ok || param.Kind != KindBool {
		t.Fatalf("documents.create fullWidth = %+v, %v; want a Bool", param, ok)
	}
	args, err := Bind(row, map[string]any{"title": "Plan", "fullWidth": true})
	if err != nil || args.Values()["fullWidth"] != true {
		t.Fatalf("Bind fullWidth true = %v, %v", args.Values(), err)
	}
	args, err = Bind(row, map[string]any{"title": "Plan"})
	if err != nil {
		t.Fatalf("Bind without fullWidth: %v", err)
	}
	if _, sent := args.Values()["fullWidth"]; sent {
		t.Fatal("fullWidth was sent without being given")
	}
}

// TestDocumentsUpdateDisplayOptionsNeedOneField checks that an update with no change is refused locally, and that a
// display-only update is accepted and sends no title and no text.
func TestDocumentsUpdateDisplayOptionsNeedOneField(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsUpdate)
	for _, name := range []string{"fullWidth", "insights"} {
		if _, ok := row.Param(name); !ok {
			t.Fatalf("documents.update has no %s parameter", name)
		}
	}
	if _, err := Bind(row, map[string]any{"documentId": "d1"}); !errors.Is(err, contract.ErrMissingArgument) {
		t.Fatalf("empty update = %v, want ErrMissingArgument", err)
	}
	if _, err := Bind(row, map[string]any{"documentId": "d1", "lastRevision": 3}); !errors.Is(err, contract.ErrMissingArgument) {
		t.Fatalf("update with only lastRevision = %v, want ErrMissingArgument", err)
	}
	args, err := Bind(row, map[string]any{"documentId": "d1", "insights": false})
	if err != nil {
		t.Fatalf("display-only update: %v", err)
	}
	for _, name := range []string{"title", "text"} {
		if _, sent := args.Values()[name]; sent {
			t.Errorf("display-only update sent %s", name)
		}
	}
	if args.Values()["insights"] != false {
		t.Errorf("insights = %v, want false", args.Values()["insights"])
	}
}

// TestDocumentsMoveToTheTopAndNotIntoItself checks the explicit top of the collection, the empty parent, and the
// refusal of a document as its own parent.
func TestDocumentsMoveToTheTopAndNotIntoItself(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsMove)
	args, err := Bind(row, map[string]any{"documentId": "d1", "parentDocumentId": ""})
	if err != nil {
		t.Fatalf("move to the top: %v", err)
	}
	if _, ok := args.Values()["parentDocumentId"].(TopLevel); !ok {
		t.Fatalf("parentDocumentId = %#v, want TopLevel", args.Values()["parentDocumentId"])
	}
	again, err := Bind(row, args.Values())
	if err != nil {
		t.Fatalf("re-bind of a top-level move: %v", err)
	}
	if _, ok := again.Values()["parentDocumentId"].(TopLevel); !ok {
		t.Fatalf("re-bound parentDocumentId = %#v, want TopLevel", again.Values()["parentDocumentId"])
	}
	if _, err := Bind(row, map[string]any{"documentId": parityDocUUID, "parentDocumentId": parityParentUUID}); err != nil {
		t.Fatalf("move under another document: %v", err)
	}
	if _, err := Bind(row, map[string]any{"documentId": parityDocUUID, "parentDocumentId": parityDocUUID}); !errors.Is(err, contract.ErrSameDocument) {
		t.Fatalf("move a document under itself = %v, want ErrSameDocument", err)
	}
	if _, err := Bind(row, map[string]any{"documentId": "d1", "parentDocumentId": "not-a-uuid"}); !errors.Is(err, contract.ErrInvalidUUID) {
		t.Fatalf("bad parent = %v, want ErrInvalidUUID", err)
	}
}

// TestCollectionsUpdateNeedsOneField checks that a collection update with no field is refused locally, and that an
// empty description is a value that clears it.
func TestCollectionsUpdateNeedsOneField(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpCollectionsUpdate)
	if _, err := Bind(row, map[string]any{"collectionId": "c1"}); !errors.Is(err, contract.ErrMissingArgument) {
		t.Fatalf("empty collection update = %v, want ErrMissingArgument", err)
	}
	args, err := Bind(row, map[string]any{"collectionId": "c1", "description": ""})
	if err != nil {
		t.Fatalf("clear the description: %v", err)
	}
	if got, ok := args.Values()["description"]; !ok || got != "" {
		t.Fatalf("description = %#v, %v; want an empty string sent", got, ok)
	}
}

// TestTopLevelMarshalsAsNull checks that the top-of-collection value is JSON null, so the engine sends null.
func TestTopLevelMarshalsAsNull(t *testing.T) {
	t.Parallel()

	raw, err := TopLevel{}.MarshalJSON()
	if err != nil || string(raw) != "null" {
		t.Fatalf("TopLevel marshal = %q, %v; want null", raw, err)
	}
}

// TestSelfParentMatchesTheSameIDInAnyUUIDCase checks that a document cannot be moved under itself when the two IDs are the
// same UUID in different letter cases, and that a slug is not compared with a UUID here: the server decides that pair.
func TestSelfParentMatchesTheSameIDInAnyUUIDCase(t *testing.T) {
	t.Parallel()

	row := rowOf(t, contract.OpDocumentsMove)
	upper := "AAAAAAAA-1111-4111-8111-111111111111"
	lower := "aaaaaaaa-1111-4111-8111-111111111111"
	if _, err := Bind(row, map[string]any{"documentId": upper, "parentDocumentId": lower}); !errors.Is(err, contract.ErrSameDocument) {
		t.Fatalf("the same UUID in two letter cases = %v, want ErrSameDocument", err)
	}
	if _, err := Bind(row, map[string]any{"documentId": "doc-one", "parentDocumentId": lower}); err != nil {
		t.Fatalf("a slug and a UUID = %v, want both sent", err)
	}
}
