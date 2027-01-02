//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// registerLoopbackSteps binds the steps of loopback-connections.feature.
func (w *world) registerLoopbackSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose host resolves to the loopback address of a local test server$`, w.aReadOfALocalServer)
	bind.When(`^the caller runs the read without the catalog setting$`, w.runsTheReadWithoutTheSetting)
	bind.Then(`^the read is refused$`, w.theReadIsRefused)
	bind.Then(`^the server receives no request$`, w.serverReceivesNoRequest)
	bind.Given(`^a validated read whose host resolves to the loopback address of a local TLS test server and the catalog allows private networks$`, w.anAllowedReadOfALocalServer)
	bind.Then(`^the read succeeds$`, w.theReadSucceeds)
	bind.Then(`^the key arrives in the authorization header over TLS$`, w.theKeyArrivesOverTLS)
	bind.Given(`^a validated read against a local test server that answers with a 302 redirect$`, w.aReadThatIsRedirected)
	bind.Given(`^a validated read whose spec lowers the time limit to one second against a local server that never answers$`, w.aReadThatStalls)
	bind.Then(`^the read exits with the timeout status$`, w.theReadExitsTimedOut)
	w.registerLoopbackWriteSteps(bind)
}

func (w *world) registerLoopbackWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write against a local server that reads nothing and answers nothing until the test ends$`, w.aWriteThatNeverAnswers)
	bind.When(`^the caller runs the write with a lowered time limit$`, w.runsTheWriteWithALoweredLimit)
	bind.Then(`^the write reports an unknown outcome$`, w.theWriteOutcomeIsUnknown)
	bind.Given(`^a validated write against a local TLS server that accepts it$`, w.anAcceptedWrite)
	bind.Then(`^the key arrives in the authorization header$`, w.theKeyArrives)
	bind.Then(`^the declared field is mapped$`, w.theDeclaredFieldIsMapped)
	bind.Given(`^a validated write against a local TLS server whose certificate the client does not trust$`, w.anUntrustedWrite)
	bind.Then(`^the write fails as unreachable$`, w.theWriteIsUnreachable)
	bind.Then(`^no request reaches the server$`, w.serverReceivesNoRequest)
}

// aReadOfALocalServer starts the server. The When builds the engine, because it decides on the catalog setting.
func (w *world) aReadOfALocalServer() error {
	w.wantErr = engine.ErrNetworkRefused
	return w.serve(replying(http.StatusOK, docReply))
}

func (w *world) runsTheReadWithoutTheSetting(ctx context.Context) error {
	if err := w.connect("20"); err != nil {
		return err
	}
	return w.runsTheRead(ctx)
}

func (w *world) theReadIsRefused() error {
	return w.failedWith(w.wantErr)
}

func (w *world) serverReceivesNoRequest() error {
	return w.received(0)
}

func (w *world) anAllowedReadOfALocalServer() error {
	return w.serveAllowed("20", replying(http.StatusOK, docReply))
}

func (w *world) theReadSucceeds() error {
	if w.err != nil {
		return fmt.Errorf("the read fails: %w", w.err)
	}
	if got := w.record.Str("title"); got != "First document" {
		return fmt.Errorf("title = %q, want the reply", got)
	}
	return nil
}

// onlyRequest returns the single request that the server received.
func (w *world) onlyRequest() (loopRequest, error) {
	reqs := w.server.received()
	if len(reqs) != 1 {
		return loopRequest{}, fmt.Errorf("the server received %d requests, want exactly one", len(reqs))
	}
	return reqs[0], nil
}

func (w *world) theKeyArrives() error {
	req, err := w.onlyRequest()
	if err != nil {
		return err
	}
	if want := "Bearer " + loopKey; req.auth != want {
		return fmt.Errorf("authorization header = %q, want the key in the bearer form", req.auth)
	}
	return nil
}

func (w *world) theKeyArrivesOverTLS() error {
	req, err := w.onlyRequest()
	if err != nil {
		return err
	}
	if !req.tls {
		return errors.New("the request did not arrive over TLS")
	}
	return w.theKeyArrives()
}

func (w *world) aReadThatIsRedirected() error {
	w.wantErr = contract.ErrRedirected
	return w.serveAllowed("20", func(rw http.ResponseWriter, r *http.Request) {
		http.Redirect(rw, r, "https://"+loopHost+"/v1/elsewhere", http.StatusFound)
	})
}

func (w *world) aReadThatStalls() error {
	return w.serveAllowed("1", func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
}

func (w *world) theReadExitsTimedOut() error {
	if got := engine.ExitStatus(w.err); got != engine.ExitTimedOut {
		return fmt.Errorf("exit status = %d (err %w), want the timeout status %d", got, w.err, engine.ExitTimedOut)
	}
	return nil
}

// aWriteThatNeverAnswers starts a server that holds each request until the scenario ends.
func (w *world) aWriteThatNeverAnswers() error {
	release := make(chan struct{})
	if err := w.serve(func(http.ResponseWriter, *http.Request) { <-release }); err != nil {
		return err
	}
	// The release runs before the server closes, which waits for its handlers.
	w.undo = append(w.undo, func() error {
		close(release)
		return nil
	})
	return nil
}

func (w *world) runsTheWriteWithALoweredLimit(ctx context.Context) error {
	if err := w.connect("1", engine.AllowPrivateNetwork()); err != nil {
		return err
	}
	return w.runsTheWrite(ctx)
}

func (w *world) theWriteOutcomeIsUnknown() error {
	return w.failedWith(contract.ErrWriteOutcomeUnknown)
}

func (w *world) anAcceptedWrite() error {
	return w.serveAllowed("20", replying(http.StatusCreated, `{"id":"doc-1"}`))
}

func (w *world) theDeclaredFieldIsMapped() error {
	if w.err != nil {
		return fmt.Errorf("the write fails: %w", w.err)
	}
	if got := w.record.Str("id"); got != "doc-1" {
		return fmt.Errorf("id = %q, want the declared field", got)
	}
	return nil
}

// anUntrustedWrite starts a server and builds an engine that does not hold the server's certificate.
func (w *world) anUntrustedWrite() error {
	if err := w.serve(replying(http.StatusCreated, "")); err != nil {
		return err
	}
	model, err := loopSpec("20")
	if err != nil {
		return err
	}
	w.eng, err = loopEngine(model, w.server.network("127.0.0.1"), nil, engine.AllowPrivateNetwork())
	return err
}

func (w *world) theWriteIsUnreachable() error {
	return w.failedWith(contract.ErrUnreachable)
}
