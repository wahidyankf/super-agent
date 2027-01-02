package unit_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net" //nolint:depguard // the Network port dials a net.Conn; net.Pipe joins two ends in memory, so no socket opens
	"net/http"
	"net/netip"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// The operations of the write scenarios.
const writesDocOp = `  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
        flags:
          pointer: /flags
          bool_map: true
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`

const writesHeaderDoc = `  - id: example-wiki.docs.create
    summary: Create one document with a header slot.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
      - name: note
        type: Text
        in: query
        required: false
    headers:
      X-Example-Client: retriever
      X-Note: "{note}"
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`

const writesPathDoc = `  - id: example-wiki.docs.update
    summary: Update one document.
    access: write
    method: PUT
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
      - name: title
        type: Text
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          id: doc-1
          title: First
        response:
          status: 200
          body:
            id: doc-1
        expect:
          id: doc-1
`

const writesOptionalDoc = `  - id: example-wiki.docs.create
    summary: Create one document with an optional note.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
      - name: note
        type: Text
        in: body
        required: false
    body:
      title: "{{title}}"
      note: "{{note}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`

const writesErrorsDoc = `  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      errors:
        "409": document_conflict
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`

const writesNoneDoc = `  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
    body:
      title: "{{title}}"
    pagination:
      style: none
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`

const writesAdminDoc = `  - id: example-wiki.admin.reset
    summary: Reset the example wiki.
    access: admin
    method: POST
    path: /admin/reset
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            id: reset-1
        expect:
          id: reset-1
`

// writesConvertDoc is a write whose reply field names the converter.
func writesConvertDoc(convert string) string {
	return `  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Text
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        summary:
          pointer: /summary
          convert: ` + convert + `
    examples:
      - request:
          title: First
        response:
          status: 201
          body:
            summary: Hi
        expect:
          summary: Hi
`
}

// writesBody returns the JSON body of the last request that the in-memory transport received.

const (
	writesUpdate  = "example-wiki.docs.update"
	writesReset   = "example-wiki.admin.reset"
	writesCreated = `{"id":"doc-9"}`
	// writesReplyText is a text that a 4xx reply holds and no failure may show.
	writesReplyText = "the secret body text"
)

// registerWriteSteps binds the steps of writes-and-outcomes.feature.
func (w *world) registerWriteSteps(bind *bddsuite.Binder) {
	w.registerAcceptedWriteSteps(bind)
	w.registerFailedWriteSteps(bind)
	w.registerRejectedWriteSteps(bind)
	w.registerRenderedWriteSteps(bind)
	w.registerRefusedWriteSteps(bind)
}

func (w *world) registerAcceptedWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write and a replay that accepts it$`, w.anAcceptedCreate)
	bind.Then(`^no confirmation is asked$`, w.oneRequestIsSent)
	bind.Then(`^the result maps the declared fields$`, w.theResultMapsTheID)
	bind.Given(`^a validated write and a replay that answers 429 with a usable wait and then accepts the write$`, w.aWriteRetriedOnce)
	bind.Then(`^the write waits the Retry-After time and is sent again$`, w.waitedBeforeTheSecondRequest)
	bind.Then(`^the write succeeds$`, w.theResultMapsTheID)
	bind.Given(`^a validated write and a source that keeps answering 429$`, w.aWriteThatKeepsBeingRateLimited)
	bind.Then(`^the write stops after three retries$`, w.theWriteStopsAfterThreeRetries)
}

func (w *world) registerFailedWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose request times out after it left$`, w.aWriteThatTimesOut)
	bind.Given(`^a validated write whose (a reply that is over the reply cap|a reply nested past the depth cap|a reply body that breaks while it is read|a connection cut after the request left|an injected transport that fails after sending|a bool map with a value that is not a flag) happens after the request left$`, w.aFailureAfterTheRequestLeft)
	bind.Given(`^a validated write whose (a connection that never opens|a TLS handshake that fails|a source name on a private address) happens before the request leaves$`, w.aFailureBeforeTheRequestLeaves)
	bind.Then(`^the write is refused as a known failure$`, w.refusedAsAKnownFailure)
	bind.Then(`^no request is sent$`, w.noRequestLeaves)
}

func (w *world) registerRejectedWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose source answers with a 4xx status that the spec maps to an error$`, w.aMappedStatus)
	bind.Then(`^the write fails with the error that the spec maps to that status$`, w.failsAsTheMappedError)
	bind.Then(`^the write is not reported as an unknown outcome$`, w.theOutcomeIsNotUnknown)
	bind.Given(`^a validated write whose source answers with a 4xx reply that holds a body$`, w.aRejectionWithABody)
	bind.Then(`^the error does not show the body of the reply$`, w.theErrorHidesThePlantedValue)
	bind.Given(`^a validated write whose source answers with a redirect$`, w.aRedirectedWrite)
	bind.Then(`^the write is refused and exactly one request is sent$`, w.refusedAsRedirectedAfterOneRequest)
}

func (w *world) registerRenderedWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write and an environment with extra headers available$`, w.aWriteWithExtraHeadersAvailable)
	bind.Then(`^the request holds only those headers$`, w.onlyTheWriteHeaders)
	bind.Given(`^a validated write with a key$`, w.anAcceptedCreate)
	bind.Given(`^a validated write with an optional body parameter that the caller does not set$`, w.anUnsetOptionalParameter)
	bind.Then(`^the body has no key for that parameter$`, w.theBodyLacksTheKey)
	bind.Given(`^a validated write whose paging style is none$`, w.aWriteWithPagingStyleNone)
	bind.Then(`^the write runs as an unpaged write$`, w.theWriteRunsUnpaged)
	bind.Given(`^a validated spec with an operation labelled admin$`, w.anAdminOperation)
	bind.When(`^the caller runs the operation through the write path and through the read path$`, w.runsThroughBothPaths)
	bind.Then(`^the write path serves it$`, w.theWritePathServesIt)
	bind.Then(`^the read path refuses it$`, w.theReadPathRefusesIt)
	bind.Given(`^a validated write whose reply field names the editor-data converter$`, w.anEditorDataWrite)
	bind.Then(`^the write is served and no request is refused for the converter$`, w.theEditorTextIsServed)
}

func (w *world) registerRefusedWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose header slot takes a value with a line break$`, w.aWriteHeaderWithALineBreak)
	bind.Given(`^a validated write whose path slot takes a value such as \.\./admin$`, w.aWritePathThatLeavesItsSegment)
	bind.Given(`^a hand-built write model with a paging rule$`, w.aPagedWrite)
	bind.Given(`^a call to a write with an unknown operation, a read operation, an undeclared argument, or a missing required argument$`, w.writesThatTheCatalogRefuses)
	bind.Given(`^a validated write whose reply field names a converter the engine does not serve$`, w.anUnservedWriteConverter)
}

// create keeps the write of one document over the operations, which gets the replies.
func (w *world) create(operations string, replies ...rebindReply) (*call, error) {
	return w.prepare(operations, wireCreate, map[string]any{"title": "First"}, replies...)
}

// creating is create for a step that needs nothing more from the call.
func (w *world) creating(operations string, replies ...rebindReply) error {
	_, err := w.create(operations, replies...)
	return err
}

func (w *world) anAcceptedCreate() error {
	c, err := w.create(writesDocOp, rebindJSON(http.StatusCreated, writesCreated))
	if err != nil {
		return err
	}
	c.succeeds = true
	return nil
}

func (w *world) theResultMapsTheID() error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str("id"); got != "doc-9" {
			return fmt.Errorf("the result holds id %q, want the declared field", got)
		}
		return nil
	})
}

func (w *world) aWriteRetriedOnce() error {
	c, err := w.create(writesDocOp, timingRetryAfter("1"), rebindJSON(http.StatusCreated, writesCreated))
	if err != nil {
		return err
	}
	c.wantWaits = "[1s]"
	return nil
}

func (w *world) aWriteThatKeepsBeingRateLimited() error {
	return w.creating(writesDocOp, timingRetryAfter("1"))
}

func (w *world) theWriteStopsAfterThreeRetries() error {
	if err := w.failsWith(contract.ErrSourceRateLimited); err != nil {
		return err
	}
	return w.stoppedAfterThreeWaits()
}

func (w *world) aWriteThatTimesOut() error {
	c, err := w.create(writesDocOp, rebindReply{stall: true})
	if err != nil {
		return err
	}
	c.clock.expired = true
	return nil
}

// writesFailureReply is the reply, or the transport failure, of a failure that happens after the request left.
func writesFailureReply(failure string) rebindReply {
	switch failure {
	case "a reply that is over the reply cap":
		return rebindJSON(http.StatusCreated, strings.Repeat(" ", replyDefaultCap+1))
	case "a reply nested past the depth cap":
		return rebindJSON(http.StatusCreated, `{"id":`+strings.Repeat("[", replyDepth)+strings.Repeat("]", replyDepth)+"}")
	case "a reply body that breaks while it is read":
		rep := rebindJSON(http.StatusCreated, writesCreated)
		rep.bodyErr = errors.New("the body broke while it was read")
		return rep
	case "a connection cut after the request left":
		return rebindReply{err: io.ErrUnexpectedEOF}
	case "an injected transport that fails after sending":
		return rebindReply{err: errors.New("the injected transport failed after it sent")}
	default:
		return rebindJSON(http.StatusCreated, `{"id":"doc-9","flags":{"alpha":5}}`)
	}
}

func (w *world) aFailureAfterTheRequestLeft(failure string) error {
	return w.creating(writesDocOp, writesFailureReply(failure))
}

// closedPipe is a connection whose other end is already closed, so a TLS handshake on it fails.
func closedPipe() (net.Conn, error) {
	client, server := net.Pipe()
	if err := server.Close(); err != nil {
		return nil, fmt.Errorf("close the far end: %w", err)
	}
	return client, nil
}

// guardedWrite keeps the write of one document over an engine that dials through the network double.
func (w *world) guardedWrite(network *wireNetwork, dials int) error {
	model, err := rebindSpec(writesDocOp)
	if err != nil {
		return err
	}
	source, err := rebindSource()
	if err != nil {
		return err
	}
	eng, err := engine.New(model, source, engine.Ports{
		Credentials: &rebindCredentials{},
		Identities:  rebindIdentities{},
		Clock:       &rebindClock{},
		Network:     network.network(),
	})
	if err != nil {
		return fmt.Errorf("build the engine: %w", err)
	}
	w.calls = append(w.calls, &call{
		name: "a guarded write", eng: eng, op: wireCreate, args: map[string]any{"title": "First"},
		network: network, wantRequests: dials,
	})
	return nil
}

func (w *world) aFailureBeforeTheRequestLeaves(failure string) error {
	public := netip.MustParseAddr("203.0.113.10")
	switch failure {
	case "a connection that never opens":
		return w.guardedWrite(&wireNetwork{
			answers: map[string][]netip.Addr{wireHost: {public}}, dialErr: errors.New("connection refused"),
		}, 1)
	case "a TLS handshake that fails":
		return w.guardedWrite(&wireNetwork{answers: map[string][]netip.Addr{wireHost: {public}}, open: closedPipe}, 1)
	default:
		private := netip.AddrFrom4([4]byte{10, 0, 0, 5})
		return w.guardedWrite(&wireNetwork{
			answers: map[string][]netip.Addr{wireHost: {private}}, dialErr: errors.New("dial must not be reached"),
		}, 0)
	}
}

// refusedAsAKnownFailure checks that each write failed before it left: the error is not an unknown outcome, and the
// source was dialed as often as the Given expects.
func (w *world) refusedAsAKnownFailure() error {
	return w.each(func(c *call) error {
		if c.err == nil || errors.Is(c.err, contract.ErrWriteOutcomeUnknown) {
			return fmt.Errorf("the error is %w, want a known failure that is not an unknown outcome", c.err)
		}
		if got := len(c.network.dialed()); got != c.wantRequests {
			return fmt.Errorf("the source was dialed %d times, want %d", got, c.wantRequests)
		}
		return nil
	})
}

func (w *world) noRequestLeaves() error {
	return w.each(func(c *call) error {
		if c.network == nil {
			return errors.New("the scenario has no network to check")
		}
		if n := c.network.bytesSent(); n != 0 {
			return fmt.Errorf("%d bytes left for the source, want none", n)
		}
		return nil
	})
}

func (w *world) aMappedStatus() error {
	return w.creating(writesErrorsDoc, rebindJSON(http.StatusConflict, `{"message":"taken"}`))
}

func (w *world) failsAsTheMappedError() error {
	return w.failsWith(contract.ErrDocumentConflict)
}

func (w *world) theOutcomeIsNotUnknown() error {
	return w.each(func(c *call) error {
		if c.err == nil || errors.Is(c.err, contract.ErrWriteOutcomeUnknown) {
			return fmt.Errorf("the error is %w, want a failure that is not an unknown outcome", c.err)
		}
		return nil
	})
}

func (w *world) aRejectionWithABody() error {
	c, err := w.create(writesDocOp, rebindJSON(http.StatusBadRequest, `{"message":"`+writesReplyText+`"}`))
	if err != nil {
		return err
	}
	c.planted = writesReplyText
	return nil
}

func (w *world) aRedirectedWrite() error {
	redirect := rebindReply{status: http.StatusFound, header: http.Header{"Location": {"https://elsewhere.example.test/docs"}}}
	return w.creating(writesDocOp, redirect)
}

func (w *world) refusedAsRedirectedAfterOneRequest() error {
	if err := w.failsAsRedirected(); err != nil {
		return err
	}
	return w.sends(1)
}

func (w *world) aWriteWithExtraHeadersAvailable() error {
	return w.creating(writesHeaderDoc, rebindJSON(http.StatusCreated, writesCreated))
}

func (w *world) onlyTheWriteHeaders() error {
	return w.onlyExchange(func(sent wireExchange) error {
		got := strings.Join(requestsHeaderNames(sent.header), ",")
		if want := "Accept,Authorization,Content-Type,X-Example-Client"; got != want {
			return fmt.Errorf("the request holds headers %s, want %s", got, want)
		}
		return nil
	})
}

func (w *world) anUnsetOptionalParameter() error {
	c, err := w.create(writesOptionalDoc, rebindJSON(http.StatusCreated, writesCreated))
	if err != nil {
		return err
	}
	c.field = "note"
	return nil
}

// lastBody runs check on the JSON body of the last request of each call that succeeded.
func (w *world) lastBody(check func(made *call, body map[string]any) error) error {
	return w.succeeded(func(made *call) error {
		sent := len(made.requests())
		if sent == 0 {
			return errors.New("no request was sent")
		}
		body, err := sentBody(made, sent-1, sent)
		if err != nil {
			return err
		}
		return check(made, body)
	})
}

func (w *world) theBodyLacksTheKey() error {
	return w.lastBody(func(c *call, body map[string]any) error {
		if value, present := body[c.field]; c.field == "" || present {
			return fmt.Errorf("the body holds a %q key %v, want none", c.field, value)
		}
		return nil
	})
}

func (w *world) aWriteWithPagingStyleNone() error {
	return w.creating(writesNoneDoc, rebindJSON(http.StatusCreated, writesCreated))
}

func (w *world) theWriteRunsUnpaged() error {
	if err := w.theResultMapsTheID(); err != nil {
		return err
	}
	return w.sends(1)
}

func (w *world) anAdminOperation() error {
	return w.preparing(writesAdminDoc, writesReset, nil, rebindJSON(http.StatusOK, `{"id":"reset-1"}`))
}

func (w *world) runsThroughBothPaths(ctx context.Context) error {
	return w.run(func(c *call) {
		_, c.err = c.eng.Write(ctx, c.op, contract.NewArgs(c.args))
		_, c.again = c.eng.Read(ctx, c.op, contract.NewArgs(c.args))
	})
}

func (w *world) theWritePathServesIt() error {
	return w.succeeded(func(c *call) error { return requested(c, 1) })
}

func (w *world) theReadPathRefusesIt() error {
	return w.each(func(c *call) error {
		if !errors.Is(c.again, contract.ErrWrongOperationClass) {
			return fmt.Errorf("the read path error is %w, want the wrong operation class", c.again)
		}
		return nil
	})
}

func (w *world) anEditorDataWrite() error {
	editor := `{"summary":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hi"}]}]}}`
	return w.creating(writesConvertDoc("text-from-editor-data"), rebindJSON(http.StatusCreated, editor))
}

func (w *world) theEditorTextIsServed() error {
	return w.succeeded(func(c *call) error {
		if !strings.Contains(c.record.Str("summary"), "Hi") {
			return fmt.Errorf("the summary is %q, want the plain text of the editor data", c.record.Str("summary"))
		}
		return requested(c, 1)
	})
}

func (w *world) aWriteHeaderWithALineBreak() error {
	c, err := w.create(writesHeaderDoc, rebindJSON(http.StatusCreated, writesCreated))
	if err != nil {
		return err
	}
	c.args["note"], c.wantErr = "line one\nline two", engine.ErrInvalidHeader
	return nil
}

func (w *world) aWritePathThatLeavesItsSegment() error {
	c, err := w.prepare(writesPathDoc, writesUpdate, map[string]any{"id": "../admin", "title": "x"},
		rebindJSON(http.StatusOK, `{"id":"doc-1"}`))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrInvalidID
	return nil
}

// The engine may refuse the model when it is built or the write when it runs; either refusal sends nothing.
func (w *world) aPagedWrite() error {
	model, err := rebindSpec(writesDocOp)
	if err != nil {
		return err
	}
	model.Operations[0].Pagination = &spec.Pagination{Style: "page-all", PageSize: 2, MaxPages: 2}
	source, err := rebindSource()
	if err != nil {
		return err
	}
	transport := rebindReplies(rebindJSON(http.StatusCreated, writesCreated))
	eng, buildErr := engine.New(model, source, wirePorts(&rebindClock{}, transport))
	w.calls = append(w.calls, &call{
		name: "a paged write", eng: eng, op: wireCreate, args: map[string]any{"title": "First"},
		transport: transport, err: buildErr, wantErr: contract.ErrUnsupportedOperation,
	})
	return nil
}

func (w *world) writesThatTheCatalogRefuses() error {
	rows := []struct {
		op   contract.OperationID
		args map[string]any
		want error
	}{
		{op: "example-wiki.docs.nope", args: map[string]any{"title": "x"}, want: contract.ErrUnsupportedOperation},
		{op: requestsOne, args: map[string]any{"id": "doc-1"}, want: contract.ErrWrongOperationClass},
		{op: wireCreate, args: map[string]any{"title": "x", "extra": "y"}, want: contract.ErrUnknownArgument},
		{op: wireCreate, args: map[string]any{}, want: contract.ErrMissingArgument},
	}
	for _, row := range rows {
		c, err := w.prepare(writesDocOp+readsObjectDoc(""), row.op, row.args, rebindJSON(http.StatusCreated, writesCreated))
		if err != nil {
			return err
		}
		c.wantErr = row.want
	}
	return nil
}

func (w *world) anUnservedWriteConverter() error {
	c, err := w.create(writesConvertDoc("markdown-from-html"), rebindJSON(http.StatusCreated, `{"summary":"<p>Hi</p>"}`))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrUnsupportedOperation
	return nil
}
