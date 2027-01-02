package sources

import (
	"context"
	"errors"
	"reflect"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// writeService returns a service over one outline source, whose writer is writer. The writer is served
// through the resolver, so a test can see whether the use case asked for it.
func writeService(t *testing.T, writer *fakeWriter) (Service, *fakeResolver) {
	t.Helper()
	ident, err := contract.NewSourceID("outline")
	if err != nil {
		t.Fatalf("NewSourceID: %v", err)
	}
	endpoint, err := contract.NewEndpoint("https://wiki0.example.com")
	if err != nil {
		t.Fatalf("NewEndpoint: %v", err)
	}
	ref, err := contract.NewCredentialRef("KEY0_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	tags := mustTagSet(t)
	cat, err := contract.NewCatalog([]contract.Source{contract.NewSource(ident, contract.KindOutline, tags, endpoint, ref)})
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	res := &fakeResolver{gateways: map[string]ports.SourceGateway{"outline": &fakeGateway{}}, writer: writer}
	return Service{Catalog: cat, Gateways: res}, res
}

// writtenDocument is a reply the documents.update row accepts: a document with its revision.
func writtenDocument() contract.Record {
	return contract.NewRecord(
		contract.Field{Name: "id", Value: "doc-1"},
		contract.Field{Name: "title", Value: "Getting Started"},
		contract.Field{Name: "url", Value: "/doc/getting-started"},
		contract.Field{Name: "collectionId", Value: "col-1"},
		contract.Field{Name: "revision", Value: 3},
		contract.Field{Name: "createdAt", Value: "2026-01-01T00:00:00Z"}, contract.Field{Name: "updatedAt", Value: "2026-01-02T00:00:00Z"}, contract.Field{Name: "publishedAt", Value: nil},
	)
}

func TestWriteRefusesEveryBadCallBeforeAnySourceIsAskedOrAnyRequestIsMade(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		op     contract.OperationID
		source *string
		raw    map[string]any
		want   error
	}{
		{"a read operation", contract.OpDocumentsList, new("outline"), nil, contract.ErrWrongOperationClass},
		{"an unknown operation", contract.OperationID("nope.nope"), new("outline"), nil, contract.ErrUnsupportedOperation},
		{"no source named", contract.OpDocumentsUpdate, nil, map[string]any{"documentId": "doc-1", "title": "New"}, contract.ErrSourceRequired},
		{"a source ID that is not a slug", contract.OpDocumentsUpdate, new("Outline"), map[string]any{"documentId": "doc-1", "title": "New"}, contract.ErrInvalidSourceID},
		{"a document ID with a dot", contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "a.b"}, contract.ErrInvalidDocumentID},
		{"no document named", contract.OpDocumentsUpdate, new("outline"), map[string]any{}, contract.ErrMissingArgument},
		{"an argument the row does not declare", contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "bogus": 1}, contract.ErrUnknownArgument},
		{"an edit mode outside the list", contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "editMode": "merge"}, contract.ErrInvalidEnum},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			writer := &fakeWriter{reply: writtenDocument()}
			svc, res := writeService(t, writer)
			if _, err := Write(context.Background(), svc, testCase.op, testCase.source, testCase.raw); !errors.Is(err, testCase.want) {
				t.Fatalf("error = %v, want %v", err, testCase.want)
			}
			if len(res.asked) != 0 || len(writer.ops) != 0 {
				t.Fatalf("a bad call reached the source: asked %v, writer ran %v", res.asked, writer.ops)
			}
		})
	}
}

// TestWriteCallsTheWriterWithTheBoundArgsAndReturnsItsReply checks the call: the bound arguments reach the writer,
// and its reply comes back when it has the row's shape.
func TestWriteCallsTheWriterWithTheBoundArgsAndReturnsItsReply(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{reply: writtenDocument()}
	svc, res := writeService(t, writer)
	reply, err := Write(context.Background(), svc, contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "title": "New"})
	if err != nil {
		t.Fatalf("Write = %v", err)
	}
	if got := reply.Str("id"); got != "doc-1" {
		t.Fatalf("reply id = %q", got)
	}
	if !reflect.DeepEqual(res.asked, []string{"outline"}) {
		t.Fatalf("asked sources = %v, want only outline", res.asked)
	}
	if !reflect.DeepEqual(writer.ops, []contract.OperationID{contract.OpDocumentsUpdate}) {
		t.Fatalf("writer ops = %v", writer.ops)
	}
	if got := writer.args[0].String("documentId"); got != "doc-1" {
		t.Fatalf("bound documentId = %q", got)
	}
	if got := writer.args[0].String("title"); got != "New" {
		t.Fatalf("bound title = %q", got)
	}
}

// TestWriteAcceptsAListReplyForAListRow checks that a list row (documents.move answers the documents that moved) takes
// a list reply, and that each item holds the declared fields.
func TestWriteAcceptsAListReplyForAListRow(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{reply: contract.NewList([]contract.Record{writtenDocument()})}
	svc, _ := writeService(t, writer)
	reply, err := Write(context.Background(), svc, contract.OpDocumentsMove, new("outline"), map[string]any{"documentId": "doc-1"})
	if err != nil {
		t.Fatalf("Write = %v", err)
	}
	if !reply.IsList() || len(reply.Items()) != 1 {
		t.Fatalf("reply = %+v, want one document", reply)
	}
}

// TestWriteRefusesAReplyOfTheWrongShape covers a writer whose reply part is missing or of the wrong shape: the caller
// gets ErrWriteOutcomeUnknown, because the request was sent and the change may have run, and never a value it would
// dereference.
func TestWriteRefusesAReplyOfTheWrongShape(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		op    contract.OperationID
		reply contract.Record
	}{
		{
			"an object missing a declared field", contract.OpDocumentsUpdate,
			contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"}),
		},
		{
			"a list for an object row", contract.OpDocumentsUpdate,
			contract.NewList([]contract.Record{writtenDocument()}),
		},
		{"an object for a list row", contract.OpDocumentsMove, writtenDocument()},
		{
			"a list item missing a declared field", contract.OpDocumentsMove,
			contract.NewList([]contract.Record{contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"})}),
		},
	}
	for _, caseRow := range cases {
		t.Run(caseRow.name, func(t *testing.T) {
			t.Parallel()

			svc, _ := writeService(t, &fakeWriter{reply: caseRow.reply})
			raw := map[string]any{"documentId": "doc-1"}
			if caseRow.op == contract.OpDocumentsUpdate {
				raw["title"] = "New"
			}
			if _, err := Write(context.Background(), svc, caseRow.op, new("outline"), raw); !errors.Is(err, contract.ErrWriteOutcomeUnknown) {
				t.Fatalf("error = %v, want ErrWriteOutcomeUnknown", err)
			}
		})
	}
}

// TestWriteReturnsTheWritersErrors checks that an error of the writer reaches the caller unchanged: a timed out write
// stays ErrWriteOutcomeUnknown, and a conflict stays ErrDocumentConflict.
func TestWriteReturnsTheWritersErrors(t *testing.T) {
	t.Parallel()

	for _, want := range []error{contract.ErrWriteOutcomeUnknown, contract.ErrDocumentConflict} {
		svc, _ := writeService(t, &fakeWriter{err: want})
		if _, err := Write(context.Background(), svc, contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "title": "New"}); !errors.Is(err, want) {
			t.Fatalf("error = %v, want %v", err, want)
		}
	}
}

// TestWriteReportsAMissingWriter checks that a source with no writer is unsupported, and that the call stops there.
func TestWriteReportsAMissingWriter(t *testing.T) {
	t.Parallel()

	svc, _ := writeService(t, nil)
	if _, err := Write(context.Background(), svc, contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "title": "New"}); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("error = %v, want ErrUnsupportedSource", err)
	}
}

// TestWriteRefusesEveryCallInReadOnlyModeBeforeAnyLookup checks the read-only switch: a write is refused as read-only
// before the row is looked up, before a source is named or selected, and before any gateway call, whatever the call.
func TestWriteRefusesEveryCallInReadOnlyModeBeforeAnyLookup(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		op     contract.OperationID
		source *string
		raw    map[string]any
	}{
		{"a valid change", contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "title": "New"}},
		{"a change that names no source", contract.OpDocumentsUpdate, nil, map[string]any{"documentId": "doc-1", "title": "New"}},
		{"a change with no document named", contract.OpDocumentsUpdate, new("outline"), map[string]any{}},
		{"a read operation", contract.OpDocumentsList, new("outline"), nil},
		{"an unknown operation", contract.OperationID("nope.nope"), new("outline"), nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			writer := &fakeWriter{reply: writtenDocument()}
			svc, res := writeService(t, writer)
			svc.ReadOnly = true
			if _, err := Write(context.Background(), svc, testCase.op, testCase.source, testCase.raw); !errors.Is(err, contract.ErrReadOnly) {
				t.Fatalf("error = %v, want ErrReadOnly", err)
			}
			if len(res.asked) != 0 || len(writer.ops) != 0 {
				t.Fatalf("a read-only call reached the source: asked %v, writer ran %v", res.asked, writer.ops)
			}
		})
	}
}

// TestReadOnlyLeavesTheReadsOpen checks that read-only mode refuses writes only: a read of the same service still
// reaches its gateway and returns its answer.
func TestReadOnlyLeavesTheReadsOpen(t *testing.T) {
	t.Parallel()

	gateway := &fakeGateway{}
	svc, _ := outlineService(t, gateway)
	svc.ReadOnly = true
	if _, err := ListCollections(context.Background(), svc, contract.KindOutline, new("outline")); err != nil {
		t.Fatalf("ListCollections in read-only mode = %v, want nil", err)
	}
	if !reflect.DeepEqual(gateway.calls, []string{"collections"}) {
		t.Fatalf("gateway calls = %v, want one collections call", gateway.calls)
	}
}
