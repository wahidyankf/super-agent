package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// findEnum returns the first enum array in a decoded JSON value that holds the given text, or nil.
func findEnum(v any, holds string) []any {
	switch node := v.(type) {
	case map[string]any:
		if enum, ok := node["enum"].([]any); ok {
			for _, item := range enum {
				if item == holds {
					return enum
				}
			}
		}
		for _, child := range node {
			if found := findEnum(child, holds); found != nil {
				return found
			}
		}
	case []any:
		for _, child := range node {
			if found := findEnum(child, holds); found != nil {
				return found
			}
		}
	}
	return nil
}

// schemaChanges are the changes to the bundled example that the schema refuses, as the schema Examples name them.
func schemaChanges() map[string]variant {
	const version, kind = "version: 1\n", "kind: example-wiki\n"
	return map[string]variant{
		"the version is 2":                    change(exampleWiki, version, "version: 2\n"),
		"the version is written as text":      change(exampleWiki, version, "version: \"1\"\n"),
		"an unknown top-level field is added": change(exampleWiki, kind, "extra: x\n"+kind),
		"an unknown field is added to the second operation": change(exampleWiki,
			"    summary: Read one document.\n", "    summary: Read one document.\n    verb: GET\n"),
		"the second operation has no summary": change(exampleWiki, "    summary: Read one document.\n", ""),
		"the fourth operation has no example": change(exampleWiki, docsDeleteExample, ""),
		"the spec has no operation at all":    change(header(), "operations:\n", "operations: []\n"),
		"a header of the second operation is a number, not text": change(exampleWiki,
			"    path: /docs/{id}\n    params:", "    path: /docs/{id}\n    headers:\n      X-Tenant: 5\n    params:"),
		"a response field uses a converter the spec does not know": change(exampleWiki,
			"convert: markdown-from-html", "convert: nope-convert"),
		"an enum parameter has no values": change(exampleWiki,
			"      - name: limit\n        type: Limit\n        in: query\n        required: false\n        default: 20",
			"      - name: limit\n        type: Enum\n        in: query\n        required: false\n        values: []"),
		"a parameter kind is not in the operation catalog": change(exampleWiki,
			"      - name: limit\n        type: Limit", "      - name: limit\n        type: Bogus"),
		"an example reply has a status of 99, below 100": change(exampleWiki, "status: 204", "status: 99"),
		"the first operation pages with no maximum page count": change(exampleWiki,
			"      max_pages: 5\n      cursor_param", "      cursor_param"),
		"a limit asks for 21 pages, above the cap of 20": change(exampleWiki,
			"limits:\n  timeout_seconds: 20\n  max_pages: 5\n", "limits:\n  timeout_seconds: 20\n  max_pages: 21\n"),
		"a limit asks for a timeout above 30 seconds": change(exampleWiki,
			"timeout_seconds: 20", "timeout_seconds: 31"),
	}
}

// registerSchemaSteps binds the steps of the shape of a spec and of its schema.
func (w *world) registerSchemaSteps(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec whose first operation names a command-line name of "([^"]*)"$`, w.commandLineName)
	bind.Given(`^the module is loaded$`, w.moduleLoaded)
	bind.Given(`^the caller has read the schema of the spec$`, w.holdSchema)
	bind.When(`^the caller reads the schema of the spec$`, w.readSchema)
	bind.When(`^the caller overwrites the bytes it holds$`, w.overwriteSchema)
	bind.When(`^the caller reads the schema of the spec again$`, w.readSchemaAgain)
	bind.Then(`^the schema declares the draft 2020-12 dialect of JSON Schema$`, w.declaresDraft)
	bind.Then(`^the schema accepts version (\d+) and no other version$`, w.acceptsOneVersion)
	bind.Then(`^the second read returns the original schema$`, w.secondReadIsOriginal)
	bind.Then(`^the parameter kinds it allows are the kinds of the operation catalog$`, w.allowsCatalogKinds)
}

func (w *world) commandLineName(name string) error {
	return w.apply(withSurfaces("    cli: " + name + "\n"))
}

// moduleLoaded checks that the linked module carries its schema.
func (*world) moduleLoaded() error {
	if len(spec.Schema()) == 0 {
		return errors.New("the module has no schema")
	}
	return nil
}

func (w *world) holdSchema() {
	w.original = string(spec.Schema())
	w.schema = spec.Schema()
}

func (w *world) readSchema() {
	w.schema = spec.Schema()
}

func (w *world) overwriteSchema() error {
	if len(w.schema) == 0 {
		return errors.New("the caller holds no schema bytes")
	}
	for i := range w.schema {
		w.schema[i] = 'X'
	}
	return nil
}

func (w *world) readSchemaAgain() {
	w.schemaAgain = spec.Schema()
}

// schemaDocument decodes the schema that the When read as a generic JSON object.
func (w *world) schemaDocument() (map[string]any, error) {
	var doc map[string]any
	if err := json.Unmarshal(w.schema, &doc); err != nil {
		return nil, fmt.Errorf("the schema is not JSON: %w", err)
	}
	return doc, nil
}

func (w *world) declaresDraft() error {
	doc, err := w.schemaDocument()
	if err != nil {
		return err
	}
	if got := doc["$schema"]; got != "https://json-schema.org/draft/2020-12/schema" {
		return fmt.Errorf("$schema = %v; want the draft 2020-12 dialect", got)
	}
	return nil
}

// acceptsOneVersion checks the constant that the schema holds, and then the loader, with the version and the next one.
func (w *world) acceptsOneVersion(want int) error {
	doc, err := w.schemaDocument()
	if err != nil {
		return err
	}
	props, ok := doc["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("the schema properties = %v; want an object", doc["properties"])
	}
	version, ok := props["version"].(map[string]any)
	if !ok || version["const"] != float64(want) {
		return fmt.Errorf("version schema = %v; want const %d", version, want)
	}
	if err = accepted(validate(exampleWiki)); err != nil {
		return err
	}
	other, err := mutate(exampleWiki, "version: 1\n", fmt.Sprintf("version: %d\n", want+1))
	if err != nil {
		return err
	}
	w.use(other)
	if err = w.validate(); err != nil {
		return err
	}
	return w.findingNamesPath("/version")
}

func (w *world) secondReadIsOriginal() error {
	if w.original == "" || string(w.schemaAgain) != w.original {
		return errors.New("the next read of the schema returns the bytes that a caller overwrote")
	}
	return nil
}

// allowsCatalogKinds checks that the parameter kind list of the schema allows every kind of the operation catalog.
func (w *world) allowsCatalogKinds() error {
	doc, err := w.schemaDocument()
	if err != nil {
		return err
	}
	// CollectionID is held only by the parameter kind list. The path parameter types hold no such kind, so the search
	// cannot land on that smaller list whatever order the map walk visits it in.
	enum := findEnum(doc, "CollectionID")
	if enum == nil {
		return errors.New("the schema holds no parameter kind list")
	}
	allowed := make(map[string]bool, len(enum))
	for _, item := range enum {
		name, ok := item.(string)
		if !ok {
			return fmt.Errorf("the parameter kind list holds %v, which is not text", item)
		}
		allowed[name] = true
	}
	return allowsEveryRow(allowed)
}

// allowsEveryRow checks the kinds of the catalog rows. The catalog exports its rows but no list of its kinds, so this
// checks every kind that a row uses.
func allowsEveryRow(allowed map[string]bool) error {
	for _, row := range operations.BuiltinCatalog().Rows() {
		for _, p := range row.Params {
			if !allowed[string(p.Kind)] {
				return fmt.Errorf("catalog kind %q is not allowed by the schema", p.Kind)
			}
		}
	}
	return nil
}
