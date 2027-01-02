package unit_test

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// docLayoutOp is a single-object read at index zero whose document layout has ten metadata lines. The first nine are
// field lines, and the tenth is a verbatim line. Its body converts with markdown-from-adf, as its field does.
func docLayoutOp() string {
	var data strings.Builder
	data.WriteString(`  - id: example-wiki.docs.report
    summary: Render one document report.
    access: read
    method: GET
    path: /docs/{id}/report
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
        key:
          pointer: /key
        body:
          pointer: /body
          convert: markdown-from-adf
`)
	for i := range 9 {
		fmt.Fprintf(&data, "        f%d:\n          pointer: /f%d\n", i, i)
	}
	data.WriteString("      document:\n        title: title\n        lines:\n")
	for i := range 9 {
		fmt.Fprintf(&data, "          - label: Field %d\n            field: f%d\n", i, i)
	}
	data.WriteString(`          - label: Key
            verbatim: key
        body:
          field: body
          convert: markdown-from-adf
          heading: Description
          empty: (no description)
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: Report
            key: EX-1
            body: ""
        expect: {}
`)
	return data.String()
}

// layoutDocuments are the fixed Given sentences of the document layout, on a read of one document at index zero.
func layoutDocuments() map[string]variant {
	base := oneOp(docLayoutOp())
	return map[string]variant{
		"a connector spec whose single-object read renders a document with a title, metadata lines, and a body": change(
			base),
		"a connector spec whose list read declares a document layout": change(base,
			"    response:\n      fields:\n", "    response:\n      items: /items\n      fields:\n"),
		"a connector spec whose single-object read sets both a document layout and a markdown output field": change(base,
			"      document:\n", "      markdown: body\n      document:\n"),
		"a connector spec whose first metadata line has a label that is not in the closed form": change(base,
			"          - label: Field 0\n", "          - label: "+strings.Repeat("L", 33)+"\n"),
		"a connector spec whose verbatim metadata line also sets a join": change(base,
			"          - label: Key\n            verbatim: key\n",
			"          - label: Key\n            verbatim: key\n            join: \", \"\n"),
		// The body names the converter of its field. Here the body names another converter than the field uses.
		"a connector spec whose description body names a converter that its field does not use": change(base,
			"        body:\n          field: body\n          convert: markdown-from-adf\n",
			"        body:\n          field: body\n          convert: markdown-from-html\n"),
		"a connector spec whose document layout names a field that the operation does not declare": change(base,
			"          - label: Field 0\n            field: f0\n",
			"          - label: Field 0\n            field: missing\n"),
	}
}

// registerLayoutSteps binds the steps of the document layout.
func (w *world) registerLayoutSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, layoutDocuments())
	bind.Then(`^the finding names a path under the document of the first operation$`, w.findingUnderFirstDocument)
}

func (w *world) findingUnderFirstDocument() error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	if !hasFindingUnder(result, "/operations/0/response/document") {
		return errors.New("no finding under the document of the first operation:\n" + text(result))
	}
	return nil
}
