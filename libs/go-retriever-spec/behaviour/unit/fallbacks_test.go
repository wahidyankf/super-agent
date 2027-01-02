package unit_test

import (
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// fallbackMetaTemplate is a single-object read at index four with one fallback. The three values are the target
// operation, the closed trigger as a flow mapping, and the fill list as a flow sequence.
const fallbackMetaTemplate = `  - id: example-wiki.docs.meta
    summary: Read the metadata of one document.
    access: read
    method: GET
    path: /docs/{id}/meta
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
        body:
          pointer: /body
    fallback:
      operation: %s
      when: %s
      fill: %s
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
        expect: {}
`

// fullOp is a single-object read with the same parameter as the metadata read, so it is a valid fallback target.
const fullOp = `  - id: example-wiki.docs.full
    summary: Read the full text of one document.
    access: read
    method: GET
    path: /docs/{id}/full
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
        body:
          pointer: /body
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            body: Hello
        expect: {}
`

// chainOp is a single-object read that declares a fallback of its own, so it may not be the target of another.
const chainOp = `  - id: example-wiki.docs.chain
    summary: Read a document through a chain.
    access: read
    method: GET
    path: /docs/{id}/chain
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
        body:
          pointer: /body
    fallback:
      operation: example-wiki.docs.get
      when: {status: [404]}
      fill: [body]
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            body: Hello
        expect: {}
`

// meta returns the metadata read at index four with the given target, trigger, and fill.
func meta(target, when, fill string) string {
	return fmt.Sprintf(fallbackMetaTemplate, target, when, fill)
}

// fallbackRead returns the variant that appends the metadata read, whose fallback reads the full document, and that
// full read.
func fallbackRead(when, fill string) variant {
	return change(withOps(meta("example-wiki.docs.full", when, fill), fullOp))
}

// chainChanges is the fallback change that the "in which" Given sentence names.
func chainChanges() map[string]variant {
	return map[string]variant{
		"the fallback target also declares a fallback": change(
			withOps(meta("example-wiki.docs.chain", "{status: [404]}", "[title]"), chainOp)),
	}
}

// fallbackTriggers are the closed triggers, as the Examples name them.
func fallbackTriggers() map[string]variant {
	return map[string]variant{
		"the markdown field is empty":    fallbackRead("{empty: body}", "[title]"),
		"the first reply has status 404": fallbackRead("{status: [404]}", "[title]"),
	}
}

// fallbackTargets are the targets that are not a read of the same spec with the same parameters.
func fallbackTargets() map[string]variant {
	read := func(target string) string { return withOps(meta(target, "{status: [404]}", "[title]")) }
	return map[string]variant{
		"a write operation": change(read("example-wiki.docs.delete")),
		"an operation id that the spec does not declare": change(read("example-wiki.docs.none")),
		// The target of this row declares a parameter that the metadata read does not declare, so the metadata read has
		// no path parameter here.
		"a read that declares a parameter the first read does not declare": change(read("example-wiki.docs.get"),
			"    path: /docs/{id}/meta\n    params:\n      - name: id\n        type: ID\n        in: path\n"+
				"        required: true\n",
			"    path: /docs/meta\n"),
	}
}

// registerFallbackSteps binds the steps of the fallback reads and the fallback pointers.
func (w *world) registerFallbackSteps(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec whose metadata read falls back to the body read when (.+)$`,
		w.choose(fallbackTriggers()))
	bind.Given(`^a connector spec whose fallback names both an empty field and an HTTP status as its trigger$`,
		w.given(fallbackRead("{empty: body, status: [404]}", "[title]")))
	bind.Given(`^a connector spec whose fallback fill list is empty$`,
		w.given(fallbackRead("{status: [404]}", "[]")))
	bind.Given(`^a connector spec whose fallback trigger lists the status (\d+)$`, w.triggerStatus)
	bind.Given(`^a connector spec whose fallback targets (.+)$`, w.choose(fallbackTargets()))
	bind.Given(`^a connector spec whose document read maps the id from a wrapped pointer, with a second pointer `+
		`for the unwrapped shape$`, w.given(change(exampleWiki, "        id:\n          pointer: /id\n        title:",
		"        id:\n          pointer: /data/id\n          fallback_pointer: /id\n        title:")))
}

func (w *world) triggerStatus(status int) error {
	return w.apply(fallbackRead(fmt.Sprintf("{status: [%d]}", status), "[title]"))
}
