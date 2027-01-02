package sources

import (
	"context"
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

func TestListCollectionsUsesTheSelectedSource(t *testing.T) {
	t.Parallel()

	gw := &fakeGateway{collections: []contract.Collection{{ID: "col-1", Name: "Team"}}}
	svc, resolver := outlineService(t, gw)
	got, err := ListCollections(context.Background(), svc, contract.KindOutline, new("outline"))
	if err != nil || len(got) != 1 || got[0].ID != "col-1" {
		t.Fatalf("ListCollections = %v, %v", got, err)
	}
	if len(resolver.asked) != 1 || resolver.asked[0] != "outline" {
		t.Fatalf("resolver was asked for %v, want [outline]", resolver.asked)
	}
}

func TestListCollectionsWithNoSourceUsesTheOnlyOutlineSource(t *testing.T) {
	t.Parallel()

	gw := &fakeGateway{collections: []contract.Collection{{ID: "col-1", Name: "Team"}}}
	svc, _ := outlineService(t, gw)
	if got, err := ListCollections(context.Background(), svc, contract.KindOutline, nil); err != nil || len(got) != 1 {
		t.Fatalf("ListCollections(nil) = %v, %v", got, err)
	}
}

func TestSourceErrorsStopBeforeAnyGatewayCall(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  *string
		ids     []string
		wantErr error
	}{
		{name: "an invalid source ID", source: new("Outline"), ids: []string{"outline"}, wantErr: contract.ErrInvalidSourceID},
		{name: "an unknown source ID", source: new("rnd"), ids: []string{"outline"}, wantErr: contract.ErrUnknownSource},
		{name: "an omitted source with two outline sources", source: nil, ids: []string{"outline", "outline-engineering"}, wantErr: nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			gateway := &fakeGateway{}
			gws := map[string]ports.SourceGateway{}
			for _, id := range testCase.ids {
				gws[id] = gateway
			}
			svc, resolver := serviceOf(t, gws)
			_, err := ListCollections(context.Background(), svc, contract.KindOutline, testCase.source)
			if err == nil || (testCase.wantErr != nil && !errors.Is(err, testCase.wantErr)) {
				t.Fatalf("ListCollections error = %v, want %v", err, testCase.wantErr)
			}
			var amb contract.AmbiguousSourceError
			if testCase.source == nil && !errors.As(err, &amb) {
				t.Fatalf("omitted source error = %v, want AmbiguousSourceError", err)
			}
			if len(resolver.asked) != 0 || len(gateway.calls) != 0 {
				t.Fatalf("a bad source reached the resolver %v or the gateway %v", resolver.asked, gateway.calls)
			}
		})
	}
}

func TestListCollectionTreeValidatesTheCollectionBeforeTheGateway(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		id        string
		wantErr   error
		wantCalls []string
	}{
		{name: "a dotted collection ID is invalid and sends no request", id: "col.1", wantErr: contract.ErrInvalidCollectionID},
		{name: "an empty collection ID is invalid and sends no request", id: "", wantErr: contract.ErrInvalidCollectionID},
		{name: "a valid collection ID reaches the gateway once", id: "col-1", wantCalls: []string{"tree:col-1"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			gateway := &fakeGateway{tree: []contract.TreeNode{{ID: "doc-1", Title: "Root", URL: "", ParentID: nil, Depth: 0}}}
			svc, resolver := outlineService(t, gateway)
			got, err := ListCollectionTree(context.Background(), svc, contract.KindOutline, new("outline"), testCase.id)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) || len(gateway.calls) != 0 || len(resolver.asked) != 0 {
					t.Fatalf("error = %v, calls = %v, asked = %v", err, gateway.calls, resolver.asked)
				}
				return
			}
			if err != nil || len(got) != 1 || len(gateway.calls) != 1 || gateway.calls[0] != testCase.wantCalls[0] {
				t.Fatalf("tree = %v, err = %v, calls = %v", got, err, gateway.calls)
			}
		})
	}
}

func TestListCollectionTreePassesGatewayErrors(t *testing.T) {
	t.Parallel()

	svc, _ := outlineService(t, &fakeGateway{err: contract.ErrCollectionNotFound})
	if _, err := ListCollectionTree(context.Background(), svc, contract.KindOutline, new("outline"), "col-missing"); !errors.Is(err, contract.ErrCollectionNotFound) {
		t.Fatalf("error = %v, want ErrCollectionNotFound", err)
	}
}

func TestGetDocumentValidatesTheDocumentBeforeTheGateway(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		id        string
		wantErr   error
		wantCalls []string
	}{
		{name: "a dotted document ID is invalid and sends no request", id: "doc.1", wantErr: contract.ErrInvalidDocumentID},
		{name: "a semicolon in the document ID is invalid", id: "doc;ls", wantErr: contract.ErrInvalidDocumentID},
		{name: "a valid document ID reaches the gateway once", id: "doc-1", wantCalls: []string{"doc:doc-1"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			gateway := &fakeGateway{doc: contract.SourceDocument{ID: "doc-1", Title: "Getting Started", URL: "", Markdown: "", CollectionID: ""}}
			svc, _ := outlineService(t, gateway)
			doc, err := GetDocument(context.Background(), svc, contract.KindOutline, new("outline"), testCase.id)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) || len(gateway.calls) != 0 {
					t.Fatalf("error = %v, calls = %v", err, gateway.calls)
				}
				return
			}
			if err != nil || doc.Title != "Getting Started" || len(gateway.calls) != 1 || gateway.calls[0] != testCase.wantCalls[0] {
				t.Fatalf("doc = %+v, err = %v, calls = %v", doc, err, gateway.calls)
			}
		})
	}
}

func TestGetDocumentMissingReturnsNotFound(t *testing.T) {
	t.Parallel()

	svc, _ := outlineService(t, &fakeGateway{err: contract.ErrDocumentNotFound})
	if _, err := GetDocument(context.Background(), svc, contract.KindOutline, new("outline"), "doc-missing"); !errors.Is(err, contract.ErrDocumentNotFound) {
		t.Fatalf("error = %v, want ErrDocumentNotFound", err)
	}
}

// badSourceCase is a source argument that must stop a use case before any gateway call.
type badSourceCase struct {
	name          string
	source        *string
	ids           []string
	wantErr       error
	wantAmbiguous bool
}

// badSourceCases are the arguments every source-scoped use case must refuse with zero gateway calls: an invalid ID,
// an unknown ID, and an omitted source when two outline sources exist.
func badSourceCases() []badSourceCase {
	return []badSourceCase{
		{name: "an invalid source ID", source: new("Outline"), ids: []string{"outline"}, wantErr: contract.ErrInvalidSourceID},
		{name: "an unknown source ID", source: new("rnd"), ids: []string{"outline"}, wantErr: contract.ErrUnknownSource},
		{name: "an omitted source with two outline sources", source: nil, ids: []string{"outline", "outline-engineering"}, wantAmbiguous: true},
	}
}

// gatewaysFor maps every ID to gw, so each source of the catalog is served by the same recording gateway.
func gatewaysFor(gw ports.SourceGateway, ids []string) map[string]ports.SourceGateway {
	gws := map[string]ports.SourceGateway{}
	for _, id := range ids {
		gws[id] = gw
	}
	return gws
}

// checkBadSourceError fails the test unless err is the case's refusal.
func checkBadSourceError(t *testing.T, testCase badSourceCase, err error) {
	t.Helper()
	if testCase.wantAmbiguous {
		if _, ok := errors.AsType[contract.AmbiguousSourceError](err); !ok {
			t.Fatalf("error = %v, want AmbiguousSourceError", err)
		}
		return
	}
	if !errors.Is(err, testCase.wantErr) {
		t.Fatalf("error = %v, want %v", err, testCase.wantErr)
	}
}

func TestListCollectionTreeStopsOnABadSourceBeforeTheGateway(t *testing.T) {
	t.Parallel()

	for _, badSourceCase := range badSourceCases() {
		t.Run(badSourceCase.name, func(t *testing.T) {
			t.Parallel()

			gw := &fakeGateway{tree: []contract.TreeNode{{ID: "doc-1", Title: "Root", URL: "", ParentID: nil, Depth: 0}}}
			svc, resolver := serviceOf(t, gatewaysFor(gw, badSourceCase.ids))
			_, err := ListCollectionTree(context.Background(), svc, contract.KindOutline, badSourceCase.source, "col-1")
			checkBadSourceError(t, badSourceCase, err)
			if len(resolver.asked) != 0 || len(gw.calls) != 0 {
				t.Fatalf("a bad source reached the resolver %v or the gateway %v", resolver.asked, gw.calls)
			}
		})
	}
}

func TestGetDocumentStopsOnABadSourceBeforeTheGateway(t *testing.T) {
	t.Parallel()

	for _, badSourceCase := range badSourceCases() {
		t.Run(badSourceCase.name, func(t *testing.T) {
			t.Parallel()

			gw := &fakeGateway{doc: contract.SourceDocument{ID: "doc-1", Title: "Getting Started", URL: "", Markdown: "", CollectionID: ""}}
			svc, resolver := serviceOf(t, gatewaysFor(gw, badSourceCase.ids))
			_, err := GetDocument(context.Background(), svc, contract.KindOutline, badSourceCase.source, "doc-1")
			checkBadSourceError(t, badSourceCase, err)
			if len(resolver.asked) != 0 || len(gw.calls) != 0 {
				t.Fatalf("a bad source reached the resolver %v or the gateway %v", resolver.asked, gw.calls)
			}
		})
	}
}

func TestNilGatewayIsUnsupported(t *testing.T) {
	t.Parallel()

	svc, _ := serviceOf(t, map[string]ports.SourceGateway{"outline": nil})
	if _, err := ListCollections(context.Background(), svc, contract.KindOutline, new("outline")); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("error = %v, want ErrUnsupportedSource", err)
	}
}

// TestEveryUseCaseStopsWhenTheResolverHasNoGateway checks that each use case that needs a gateway returns the
// resolver error, and that an export writes nothing when the gateway is missing.
func TestEveryUseCaseStopsWhenTheResolverHasNoGateway(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc, _ := serviceOf(t, map[string]ports.SourceGateway{"outline": nil})
	sink := newFakeSink()

	if _, err := ListCollectionTree(ctx, svc, contract.KindOutline, new("outline"), "col-1"); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("ListCollectionTree error = %v, want ErrUnsupportedSource", err)
	}
	if _, err := GetDocument(ctx, svc, contract.KindOutline, new("outline"), "doc-1"); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("GetDocument error = %v, want ErrUnsupportedSource", err)
	}
	if _, err := ExportDocument(ctx, svc, sink, contract.KindOutline, new("outline"), "doc-1"); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("ExportDocument error = %v, want ErrUnsupportedSource", err)
	}
	if len(sink.names) != 0 {
		t.Fatalf("a refused export wrote %v", sink.names)
	}
}
