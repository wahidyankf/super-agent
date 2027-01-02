package unit_test

import (
	"context"
	"fmt"
	"reflect"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerMappingSteps binds the steps that read collections, a tree, and a document through the gateway.
func (w *world) registerMappingSteps(bind *bddsuite.Binder) {
	w.registerCollectionSteps(bind)
	w.registerDocumentSteps(bind)
}

// registerCollectionSteps binds the steps about the collection list and the collection tree.
func (w *world) registerCollectionSteps(bind *bddsuite.Binder) {
	bind.Given(`^a source whose plugin lists two collections$`, w.aPluginThatListsTwoCollections)
	bind.Given(`^a plugin whose collection list reply is (.+)$`, w.aBadCollectionList)
	bind.When(`^the caller lists the collections through the gateway$`, w.call)
	bind.Then(`^the result holds the two collections in reply order$`, w.theTwoCollectionsInReplyOrder)
	bind.Given(`^a plugin whose collection tree reply holds a root and a child with its depth$`, w.aTreeWithARootAndAChild)
	bind.Given(`^a plugin whose collection tree reply is (.+)$`, w.aBadCollectionTree)
	bind.When(`^the caller reads the collection tree through the gateway$`, w.readsTheTree)
	bind.Then(`^the root has no parent$`, w.theRootHasNoParent)
	bind.Then(`^each node carries its depth as a number$`, w.eachNodeCarriesItsDepth)
}

// registerDocumentSteps binds the steps about the read of one document.
func (w *world) registerDocumentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin whose document reply holds an object with its fields$`, w.aDocumentReply)
	bind.Given(`^a plugin whose document reply is (.+)$`, w.aBadDocument)
	bind.Given(`^a plugin whose reply holds a null result$`, w.aNullResult)
	bind.When(`^the caller reads (?:a|the) document through the gateway$`, w.readsADocument)
	bind.Then(`^the result is the document of the reply$`, w.theDocumentOfTheReply)
	bind.Then(`^the gateway refuses the reply as a missing object$`, w.failsWithAProtocolError)
}

// prepareReplies adds one gateway attempt whose plugin answers with the result that row names in rows.
func (w *world) prepareReplies(rows map[string]string, row string) error {
	result, ok := rows[row]
	if !ok {
		return fmt.Errorf("no reply is prepared for the row %q", row)
	}
	_, err := w.prepareGateway(row, false, answering(okFrame(result)))
	return err
}

func (w *world) aPluginThatListsTwoCollections() error {
	reply := `{"collections":[{"id":"c1","name":"One"},{"id":"c2","name":"Two"}]}`
	_, err := w.prepareGateway("two collections", false, answering(okFrame(reply)))
	return err
}

func (w *world) aBadCollectionList(shape string) error {
	return w.prepareReplies(map[string]string{
		"a result that is not a list":                 `{"collections":"x"}`,
		"a collection that is not an object":          `{"collections":["x"]}`,
		"a collection with a field of the wrong type": `{"collections":[{"id":1,"name":"One"}]}`,
	}, shape)
}

func (w *world) theTwoCollectionsInReplyOrder() error {
	return w.succeeded(func(att *attempt) error {
		want := []contract.Collection{{ID: "c1", Name: "One"}, {ID: "c2", Name: "Two"}}
		if !reflect.DeepEqual(att.collections, want) {
			return fmt.Errorf("collections = %+v, want %+v", att.collections, want)
		}
		return nil
	})
}

func (w *world) aTreeWithARootAndAChild() error {
	reply := `{"nodes":[` +
		`{"id":"n1","title":"Root","url":"/r","parent_id":null,"depth":0},` +
		`{"id":"n2","title":"Child","url":"/c","parent_id":"n1","depth":1}]}`
	_, err := w.prepareGateway("root and child", false, answering(okFrame(reply)))
	return err
}

func (w *world) aBadCollectionTree(shape string) error {
	return w.prepareReplies(map[string]string{
		"a node that is not an object":            `{"nodes":["x"]}`,
		"a node with a missing or mistyped field": `{"nodes":[{"id":"n1","title":"T","url":"/u"}]}`,
	}, shape)
}

func (w *world) readsTheTree(ctx context.Context) error {
	collection, err := contract.NewCollectionID("col-1")
	if err != nil {
		return err
	}
	return w.each(func(att *attempt) error {
		att.nodes, att.err = att.gateway.CollectionTree(ctx, collection)
		return nil
	})
}

// twoNodes checks every attempt that read the tree of the root and its child.
func (w *world) twoNodes(check func(root, child contract.TreeNode) error) error {
	return w.succeeded(func(att *attempt) error {
		if len(att.nodes) != 2 {
			return fmt.Errorf("nodes = %d, want 2", len(att.nodes))
		}
		return check(att.nodes[0], att.nodes[1])
	})
}

func (w *world) theRootHasNoParent() error {
	return w.twoNodes(func(root, child contract.TreeNode) error {
		if root.ParentID != nil {
			return fmt.Errorf("root parent = %q, want none", *root.ParentID)
		}
		if child.ParentID == nil || *child.ParentID != "n1" {
			return fmt.Errorf("child parent = %v, want n1", child.ParentID)
		}
		return nil
	})
}

func (w *world) eachNodeCarriesItsDepth() error {
	return w.twoNodes(func(root, child contract.TreeNode) error {
		if root.Depth != 0 || child.Depth != 1 {
			return fmt.Errorf("depths = %d and %d, want 0 and 1", root.Depth, child.Depth)
		}
		return nil
	})
}

func (w *world) aDocumentReply() error {
	reply := `{"id":"doc-1","title":"Notes","url":"/n","markdown":"# Notes","collection_id":"col-1"}`
	_, err := w.prepareGateway("document", false, answering(okFrame(reply)))
	return err
}

func (w *world) aBadDocument(shape string) error {
	return w.prepareReplies(map[string]string{
		"a missing object": "null",
		"a missing field":  `{"id":"doc-1","title":"Notes","url":"/n","markdown":"# Notes"}`,
	}, shape)
}

func (w *world) aNullResult() error {
	_, err := w.prepareGateway("null result", false, answering(okFrame("null")))
	return err
}

func (w *world) readsADocument(ctx context.Context) error {
	document, err := contract.NewDocumentID("doc-1")
	if err != nil {
		return err
	}
	return w.each(func(att *attempt) error {
		att.document, att.err = att.gateway.Document(ctx, document)
		return nil
	})
}

func (w *world) theDocumentOfTheReply() error {
	return w.succeeded(func(att *attempt) error {
		want := contract.SourceDocument{ID: "doc-1", Title: "Notes", URL: "/n", Markdown: "# Notes", CollectionID: "col-1"}
		if !reflect.DeepEqual(att.document, want) {
			return fmt.Errorf("document = %+v, want %+v", att.document, want)
		}
		return nil
	})
}
