package sources

import (
	"context"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
)

// TestExportDocumentRefusesAnUnknownSourceBeforeAnyFetch checks that a source ID the catalog does not hold stops the
// export before the gateway is called and before the sink is used.
func TestExportDocumentRefusesAnUnknownSourceBeforeAnyFetch(t *testing.T) {
	t.Parallel()

	cat := kindedCatalog(t, kindedSource{"outline", domain.KindOutline})
	gateway := &fakeGateway{doc: domain.SourceDocument{ID: "doc-1", Title: "Doc", Markdown: "Body.\n", URL: "", CollectionID: ""}}
	svc, _ := kindedService(t, cat, gateway, nil)
	sink := newFakeSink()

	_, err := ExportDocument(context.Background(), svc, sink, domain.KindOutline, new("missing"), "doc-1")
	if err == nil {
		t.Fatal("ExportDocument with an unknown source returned no error")
	}
	if len(gateway.calls) != 0 || len(sink.names) != 0 {
		t.Fatalf("calls = %v, writes = %v; want none", gateway.calls, sink.names)
	}
}
