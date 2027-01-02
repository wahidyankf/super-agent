package unit_test

import (
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// titleAnchor is the last reply field of the first operation of the bundled example, before its examples.
const titleAnchor = "        title:\n          pointer: /title\n    examples:"

// withTitle returns the bundled example with more lines after that field.
func withTitle(more string) variant {
	return change(exampleWiki, titleAnchor, "        title:\n          pointer: /title\n"+more+"    examples:")
}

// limitDefault is the end of the limit parameter of the first operation of the bundled example.
const limitDefault = "        default: 20\n    pagination:"

// cursorParam is the start of the cursor parameter of the first operation of the bundled example.
const cursorParam = "      - name: cursor\n        type: ID"

// wireKeyTakers are the parameters that cannot take a wire key.
func wireKeyTakers() map[string]variant {
	return map[string]variant{
		"path parameter": change(exampleWiki, "        in: path\n", "        in: path\n        query_key: docId\n"),
		"body parameter": change(exampleWiki, "        in: body\n", "        in: body\n        query_key: title\n"),
	}
}

// wireKeyClashes are the wire keys that repeat another name.
func wireKeyClashes() map[string]variant {
	const help = "        help: The cursor of the next page.\n"
	return map[string]variant{
		"repeats the parameter name": change(exampleWiki,
			limitDefault, "        default: 20\n        query_key: limit\n    pagination:"),
		"is the same as another query key": change(exampleWiki,
			help, help+"        query_key: pageSize\n",
			limitDefault, "        default: 20\n        query_key: pageSize\n    pagination:"),
	}
}

// parameterDocuments are the fixed Given sentences of the parameters and the reply fields.
func parameterDocuments() map[string]variant {
	return map[string]variant{
		"a connector spec whose query parameter travels under a different wire key": change(exampleWiki,
			limitDefault, "        default: 20\n        query_key: maxResults\n    pagination:"),
		"a connector spec whose list read builds a project key from one issue key pointer": withTitle(
			"        projectKey:\n          project_key: /key\n"),
		"a connector spec whose project key field names a pointer and also builds a key": withTitle(
			"        projectKey:\n          project_key: /key\n          pointer: /key\n"),
		"a connector spec whose built project key field also sets a format": withTitle(
			"        projectKey:\n          project_key: /key\n          format: id\n"),
		"a connector spec whose reply field names a converter that the spec does not know": change(exampleWiki,
			"convert: markdown-from-html", "convert: unknown-converter"),
		"a connector spec whose first operation adds an enum parameter with no values after its two parameters": change(
			exampleWiki, limitDefault,
			"        default: 20\n      - name: state\n        type: Enum\n        in: query\n"+
				"        required: false\n    pagination:"),
	}
}

// registerParameterSteps binds the steps of the parameters, the query keys, the built keys, and the converters.
func (w *world) registerParameterSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, parameterDocuments())
	bind.Given(`^a connector spec whose (path parameter|body parameter) sets a wire key$`, w.choose(wireKeyTakers()))
	bind.Given(`^a connector spec whose query parameter sets a wire key that (.+)$`, w.choose(wireKeyClashes()))
	bind.Given(`^a connector spec whose reply field uses the converter (\S+)$`, w.converter)
	bind.Given(`^a connector spec whose read takes a parameter of the kind (\S+)$`, w.parameterKind)
}

func (w *world) converter(name string) error {
	return w.apply(withTitle("          convert: " + name + "\n"))
}

// parameterKind gives the cursor parameter of the bundled example the kind. An enum also needs its closed values.
func (w *world) parameterKind(kind string) error {
	repl := "      - name: cursor\n        type: " + kind
	if kind == "Enum" {
		repl += "\n        values: [open, closed]"
	}
	return w.apply(change(exampleWiki, cursorParam, repl))
}
