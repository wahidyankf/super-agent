package cli

import (
	"bytes"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// pagedDocuments returns the documents.list row and a list of one document that is paged at the given page.
func pagedDocuments(t *testing.T, page contract.Page) (operations.Row, contract.Record) {
	t.Helper()
	row, ok := operations.Lookup(contract.OpDocumentsList)
	if !ok {
		t.Fatal("no documents.list row")
	}
	doc := contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"}, contract.Field{Name: "title", Value: "Plan"})
	return row, contract.NewList([]contract.Record{doc}).WithPage(page)
}

// TestTextOfAFullPageNamesTheNextOffset checks that a list page with more rows to come names the offset of the next page,
// and that a last page names none.
func TestTextOfAFullPageNamesTheNextOffset(t *testing.T) {
	t.Parallel()
	row, full := pagedDocuments(t, contract.NewPage(0, 1, 1))
	var buf bytes.Buffer
	writeText(&buf, row, full)
	if !strings.Contains(buf.String(), "More rows may follow. Next page: --offset 1") {
		t.Fatalf("text of a full page = %q, want the next offset", buf.String())
	}

	row, last := pagedDocuments(t, contract.NewPage(0, 5, 1))
	buf.Reset()
	writeText(&buf, row, last)
	if strings.Contains(buf.String(), "--offset") {
		t.Fatalf("text of a last page = %q, want no next offset", buf.String())
	}
}

// TestJSONOfAPagedListCarriesHasMoreAndTheNextOffset checks the JSON document of a paged list: has_more is always there,
// and next_offset only when more rows may follow.
func TestJSONOfAPagedListCarriesHasMoreAndTheNextOffset(t *testing.T) {
	t.Parallel()
	row, full := pagedDocuments(t, contract.NewPage(10, 1, 1))
	doc := jsonDocument(row, full)
	if doc["has_more"] != true || doc["next_offset"] != 11 {
		t.Fatalf("JSON of a full page = %v, want has_more true and next_offset 11", doc)
	}

	row, last := pagedDocuments(t, contract.NewPage(10, 5, 1))
	doc = jsonDocument(row, last)
	if doc["has_more"] != false {
		t.Fatalf("JSON of a last page = %v, want has_more false", doc)
	}
	if _, ok := doc["next_offset"]; ok {
		t.Fatalf("JSON of a last page = %v, want no next_offset", doc)
	}
}

// TestUnpagedListsKeepTheirOldText checks that a list with no paging prints no continuation and no paging keys.
func TestUnpagedListsKeepTheirOldText(t *testing.T) {
	t.Parallel()
	row, ok := operations.Lookup(contract.OpDocumentsList)
	if !ok {
		t.Fatal("no documents.list row")
	}
	doc := contract.NewRecord(contract.Field{Name: "id", Value: "doc-1"})
	rec := contract.NewList([]contract.Record{doc})
	var b bytes.Buffer
	writeText(&b, row, rec)
	if strings.Contains(b.String(), "More rows") {
		t.Fatalf("an unpaged list printed a continuation: %q", b.String())
	}
	if _, ok := jsonDocument(row, rec)["has_more"]; ok {
		t.Fatal("an unpaged list carries has_more")
	}
}
