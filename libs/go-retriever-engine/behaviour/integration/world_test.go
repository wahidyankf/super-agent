//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// docReply is the body of a successful read of one document.
const docReply = `{"title":"First document"}`

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	// What the Given prepared.
	server  *loopServer
	eng     *engine.Engine
	wantErr error
	// The dial targets of a network guard scenario, and what records the bytes a write sent.
	targets []string
	address string
	written func() []string

	// What the When got back.
	record contract.Record
	err    error
	dials  []dialAttempt

	undo []func() error
}

// register binds every step of this level to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerSharedSteps(bind)
	w.registerLoopbackSteps(bind)
	w.registerNetworkGuardSteps(bind)
	w.registerRequestSafeguardSteps(bind)
	w.registerTimingSteps(bind)
	w.registerWriteSteps(bind)
}

// registerSharedSteps binds the calls and the counts that several feature files share.
func (w *world) registerSharedSteps(bind *bddsuite.Binder) {
	bind.When(`^the caller runs the read$`, w.runsTheRead)
	bind.When(`^the caller runs the write$`, w.runsTheWrite)
	bind.Then(`^the server receives exactly one request$`, w.serverReceivesOneRequest)
	bind.Then(`^exactly one request is sent$`, w.serverReceivesOneRequest)
}

// close releases what the scenario opened, last first.
func (w *world) close() error {
	var errs []error
	for _, undo := range slices.Backward(w.undo) {
		errs = append(errs, undo())
	}
	return errors.Join(errs...)
}

// serve starts the loopback server of the scenario, which closes when the scenario ends.
func (w *world) serve(handler http.HandlerFunc) error {
	server, err := startLoopServer(handler)
	if err != nil {
		return err
	}
	w.server = server
	w.undo = append(w.undo, func() error {
		server.srv.Close()
		return nil
	})
	return nil
}

// replying returns a handler that answers with the status and the body.
func replying(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body)) //nolint:errcheck // the client sees a failed write as its own error
	}
}

// connect builds the engine of the scenario over the loopback server and its certificate, with the given time limit in
// seconds and options.
func (w *world) connect(timeoutSeconds string, opts ...engine.Option) error {
	model, err := loopSpec(timeoutSeconds)
	if err != nil {
		return err
	}
	w.eng, err = loopEngine(model, w.server.network("127.0.0.1"), w.server.roots, opts...)
	return err
}

// serveAllowed starts the loopback server and builds an engine that may reach it.
func (w *world) serveAllowed(timeoutSeconds string, handler http.HandlerFunc) error {
	if err := w.serve(handler); err != nil {
		return err
	}
	return w.connect(timeoutSeconds, engine.AllowPrivateNetwork())
}

// runsTheRead runs the read of the scenario's engine and keeps its outcome.
func (w *world) runsTheRead(ctx context.Context) error {
	if w.eng == nil {
		return errors.New("the scenario prepared no engine")
	}
	w.record, w.err = w.eng.Read(ctx, loopRead, loopDocArgs())
	return nil
}

// runsTheWrite runs the write of the scenario's engine and keeps its outcome.
func (w *world) runsTheWrite(ctx context.Context) error {
	if w.eng == nil {
		return errors.New("the scenario prepared no engine")
	}
	w.record, w.err = w.eng.Write(ctx, loopWrite, loopTitleArgs())
	return nil
}

// failedWith checks that the call of the scenario failed with the target.
func (w *world) failedWith(target error) error {
	if target == nil {
		return errors.New("the scenario expects no error to compare with")
	}
	if !errors.Is(w.err, target) {
		return fmt.Errorf("err = %w, want %w", w.err, target)
	}
	return nil
}

// received checks how many requests the loopback server received.
func (w *world) received(want int) error {
	if n := w.server.count(); n != want {
		return fmt.Errorf("the server received %d requests, want %d", n, want)
	}
	return nil
}

func (w *world) serverReceivesOneRequest() error {
	return w.received(1)
}
