package sources

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// TestWithPageNamesTheNextPageOfAPagedListOnly checks the page of a read: a paged list gets the continuation of its page,
// from the offset and the limit of the call, and a list without those parameters or a reply that is not a list keeps no
// page.
func TestWithPageNamesTheNextPageOfAPagedListOnly(t *testing.T) {
	t.Parallel()

	documents, found := operations.Lookup(contract.OpDocumentsList)
	if !found {
		t.Fatal("no documents.list row")
	}
	collections, found := operations.Lookup(contract.OpCollectionsList)
	if !found {
		t.Fatal("no collections.list row")
	}
	page := contract.NewList([]contract.Record{contract.NewRecord(contract.Field{Name: "id", Value: "a"})})
	args := contract.NewArgs(map[string]any{"offset": 20, "limit": 1})

	got := withPage(documents, args, page)
	p, found := got.Page()
	if !found || p.Offset != 20 || !p.HasMore || p.NextOffset != 21 {
		t.Fatalf("paged list page = %+v, %v; want more rows at 21 after offset 20", p, found)
	}

	if _, ok := withPage(collections, args, page).Page(); ok {
		t.Fatal("a list with no offset and limit parameter got a page")
	}
	object := contract.NewRecord(contract.Field{Name: "id", Value: "a"})
	if _, ok := withPage(documents, args, object).Page(); ok {
		t.Fatal("a reply that is not a list got a page")
	}
}
