package unit_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// postReadOp is a read sent over POST with its read-over-POST marker and an empty body.
const postReadOp = `  - id: example-wiki.docs.search
    summary: Search documents.
    access: read
    method: POST
    read_over_post: true
    path: /search
    body: {}
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            id: doc-1
        expect:
          id: doc-1
`

// callOpTemplate is one operation of the given label and method. The marker and the body lines are optional.
const callOpTemplate = `  - id: example-wiki.docs.call
    summary: Call the operation.
    access: %s
    method: %s
%s    path: /docs
%s    response:
      fields:
        id:
          pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            id: doc-1
        expect:
          id: doc-1
`

// singleOpDoc returns a document of one operation with the label, the method, and the POST marker given. A marked
// operation carries the empty body that a POST read needs.
func singleOpDoc(access, method string, marker bool) string {
	extra, body := "", ""
	if marker {
		extra = "    read_over_post: true\n"
		body = "    body: {}\n"
	}
	return oneOp(fmt.Sprintf(callOpTemplate, access, method, extra, body))
}

// nestedBody returns a flow mapping that nests the given number of levels, with the top-level object as level one.
func nestedBody(levels int) string {
	return strings.Repeat("{k: ", levels) + "1" + strings.Repeat("}", levels)
}

// accessPair is an access label, a method, and the read-over-POST marker.
type accessPair struct {
	access, method string
	marker         bool
}

// postReadDocuments are the fixed Given sentences that change a POST read, which is the operation at index four.
func postReadDocuments() map[string]variant {
	return map[string]variant{
		"a connector spec whose POST read declares no body": change(withOps(postReadOp), "    body: {}\n", ""),
		"a connector spec whose POST read body takes a path parameter in its collection field": change(withOps(postReadOp),
			"    path: /search\n    body: {}\n",
			"    path: /docs/{id}\n    params:\n      - name: id\n        type: ID\n        in: path\n        required: true\n"+
				"    body:\n      collectionId: \"{{id}}\"\n"),
		"a connector spec whose POST read body holds the text \"id-\" followed by a body slot": change(withOps(postReadOp),
			"    body: {}\n",
			"    params:\n      - name: title\n        type: Name\n        in: body\n        required: true\n"+
				"    body:\n      title: \"id-{{title}}\"\n"),
		"a connector spec whose POST read declares a parameter with a resolve": change(withOps(postReadOp), "    body: {}\n",
			"    params:\n      - name: query\n        type: Text\n        in: body\n        required: false\n"+
				"        resolve:\n          operation: example-wiki.docs.list\n          field: id\n"+
				"    body:\n      query: \"{{query}}\"\n"),
	}
}

// registerAccessSteps binds the steps of the access labels, the methods, and the POST read marker.
func (w *world) registerAccessSteps(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec with one operation labelled (\S+), sent with method (\S+), and marker (yes|no)$`,
		w.oneOperation)
	bind.Given(`^a connector spec whose first operation is labelled (\S+)$`, w.labelledFirstOperation)
	bind.Given(`^a connector spec whose delete operation is labelled read$`,
		w.given(change(exampleWiki, "    access: write\n    method: DELETE", "    access: read\n    method: DELETE")))
	bind.Given(`^a connector spec whose POST read omits the read-over-POST marker$`,
		w.givenAfterAccepted(change(withOps(postReadOp), "    read_over_post: true\n", "")))
	bind.Given(`^a connector spec whose GET read sets the read-over-POST marker$`,
		w.given(change(exampleWiki, "    method: GET\n    path: /docs\n",
			"    method: GET\n    read_over_post: true\n    path: /docs\n")))
	w.givenEach(bind, postReadDocuments())
	bind.Given(`^a connector spec whose POST read body nests (\d+) levels$`, w.nestedPostBody)
	bind.Given(`^a connector spec whose POST read sets the header (\S+) to text/plain$`, w.postReadHeader)
	w.registerAccessCalls(bind)
}

// registerAccessCalls binds the calls of the access rules and their outcomes.
func (w *world) registerAccessCalls(bind *bddsuite.Binder) {
	bind.Given(`^a body that is a list holding an object whose field is a list of one text value$`, w.nestedListBody)
	bind.When(`^the caller checks the pair against the access matrix$`, w.checkPair)
	bind.When(`^the caller validates a spec that holds the operation$`, w.validate)
	bind.When(`^the caller reads the POST body limits$`, w.readPostBodyLimits)
	bind.When(`^the caller measures the depth of the body$`, w.measureDepth)
	bind.Then(`^the matrix answers (accepted|refused) for the pair$`, w.matrixAnswers)
	bind.Then(`^the size limit is (\d+) bytes$`, w.sizeLimitIs)
	bind.Then(`^the depth limit is (\d+) levels$`, w.depthLimitIs)
	bind.Then(`^the depth is (\d+) levels$`, w.depthIs)
}

func (w *world) oneOperation(access, method, marker string) {
	w.pair = accessPair{access: access, method: method, marker: marker == "yes"}
	w.use(singleOpDoc(access, method, w.pair.marker))
}

func (w *world) labelledFirstOperation(label string) error {
	return w.apply(change(exampleWiki, "    access: read\n    method: GET\n    path: /docs\n    params:",
		"    access: "+label+"\n    method: GET\n    path: /docs\n    params:"))
}

func (w *world) nestedPostBody(levels int) error {
	return w.apply(change(withOps(postReadOp), "    body: {}\n", "    body: "+nestedBody(levels)+"\n"))
}

func (w *world) postReadHeader(header string) error {
	return w.apply(change(withOps(postReadOp), "    body: {}\n",
		"    body: {}\n    headers:\n      "+header+": text/plain\n"))
}

func (w *world) nestedListBody() {
	w.body = []any{map[string]any{"field": []any{"text"}}}
}

func (w *world) checkPair() error {
	if w.pair.access == "" {
		return errors.New("no Given named a pair")
	}
	allowed := spec.AccessMethodAllowed(w.pair.access, w.pair.method, w.pair.marker)
	w.allowed = &allowed
	return nil
}

func (w *world) matrixAnswers(verdict string) error {
	if w.allowed == nil {
		return errors.New("no When asked the access matrix")
	}
	if *w.allowed != (verdict == "accepted") {
		return errors.New("the matrix answers " + strconv.FormatBool(*w.allowed) + "; want " + verdict)
	}
	return nil
}

func (w *world) readPostBodyLimits() {
	w.sizeLimit, w.depthLimit = spec.MaxPostBodyBytes, spec.MaxPostBodyDepth
}

func (w *world) measureDepth() {
	w.depth = spec.BodyDepth(w.body)
}

func (w *world) sizeLimitIs(want int) error {
	return same("size limit in bytes", w.sizeLimit, want)
}

func (w *world) depthLimitIs(want int) error {
	return same("depth limit in levels", w.depthLimit, want)
}

func (w *world) depthIs(want int) error {
	return same("depth in levels", w.depth, want)
}

// same checks one number that a scenario states.
func same(what string, got, want int) error {
	if got != want {
		return fmt.Errorf("%s = %d; want %d", what, got, want)
	}
	return nil
}
