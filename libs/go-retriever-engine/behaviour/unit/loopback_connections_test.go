package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// At this level the loopback server is a double: a scripted transport, or a resolver and dialer double where the guard
// or the dial decides the outcome.

// registerLoopbackSteps binds the steps of loopback-connections.feature.
func (w *world) registerLoopbackSteps(bind *bddsuite.Binder) {
	w.registerLoopbackReadSteps(bind)
	w.registerLoopbackWriteSteps(bind)
}

func (w *world) registerLoopbackReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose host resolves to the loopback address of a local test server$`, w.aReadOfALocalServer)
	bind.When(`^the caller runs the read without the catalog setting$`, w.runsTheRead)
	bind.Then(`^the read is refused$`, w.theReadIsRefused)
	bind.Then(`^the server receives no request$`, w.neverDialed)
	bind.Then(`^the server receives exactly one request$`, w.oneRequestIsSent)
	bind.Given(`^a validated read whose host resolves to the loopback address of a local TLS test server and the catalog allows private networks$`, w.anAllowedReadOfALocalServer)
	bind.Then(`^the read succeeds$`, w.theReadSucceeds)
	bind.Then(`^the key arrives in the authorization header over TLS$`, w.theKeyArrivesOverTLS)
	bind.Given(`^a validated read against a local test server that answers with a 302 redirect$`, w.aReadThatIsRedirected)
	bind.Given(`^a validated read whose spec lowers the time limit to one second against a local server that never answers$`, w.aReadThatStalls)
	bind.Then(`^the read exits with the timeout status$`, w.theReadExitsTimedOut)
}

func (w *world) registerLoopbackWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write against a local server that reads nothing and answers nothing until the test ends$`, w.aWriteThatNeverAnswers)
	bind.When(`^the caller runs the write with a lowered time limit$`, w.runsTheWrite)
	bind.Then(`^the write reports an unknown outcome$`, w.theWriteOutcomeIsUnknown)
	bind.Given(`^a validated write against a local TLS server that accepts it$`, w.anAcceptedWrite)
	bind.Then(`^the key arrives in the authorization header$`, w.theKeyArrives)
	bind.Then(`^the declared field is mapped$`, w.theDeclaredFieldIsMapped)
	bind.Given(`^a validated write against a local TLS server whose certificate the client does not trust$`, w.anUntrustedWrite)
	bind.Then(`^the write fails as unreachable$`, w.theWriteFailsAsUnreachable)
	bind.Then(`^no request reaches the server$`, w.theOnlyDialFailed)
}

// wireTitleArgs are the arguments of the write of wireNetOps.
func wireTitleArgs() map[string]any {
	return map[string]any{"title": "First document"}
}

// loopbackCall keeps a call of wireNetOps over a scripted transport that gets the reply.
func (w *world) loopbackCall(operation contract.OperationID, reply rebindReply, opts ...engine.Option) error {
	model, err := rebindSpec(wireNetOps)
	if err != nil {
		return err
	}
	args := wireNetDocArgs()
	if operation == wireNetCreate {
		args = wireTitleArgs()
	}
	_, err = w.addModel(model, operation, args, rebindReplies(reply), opts...)
	return err
}

// slowCall keeps a call over a one second time limit that has already passed, which gets the reply.
func (w *world) slowCall(op contract.OperationID, args map[string]any, reply rebindReply) error {
	header, err := wireReplace(rebindHeader, "timeout_seconds: 20", "timeout_seconds: 1")
	if err != nil {
		return err
	}
	c, err := w.add(header+wireNetOps, op, args, reply)
	if err != nil {
		return err
	}
	c.clock.expired = true
	return nil
}

func (w *world) aReadOfALocalServer() error {
	if err := w.netRead(nil, "127.0.0.1"); err != nil {
		return err
	}
	w.calls[0].wantErr = engine.ErrNetworkRefused
	return nil
}

// theReadIsRefused checks the error that the Given of each call expects.
func (w *world) theReadIsRefused() error {
	return w.each(func(c *call) error {
		if c.wantErr == nil {
			return errors.New("the scenario expects no error to compare with")
		}
		return failed(c, c.wantErr)
	})
}

func (w *world) anAllowedReadOfALocalServer() error {
	return w.loopbackCall(wireNetGet, rebindJSON(200, `{"title":"First document"}`), engine.AllowPrivateNetwork())
}

func (w *world) theReadSucceeds() error {
	return w.textIs("title", "First document")
}

// onlyRequest runs check on the single request of every call.
func (w *world) onlyRequest(check func(rebindRequest) error) error {
	return w.each(func(c *call) error {
		seen := c.transport.seen()
		if len(seen) != 1 {
			return fmt.Errorf("got %d requests, want exactly one", len(seen))
		}
		return check(seen[0])
	})
}

func (w *world) theKeyArrives() error {
	return w.onlyRequest(func(req rebindRequest) error {
		if want := "Bearer " + rebindKey; req.header.Get("Authorization") != want {
			return fmt.Errorf("authorization header = %q, want the key in the bearer form", req.header.Get("Authorization"))
		}
		return nil
	})
}

func (w *world) theKeyArrivesOverTLS() error {
	if err := w.onlyRequest(func(req rebindRequest) error {
		if req.url.Scheme != "https" {
			return fmt.Errorf("the request scheme is %q, want https", req.url.Scheme)
		}
		return nil
	}); err != nil {
		return err
	}
	return w.theKeyArrives()
}

func (w *world) aReadThatIsRedirected() error {
	reply := rebindReply{status: http.StatusFound, header: http.Header{"Location": {"https://docs.example.test/v1/elsewhere"}}}
	if err := w.loopbackCall(wireNetGet, reply); err != nil {
		return err
	}
	w.calls[0].wantErr = contract.ErrRedirected
	return nil
}

func (w *world) aReadThatStalls() error {
	return w.slowCall(wireNetGet, wireNetDocArgs(), rebindReply{stall: true})
}

func (w *world) theReadExitsTimedOut() error {
	return w.each(func(c *call) error {
		if got := engine.ExitStatus(c.err); got != engine.ExitTimedOut {
			return fmt.Errorf("exit status = %d (err %w), want the timeout status %d", got, c.err, engine.ExitTimedOut)
		}
		return nil
	})
}

func (w *world) aWriteThatNeverAnswers() error {
	return w.slowCall(wireNetCreate, wireTitleArgs(), rebindReply{err: context.DeadlineExceeded})
}

func (w *world) theWriteOutcomeIsUnknown() error {
	return w.failsWith(contract.ErrWriteOutcomeUnknown)
}

func (w *world) anAcceptedWrite() error {
	return w.loopbackCall(wireNetCreate, rebindJSON(http.StatusCreated, `{"id":"doc-1"}`), engine.AllowPrivateNetwork())
}

func (w *world) theDeclaredFieldIsMapped() error {
	return w.textIs("id", "doc-1")
}

func (w *world) anUntrustedWrite() error {
	network := &wireNetwork{answers: wireAnswers(wirePublic), dialErr: errors.New("the certificate is not trusted")}
	return w.netCall(network, wireNetCreate, wireTitleArgs())
}

func (w *world) theWriteFailsAsUnreachable() error {
	return w.each(func(c *call) error {
		if errors.Is(c.err, contract.ErrWriteOutcomeUnknown) {
			return errors.New("a failed handshake was reported as an unknown outcome")
		}
		return failed(c, contract.ErrUnreachable)
	})
}

// theOnlyDialFailed checks that the one attempt to connect failed, so no request could leave.
func (w *world) theOnlyDialFailed() error {
	return w.each(func(c *call) error {
		if got := c.network.dialed(); len(got) != 1 {
			return fmt.Errorf("dials = %v, want the one failed attempt", got)
		}
		return nil
	})
}
