package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// wireFallbackDoc is a metadata read with a fallback to an export read. The export takes the same path parameter, and
// the time limit is lowered to 10 seconds. It names example hosts only.
const wireFallbackDoc = `version: 1
kind: example-wiki
summary: Read the metadata of one document, and fall back to its body.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
limits:
  timeout_seconds: 10
operations:
  - id: example-wiki.docs.meta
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
        markdown:
          pointer: /markdown
    fallback:
      operation: example-wiki.docs.export
      when:
        empty: markdown
      fill: [markdown]
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            markdown: Full text
        expect:
          title: First document
          markdown: Full text
  - id: example-wiki.docs.export
    summary: Read the body of one document.
    access: read
    method: GET
    path: /docs/{id}/export
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        markdown:
          pointer: /markdown
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            markdown: Full text
        expect:
          markdown: Full text
`

// wireDualShapeOps is a read whose fields map two reply shapes: the primary pointer reads the wrapped shape, and the
// fallback pointer reads the unwrapped shape. A 404 carries the mapped reason, unless its body message is exactly the
// declared unavailable message. It names example hosts only.
const wireDualShapeOps = `  - id: example-wiki.docs.get
    summary: Read one document in either reply shape.
    access: read
    method: POST
    read_over_post: true
    path: /docs/get
    params:
      - name: id
        type: ID
        in: body
        required: true
    body:
      id: "{{id}}"
    response:
      fields:
        id:
          pointer: /data/document/id
          fallback_pointer: /data/id
          required: true
        title:
          pointer: /data/document/title
          fallback_pointer: /data/title
      errors:
        "404": not_found
      unavailable_message: Endpoint not found
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            data:
              id: doc-1
              title: Setup
        expect:
          id: doc-1
`

// The operations of the fallback specs.
const (
	wireMeta    = "example-wiki.docs.meta"
	wireDualGet = "example-wiki.docs.get"
)

// The replies that a fallback read gets when the first has no Markdown.
const (
	wireEmptyMeta = `{"title":"First document","markdown":""}`
	wireExport    = `{"markdown":"# Body"}`
)

// registerFallbackSteps binds the steps of fallbacks-and-shapes.feature.
func (w *world) registerFallbackSteps(bind *bddsuite.Binder) {
	w.registerFallbackRunSteps(bind)
	w.registerFallbackRefusalSteps(bind)
	w.registerShapeSteps(bind)
}

func (w *world) registerFallbackRunSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated fallback read whose markdown field is empty in the first reply$`, w.aFallbackOverAnEmptyField)
	bind.Then(`^exactly two requests are sent$`, w.twoRequestsAreSent)
	bind.Then(`^the markdown field holds the value of the export$`, w.theMarkdownIsTheExport)
	bind.Then(`^the title of the first reply is kept$`, w.theFirstTitleIsKept)
	bind.Given(`^a validated fallback read whose filled field is present in the first reply$`, w.aFallbackOverAPresentField)
	bind.Given(`^a validated fallback read whose spec lowers the time limit to 10 seconds$`, w.aFallbackOverAnEmptyField)
	bind.Then(`^the shared time limit is recorded once for the read and once for each request$`, w.theLimitIsRecordedThrice)
	bind.Then(`^both requests are sent$`, w.twoRequestsAreSent)
	bind.Given(`^a validated fallback read whose export answers with a redirect$`, w.aFallbackThatIsRedirected)
	bind.Then(`^exactly two requests are sent and none reaches the host the redirect names$`, w.twoRequestsStayOnTheHost)
	bind.Given(`^a validated fallback read whose first reply carries a listed status$`, w.aFallbackOnAListedStatus)
	bind.Then(`^the export is run and its fields fill the record$`, w.theMarkdownIsTheExport)
	bind.Then(`^the record keeps the shape of the first read$`, w.theFirstShapeIsKept)
}

func (w *world) registerFallbackRefusalSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated fallback read whose export answers with not found$`, w.aFallbackThatIsNotFound)
	bind.Then(`^the read fails with the not-found error of the export$`, w.failsAsNotFound)
	bind.Given(`^a validated fallback read whose required markdown field has no value in the first reply$`, w.aFallbackOverAMissingRequiredField)
	bind.Then(`^the read fails with the mapping failure$`, w.failsAsUnexpected)
	bind.Given(`^a validated fallback read with a small reply cap and an export value that no longer fits$`, w.aFallbackOverASmallBudget)
	bind.Given(`^a validated fallback read whose first request gets no reply$`, w.aFallbackWhoseFirstRequestFails)
	bind.Then(`^the read ends with the transport error$`, w.failsAsUnreachable)
	bind.Given(`^a validated fallback read whose first reply cannot be mapped$`, w.aFallbackOverAnUnmappableReply)
	bind.Then(`^the read fails with the mapping error$`, w.theMappingFailsWithoutAFallback)
	bind.Given(`^a validated fallback read whose target field names a converter the engine does not serve$`, w.aFallbackToAnUnservedConverter)
	bind.Then(`^the read is unsupported and raw markup never passes as Markdown$`, w.unsupportedWithoutRawMarkup)
	bind.Given(`^a validated fallback read whose export needs a revision the caller does not give$`, w.aFallbackNeedingARevision)
	bind.Then(`^the read fails with the missing-argument error$`, w.failsAsMissingArgument)
}

func (w *world) registerShapeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field has a primary pointer and a fallback pointer, and a reply with only the fallback shape$`, w.aReplyInTheFallbackShape)
	bind.Then(`^the field holds the value of the fallback pointer$`, w.theIDIsTheFallbackValue)
	bind.Then(`^the fallback pointer of the other field is used too$`, w.theTitleIsTheFallbackValue)
	bind.Given(`^a validated dual-shape read and a reply in the primary shape$`, w.aReplyInThePrimaryShape)
	bind.Then(`^the primary pointers map the reply$`, w.thePrimaryPointersMapTheReply)
	bind.Then(`^the fallback pointers are unused$`, w.theFallbackValuesAreUnused)
	bind.Given(`^a validated dual-shape read whose primary pointer holds an explicit null$`, w.aPrimaryNull)
	bind.Then(`^the field keeps the null and the fallback is not used$`, w.theNullIsKept)
	bind.Given(`^a validated read with an unavailable message rule and a 404 reply that carries the declared message$`, w.a404WithTheMessage)
	bind.Then(`^the read fails as operation unavailable$`, w.failsAsOperationUnavailable)
	bind.Given(`^a validated read with an unavailable message rule and a 404 reply without the declared message$`, w.a404WithoutTheMessage)
	bind.Then(`^the read fails with the mapped not-found reason$`, w.failsAsNotFound)
	bind.Given(`^a validated read with an unavailable message rule and a 401 reply that carries the declared message$`, w.a401WithTheMessage)
	bind.Then(`^the read fails with the error of the 401 status and not as operation unavailable$`, w.failsAsKeyRejected)
}

// fallbackRead keeps a read of the metadata over the document, which answers with the replies.
func (w *world) fallbackRead(doc string, replies ...rebindReply) (*call, error) {
	return w.add(doc, wireMeta, map[string]any{"id": "doc-1"}, replies...)
}

// editedFallback is fallbackRead over the fallback document with one part replaced.
func (w *world) editedFallback(from, to string, replies ...rebindReply) error {
	doc, err := wireReplace(wireFallbackDoc, from, to)
	if err != nil {
		return err
	}
	_, err = w.fallbackRead(doc, replies...)
	return err
}

// plainFallback is fallbackRead over the fallback document.
func (w *world) plainFallback(replies ...rebindReply) error {
	_, err := w.fallbackRead(wireFallbackDoc, replies...)
	return err
}

func (w *world) aFallbackOverAnEmptyField() error {
	return w.plainFallback(rebindJSON(200, wireEmptyMeta), rebindJSON(200, wireExport))
}

func (w *world) twoRequestsAreSent() error {
	return w.sends(2)
}

func (w *world) theMarkdownIsTheExport() error {
	return w.textIs("markdown", "# Body")
}

func (w *world) theFirstTitleIsKept() error {
	return w.textIs("title", "First document")
}

// aFallbackOverAPresentField covers a Markdown text and a number, which both count as present.
func (w *world) aFallbackOverAPresentField() error {
	for _, body := range []string{`{"title":"First document","markdown":"Full text"}`, `{"title":"First document","markdown":5}`} {
		c, err := w.fallbackRead(wireFallbackDoc, rebindJSON(200, body))
		if err != nil {
			return err
		}
		c.succeeds = true
	}
	return nil
}

func (w *world) theLimitIsRecordedThrice() error {
	return w.succeeded(func(c *call) error {
		limits := c.clock.recordedLimits()
		if len(limits) != 3 {
			return fmt.Errorf("got %d time limits, want 3: one shared scope and one per request", len(limits))
		}
		for i, d := range limits {
			if d.Seconds() != 10 {
				return fmt.Errorf("limit %d = %v, want the lowered 10 seconds", i, d)
			}
		}
		return nil
	})
}

func (w *world) aFallbackThatIsRedirected() error {
	return w.plainFallback(rebindJSON(200, wireEmptyMeta), rebindReply{
		status: http.StatusMovedPermanently,
		header: http.Header{"Location": {"https://elsewhere.example.test/v1/docs/doc-1/export"}},
	})
}

func (w *world) twoRequestsStayOnTheHost() error {
	if err := w.sends(2); err != nil {
		return err
	}
	return w.each(func(c *call) error {
		for i, req := range c.transport.seen() {
			if req.url.Host != "docs.example.test" {
				return fmt.Errorf("request %d reached %s, want only docs.example.test", i, req.url.Host)
			}
		}
		return nil
	})
}

func (w *world) aFallbackOnAListedStatus() error {
	return w.editedFallback("      when:\n        empty: markdown\n", "      when:\n        status: [503]\n",
		rebindJSON(http.StatusServiceUnavailable, `{"title":"First document"}`), rebindJSON(200, wireExport))
}

// fieldIsNull checks that the field of every call that succeeded is present and null.
func (w *world) fieldIsNull(name string) error {
	return w.succeeded(func(c *call) error {
		v, present := c.record.Get(name)
		if !present || v != nil {
			return fmt.Errorf("%s = %v (present %v), want null", name, v, present)
		}
		return nil
	})
}

func (w *world) theFirstShapeIsKept() error {
	return w.fieldIsNull("title")
}

func (w *world) aFallbackThatIsNotFound() error {
	return w.plainFallback(rebindJSON(200, wireEmptyMeta), rebindJSON(http.StatusNotFound, `{}`))
}

func (w *world) failsAsNotFound() error {
	return w.failsWith(contract.ErrNotFound)
}

func (w *world) aFallbackOverAMissingRequiredField() error {
	return w.editedFallback("        markdown:\n          pointer: /markdown\n    fallback:",
		"        markdown:\n          pointer: /markdown\n          required: true\n    fallback:",
		rebindJSON(200, `{"title":"First document"}`))
}

func (w *world) aFallbackOverASmallBudget() error {
	title, export := strings.Repeat("t", 50), strings.Repeat("e", 60)
	return w.editedFallback("timeout_seconds: 10", "timeout_seconds: 10\n  max_reply_bytes: 100",
		rebindJSON(200, `{"title":"`+title+`","markdown":""}`), rebindJSON(200, `{"markdown":"`+export+`"}`))
}

func (w *world) aFallbackWhoseFirstRequestFails() error {
	return w.plainFallback(rebindReply{err: errors.New("the connection was refused by the fixture")})
}

func (w *world) failsAsUnreachable() error {
	return w.failsWith(contract.ErrUnreachable)
}

func (w *world) aFallbackOverAnUnmappableReply() error {
	return w.plainFallback(rebindJSON(200, `not json`))
}

// theMappingFailsWithoutAFallback checks the error, and that no fallback request was sent.
func (w *world) theMappingFailsWithoutAFallback() error {
	if err := w.failsAsUnexpected(); err != nil {
		return err
	}
	return w.sends(1)
}

func (w *world) aFallbackToAnUnservedConverter() error {
	return w.editedFallback("          pointer: /markdown\n    examples:",
		"          pointer: /markdown\n          convert: markdown-from-html\n    examples:",
		rebindJSON(200, wireEmptyMeta), rebindJSON(200, `{"markdown":"<p>raw markup</p>"}`))
}

func (w *world) unsupportedWithoutRawMarkup() error {
	return w.each(func(c *call) error {
		if c.record.Str("markdown") != "" {
			return errors.New("raw markup passed as Markdown")
		}
		return failed(c, contract.ErrUnsupportedOperation)
	})
}

// wireRevision is a revision parameter of the given requirement, which follows the id parameter of an operation.
func wireRevision(required string) string {
	return "      - name: revision\n        type: ID\n        in: query\n        required: " + required + "\n"
}

func (w *world) aFallbackNeedingARevision() error {
	const id = "    params:\n      - name: id\n        type: ID\n        in: path\n        required: true\n"
	meta, export := "    path: /docs/{id}/meta\n"+id, "    path: /docs/{id}/export\n"+id
	doc, err := wireReplace(wireFallbackDoc, meta, meta+wireRevision("false"))
	if err != nil {
		return err
	}
	doc, err = wireReplace(doc, export, export+wireRevision("true"))
	if err != nil {
		return err
	}
	_, err = w.fallbackRead(doc, rebindJSON(200, wireEmptyMeta))
	return err
}

func (w *world) failsAsMissingArgument() error {
	return w.failsWith(contract.ErrMissingArgument)
}

// dualRead keeps a read of the dual-shape document that gets the reply.
func (w *world) dualRead(reply rebindReply) error {
	return w.preparing(wireDualShapeOps, wireDualGet, map[string]any{"id": "doc-1"}, reply)
}

func (w *world) aReplyInTheFallbackShape() error {
	return w.dualRead(rebindJSON(200, `{"data":{"id":"doc-1","title":"Setup"}}`))
}

func (w *world) theIDIsTheFallbackValue() error {
	return w.textIs("id", "doc-1")
}

func (w *world) theTitleIsTheFallbackValue() error {
	return w.textIs("title", "Setup")
}

func (w *world) aReplyInThePrimaryShape() error {
	return w.dualRead(rebindJSON(200, `{"data":{"document":{"id":"doc-1","title":"Primary"},"id":"other","title":"Fallback"}}`))
}

func (w *world) thePrimaryPointersMapTheReply() error {
	if err := w.textIs("title", "Primary"); err != nil {
		return err
	}
	return w.textIs("id", "doc-1")
}

func (w *world) theFallbackValuesAreUnused() error {
	return w.succeeded(func(c *call) error {
		if id, title := c.record.Str("id"), c.record.Str("title"); id == "other" || title == "Fallback" {
			return fmt.Errorf("id = %q, title = %q, want no value of the fallback pointers", id, title)
		}
		return nil
	})
}

func (w *world) aPrimaryNull() error {
	return w.dualRead(rebindJSON(200, `{"data":{"document":{"id":"doc-1","title":null},"title":"Fallback"}}`))
}

func (w *world) theNullIsKept() error {
	return w.fieldIsNull("title")
}

func (w *world) a404WithTheMessage() error {
	return w.dualRead(rebindJSON(http.StatusNotFound, `{"message":"Endpoint not found"}`))
}

func (w *world) failsAsOperationUnavailable() error {
	return w.each(func(c *call) error {
		if _, ok := errors.AsType[contract.OperationUnavailableError](c.err); !ok {
			return fmt.Errorf("err = %w, want OperationUnavailableError", c.err)
		}
		return nil
	})
}

func (w *world) a404WithoutTheMessage() error {
	return w.dualRead(rebindJSON(http.StatusNotFound, `{"message":"No document with this ID"}`))
}

func (w *world) a401WithTheMessage() error {
	return w.dualRead(rebindJSON(http.StatusUnauthorized, `{"message":"Endpoint not found"}`))
}

func (w *world) failsAsKeyRejected() error {
	return w.each(func(c *call) error {
		if _, ok := errors.AsType[contract.OperationUnavailableError](c.err); ok {
			return errors.New("a 401 was reported as operation unavailable")
		}
		return failed(c, contract.ErrKeyRejected)
	})
}
