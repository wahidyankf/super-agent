package mcp

import (
	"context"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// fakeGateway answers every source call from fields the test sets. It makes no network call.
type fakeGateway struct {
	collections []contract.Collection
	tree        []contract.TreeNode
	doc         contract.SourceDocument
	err         error
	calls       int
	// reply is the Record that Read returns for the list and account operations, and ops records the operations it was
	// asked to run. The other operations are answered from the typed fields above.
	reply contract.Record
	ops   []contract.OperationID
	// writeReply is the Record that Write returns. writes and writeArgs record each write the gateway was asked to run.
	writeReply contract.Record
	writes     []contract.OperationID
	writeArgs  []contract.Args
}

// Write records the write and its arguments, and answers with the configured reply or error.
func (g *fakeGateway) Write(_ context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	g.calls++
	g.writes = append(g.writes, op)
	g.writeArgs = append(g.writeArgs, args)
	if g.err != nil {
		return contract.Record{}, g.err
	}
	return g.writeReply, nil
}

// Read answers an operation from the configured fields, or with the configured error, and records the operation.
func (g *fakeGateway) Read(_ context.Context, opID contract.OperationID, _ contract.Args) (contract.Record, error) {
	g.calls++
	g.ops = append(g.ops, opID)
	if g.err != nil {
		return contract.Record{}, g.err
	}
	switch opID {
	case contract.OpCollectionsList:
		items := make([]contract.Record, 0, len(g.collections))
		for _, c := range g.collections {
			items = append(items, contract.NewRecord(contract.Field{Name: "id", Value: c.ID}, contract.Field{Name: "name", Value: c.Name}))
		}
		return contract.NewList(items), nil
	case contract.OpCollectionsDocuments:
		items := make([]contract.Record, 0, len(g.tree))
		for _, node := range g.tree {
			var parent any
			if node.ParentID != nil {
				parent = *node.ParentID
			}
			items = append(items, contract.NewRecord(
				contract.Field{Name: "id", Value: node.ID}, contract.Field{Name: "title", Value: node.Title},
				contract.Field{Name: "url", Value: node.URL}, contract.Field{Name: "parentId", Value: parent},
				contract.Field{Name: "depth", Value: node.Depth}))
		}
		return contract.NewList(items), nil
	case contract.OpDocumentsGet:
		return contract.NewRecord(
			contract.Field{Name: "id", Value: g.doc.ID}, contract.Field{Name: "title", Value: g.doc.Title},
			contract.Field{Name: "url", Value: g.doc.URL}, contract.Field{Name: "collectionId", Value: g.doc.CollectionID},
			contract.Field{Name: "revision", Value: 1}, contract.Field{Name: "createdAt", Value: "2026-01-01T00:00:00Z"}, contract.Field{Name: "updatedAt", Value: "2026-01-02T00:00:00Z"}, contract.Field{Name: "publishedAt", Value: nil}, contract.Field{Name: "markdown", Value: g.doc.Markdown}), nil
	case contract.OpCollectionsInfo:
		c := contract.Collection{ID: "", Name: ""}
		if len(g.collections) > 0 {
			c = g.collections[0]
		}
		return contract.NewRecord(contract.Field{Name: "id", Value: c.ID}, contract.Field{Name: "name", Value: c.Name}), nil
	}
	return g.reply, nil
}

// ListCollections returns the configured collections or the configured error.
func (g *fakeGateway) ListCollections(context.Context) ([]contract.Collection, error) {
	g.calls++
	return g.collections, g.err
}

// CollectionTree returns the configured nodes or the configured error.
func (g *fakeGateway) CollectionTree(context.Context, contract.CollectionID) ([]contract.TreeNode, error) {
	g.calls++
	return g.tree, g.err
}

// Document returns the configured document or the configured error.
func (g *fakeGateway) Document(context.Context, contract.DocumentID) (contract.SourceDocument, error) {
	g.calls++
	return g.doc, g.err
}

// fakeResolver hands every source the same gateway.
type fakeResolver struct {
	gw ports.SourceGateway
}

// For returns the one gateway the test configured.
func (r fakeResolver) For(contract.Source) (ports.SourceGateway, error) {
	return r.gw, nil
}

// Reader returns the configured gateway as a reader, when it can read operations.
func (r fakeResolver) Reader(contract.Source) (ports.SourceReader, error) {
	reader, ok := r.gw.(ports.SourceReader)
	if !ok {
		return nil, contract.ErrUnsupportedSource
	}
	return reader, nil
}

// Writer returns the configured gateway as a writer, when it can write operations.
func (r fakeResolver) Writer(contract.Source) (ports.SourceWriter, error) {
	writer, ok := r.gw.(ports.SourceWriter)
	if !ok {
		return nil, contract.ErrUnsupportedSource
	}
	return writer, nil
}

// mustSource builds a source from valid literals, failing the test on a bad literal.
func mustSource(t *testing.T, id string) contract.Source {
	t.Helper()
	sid, err := contract.NewSourceID(id)
	if err != nil {
		t.Fatal(err)
	}
	kind, err := contract.NewSourceKind("outline")
	if err != nil {
		t.Fatal(err)
	}
	set, err := contract.NewTagSet()
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := contract.NewEndpoint("https://docs.example.test")
	if err != nil {
		t.Fatal(err)
	}
	credential, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	return contract.NewSource(sid, kind, set, endpoint, credential)
}

// serviceWith returns a service whose catalog holds the given sources and whose gateways all answer from gw.
func serviceWith(t *testing.T, gateway ports.SourceGateway, list ...contract.Source) sources.Service {
	t.Helper()
	cat, err := contract.NewCatalog(list)
	if err != nil {
		t.Fatal(err)
	}
	return sources.Service{Catalog: cat, Gateways: fakeResolver{gw: gateway}}
}

// emptyService returns a service with one read source and an empty gateway.
func emptyService(t *testing.T) sources.Service {
	t.Helper()
	return serviceWith(t, &fakeGateway{}, mustSource(t, "outline"))
}
