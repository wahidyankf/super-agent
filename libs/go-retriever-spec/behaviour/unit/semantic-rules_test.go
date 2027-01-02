package unit_test

import (
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// semanticChanges are the changes to the bundled example that compare two fields, as the semantic Examples name them.
func semanticChanges() map[string]variant {
	const first, path = "  - id: example-wiki.docs.list", "    path: /docs/{id}\n    params:"
	return map[string]variant{
		"the first operation id starts with a kind other than the spec kind": change(exampleWiki,
			first, "  - id: other.docs.list"),
		"the second operation id repeats the first operation id": change(exampleWiki,
			"  - id: example-wiki.docs.get", first),
		"the path of the second operation has a slot with no declared parameter": unknownSlot(),
		"a body slot of the third operation names no body parameter": change(exampleWiki,
			`      title: "{{title}}"`, `      title: "{{nope}}"`),
		"a body slot inside a list names no body parameter": change(exampleWiki,
			"      text: \"{{text}}\"\n", "      text: \"{{text}}\"\n      labels:\n        - plain\n        - \"{{nope}}\"\n"),
		"a header slot of the second operation names no parameter": change(exampleWiki,
			path, "    path: /docs/{id}\n    headers:\n      X-Tenant: \"{tenant}\"\n    params:"),
	}
}

// semanticDocuments are the fixed Given sentences of the rules that compare two fields.
func semanticDocuments() map[string]variant {
	return map[string]variant{
		"a connector spec whose second operation declares a path parameter that its path never uses": change(exampleWiki,
			"    path: /docs/{id}\n    params:", "    path: /docs\n    params:"),
		"a connector spec whose first operation declares two parameters with the same name": change(exampleWiki,
			"      - name: limit\n        type: Limit", "      - name: cursor\n        type: Limit"),
		"a connector spec whose first operation names a cursor parameter that it does not declare as a query parameter": missingCursor(),
		"a connector spec whose second operation names a markdown output field that the operation does not map": change(
			exampleWiki, "      markdown: body", "      markdown: nope"),
	}
}

// registerSemanticSteps binds the steps of the rules that compare two fields of a spec.
func (w *world) registerSemanticSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, semanticDocuments())
	bind.Given(`^a connector spec whose second operation resolves a name through (.+)$`, w.nameLookup)
}

func (w *world) nameLookup(target string) error {
	operation, err := lookup(map[string]string{
		"an operation id that the spec does not declare": "example-wiki.docs.none",
		"a write operation of the same spec":             "example-wiki.docs.create",
	}, target)
	if err != nil {
		return err
	}
	return w.apply(change(exampleWiki, "        required: true\n    response:\n      fields:\n        title:",
		"        required: true\n        resolve:\n          operation: "+operation+"\n          field: id\n"+
			"    response:\n      fields:\n        title:"))
}
