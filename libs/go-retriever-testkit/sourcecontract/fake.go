package sourcecontract

import (
	"context"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// Gateway is a source that serves both the gateway methods and the catalog reads. The Outline adapter and the
// in-memory fake are both Gateways.
type Gateway interface {
	ports.SourceGateway
	ports.SourceReader
}

// fake is an in-memory Gateway over a Wiring's dataset.
type fake struct {
	wiring Wiring
}

var _ Gateway = fake{}

// NewFake returns an in-memory gateway that serves the Wiring's dataset and answers
// with its fault. It is the unit-level implementation the contract suite runs against.
func NewFake(w Wiring) Gateway { //nolint:ireturn // the fake is reached only through the gateway ports it implements
	return fake{wiring: w}
}

// failure returns the error the fault answers every call with, or nil.
func (f fake) failure() error {
	switch f.wiring.Fault {
	case FaultNone:
	case FaultKeyRejected:
		return contract.ErrKeyRejected
	case FaultAccessDenied:
		return contract.ErrAccessDenied
	case FaultMissingKey:
		return contract.MissingKeyError{Variable: MissingKeyVariable}
	case FaultUpstream:
		return contract.ErrUpstreamFailure
	}
	return nil
}

// ListCollections returns the dataset's collections in order.
func (f fake) ListCollections(context.Context) ([]contract.Collection, error) {
	if err := f.failure(); err != nil {
		return nil, err
	}
	out := make([]contract.Collection, 0, len(f.wiring.Dataset.Collections))
	for _, c := range f.wiring.Dataset.Collections {
		out = append(out, contract.Collection{ID: c.ID, Name: c.Name})
	}
	return out, nil
}

// CollectionTree returns the documents of one collection, flattened depth first.
func (f fake) CollectionTree(_ context.Context, collectionID contract.CollectionID) ([]contract.TreeNode, error) {
	if err := f.failure(); err != nil {
		return nil, err
	}
	if !f.hasCollection(collectionID.String()) {
		return nil, contract.ErrCollectionNotFound
	}
	return flattenTree(f.wiring.Dataset.Documents, collectionID.String()), nil
}

// Document returns one document of the dataset.
func (f fake) Document(_ context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	if err := f.failure(); err != nil {
		return contract.SourceDocument{}, err
	}
	for _, document := range f.wiring.Dataset.Documents {
		if document.ID == id.String() {
			return contract.SourceDocument{
				ID:           document.ID,
				Title:        document.Title,
				URL:          document.URL,
				Markdown:     document.Markdown,
				CollectionID: document.CollectionID,
			}, nil
		}
	}
	return contract.SourceDocument{}, contract.ErrDocumentNotFound
}

// Read runs one catalog operation over the dataset. The arguments are the ones the catalog's binder checked, so a
// missing argument reads as its zero value. The whoami operation is not served, because the dataset holds no account.
func (f fake) Read(_ context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	if err := f.failure(); err != nil {
		return contract.Record{}, err
	}
	switch op { //nolint:exhaustive // the fake serves the dataset reads; every other operation is unsupported below
	case contract.OpCollectionsList:
		items := make([]contract.Record, 0, len(f.wiring.Dataset.Collections))
		for _, c := range f.wiring.Dataset.Collections {
			items = append(items, collectionRecord(c.ID, c.Name))
		}
		return contract.NewList(items), nil
	case contract.OpCollectionsInfo:
		return f.collectionInfo(args.String("collectionId"))
	case contract.OpCollectionsDocuments:
		return f.collectionTree(args.String("collectionId"))
	case contract.OpDocumentsGet:
		return f.documentGet(args.String("documentId"))
	case contract.OpDocumentsList:
		return f.documentPage(args.String("collectionId"), false, "", args.Int("offset"), args.Int("limit")), nil
	case contract.OpDocumentsSearch:
		return f.documentPage("", true, args.String("query"), args.Int("offset"), args.Int("limit")), nil
	}
	return contract.Record{}, contract.ErrUnsupportedOperation
}

// collectionInfo returns the collection with the id, or reports that the dataset has none.
func (f fake) collectionInfo(id string) (contract.Record, error) {
	for _, c := range f.wiring.Dataset.Collections {
		if c.ID == id {
			return collectionRecord(c.ID, c.Name), nil
		}
	}
	return contract.Record{}, contract.ErrCollectionNotFound
}

// collectionTree returns the flattened document tree of the collection with the id.
func (f fake) collectionTree(id string) (contract.Record, error) {
	if !f.hasCollection(id) {
		return contract.Record{}, contract.ErrCollectionNotFound
	}
	nodes := flattenTree(f.wiring.Dataset.Documents, id)
	items := make([]contract.Record, 0, len(nodes))
	for _, treeNode := range nodes {
		var parent any
		if treeNode.ParentID != nil {
			parent = *treeNode.ParentID
		}
		items = append(items, contract.NewRecord(
			contract.Field{Name: "id", Value: treeNode.ID},
			contract.Field{Name: "title", Value: treeNode.Title},
			contract.Field{Name: "url", Value: treeNode.URL},
			contract.Field{Name: "parentId", Value: parent},
			contract.Field{Name: "depth", Value: treeNode.Depth},
		))
	}
	return contract.NewList(items), nil
}

// documentGet returns the document with the id, or reports that the dataset has none.
func (f fake) documentGet(id string) (contract.Record, error) {
	for _, document := range f.wiring.Dataset.Documents {
		if document.ID == id {
			return contract.NewRecord(
				contract.Field{Name: "id", Value: document.ID},
				contract.Field{Name: "title", Value: document.Title},
				contract.Field{Name: "url", Value: document.URL},
				contract.Field{Name: "collectionId", Value: document.CollectionID},
				contract.Field{Name: "revision", Value: 1},
				contract.Field{Name: "markdown", Value: document.Markdown},
			), nil
		}
	}
	return contract.Record{}, contract.ErrDocumentNotFound
}

// documentPage returns one page of the documents, in dataset order. A collection filter applies when collectionID is
// set. A search keeps the documents whose title or Markdown holds the query, without regard to case, as the Outline
// search does.
func (f fake) documentPage(collectionID string, search bool, query string, offset, limit int) contract.Record {
	matches := []Document{}
	for _, document := range f.wiring.Dataset.Documents {
		if collectionID != "" && document.CollectionID != collectionID {
			continue
		}
		if search && !containsFold(document.Title, query) && !containsFold(document.Markdown, query) {
			continue
		}
		matches = append(matches, document)
	}
	start := min(offset, len(matches))
	end := min(start+limit, len(matches))
	items := make([]contract.Record, 0, end-start)
	for _, d := range matches[start:end] {
		items = append(items, contract.NewRecord(
			contract.Field{Name: "id", Value: d.ID},
			contract.Field{Name: "title", Value: d.Title},
			contract.Field{Name: "url", Value: d.URL},
			contract.Field{Name: "collectionId", Value: d.CollectionID},
		))
	}
	return contract.NewList(items)
}

// collectionRecord returns the record of one collection.
func collectionRecord(id, name string) contract.Record {
	return contract.NewRecord(contract.Field{Name: "id", Value: id}, contract.Field{Name: "name", Value: name})
}

// containsFold reports whether s holds sub, without regard to case.
func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func (f fake) hasCollection(id string) bool {
	for _, c := range f.wiring.Dataset.Collections {
		if c.ID == id {
			return true
		}
	}
	return false
}

// flattenTree lists the documents of one collection depth first. Siblings keep
// their slice order, and a root has a nil ParentID.
func flattenTree(documents []Document, collectionID string) []contract.TreeNode {
	var out []contract.TreeNode
	var walk func(parentID string, depth int)
	walk = func(parentID string, depth int) {
		for _, document := range documents {
			if document.CollectionID != collectionID || document.ParentID != parentID {
				continue
			}
			node := contract.TreeNode{
				ID:       document.ID,
				Title:    document.Title,
				URL:      document.URL,
				Depth:    depth,
				ParentID: nil,
			}
			if parentID != "" {
				parent := parentID
				node.ParentID = &parent
			}
			out = append(out, node)
			walk(document.ID, depth+1)
		}
	}
	walk("", 0)
	return out
}
