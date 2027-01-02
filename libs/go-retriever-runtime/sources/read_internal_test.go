package sources

import (
	"context"
	"errors"
	"reflect"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// readService returns a service over one outline source whose reader is reader.
func readService(t *testing.T, reader *fakeReader) (Service, *fakeResolver) {
	t.Helper()
	svc, res := outlineService(t, &fakeGateway{})
	res.reader = reader
	return svc, res
}

// documentPage is a reply the list operations of the catalog accept.
func documentPage() contract.Record {
	return contract.NewList([]contract.Record{contract.NewRecord(
		contract.Field{Name: "id", Value: "doc-1"},
		contract.Field{Name: "title", Value: "Getting Started"},
		contract.Field{Name: "url", Value: "/doc/getting-started"},
		contract.Field{Name: "collectionId", Value: "123e4567-e89b-12d3-a456-426614174000"},
		contract.Field{Name: "createdAt", Value: "2026-01-01T00:00:00Z"}, contract.Field{Name: "updatedAt", Value: "2026-01-02T00:00:00Z"},
		contract.Field{Name: "publishedAt", Value: nil},
	)})
}

// docObject is a reply the object operations of the catalog accept for documents.get.
func docObject() contract.Record {
	return contract.NewRecord(
		contract.Field{Name: "id", Value: "doc-1"},
		contract.Field{Name: "title", Value: "Getting Started"},
		contract.Field{Name: "url", Value: "/doc/getting-started"},
		contract.Field{Name: "collectionId", Value: "col-1"},
		contract.Field{Name: "revision", Value: 1},
		contract.Field{Name: "createdAt", Value: "2026-01-01T00:00:00Z"}, contract.Field{Name: "updatedAt", Value: "2026-01-02T00:00:00Z"}, contract.Field{Name: "publishedAt", Value: nil},
		contract.Field{Name: "markdown", Value: "text"},
	)
}

func TestReadRefusesEveryBadArgumentBeforeAnySourceIsAsked(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		op   contract.OperationID
		raw  map[string]any
		want error
	}{
		{"an unknown operation", contract.OperationID("nope.nope"), nil, contract.ErrUnsupportedOperation},
		{"a document ID with a dot", contract.OpDocumentsGet, map[string]any{"documentId": "a.b"}, contract.ErrInvalidDocumentID},
		{"a limit of 101", contract.OpDocumentsList, map[string]any{"limit": 101}, contract.ErrInvalidLimit},
		{"a negative offset", contract.OpDocumentsList, map[string]any{"offset": -1}, contract.ErrInvalidOffset},
		{"a blank query", contract.OpDocumentsSearch, map[string]any{"query": " "}, contract.ErrInvalidQuery},
		{"a list collection that is a urlId", contract.OpDocumentsList, map[string]any{"collectionId": "col-1"}, contract.ErrInvalidCollectionID},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			reader := &fakeReader{reply: documentPage()}
			svc, res := readService(t, reader)
			if _, err := Read(context.Background(), svc, testCase.op, nil, testCase.raw); !errors.Is(err, testCase.want) {
				t.Fatalf("error = %v, want %v", err, testCase.want)
			}
			if len(res.asked) != 0 || len(reader.ops) != 0 {
				t.Fatalf("a bad call reached the source: asked %v, reader ran %v", res.asked, reader.ops)
			}
		})
	}
}

func TestReadBindsTheArgumentsAndCallsTheReaderWithThem(t *testing.T) {
	t.Parallel()

	reader := &fakeReader{reply: documentPage()}
	svc, _ := readService(t, reader)
	raw := map[string]any{"collectionId": "123e4567-e89b-12d3-a456-426614174000", "limit": 10}
	reply, err := Read(context.Background(), svc, contract.OpDocumentsList, nil, raw)
	if err != nil {
		t.Fatalf("Read = %v", err)
	}
	if !reply.IsList() || len(reply.Items()) != 1 {
		t.Fatalf("reply = %+v, want one document", reply)
	}
	if !reflect.DeepEqual(reader.ops, []contract.OperationID{contract.OpDocumentsList}) {
		t.Fatalf("reader ops = %v", reader.ops)
	}
	got := reader.args[0]
	if got.String("collectionId") != "123e4567-e89b-12d3-a456-426614174000" || got.Int("limit") != 10 || got.Int("offset") != 0 {
		t.Fatalf("bound args = collectionId %q limit %d offset %d", got.String("collectionId"), got.Int("limit"), got.Int("offset"))
	}
}

func TestReadWithANamedSourceAsksThatSourceOnly(t *testing.T) {
	t.Parallel()

	reader := &fakeReader{reply: docObject()}
	svc, res := readService(t, reader)
	id := "outline"
	if _, err := Read(context.Background(), svc, contract.OpDocumentsGet, &id, map[string]any{"documentId": "doc-1"}); err != nil {
		t.Fatalf("Read = %v", err)
	}
	if !reflect.DeepEqual(res.asked, []string{"outline"}) {
		t.Fatalf("asked sources = %v, want only outline", res.asked)
	}
}

func TestReadStopsAtAnUnknownOrInvalidSourceID(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"Outline", "a--b", "missing"} {
		reader := &fakeReader{reply: docObject()}
		svc, res := readService(t, reader)
		src := bad
		_, err := Read(context.Background(), svc, contract.OpAuthWhoami, &src, nil)
		if err == nil {
			t.Fatalf("source %q: no error", bad)
		}
		if len(reader.ops) != 0 {
			t.Fatalf("source %q reached the reader", bad)
		}
		if bad == "Outline" && len(res.asked) != 0 {
			t.Fatalf("a bad source name reached For: %v", res.asked)
		}
	}
}

func TestReadReportsAMissingOrFailingReader(t *testing.T) {
	t.Parallel()

	svc, _ := readService(t, nil)
	if _, err := Read(context.Background(), svc, contract.OpAuthWhoami, nil, nil); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("a source with no reader: error = %v, want ErrUnsupportedSource", err)
	}

	failing := &fakeReader{err: contract.ErrOperationUnavailable}
	svc, _ = readService(t, failing)
	if _, err := Read(context.Background(), svc, contract.OpAuthWhoami, nil, nil); !errors.Is(err, contract.ErrOperationUnavailable) {
		t.Fatalf("a failing reader: error = %v, want ErrOperationUnavailable", err)
	}
}

// TestReadRefusesAReplyOfTheWrongShape covers finding A7: a reader whose reply part is missing or of the wrong shape
// yields ErrUnexpectedResponse, never a value a caller would dereference.
func TestReadRefusesAReplyOfTheWrongShape(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		op    contract.OperationID
		raw   map[string]any
		reply contract.Record
	}{
		{"an object for a list operation", contract.OpDocumentsList, nil, docObject()},
		{"a list for an object operation", contract.OpDocumentsGet, map[string]any{"documentId": "doc-1"}, documentPage()},
		{"an empty reply for an object operation", contract.OpCollectionsInfo, map[string]any{"collectionId": "col-1"}, contract.Record{}},
		{
			"an object missing a declared field", contract.OpDocumentsGet,
			map[string]any{"documentId": "doc-1"},
			contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"}),
		},
		// F5: the check reaches every item of a list, not only the list. An item that misses a declared field is the
		// same defect as an object that does.
		{
			"a list whose item misses a declared field", contract.OpDocumentsList, nil,
			contract.NewList([]contract.Record{contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"})}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			svc, _ := readService(t, &fakeReader{reply: tc.reply})
			if _, err := Read(context.Background(), svc, tc.op, nil, tc.raw); !errors.Is(err, contract.ErrUnexpectedResponse) {
				t.Fatalf("error = %v, want ErrUnexpectedResponse", err)
			}
		})
	}
}
