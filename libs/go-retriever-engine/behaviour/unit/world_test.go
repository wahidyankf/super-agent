package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
)

// call is one call that a scenario makes: what its Given prepared, and what its When got back.
type call struct {
	name string

	eng       *engine.Engine
	op        contract.OperationID
	args      map[string]any
	transport *rebindTransport
	clock     *rebindClock

	// What the Given expects: the field or fields to look at, the text a failure names, and the text it must not show.
	field   string
	fields  []string
	named   string
	planted string
	wantErr error
	// succeeds marks a call that must return no error, for a Then that only counts requests.
	succeeds bool
	// network is set for a call that dials through the guard instead of a scripted transport.
	network *wireNetwork
	// stub is set for a call that the replay stub answers instead of a scripted transport.
	stub *replay.Stub
	// The items a list read returns, the query of each request it sends, the count of requests, and the waits.
	wantIDs      []string
	wantSent     []map[string]string
	wantRequests int
	// lastPage marks a read that reports its page and says that no further one exists.
	lastPage  bool
	wantWaits string

	// What the When got back.
	record      contract.Record
	collections []contract.Collection
	status      int
	err         error
	// again is the error of a second run of the same call.
	again error
}

// requests returns what the call sent, from the replay stub or from the in-memory transport.
func (c *call) requests() []wireExchange {
	sent := []wireExchange{}
	if c.stub != nil {
		for _, r := range c.stub.Requests() {
			sent = append(sent, wireExchange{method: r.Method, path: r.Path, rawQuery: r.Query, target: r.Path + "?" + r.Query, header: r.Header, body: r.Body})
		}
		return sent
	}
	for _, r := range c.transport.seen() {
		sent = append(sent, wireExchange{method: r.method, path: r.url.Path, rawQuery: r.url.RawQuery, target: r.url.String(), header: r.header, body: r.body})
	}
	return sent
}

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once. A scenario whose text
// names several cases holds one call, build, or rendering for each.
type world struct {
	calls      []*call
	builds     []*build
	renderings []*rendering

	// The hosts that the network guard scenarios dial, and what each dial got.
	targets []string
	dials   []*guardDial

	// The field that a closed format scenario adds, until its When sends the reply.
	formatField string

	// What the replay stub scenarios send, and the spec that a load scenario validates.
	exchange *exchange
	load     *specLoad
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerSharedSteps(bind)
	w.registerConstructionSteps(bind)
	w.registerADFSteps(bind)
	w.registerTextAndTimeSteps(bind)
	w.registerDocumentSteps(bind)
	w.registerErrorSteps(bind)
	w.registerFallbackSteps(bind)
	w.registerLoopbackSteps(bind)
	w.registerMergeSteps(bind)
	w.registerNetworkGuardSteps(bind)
	w.registerPagingSteps(bind)
	w.registerPostReadSteps(bind)
	w.registerReadSteps(bind)
	w.registerReplaySteps(bind)
	w.registerReplySafeguardSteps(bind)
	w.registerRequestSafeguardSteps(bind)
	w.registerTimingSteps(bind)
	w.registerWriteLookupSteps(bind)
	w.registerWriteSteps(bind)
}

// registerSharedSteps binds the calls and the outcomes that several feature files share.
func (w *world) registerSharedSteps(bind *bddsuite.Binder) {
	bind.When(`^the caller runs the read$`, w.runsTheRead)
	bind.When(`^the caller runs a read$`, w.runsTheRead)
	bind.When(`^the caller runs the write$`, w.runsTheWrite)
	bind.When(`^the caller builds the engine$`, w.buildsTheEngine)
	bind.When(`^the caller builds the engine from the model$`, w.buildsTheEngine)
	w.registerSharedOutcomeSteps(bind)
}

// registerSharedOutcomeSteps binds the outcomes that several feature files share.
func (w *world) registerSharedOutcomeSteps(bind *bddsuite.Binder) {
	bind.Then(`^the construction fails and no engine is returned$`, w.noEngineIsReturned)
	bind.Then(`^the construction fails and no request is sent$`, w.theModelIsRefusedBeforeAnyRequest)
	bind.Then(`^the read is unsupported and no request is sent$`, w.unsupportedWithoutARequest)
	bind.Then(`^the read fails with an unexpected response$`, w.failsAsUnexpected)
	bind.Then(`^the read fails with the reply-size error$`, w.failsAsTooLarge)
	bind.Then(`^the read fails with an unexpected response naming the field$`, w.failsAsUnexpectedNamingTheField)
	bind.Then(`^the read is refused and no request is sent$`, w.refusedWithoutARequest)
	bind.Then(`^the call is refused and no request is sent$`, w.refusedWithoutARequest)
	bind.Then(`^exactly one request is sent$`, w.oneRequestIsSent)
	bind.Then(`^the read fails with the redirect error$`, w.failsAsRedirected)
	bind.Then(`^the error text holds no key$`, w.theErrorHoldsNoKey)
}

// theErrorHoldsNoKey checks every call that is expected to fail, and fails when there is none.
func (w *world) theErrorHoldsNoKey() error {
	checked := 0
	err := w.each(func(c *call) error {
		if c.succeeds {
			return nil
		}
		checked++
		return hides(c.err, rebindKey)
	})
	if err == nil && checked == 0 {
		return errors.New("the scenario has no failing call to check")
	}
	return err
}

func (w *world) failsAsRedirected() error {
	return w.failsWith(contract.ErrRedirected)
}

// add keeps a call over the engine of the document, which answers with the replies, on a clock of its own.
func (w *world) add(doc string, op contract.OperationID, args map[string]any, replies ...rebindReply) (*call, error) {
	model, err := rebindDoc(doc)
	if err != nil {
		return nil, err
	}
	return w.addModel(model, op, args, rebindReplies(replies...))
}

// addModel keeps a call over the engine of the model and the transport.
func (w *world) addModel(model *spec.Spec, operation contract.OperationID, args map[string]any, transport *rebindTransport, opts ...engine.Option) (*call, error) {
	clock := &rebindClock{}
	eng, err := rebindEngine(model, transport, clock, opts...)
	if err != nil {
		return nil, err
	}
	made := &call{name: fmt.Sprintf("%s #%d", operation, len(w.calls)+1), eng: eng, op: operation, args: args, transport: transport, clock: clock}
	w.calls = append(w.calls, made)
	return made, nil
}

// prepare keeps a call of the operation, over a spec of the shared header and the operations.
func (w *world) prepare(operations string, op contract.OperationID, args map[string]any, replies ...rebindReply) (*call, error) {
	return w.add(rebindHeader+operations, op, args, replies...)
}

// preparing is prepare for a step that needs nothing more from the call.
func (w *world) preparing(operations string, op contract.OperationID, args map[string]any, replies ...rebindReply) error {
	_, err := w.prepare(operations, op, args, replies...)
	return err
}

// prepareStub keeps a call of the operation that the replay stub of the operations answers.
func (w *world) prepareStub(operations string, operation contract.OperationID, args map[string]any) (*call, error) {
	model, err := rebindSpec(operations)
	if err != nil {
		return nil, err
	}
	stub, err := rebindStub(model)
	if err != nil {
		return nil, err
	}
	clock := &rebindClock{}
	eng, err := rebindEngine(model, stub, clock)
	if err != nil {
		return nil, err
	}
	made := &call{name: fmt.Sprintf("%s #%d", operation, len(w.calls)+1), eng: eng, op: operation, args: args, stub: stub, clock: clock}
	w.calls = append(w.calls, made)
	return made, nil
}

// run makes every prepared call.
func (w *world) run(act func(*call)) error {
	return w.each(func(c *call) error {
		act(c)
		return nil
	})
}

func (w *world) runsTheRead(ctx context.Context) error {
	return w.run(func(c *call) { c.record, c.err = c.eng.Read(ctx, c.op, contract.NewArgs(c.args)) })
}

func (w *world) runsTheWrite(ctx context.Context) error {
	return w.run(func(c *call) {
		// A write that the engine refused when it was built keeps that refusal: there is no engine to run it.
		if c.eng != nil {
			c.record, c.err = c.eng.Write(ctx, c.op, contract.NewArgs(c.args))
		}
		c.status = engine.ExitStatus(c.err)
	})
}

// each runs check on every call, and fails when the scenario prepared none, so no step passes over nothing.
func (w *world) each(check func(*call) error) error {
	if len(w.calls) == 0 {
		return errors.New("the scenario prepared no call")
	}
	for _, c := range w.calls {
		if err := check(c); err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
	}
	return nil
}

// succeeded runs check on every call, after it showed that the call returned no error.
func (w *world) succeeded(check func(*call) error) error {
	return w.each(func(c *call) error {
		if c.err != nil {
			return fmt.Errorf("the call fails: %w", c.err)
		}
		return check(c)
	})
}

// failed checks that the call failed with the target.
func failed(c *call, target error) error {
	if !errors.Is(c.err, target) {
		return fmt.Errorf("err = %w, want %w", c.err, target)
	}
	return nil
}

// failsWith checks that every call failed with the target.
func (w *world) failsWith(target error) error {
	return w.each(func(c *call) error { return failed(c, target) })
}

// sends checks that every call sent the given number of requests.
func (w *world) sends(want int) error {
	return w.each(func(c *call) error {
		if n := len(c.requests()); n != want {
			return fmt.Errorf("the call sent %d requests, want %d", n, want)
		}
		return nil
	})
}

func (w *world) oneRequestIsSent() error {
	if err := w.each(func(c *call) error {
		if c.succeeds && c.err != nil {
			return fmt.Errorf("the call fails: %w", c.err)
		}
		return nil
	}); err != nil {
		return err
	}
	return w.sends(1)
}

// failsWithoutARequest checks that every call failed with the target and sent nothing.
func (w *world) failsWithoutARequest(target error) error {
	if err := w.failsWith(target); err != nil {
		return err
	}
	return w.sends(0)
}

func (w *world) unsupportedWithoutARequest() error {
	return w.failsWithoutARequest(contract.ErrUnsupportedOperation)
}

// refusedWithoutARequest checks the error that the Given of each call expects, and that nothing was sent.
func (w *world) refusedWithoutARequest() error {
	if err := w.each(func(c *call) error {
		if c.wantErr == nil {
			return errors.New("the scenario expects no error to compare with")
		}
		return failed(c, c.wantErr)
	}); err != nil {
		return err
	}
	return w.sends(0)
}

func (w *world) failsAsUnexpected() error {
	return w.failsWith(contract.ErrUnexpectedResponse)
}

func (w *world) failsAsTooLarge() error {
	return w.failsWith(contract.ErrReplyTooLarge)
}

func (w *world) failsAsUnexpectedNamingTheField() error {
	return w.each(func(c *call) error {
		if err := failed(c, contract.ErrUnexpectedResponse); err != nil {
			return err
		}
		return names(c.err, c.named)
	})
}

// quoteJSON returns the text as a JSON string.
func quoteJSON(text string) string {
	b, err := json.Marshal(text)
	if err != nil {
		panic(err)
	}
	return string(b)
}
