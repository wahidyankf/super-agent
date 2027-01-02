package unit_test

import (
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// echoOp is a single-object read whose reply echoes its key parameter at the pointer of its id field.
const echoOp = `  - id: example-wiki.docs.fetch
    summary: Fetch one document.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        id:
          pointer: /id
      echo:
        param: id
        pointer: /id
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            id: doc-1
        expect:
          id: doc-1
`

// echoDocuments are the fixed Given sentences of the key echo.
func echoDocuments() map[string]variant {
	base := oneOp(echoOp)
	return map[string]variant{
		"a connector spec whose single-object read echoes the key parameter at a reply pointer": change(base),
		"a connector spec whose list read declares a key echo": change(exampleWiki,
			"    response:\n      items: /items\n",
			"    response:\n      items: /items\n      echo:\n        param: cursor\n        pointer: /id\n"),
		"a connector spec whose single-object read echoes a parameter named other that it does not declare": change(base,
			"        param: id", "        param: other"),
		"a connector spec whose single-object read echoes a key with no pointer": change(base,
			"      echo:\n        param: id\n        pointer: /id\n", "      echo:\n        param: id\n"),
		"a connector spec whose write declares a key echo": change(base,
			"    access: read\n    method: GET\n", "    access: write\n    method: PUT\n"),
	}
}

// registerEchoSteps binds the steps of the key echo.
func (w *world) registerEchoSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, echoDocuments())
}
