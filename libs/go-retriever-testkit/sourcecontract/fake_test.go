package sourcecontract_test

import (
	"context"
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/sourcecontract"
)

// TestFakeGatewayPassesTheSourceContract runs the shared contract suite against the
// in-memory fake, the unit-level implementation of ports.SourceGateway.
func TestFakeGatewayPassesTheSourceContract(t *testing.T) {
	t.Parallel()

	sourcecontract.Run(t, func(_ *testing.T, w sourcecontract.Wiring) ports.SourceGateway {
		return sourcecontract.NewFake(w)
	})
}

// standardFake returns the fake over the standard dataset with no fault.
func standardFake() sourcecontract.Gateway { //nolint:ireturn // the tests use the fake through the gateway ports it implements
	return sourcecontract.NewFake(sourcecontract.Wiring{Dataset: sourcecontract.StandardDataset(), Fault: sourcecontract.FaultNone})
}

// TestFakeReadRefusesAnOperationItDoesNotServe checks that the fake answers an operation outside its dataset with
// ErrUnsupportedOperation. The dataset holds no account, so auth.whoami is not served.
func TestFakeReadRefusesAnOperationItDoesNotServe(t *testing.T) {
	t.Parallel()

	_, err := standardFake().Read(context.Background(), contract.OpAuthWhoami, contract.NewArgs(nil))
	if !errors.Is(err, contract.ErrUnsupportedOperation) {
		t.Fatalf("Read(auth.whoami) error = %v, want ErrUnsupportedOperation", err)
	}
}

// TestFakeReadReportsAnUnknownCollectionForItsDocuments checks that collections.documents fails as not found for a
// collection the dataset does not hold.
func TestFakeReadReportsAnUnknownCollectionForItsDocuments(t *testing.T) {
	t.Parallel()

	_, err := standardFake().Read(context.Background(), contract.OpCollectionsDocuments,
		contract.NewArgs(map[string]any{"collectionId": "col-missing"}))
	if !errors.Is(err, contract.ErrCollectionNotFound) {
		t.Fatalf("Read(collections.documents) error = %v, want ErrCollectionNotFound", err)
	}
}

// TestFakeReadFiltersDocumentsByCollection checks that documents.list with a collection filter returns only the
// documents of that collection, and that the filter leaves the other collections out.
func TestFakeReadFiltersDocumentsByCollection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		collection string
		wantIDs    []string
	}{
		{name: "a collection with one document", collection: "col-03", wantIDs: []string{"doc-6"}},
		{name: "a collection with no document", collection: "col-empty", wantIDs: nil},
		{name: "no filter", collection: "", wantIDs: []string{"doc-1", "doc-2", "doc-3", "doc-4", "doc-5", "doc-6"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rec, err := standardFake().Read(context.Background(), contract.OpDocumentsList,
				contract.NewArgs(map[string]any{"collectionId": testCase.collection, "offset": 0, "limit": 25}))
			if err != nil {
				t.Fatalf("Read(documents.list): %v", err)
			}
			items := rec.Items()
			if len(items) != len(testCase.wantIDs) {
				t.Fatalf("documents.list returned %d documents, want %d", len(items), len(testCase.wantIDs))
			}
			for i, want := range testCase.wantIDs {
				if got := items[i].Str("id"); got != want {
					t.Fatalf("document %d = %q, want %q", i, got, want)
				}
			}
		})
	}
}
