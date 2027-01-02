package unit_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// wireMergeOps is a mention search that merges three lists. Two lists carry the user label, and the reply holds
// them in a different order from the declared one, so a binding can see the declared order win.
const wireMergeOps = `  - id: example-wiki.mention.search
    summary: Search mentions across users and documents.
    access: read
    method: GET
    path: /mention
    response:
      merge:
        label_field: kind
        lists:
          - items: /data/users
            label: user
            fields:
              id:
                pointer: /id
          - items: /data/guests
            label: user
            fields:
              id:
                pointer: /id
          - items: /data/documents
            label: document
            fields:
              id:
                pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              users:
                - id: u-1
              guests: []
              documents: []
        expect:
          id: u-1
          kind: user
`

// wireMergeKindOps is a mention search whose reply holds its own kind field on each record. The constant label of each
// list must win over that field.
const wireMergeKindOps = `  - id: example-wiki.mention.search
    summary: Search mentions across users and documents, with the kind field of the reply.
    access: read
    method: GET
    path: /mention
    response:
      merge:
        label_field: kind
        lists:
          - items: /data/users
            label: user
            fields:
              id:
                pointer: /id
              kind:
                pointer: /kind
          - items: /data/documents
            label: document
            fields:
              id:
                pointer: /id
              kind:
                pointer: /kind
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              users:
                - id: u-1
                  kind: other
              documents: []
        expect:
          id: u-1
          kind: user
`

// wireMergeConvertOps is a mention search whose user list names a converter the engine does not serve.
const wireMergeConvertOps = `  - id: example-wiki.mention.search
    summary: Search mentions across users and documents.
    access: read
    method: GET
    path: /mention
    response:
      merge:
        label_field: kind
        lists:
          - items: /data/users
            label: user
            fields:
              id:
                pointer: /id
                convert: markdown-from-html
          - items: /data/documents
            label: document
            fields:
              id:
                pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              users:
                - id: u-1
              documents: []
        expect:
          id: u-1
          kind: user
`

// wireMergePagedOps is a paged mention search that merges a user list and a document list, two items to a page.
const wireMergePagedOps = `  - id: example-wiki.mention.search
    summary: Search mentions across users and documents, one page at a time.
    access: read
    method: GET
    path: /mention
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
    response:
      merge:
        label_field: kind
        lists:
          - items: /data/users
            label: user
            fields:
              id:
                pointer: /id
          - items: /data/documents
            label: document
            fields:
              id:
                pointer: /id
    pagination:
      style: offset
      max_pages: 5
      limit_param: limit
      offset_param: offset
    examples:
      - request:
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            data:
              users:
                - id: u-1
              documents: []
        expect:
          id: u-1
          kind: user
`

// wireTreeDoc is a document tree read that reads its roots from the items and its children from the children field.
const wireTreeDoc = `version: 1
kind: example-wiki
summary: Read the documents of a collection as a tree.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
operations:
  - id: example-wiki.docs.tree
    summary: Read the documents of a collection as a tree.
    access: read
    method: GET
    path: /tree
    params:
      - name: document_id
        type: ID
        in: query
        required: false
    response:
      items: /data
      fields:
        id:
          pointer: /id
          required: true
        title:
          pointer: /title
      tree:
        children: /children
        parent_field: parent_id
        depth_field: depth
        root_parent_param: document_id
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              - id: doc-1
                title: Root
                children:
                  - id: doc-2
                    title: Child
        expect:
          id: doc-1
          title: Root
          parent_id: null
          depth: 0
`

// wirePagedTreeOps is a tree read with offset paging, two roots to a page.
const wirePagedTreeOps = `  - id: example-wiki.docs.treepage
    summary: Read one page of a document tree.
    access: read
    method: GET
    path: /treepage
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
    pagination:
      style: offset
      max_pages: 20
      limit_param: limit
      offset_param: offset
    response:
      items: /data
      fields:
        id:
          pointer: /id
          required: true
        title:
          pointer: /title
      tree:
        children: /children
        parent_field: parent_id
        depth_field: depth
    examples:
      - request:
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            data:
              - id: doc-1
                title: First document
        expect:
          id: doc-1
          title: First document
          depth: 0
`

// wireFlatOps is a documents read with no tree block, which takes the ordinary decode cap.
const wireFlatOps = `  - id: example-wiki.docs.flat
    summary: List documents.
    access: read
    method: GET
    path: /flat
    response:
      items: /data
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              - id: doc-1
                title: First document
        expect:
          id: doc-1
          title: First document
`

// The operations of the merge and tree specs.
const (
	wireMention  = "example-wiki.mention.search"
	wireTreeRead = "example-wiki.docs.tree"
	wireTreePage = "example-wiki.docs.treepage"
	wireFlatRead = "example-wiki.docs.flat"
)

// wireForest is a reply of two roots, one holding a child and a grandchild.
const wireForest = `{"data":[{"id":"a","children":[{"id":"a1","children":[{"id":"a11"}]},{"id":"a2"}]},{"id":"b"}]}`

// wireChain returns a reply whose data holds one chain of n tree nodes, each the child of the one before. A tree of n nodes
// nests 3+2*(n-1) JSON levels deep under the data envelope.
func wireChain(size int) string {
	var builder strings.Builder
	builder.WriteString(`{"data":[`)
	for k := range size {
		builder.WriteString(`{"id":"n-` + strconv.Itoa(k) + `","title":"T ` + strconv.Itoa(k) + `"`)
		if k == size-1 {
			builder.WriteString(`}`)
		} else {
			builder.WriteString(`,"children":[`)
		}
	}
	for range size - 1 {
		builder.WriteString(`]}`)
	}
	builder.WriteString(`]}`)
	return builder.String()
}

// wireArrays returns a reply whose data is n arrays deep around one object, which nests n+2 JSON levels.
func wireArrays(n int) string {
	return `{"data":` + strings.Repeat("[", n) + `{"id":"x","title":"X"}` + strings.Repeat("]", n) + `}`
}

// wireNode is what a record of a merge or a tree holds.
type wireNode struct {
	id, kind string
	parent   any
	depth    any
}

// registerMergeSteps binds the steps of merges-and-trees.feature.
func (w *world) registerMergeSteps(bind *bddsuite.Binder) {
	w.registerMergeListSteps(bind)
	w.registerTreeSteps(bind)
}

func (w *world) registerMergeListSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated merge read of two user lists and one document list, and a reply with one record of each$`, w.aMergeOfThreeLists)
	bind.Then(`^the records come back in declared list order, then in reply order$`, w.theRecordsAreInListOrder)
	bind.Then(`^each record carries the constant label of its own list$`, w.eachRecordCarriesItsLabel)
	bind.Given(`^a validated merge read whose reply holds its own kind field on each record$`, w.aMergeWithItsOwnKindField)
	bind.Then(`^every merged record carries the constant label of its list, not the kind field$`, w.theLabelsWinOverTheKindField)
	bind.Given(`^a validated merge read whose list is (a pointer that names no list|a list whose item is not an object)$`, w.aMergeWithABrokenList)
	bind.Given(`^a validated merge read whose list field names a converter the engine does not serve$`, w.aMergeWithAnUnservedConverter)
	bind.Given(`^a validated paged merge read and a replay of two pages$`, w.aPagedMerge)
	bind.Then(`^each page is mapped with the merge lists in declared list order and reply order$`, w.eachPageIsMerged)
}

func (w *world) registerTreeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated tree read and a reply with two roots, one holding a child and a grandchild$`, w.aTreeOfTwoRoots)
	bind.Then(`^the nodes come back depth first$`, w.theNodesAreDepthFirst)
	bind.Then(`^each node carries the ID of its parent and its depth from zero$`, w.eachNodeCarriesParentAndDepth)
	bind.Given(`^a validated tree read with the default max depth and a reply nested 70 levels deep$`, w.aChainOfSeventyLevels)
	bind.Then(`^the result keeps 65 levels of nodes, depths zero to 64$`, w.sixtyFiveLevelsAreKept)
	bind.Then(`^each deeper node is dropped with its subtree$`, w.theDeeperNodesAreDropped)
	bind.Given(`^a validated tree read whose max depth is one$`, w.aTreeOfDepthOne)
	bind.Then(`^the result holds the roots and their direct children only$`, w.theRootsAndChildrenRemain)
	bind.Given(`^a tree reply nested past 64 JSON levels and a read reply of another kind nested equally deep$`, w.twoDeeplyNestedReplies)
	bind.When(`^the caller runs both reads$`, w.runsTheRead)
	bind.Then(`^the tree reply decodes$`, w.theTreeReplyDecodes)
	bind.Then(`^the other reply fails with an unexpected response$`, w.theOtherReplyFails)
	bind.Given(`^a hand-built tree model without a required ID field$`, w.aTreeModelWithoutItsID)
	bind.Given(`^a validated paged tree read and a replay of a first page of two roots with a child and a short second page$`, w.aPagedTree)
	bind.Then(`^each page is flattened depth first$`, w.eachPageIsFlattened)
	bind.Then(`^the depths start from zero on every page$`, w.theDepthsStartFromZero)
}

// records checks the items of every call that succeeded against the wanted values, which read extracts.
func (w *world) records(read func(contract.Record) wireNode, want []wireNode) error {
	return w.succeeded(func(c *call) error {
		items := c.record.Items()
		got := make([]wireNode, 0, len(items))
		for _, item := range items {
			got = append(got, read(item))
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("got %d records %+v, want %+v", len(got), got, want)
		}
		return nil
	})
}

// idOf reads the ID of a record.
func idOf(rec contract.Record) wireNode {
	return wireNode{id: rec.Str("id"), kind: "", parent: nil, depth: nil}
}

// kindOf reads the ID and the label of a record.
func kindOf(rec contract.Record) wireNode {
	return wireNode{id: rec.Str("id"), kind: rec.Str("kind"), parent: nil, depth: nil}
}

// depthOf reads the ID and the depth of a record.
func depthOf(rec contract.Record) wireNode {
	depth, _ := rec.Get("depth")
	return wireNode{id: rec.Str("id"), kind: "", parent: nil, depth: depth}
}

// nodeOf reads the ID, the parent, and the depth of a record.
func nodeOf(rec contract.Record) wireNode {
	node := depthOf(rec)
	node.parent, _ = rec.Get("parent_id")
	return node
}

func ids(values ...string) []wireNode {
	out := make([]wireNode, 0, len(values))
	for _, v := range values {
		out = append(out, wireNode{id: v, kind: "", parent: nil, depth: nil})
	}
	return out
}

// mergeRead keeps a read of the mention search over the operations, which gets the reply.
func (w *world) mergeRead(operations, body string) error {
	return w.preparing(operations, wireMention, nil, rebindJSON(200, body))
}

func (w *world) aMergeOfThreeLists() error {
	return w.mergeRead(wireMergeOps, `{"data":{"documents":[{"id":"d-1"}],"guests":[{"id":"g-1"}],"users":[{"id":"u-1"}]}}`)
}

func (w *world) theRecordsAreInListOrder() error {
	return w.records(idOf, ids("u-1", "g-1", "d-1"))
}

func (w *world) eachRecordCarriesItsLabel() error {
	return w.records(kindOf, []wireNode{
		{id: "u-1", kind: "user", parent: nil, depth: nil},
		{id: "g-1", kind: "user", parent: nil, depth: nil},
		{id: "d-1", kind: "document", parent: nil, depth: nil},
	})
}

func (w *world) aMergeWithItsOwnKindField() error {
	return w.mergeRead(wireMergeKindOps, `{"data":{"users":[{"id":"u-1","kind":"other"}],"documents":[{"id":"d-1","kind":"other"}]}}`)
}

func (w *world) theLabelsWinOverTheKindField() error {
	return w.records(kindOf, []wireNode{
		{id: "u-1", kind: "user", parent: nil, depth: nil},
		{id: "d-1", kind: "document", parent: nil, depth: nil},
	})
}

func (w *world) aMergeWithABrokenList(problem string) error {
	return w.mergeRead(wireMergeOps, map[string]string{
		"a pointer that names no list":       `{"data":{"users":{"id":"u-1"},"documents":[]}}`,
		"a list whose item is not an object": `{"data":{"users":["u-1"],"documents":[]}}`,
	}[problem])
}

func (w *world) aMergeWithAnUnservedConverter() error {
	return w.mergeRead(wireMergeConvertOps, `{"data":{"users":[{"id":"u-1"}],"documents":[]}}`)
}

// pagedRead keeps a read over the operations whose transport answers each query with its page.
func (w *world) pagedRead(operations string, op contract.OperationID, pages map[string]string, rest string) error {
	model, err := rebindDoc(rebindHeader + operations)
	if err != nil {
		return err
	}
	_, err = w.addModel(model, op, nil, rebindFunc(func(_ int, req rebindRequest) rebindReply {
		if page, ok := pages[req.url.RawQuery]; ok {
			return rebindJSON(200, page)
		}
		return rebindJSON(200, rest)
	}))
	return err
}

func (w *world) aPagedMerge() error {
	return w.pagedRead(wireMergePagedOps, wireMention, map[string]string{
		"limit=2&offset=0": `{"data":{"users":[{"id":"u-1"},{"id":"u-2"}],"documents":[]}}`,
		"limit=2&offset=2": `{"data":{"users":[],"documents":[{"id":"d-1"}]}}`,
	}, `{"data":{"users":[],"documents":[]}}`)
}

func (w *world) eachPageIsMerged() error {
	return w.records(kindOf, []wireNode{
		{id: "u-1", kind: "user", parent: nil, depth: nil},
		{id: "u-2", kind: "user", parent: nil, depth: nil},
		{id: "d-1", kind: "document", parent: nil, depth: nil},
	})
}

// treeRead keeps a read of the tree document, which gets the reply.
func (w *world) treeRead(doc, body string) error {
	_, err := w.add(doc, wireTreeRead, nil, rebindJSON(200, body))
	return err
}

func (w *world) aTreeOfTwoRoots() error {
	return w.treeRead(wireTreeDoc, wireForest)
}

func (w *world) theNodesAreDepthFirst() error {
	return w.records(idOf, ids("a", "a1", "a11", "a2", "b"))
}

func (w *world) eachNodeCarriesParentAndDepth() error {
	return w.records(nodeOf, []wireNode{
		{id: "a", kind: "", parent: nil, depth: 0},
		{id: "a1", kind: "", parent: "a", depth: 1},
		{id: "a11", kind: "", parent: "a1", depth: 2},
		{id: "a2", kind: "", parent: "a", depth: 1},
		{id: "b", kind: "", parent: nil, depth: 0},
	})
}

func (w *world) aChainOfSeventyLevels() error {
	return w.treeRead(wireTreeDoc, wireChain(70))
}

func (w *world) sixtyFiveLevelsAreKept() error {
	want := make([]wireNode, 0, 65)
	for i := range 65 {
		want = append(want, wireNode{id: "n-" + strconv.Itoa(i), kind: "", parent: nil, depth: i})
	}
	return w.records(depthOf, want)
}

func (w *world) theDeeperNodesAreDropped() error {
	return w.succeeded(func(c *call) error {
		for _, item := range c.record.Items() {
			if k, err := strconv.Atoi(strings.TrimPrefix(item.Str("id"), "n-")); err != nil || k > 64 {
				return fmt.Errorf("node %q is below the max depth", item.Str("id"))
			}
		}
		return nil
	})
}

func (w *world) aTreeOfDepthOne() error {
	doc, err := wireReplace(wireTreeDoc, "        root_parent_param: document_id\n",
		"        root_parent_param: document_id\n        max_depth: 1\n")
	if err != nil {
		return err
	}
	return w.treeRead(doc, wireForest)
}

func (w *world) theRootsAndChildrenRemain() error {
	return w.records(idOf, ids("a", "a1", "a2", "b"))
}

// twoDeeplyNestedReplies keeps a tree read and then a flat read, each of a reply nested past 64 JSON levels.
func (w *world) twoDeeplyNestedReplies() error {
	if err := w.treeRead(wireTreeDoc, wireChain(50)); err != nil {
		return err
	}
	return w.preparing(wireFlatOps, wireFlatRead, nil, rebindJSON(200, wireArrays(101)))
}

func (w *world) theTreeReplyDecodes() error {
	if len(w.calls) != 2 {
		return fmt.Errorf("%d reads ran, want 2", len(w.calls))
	}
	tree := w.calls[0]
	if tree.err != nil {
		return fmt.Errorf("the tree read fails: %w", tree.err)
	}
	if n := len(tree.record.Items()); n != 50 {
		return fmt.Errorf("got %d nodes from a tree nested past 64 levels, want 50", n)
	}
	return nil
}

func (w *world) theOtherReplyFails() error {
	if len(w.calls) != 2 {
		return fmt.Errorf("%d reads ran, want 2", len(w.calls))
	}
	return failed(w.calls[1], contract.ErrUnexpectedResponse)
}

func (w *world) aTreeModelWithoutItsID() error {
	return w.addFaultyBuild("a tree without a required id", wireTreeDoc, func(op *spec.Operation) {
		op.Response.Fields["id"] = spec.Field{Pointer: "/id"}
	})
}

func (w *world) aPagedTree() error {
	return w.pagedRead(wirePagedTreeOps, wireTreePage, map[string]string{
		"limit=2&offset=0": `{"data":[{"id":"a","title":"A","children":[{"id":"a1","title":"A1"}]},{"id":"b","title":"B"}]}`,
		"limit=2&offset=3": `{"data":[{"id":"c","title":"C"}]}`,
	}, `{"data":[]}`)
}

func (w *world) eachPageIsFlattened() error {
	return w.records(idOf, ids("a", "a1", "b", "c"))
}

func (w *world) theDepthsStartFromZero() error {
	return w.records(depthOf, []wireNode{
		{id: "a", kind: "", parent: nil, depth: 0},
		{id: "a1", kind: "", parent: nil, depth: 1},
		{id: "b", kind: "", parent: nil, depth: 0},
		{id: "c", kind: "", parent: nil, depth: 0},
	})
}
