// Package sources holds the use cases that read external source wikis and export
// their documents through an export sink. Each use case validates its input before any
// gateway call, selects one configured source by the default rule, and reaches the
// wiki only through the ports.
package sources

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// Service holds the two collaborators that every source use case needs. It never holds a gateway.
type Service struct {
	Catalog  contract.Catalog
	Gateways ports.GatewayResolver
	// Operations is the operation catalog the calls read, with the rows of every kind the run registers. Nil means the
	// built-in catalog.
	Operations *operations.Catalog
	// Profile is the active profile name, or "" when the run has no profiles folder. Inbound adapters name it in the
	// sources list, so a caller sees which profile answered.
	Profile string
	// ReadOnly refuses every change before anything else, so no source is looked up and no request is sent. Reads are not
	// affected. The composition root sets it from RETRIEVER_READ_ONLY, and no other input can.
	ReadOnly bool
	// Attachments returns the attachment store of an outline source for the attachment commands. Nil means the run has
	// none, and the attachment commands then refuse with ErrUnsupportedSource.
	Attachments ports.AttachmentResolver
}

// ListCollections returns the collections of the selected source of the kind. A nil source applies the default rule.
func ListCollections(ctx context.Context, svc Service, kind contract.SourceKind, source *string) ([]contract.Collection, error) {
	src, err := selectSource(svc, kind, source)
	if err != nil {
		return nil, err
	}
	gw, err := svc.Gateways.For(src)
	if err != nil {
		return nil, err
	}
	return gw.ListCollections(ctx)
}

// ListCollectionTree returns the flat document tree of one collection of the selected source of the kind.
func ListCollectionTree(ctx context.Context, svc Service, kind contract.SourceKind, source *string, collectionID string) ([]contract.TreeNode, error) {
	src, err := selectSource(svc, kind, source)
	if err != nil {
		return nil, err
	}
	collection, err := contract.NewCollectionID(collectionID)
	if err != nil {
		return nil, err
	}
	gw, err := svc.Gateways.For(src)
	if err != nil {
		return nil, err
	}
	return gw.CollectionTree(ctx, collection)
}

// GetDocument returns one document of the selected source of the kind, with its Markdown body.
func GetDocument(ctx context.Context, svc Service, kind contract.SourceKind, source *string, documentID string) (contract.SourceDocument, error) {
	src, err := selectSource(svc, kind, source)
	if err != nil {
		return contract.SourceDocument{}, err
	}
	docID, err := contract.NewDocumentID(documentID)
	if err != nil {
		return contract.SourceDocument{}, err
	}
	gw, err := svc.Gateways.For(src)
	if err != nil {
		return contract.SourceDocument{}, err
	}
	return gw.Document(ctx, docID)
}

// rowOf returns the catalog row of op and its source kind. An operation that the catalog does not hold, one with no
// known kind, or one that its kind does not support is ErrUnsupportedOperation, and it is refused before any source is
// selected. The kind of a row comes from its command path, so Read and Write need no
// kind argument.
func rowOf(svc Service, op contract.OperationID) (operations.Row, contract.SourceKind, error) {
	cat := svc.OperationCatalog()
	row, found := cat.Lookup(op)
	kind, known := cat.KindOf(row)
	if !found || !known || !cat.Supports(kind, row) {
		return operations.Row{}, contract.SourceKind{}, contract.ErrUnsupportedOperation
	}
	return row, kind, nil
}

// OperationCatalog returns the operation catalog the service reads: its composed catalog, or the built-in one when none is
// set. The adapters build their commands and tools from the rows of this catalog.
func (svc Service) OperationCatalog() operations.Catalog {
	if svc.Operations != nil {
		return *svc.Operations
	}
	return operations.BuiltinCatalog()
}

// selectSource validates the optional source ID and applies the default rule for the kind: with an ID, the source must
// exist and have the kind; without one, exactly one source of the kind must exist. A nil source means the default rule.
func selectSource(svc Service, kind contract.SourceKind, source *string) (contract.Source, error) {
	var sourceID *contract.SourceID
	if source != nil {
		parsed, err := contract.NewSourceID(*source)
		if err != nil {
			return contract.Source{}, err
		}
		sourceID = &parsed
	}
	return svc.Catalog.Select(kind, sourceID)
}

// Resolve returns the source of the kind that the optional source ID selects, by the default rule. It makes no gateway
// call, so an adapter can name the resolved source in its output before it reads the source.
func Resolve(svc Service, kind contract.SourceKind, source *string) (contract.Source, error) {
	return selectSource(svc, kind, source)
}
