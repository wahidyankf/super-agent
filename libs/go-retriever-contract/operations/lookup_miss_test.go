package operations_test

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// TestLookupReportsAnUnknownOperation checks the miss branch: an ID that no row names returns no row and false.
func TestLookupReportsAnUnknownOperation(t *testing.T) {
	t.Parallel()

	row, found := operations.Lookup(contract.OperationID("no.such.operation"))
	if found {
		t.Fatalf("Lookup of an unknown ID found row %+v", row)
	}
	if row.ID != "" {
		t.Errorf("Lookup of an unknown ID returned a non-zero row %+v", row)
	}
}
