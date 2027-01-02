package unit_test

import (
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// bundledValidate runs the bundled loader on a document.
func bundledValidate(doc string) spec.Result {
	return spec.ParseBundled([]byte(doc))
}

// bundledDifferences are the ways a bundled operation may differ from its catalog row, as the Examples name them.
func bundledDifferences() map[string]variant {
	return map[string]variant{
		"a parameter of another type": change(bundledJiraStub,
			"      - name: limit\n        type: Int", "      - name: limit\n        type: Text"),
		"a parameter that flips its required flag": change(bundledJiraStub,
			"      - name: limit\n        type: Int\n        in: query\n        required: false",
			"      - name: limit\n        type: Int\n        in: query\n        required: true"),
		"a parameter name the row does not name": change(bundledJiraStub,
			"      - name: jql\n        type: Query", "      - name: jqlx\n        type: Query"),
		"a row parameter the operation omits": change(bundledJiraStub,
			"      - name: offset\n        type: Offset\n        in: query\n        required: false\n        default: 0\n", ""),
		"a catalog_id of another built-in kind": change(bundledJiraStub,
			"    catalog_id: jira.projects.list", "    catalog_id: kiwi.products.list"),
		"a catalog_id that matches no catalog row": change(bundledJiraStub,
			"    catalog_id: jira.projects.list", "    catalog_id: jira.no-such-operation"),
		"a catalog_id that another operation claims": change(bundledJiraStub,
			"    catalog_id: jira.issues.search", "    catalog_id: jira.whoami"),
	}
}

// bundledSurfaces are the hidden operations that leave one surface on, by the name of that surface.
func bundledSurfaces() map[string]variant {
	const off = "    cli: false\n    mcp: false"
	return map[string]variant{
		"command-line": change(bundledHiddenStub, off, "    cli: true\n    mcp: false"),
		"MCP":          change(bundledHiddenStub, off, "    cli: false\n    mcp: true"),
	}
}

// registerBundledSteps binds the steps of the bundled loader and the built-in catalog.
func (w *world) registerBundledSteps(bind *bddsuite.Binder) {
	bind.Given(`^a bundled connector spec of the built-in kind jira with three operations$`,
		w.given(change(bundledJiraStub)))
	bind.Given(`^a user connector spec of an ordinary kind whose first operation names a catalog_id$`,
		w.given(change(exampleWiki, "    summary: List documents.\n",
			"    summary: List documents.\n    catalog_id: example-wiki.docs.list\n")))
	bind.Given(`^a bundled connector spec whose operations name catalog rows with the same parameter names, `+
		`types, and required flags$`, w.given(change(bundledJiraStub)))
	bind.Given(`^a bundled connector spec whose operation differs from its catalog row by (.+)$`,
		w.choose(bundledDifferences()))
	bind.Given(`^a bundled connector spec with a hidden operation that has no catalog row and turns off its `+
		`command-line and MCP surfaces$`, w.given(change(bundledHiddenStub)))
	bind.Given(`^a bundled connector spec with a hidden operation that has no catalog row and leaves its `+
		`(command-line|MCP) surface on$`, w.choose(bundledSurfaces()))
	bind.When(`^the caller reads the document with the bundled loader$`, w.readBundled)
	bind.When(`^the caller validates the spec document with the user loader$`, w.validate)
	bind.Then(`^the model has the kind (\S+) and three operations$`, w.modelHasKindAndThreeOperations)
}

func (w *world) readBundled() error {
	doc, err := w.document()
	if err != nil {
		return err
	}
	result := bundledValidate(doc)
	w.result = &result
	return nil
}

func (w *world) modelHasKindAndThreeOperations(kind string) error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if result.Spec == nil {
		return fmt.Errorf("no model; findings:\n%s", text(result))
	}
	if result.Spec.Kind != kind || len(result.Spec.Operations) != 3 {
		return fmt.Errorf("model = kind %q with %d operations; want %s with 3",
			result.Spec.Kind, len(result.Spec.Operations), kind)
	}
	return nil
}
