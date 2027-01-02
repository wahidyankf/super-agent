package unit_test

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// shapeOpTemplate is a list read at index four whose response block is written by the caller.
const shapeOpTemplate = `  - id: example-wiki.docs.shape
    summary: Read a shape.
    access: read
    method: GET
    path: /shape
    response:
%s    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect: {}
`

// shapeOp returns the list read at index four with the given response block.
func shapeOp(responseBlock string) string {
	return fmt.Sprintf(shapeOpTemplate, responseBlock)
}

// mergeBlock returns a response block that merges count lists, each labelled with one lower-case letter, under the
// label field source.
func mergeBlock(count int) string {
	var data strings.Builder
	data.WriteString("      merge:\n        label_field: source\n        lists:\n")
	for i := range count {
		label := string(rune('a' + i))
		fmt.Fprintf(&data, "          - items: /%s\n            label: %s\n            fields:\n              id:\n                pointer: /id\n",
			label, label)
	}
	return data.String()
}

// treeOp is a tree read at index four: its items list holds nodes that each carry a required id.
const treeOp = `  - id: example-wiki.docs.tree
    summary: Read the document tree.
    access: read
    method: GET
    path: /tree
    response:
      items: /items
      fields:
        id:
          pointer: /id
          required: true
      tree:
        children: /children
        parent_field: parent
        depth_field: depth
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: doc-1
                children: []
        expect: {}
`

// legacyOp is a single-object read that names the exact message of a missing method.
const legacyOp = `  - id: example-wiki.docs.legacy
    summary: Read a legacy document.
    access: read
    method: GET
    path: /legacy
    response:
      unavailable_message: The method is not available here.
      fields:
        id:
          pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            id: doc-1
        expect: {}
`

// twoShapes are the response blocks that name two reply shapes at once, as the Examples name them.
func twoShapes() map[string]variant {
	block := func(response string) variant { return change(withOps(shapeOp(response))) }
	return map[string]variant{
		"items and first":            block("      items: /items\n      first: /items\n"),
		"merge and items":            block(mergeBlock(2) + "      items: /items\n"),
		"merge and first":            block(mergeBlock(2) + "      first: /items\n"),
		"merge and top-level fields": block(mergeBlock(2) + "      fields:\n        id:\n          pointer: /id\n"),
	}
}

// upperCaseNames are the merge names set to an upper-case name, as the Examples name them.
func upperCaseNames() map[string]variant {
	merge := withOps(shapeOp(mergeBlock(2)))
	return map[string]variant{
		"the label of its first list": change(merge, "            label: a\n", "            label: Upper\n"),
		"the label field of the merge": change(merge,
			"        label_field: source\n", "        label_field: Upper\n"),
	}
}

// brokenTrees are the ways a tree read breaks its shape, as the Examples name them.
func brokenTrees() map[string]variant {
	const id = "      fields:\n        id:\n          pointer: /id\n          required: true\n"
	const items = "      items: /items\n"
	tree := withOps(treeOp)
	return map[string]variant{
		"has no items list to ride on": change(tree, items+id, id),
		"also names a first item":      change(tree, items+id, items+"      first: /items\n"+id),
		"sets a depth cap above 64": change(tree,
			"        depth_field: depth\n", "        depth_field: depth\n        max_depth: 65\n"),
	}
}

// shapeDocuments are the fixed Given sentences of the reply shapes.
func shapeDocuments() map[string]variant {
	return map[string]variant{
		"a connector spec whose read maps the first item of a list with a first pointer": change(oneOp(firstOp)),
		"a connector spec whose read flattens a nested tree of nodes that each carry a required id": change(
			withOps(treeOp)),
		"a connector spec whose tree read maps its nodes without a required id field": change(withOps(treeOp),
			"        id:\n          pointer: /id\n          required: true\n",
			"        name:\n          pointer: /name\n"),
		"a connector spec whose read names the exact body message that proves its method is missing": change(
			oneOp(legacyOp)),
	}
}

// registerShapeSteps binds the steps of the reply shapes.
func (w *world) registerShapeSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, shapeDocuments())
	bind.Given(`^a connector spec whose read names (.+) in one response$`, w.choose(twoShapes()))
	bind.Given(`^a connector spec whose merge read has (\d+) lists$`, w.mergeOf)
	bind.Given(`^a connector spec whose merge read sets (.+) to an upper-case name$`, w.choose(upperCaseNames()))
	bind.Given(`^a connector spec whose tree read (has no items list to ride on|also names a first item|`+
		`sets a depth cap above 64)$`, w.choose(brokenTrees()))
}

func (w *world) mergeOf(count int) {
	w.use(withOps(shapeOp(mergeBlock(count))))
}
