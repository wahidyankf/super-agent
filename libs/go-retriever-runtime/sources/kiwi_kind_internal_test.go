package sources

import (
	"context"
	"errors"
	"fmt"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// kindedSource describes one source of a test catalog: its ID and kind.
type kindedSource struct {
	id   string
	kind contract.SourceKind
}

// kindedCatalog returns a catalog of the given sources. Each source gets its own host and key name, so the catalog
// invariants hold.
func kindedCatalog(t *testing.T, list ...kindedSource) contract.Catalog {
	t.Helper()
	out := make([]contract.Source, 0, len(list))
	for index, kindedSource := range list {
		ident, err := contract.NewSourceID(kindedSource.id)
		if err != nil {
			t.Fatalf("NewSourceID(%q): %v", kindedSource.id, err)
		}
		endpoint, err := contract.NewEndpoint(fmt.Sprintf("https://%s.example.com", kindedSource.id))
		if err != nil {
			t.Fatalf("NewEndpoint: %v", err)
		}
		ref, err := contract.NewCredentialRef(fmt.Sprintf("KEY%d_API_KEY", index))
		if err != nil {
			t.Fatalf("NewCredentialRef: %v", err)
		}
		out = append(out, contract.NewSource(ident, kindedSource.kind, mustTagSet(t), endpoint, ref))
	}
	cat, err := contract.NewCatalog(out)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

// kindedService serves every source of the catalog through one gateway and reader, with no writer.
func kindedService(t *testing.T, cat contract.Catalog, gw ports.SourceGateway, reader *fakeReader) (Service, *fakeResolver) {
	t.Helper()
	gws := map[string]ports.SourceGateway{}
	for _, src := range cat.All() {
		gws[src.ID().String()] = gw
	}
	resolver := &fakeResolver{gateways: gws, reader: reader}
	return Service{Catalog: cat, Gateways: resolver}, resolver
}

// kiwiDocumentReply is a Kiwi test case as kiwi.documents.get answers it.
func kiwiDocumentReply() contract.Record {
	return contract.NewRecord(
		contract.Field{Name: "id", Value: "case-12"},
		contract.Field{Name: "title", Value: "Login works"},
		contract.Field{Name: "url", Value: "https://kiwi.example.com/case/12/"},
		contract.Field{Name: "markdown", Value: "# Login works\n"},
		contract.Field{Name: "collectionId", Value: "product-3"},
	)
}

// TestSelectSourceIsKindAware checks that every caller's kind picks a source of that kind, and that a source ID of another
// kind is refused before any gateway call.
func TestSelectSourceIsKindAware(t *testing.T) {
	t.Parallel()

	cat := kindedCatalog(t,
		kindedSource{"outline", contract.KindOutline},
		kindedSource{"kiwi", contract.KindKiwi},
	)
	svc, resolver := kindedService(t, cat, &fakeGateway{}, nil)

	got, err := Resolve(svc, contract.KindKiwi, nil)
	if err != nil || got.ID().String() != "kiwi" {
		t.Fatalf("Resolve(kiwi, nil) = %v, %v; want the kiwi source", got.ID(), err)
	}
	got, err = Resolve(svc, contract.KindOutline, nil)
	if err != nil || got.ID().String() != "outline" {
		t.Fatalf("Resolve(outline, nil) = %v, %v; want the outline source", got.ID(), err)
	}
	if _, err := Resolve(svc, contract.KindKiwi, new("outline")); !errors.Is(err, contract.ErrWrongSourceKind) {
		t.Fatalf("Resolve(kiwi, outline) error = %v, want ErrWrongSourceKind", err)
	}
	if _, err := Resolve(svc, contract.KindOutline, new("kiwi")); !errors.Is(err, contract.ErrWrongSourceKind) {
		t.Fatalf("Resolve(outline, kiwi) error = %v, want ErrWrongSourceKind", err)
	}
	if _, err := Resolve(svc, contract.KindKiwi, new("Kiwi")); !errors.Is(err, contract.ErrInvalidSourceID) {
		t.Fatalf("Resolve(kiwi, Kiwi) error = %v, want ErrInvalidSourceID", err)
	}
	if len(resolver.asked) != 0 {
		t.Fatalf("Resolve reached the gateway resolver: %v", resolver.asked)
	}
}

// TestDefaultRulePerKind checks the default rule for each kind: exactly one source of the kind, or the typed error that
// names the kind.
func TestDefaultRulePerKind(t *testing.T) {
	t.Parallel()

	two := kindedCatalog(t,
		kindedSource{"outline", contract.KindOutline},
		kindedSource{"kiwi-a", contract.KindKiwi},
		kindedSource{"kiwi-b", contract.KindKiwi},
	)
	svc, _ := kindedService(t, two, &fakeGateway{}, nil)
	if got, err := Resolve(svc, contract.KindOutline, nil); err != nil || got.ID().String() != "outline" {
		t.Fatalf("Resolve(outline, nil) with two kiwi sources = %v, %v", got.ID(), err)
	}
	_, err := Resolve(svc, contract.KindKiwi, nil)
	var amb contract.AmbiguousSourceError
	if !errors.As(err, &amb) || amb.Kind != contract.KindKiwi || len(amb.IDs) != 2 {
		t.Fatalf("Resolve(kiwi, nil) with two kiwi sources error = %v, want AmbiguousSourceError for kiwi", err)
	}

	outlineOnly := kindedCatalog(t, kindedSource{"outline", contract.KindOutline})
	svc, _ = kindedService(t, outlineOnly, &fakeGateway{}, nil)
	_, err = Resolve(svc, contract.KindKiwi, nil)
	var none contract.NoSourceOfKindError
	if !errors.As(err, &none) || none.Kind != contract.KindKiwi || err.Error() != "no kiwi source is configured" {
		t.Fatalf("Resolve(kiwi, nil) with no kiwi source error = %v, want NoSourceOfKindError for kiwi", err)
	}
	if _, err := Resolve(svc, contract.KindOutline, nil); err != nil {
		t.Fatalf("Resolve(outline, nil) = %v", err)
	}
}

// TestListGetAndExportTakeTheKind checks that the list, tree, and document use cases select by the kind they are given,
// and reach the gateway of that source only.
func TestListGetAndExportTakeTheKind(t *testing.T) {
	t.Parallel()

	cat := kindedCatalog(t,
		kindedSource{"outline", contract.KindOutline},
		kindedSource{"kiwi", contract.KindKiwi},
	)
	gw := &fakeGateway{
		collections: []contract.Collection{{ID: "product-3", Name: "Lending"}},
		tree:        []contract.TreeNode{{ID: "plan-1", Title: "", URL: "", ParentID: nil, Depth: 0}},
		doc:         contract.SourceDocument{ID: "case-12", Title: "Login works", Markdown: "x", URL: "", CollectionID: ""},
	}
	svc, resolver := kindedService(t, cat, gw, nil)

	if got, err := ListCollections(context.Background(), svc, contract.KindKiwi, nil); err != nil || len(got) != 1 {
		t.Fatalf("ListCollections(kiwi) = %v, %v", got, err)
	}
	if _, err := ListCollectionTree(context.Background(), svc, contract.KindKiwi, new("kiwi"), "product-3"); err != nil {
		t.Fatalf("ListCollectionTree(kiwi) error = %v", err)
	}
	if _, err := GetDocument(context.Background(), svc, contract.KindKiwi, nil, "case-12"); err != nil {
		t.Fatalf("GetDocument(kiwi) error = %v", err)
	}
	if len(resolver.asked) != 3 || resolver.asked[0] != "kiwi" {
		t.Fatalf("the resolver was asked for %v, want three calls for kiwi", resolver.asked)
	}
	if _, err := ListCollections(context.Background(), svc, contract.KindKiwi, new("outline")); !errors.Is(err, contract.ErrWrongSourceKind) {
		t.Fatalf("ListCollections(kiwi, outline) error = %v, want ErrWrongSourceKind", err)
	}
}

// TestReadTakesTheKindOfTheRow checks that a Kiwi row runs on a Kiwi source, and that the Outline catalog is not searched
// for it.
func TestReadTakesTheKindOfTheRow(t *testing.T) {
	t.Parallel()

	cat := kindedCatalog(t,
		kindedSource{"outline", contract.KindOutline},
		kindedSource{"kiwi", contract.KindKiwi},
	)
	reader := &fakeReader{reply: kiwiDocumentReply()}
	svc, resolver := kindedService(t, cat, &fakeGateway{}, reader)

	rec, err := Read(context.Background(), svc, contract.OpKiwiDocumentsGet, nil, map[string]any{"documentId": "case-12"})
	if err != nil {
		t.Fatalf("Read(kiwi.documents.get) error = %v", err)
	}
	if got := rec.Str("title"); got != "Login works" {
		t.Fatalf("title = %q, want Login works", got)
	}
	if len(reader.ops) != 1 || reader.ops[0] != contract.OpKiwiDocumentsGet || len(resolver.asked) != 1 || resolver.asked[0] != "kiwi" {
		t.Fatalf("reader ops %v, resolver asked %v; want the kiwi read only", reader.ops, resolver.asked)
	}
	if _, err = Read(context.Background(), svc, contract.OpKiwiDocumentsGet, new("outline"), map[string]any{"documentId": "case-12"}); !errors.Is(err, contract.ErrWrongSourceKind) {
		t.Fatalf("Read(kiwi row, outline) error = %v, want ErrWrongSourceKind", err)
	}

	outlineOnly := kindedCatalog(t, kindedSource{"outline", contract.KindOutline})
	svc, _ = kindedService(t, outlineOnly, &fakeGateway{}, reader)
	_, err = Read(context.Background(), svc, contract.OpKiwiProductsList, nil, nil)
	var none contract.NoSourceOfKindError
	if !errors.As(err, &none) || none.Kind != contract.KindKiwi {
		t.Fatalf("Read(kiwi row) with no kiwi source error = %v, want NoSourceOfKindError for kiwi", err)
	}
}

// TestRowOfRefusesAnUnknownOperation checks the guard that every use case runs first: an operation the catalog does not
// hold is ErrUnsupportedOperation, and a known operation is returned with its kind.
func TestRowOfRefusesAnUnknownOperation(t *testing.T) {
	t.Parallel()

	if _, _, err := rowOf(Service{}, contract.OperationID("nope.nope")); !errors.Is(err, contract.ErrUnsupportedOperation) {
		t.Fatalf("rowOf(unknown) error = %v, want ErrUnsupportedOperation", err)
	}
	row, kind, err := rowOf(Service{}, contract.OpKiwiPlansAddCase)
	if err != nil || kind != contract.KindKiwi || row.ID != contract.OpKiwiPlansAddCase {
		t.Fatalf("rowOf(kiwi.plans.add-case) = %v, %v, %v", row.ID, kind, err)
	}
}

// TestExportFileNameIsTheDocumentID checks that every kind names its export file by the document ID alone. The title never
// decides the name, so a second export of one document replaces the first, and two documents never share a file.
func TestExportFileNameIsTheDocumentID(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		kind  contract.SourceKind
		title string
		id    string
		want  string
	}{
		{"outline names the file by its ID", contract.KindOutline, "Getting Started", "doc-1", "doc-1.md"},
		{"outline ignores a title with no slug", contract.KindOutline, "!!!", "doc-1", "doc-1.md"},
		{"kiwi names the file by its case ID", contract.KindKiwi, "Login works", "case-12", "case-12.md"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			cat := kindedCatalog(t, kindedSource{"src", testCase.kind})
			gw := &fakeGateway{doc: contract.SourceDocument{ID: testCase.id, Title: testCase.title, Markdown: "Body.\n", URL: "", CollectionID: ""}}
			svc, _ := kindedService(t, cat, gw, nil)
			sink := newFakeSink()
			got, err := ExportDocument(context.Background(), svc, sink, testCase.kind, nil, testCase.id)
			if err != nil || got != testCase.want {
				t.Fatalf("ExportDocument(%s) = %q, %v; want %s", testCase.kind, got, err, testCase.want)
			}
			if _, ok := sink.bodies[testCase.want]; !ok {
				t.Fatalf("the file %s was not written", testCase.want)
			}
		})
	}
}

// TestExportDocumentNamesAKiwiCaseByID checks the whole export: the file of a Kiwi case is named by its ID, whatever its
// title.
func TestExportDocumentNamesAKiwiCaseByID(t *testing.T) {
	t.Parallel()

	cat := kindedCatalog(t, kindedSource{"kiwi", contract.KindKiwi})
	gw := &fakeGateway{doc: contract.SourceDocument{ID: "case-12", Title: "Login works", Markdown: "Body.\n", URL: "", CollectionID: ""}}
	svc, _ := kindedService(t, cat, gw, nil)
	sink := newFakeSink()
	got, err := ExportDocument(context.Background(), svc, sink, contract.KindKiwi, nil, "case-12")
	const want = "case-12.md"
	if err != nil || got != want {
		t.Fatalf("ExportDocument(kiwi) = %q, %v; want %s", got, err, want)
	}
	if _, ok := sink.bodies[want]; !ok {
		t.Fatalf("the file %s was not written", want)
	}
}
