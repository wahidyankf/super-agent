package unit_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
)

// The write operation of the replay stub scenarios.
const replayWriteOp = `  - id: example-wiki.docs.create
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

const (
	// replayHost is the documentation host that the requests to the stub name.
	replayHost = "https://docs.example.test"
	replayDoc  = "/v1/docs/doc-1"
	// replaySent is the body that a write sends to the stub.
	replaySent = `{"title":"First"}`
)

// replayReply is the reply of the stub, as a scenario reads it.
type replayReply struct {
	header http.Header
	body   string
	status int
	err    error
}

// replayTrackedBody is a request body that records whether it was read to its end and closed.
type replayTrackedBody struct {
	r      io.Reader
	read   bool
	closed bool
}

// Read reads the body, and records the end of it.
func (b *replayTrackedBody) Read(p []byte) (int, error) {
	count, err := b.r.Read(p)
	if errors.Is(err, io.EOF) {
		b.read = true
		return count, io.EOF
	}
	if err != nil {
		return count, fmt.Errorf("read the tracked body: %w", err)
	}
	return count, nil
}

// Close records the close.
func (b *replayTrackedBody) Close() error {
	b.closed = true
	return nil
}

// exchange is the state of a replay stub scenario: the model or the stub that the Given built, what it scripted, and
// what the When got back.
type exchange struct {
	model    *spec.Spec
	stub     *replay.Stub
	scripted error
	body     *replayTrackedBody
	replies  []replayReply
	buildErr error
}

// registerReplaySteps binds the steps of replay-stub.feature.
func (w *world) registerReplaySteps(bind *bddsuite.Binder) {
	w.registerReplayGivenSteps(bind)
	w.registerReplaySendSteps(bind)
	w.registerReplayOutcomeSteps(bind)
}

func (w *world) registerReplayGivenSteps(bind *bddsuite.Binder) {
	bind.Given(`^a replay stub built from a validated spec with a read example$`, w.aStubWithAReadExample)
	bind.Given(`^a replay stub built from a validated spec with a write example$`, w.aStubWithAWriteExample)
	bind.Given(`^a replay stub built from a validated spec$`, w.aStubOfTheDocument)
	bind.Given(`^a replay stub scripted with two replies$`, w.aStubWithTwoReplies)
	bind.Given(`^a replay stub scripted with a transport failure$`, w.aStubWithAFailure)
	bind.Given(`^a replay stub built from a validated spec with a canned reply that has no body$`, w.aStubWithoutAReplyBody)
	bind.Given(`^a replay stub and a request that carries a body$`, w.aStubAndATrackedBody)
	bind.Given(`^a validated spec with two read examples whose requests are the same$`, w.aStubWithTwoSameExamples)
	bind.Given(`^a spec whose example request names a parameter that the catalog refuses$`, w.anExampleThatDoesNotBind)
	bind.Given(`^a spec whose example body has no JSON form$`, w.anExampleBodyWithoutJSON)
}

func (w *world) registerReplaySendSteps(bind *bddsuite.Binder) {
	bind.When(`^a request matching the example is sent through the stub$`, w.sendsTheListRequest)
	bind.When(`^a request that matches both examples is sent through the stub$`, w.sendsTheListRequest)
	bind.When(`^the write is sent through the stub$`, w.sendsTheWrite)
	bind.When(`^one matching request and one unmatched request are sent$`, w.sendsOneMatchingAndOneUnmatched)
	bind.When(`^three requests are sent through the stub$`, w.sendsThreeRequests)
	bind.When(`^a request is sent through the stub$`, w.sendsTheDocumentRequest)
	bind.When(`^a matching request is sent through the stub$`, w.sendsTheDocumentRequest)
	bind.When(`^the request is sent through the stub$`, w.sendsTheTrackedBody)
	bind.When(`^the caller builds the stub$`, w.buildsTheStub)
}

func (w *world) registerReplayOutcomeSteps(bind *bddsuite.Binder) {
	bind.Then(`^the reply holds the canned status, header, and body of the example$`, w.theCannedReadReply)
	bind.Then(`^the reply holds the canned write reply$`, w.theCannedWriteReply)
	bind.Then(`^the record holds the body that the write sent$`, w.theRecordHoldsTheWrittenBody)
	bind.Then(`^the record holds both requests$`, w.theRecordHoldsBoth)
	bind.Then(`^the unmatched count is one$`, w.oneIsUnmatched)
	bind.Then(`^the first request receives the first reply$`, w.theFirstReplyComesFirst)
	bind.Then(`^the second and third requests receive the second reply$`, w.theSecondReplyRepeats)
	bind.Then(`^the stub returns the scripted error$`, w.theScriptedErrorReturns)
	bind.Then(`^the request is recorded$`, w.theRequestIsRecorded)
	bind.Then(`^the reply body is empty$`, w.theReplyBodyIsEmpty)
	bind.Then(`^the stub has read and closed the request body$`, w.theBodyWasReadAndClosed)
	bind.Then(`^the reply is the canned reply of the first example$`, w.theFirstExampleAnswers)
	bind.Then(`^the construction fails$`, w.theStubIsRefused)
}

// stubOf builds the stub of the model, after the edit of its first example.
func (w *world) stubOf(operations string, edit func(op *spec.Operation)) error {
	model, err := rebindSpec(operations)
	if err != nil {
		return err
	}
	if edit != nil {
		edit(&model.Operations[0])
	}
	stub, err := rebindStub(model)
	if err != nil {
		return err
	}
	w.exchange = &exchange{model: model, stub: stub}
	return nil
}

func (w *world) aStubWithAReadExample() error {
	return w.stubOf(readsListDoc, func(op *spec.Operation) {
		op.Examples[0].Response.Headers = map[string]string{"X-Canned": "yes"}
	})
}

func (w *world) aStubWithAWriteExample() error {
	return w.stubOf(replayWriteOp, nil)
}

func (w *world) aStubOfTheDocument() error {
	return w.stubOf(readsObjectDoc(""), nil)
}

func (w *world) aStubWithTwoReplies() error {
	if err := w.aStubOfTheDocument(); err != nil {
		return err
	}
	w.exchange.stub.Script(http.MethodGet, replayDoc,
		replay.Reply{Status: http.StatusOK, Body: []byte(`{"title":"one"}`), Header: nil},
		replay.Reply{Status: http.StatusOK, Body: []byte(`{"title":"two"}`), Header: nil},
	)
	return nil
}

func (w *world) aStubWithAFailure() error {
	if err := w.aStubOfTheDocument(); err != nil {
		return err
	}
	w.exchange.scripted = errors.New("the scripted transport failure")
	w.exchange.stub.Fail(http.MethodGet, replayDoc, w.exchange.scripted)
	return nil
}

func (w *world) aStubWithoutAReplyBody() error {
	return w.stubOf(readsObjectDoc(""), func(op *spec.Operation) { op.Examples[0].Response.Body = nil })
}

func (w *world) aStubAndATrackedBody() error {
	if err := w.stubOf(replayWriteOp, nil); err != nil {
		return err
	}
	w.exchange.body = &replayTrackedBody{r: strings.NewReader(replaySent)}
	return nil
}

func (w *world) aStubWithTwoSameExamples() error {
	return w.stubOf(readsListDoc, func(op *spec.Operation) {
		second := op.Examples[0]
		second.Response.Body = map[string]any{"items": []any{map[string]any{"id": "doc-9"}}}
		op.Examples = append(slices.Clone(op.Examples), second)
	})
}

// refusedExample keeps a model whose example the edit breaks, for the When to build a stub from.
func (w *world) refusedExample(edit func(example *spec.Example)) error {
	model, err := rebindSpec(readsObjectDoc(""))
	if err != nil {
		return err
	}
	edit(&model.Operations[0].Examples[0])
	w.exchange = &exchange{model: model}
	return nil
}

func (w *world) anExampleThatDoesNotBind() error {
	return w.refusedExample(func(example *spec.Example) { example.Request["bogus"] = "x" })
}

func (w *world) anExampleBodyWithoutJSON() error {
	return w.refusedExample(func(example *spec.Example) { example.Response.Body = make(chan int) })
}

func (w *world) buildsTheStub() error {
	if w.exchange == nil {
		return errors.New("the scenario prepared no spec")
	}
	w.exchange.stub, w.exchange.buildErr = replay.New(w.exchange.model)
	return nil
}

func (w *world) theStubIsRefused() error {
	if w.exchange == nil || w.exchange.buildErr == nil {
		return errors.New("the stub is built, want a refusal")
	}
	return nil
}

// send sends one request through the stub, and keeps the reply or the transport error.
func (w *world) send(ctx context.Context, method, path string, body io.Reader) error {
	if w.exchange == nil || w.exchange.stub == nil {
		return errors.New("the scenario built no stub")
	}
	req, err := http.NewRequestWithContext(ctx, method, replayHost+path, body)
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}
	var reply replayReply
	resp, sendErr := w.exchange.stub.RoundTrip(req)
	if sendErr == nil {
		read, readErr := io.ReadAll(resp.Body)
		if closeErr := errors.Join(readErr, resp.Body.Close()); closeErr != nil {
			return fmt.Errorf("read the reply body: %w", closeErr)
		}
		reply = replayReply{header: resp.Header, body: string(read), status: resp.StatusCode}
	}
	reply.err = sendErr
	w.exchange.replies = append(w.exchange.replies, reply)
	return nil
}

func (w *world) sendsTheListRequest(ctx context.Context) error {
	return w.send(ctx, http.MethodGet, "/v1/docs?limit=20", nil)
}

func (w *world) sendsTheDocumentRequest(ctx context.Context) error {
	return w.send(ctx, http.MethodGet, replayDoc, nil)
}

func (w *world) sendsTheWrite(ctx context.Context) error {
	return w.send(ctx, http.MethodPost, "/v1/docs", strings.NewReader(replaySent))
}

func (w *world) sendsTheTrackedBody(ctx context.Context) error {
	if w.exchange == nil || w.exchange.body == nil {
		return errors.New("the scenario prepared no request body")
	}
	return w.send(ctx, http.MethodPost, "/v1/docs", w.exchange.body)
}

func (w *world) sendsOneMatchingAndOneUnmatched(ctx context.Context) error {
	if err := w.sendsTheDocumentRequest(ctx); err != nil {
		return err
	}
	return w.send(ctx, http.MethodGet, "/v1/docs/other", nil)
}

func (w *world) sendsThreeRequests(ctx context.Context) error {
	for range 3 {
		if err := w.sendsTheDocumentRequest(ctx); err != nil {
			return err
		}
	}
	return nil
}

// replied returns the reply with the given index, out of the number of requests sent, when the stub answered it.
func (w *world) replied(index, count int) (replayReply, error) {
	if w.exchange == nil || len(w.exchange.replies) != count {
		return replayReply{}, fmt.Errorf("the scenario did not send %d requests", count)
	}
	got := w.exchange.replies[index]
	if got.err != nil {
		return replayReply{}, fmt.Errorf("the stub fails request %d: %w", index+1, got.err)
	}
	return got, nil
}

func (w *world) theCannedReadReply() error {
	got, err := w.replied(0, 1)
	if err != nil {
		return err
	}
	if got.status != http.StatusOK || got.header.Get("X-Canned") != "yes" || !strings.Contains(got.body, `"doc-1"`) {
		return fmt.Errorf("the reply is %d with header %q and body %s, want the canned status, header, and body",
			got.status, got.header.Get("X-Canned"), got.body)
	}
	return nil
}

func (w *world) theCannedWriteReply() error {
	got, err := w.replied(0, 1)
	if err != nil {
		return err
	}
	if got.status != http.StatusCreated || !strings.Contains(got.body, `"doc-9"`) {
		return fmt.Errorf("the reply is %d with body %s, want the canned write reply", got.status, got.body)
	}
	return nil
}

// recorded returns the requests that the stub recorded, when there are as many as expected.
func (w *world) recorded(count int) ([]replay.Request, error) {
	if w.exchange == nil || w.exchange.stub == nil {
		return nil, errors.New("the scenario built no stub")
	}
	requests := w.exchange.stub.Requests()
	if len(requests) != count {
		return nil, fmt.Errorf("the record holds %d requests, want %d", len(requests), count)
	}
	return requests, nil
}

func (w *world) theRecordHoldsTheWrittenBody() error {
	requests, err := w.recorded(1)
	if err != nil {
		return err
	}
	if got := string(requests[0].Body); got != replaySent {
		return fmt.Errorf("the record holds the body %s, want the body the write sent", got)
	}
	return nil
}

// The first request must be answered and the second refused.
func (w *world) theRecordHoldsBoth() error {
	if _, err := w.replied(0, 2); err != nil {
		return err
	}
	if w.exchange.replies[1].err == nil {
		return errors.New("the unmatched request is answered, want it refused")
	}
	_, err := w.recorded(2)
	return err
}

func (w *world) oneIsUnmatched() error {
	if w.exchange == nil || w.exchange.stub == nil {
		return errors.New("the scenario built no stub")
	}
	if n := w.exchange.stub.Unmatched(); n != 1 {
		return fmt.Errorf("the unmatched count is %d, want one", n)
	}
	return nil
}

// repliesHold checks the body of the replies with the given indexes, out of three.
func (w *world) repliesHold(want string, indexes ...int) error {
	for _, index := range indexes {
		got, err := w.replied(index, 3)
		if err != nil {
			return err
		}
		if !strings.Contains(got.body, want) {
			return fmt.Errorf("request %d receives %s, want %s", index+1, got.body, want)
		}
	}
	return nil
}

func (w *world) theFirstReplyComesFirst() error {
	return w.repliesHold(`"one"`, 0)
}

func (w *world) theSecondReplyRepeats() error {
	return w.repliesHold(`"two"`, 1, 2)
}

func (w *world) theScriptedErrorReturns() error {
	if w.exchange == nil || w.exchange.scripted == nil || len(w.exchange.replies) != 1 {
		return errors.New("the scenario scripted no failure, or sent no request")
	}
	if got := w.exchange.replies[0].err; !errors.Is(got, w.exchange.scripted) {
		return fmt.Errorf("the error is %w, want the scripted error", got)
	}
	return nil
}

func (w *world) theRequestIsRecorded() error {
	_, err := w.recorded(1)
	return err
}

func (w *world) theReplyBodyIsEmpty() error {
	got, err := w.replied(0, 1)
	if err != nil {
		return err
	}
	if got.body != "" {
		return fmt.Errorf("the body is %q, want it empty", got.body)
	}
	return nil
}

func (w *world) theBodyWasReadAndClosed() error {
	if _, err := w.replied(0, 1); err != nil {
		return err
	}
	if w.exchange.body == nil || !w.exchange.body.read || !w.exchange.body.closed {
		return errors.New("the request body was not both read and closed")
	}
	return nil
}

func (w *world) theFirstExampleAnswers() error {
	got, err := w.replied(0, 1)
	if err != nil {
		return err
	}
	if !strings.Contains(got.body, `"doc-1"`) || strings.Contains(got.body, `"doc-9"`) {
		return fmt.Errorf("the reply is %s, want the first example", got.body)
	}
	return nil
}
