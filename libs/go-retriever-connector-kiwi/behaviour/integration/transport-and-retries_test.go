//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// requestTimeout is the time limit of a gateway whose server never answers.
const requestTimeout = 100 * time.Millisecond

// registerTransportSteps binds the POST call, the replies, and the pacing of transport-and-retries.feature.
func (w *world) registerTransportSteps(bind *bddsuite.Binder) {
	bind.Given(`^a Kiwi gateway with a configured endpoint and key$`, w.sample)
	bind.When(`^the caller makes two calls$`, w.makesTwoCalls)
	bind.Then(`^each call is one POST to the one endpoint path of the endpoint host$`, w.eachCallIsOnePOST)
	bind.Then(`^each request carries the Bearer key$`, w.eachRequestCarriesTheKey)
	bind.Given(`^a scripted Kiwi gateway that answers with a redirect$`, w.answersWithARedirect)
	bind.Then(`^the call is refused$`, w.callIsRefused)
	bind.Given(`^a scripted Kiwi gateway whose reply sets a cookie$`, w.theReplySetsACookie)
	bind.When(`^the caller makes a second call$`, w.makesACall)
	bind.Then(`^the second request carries no Cookie header$`, w.secondRequestCarriesNoCookie)
	bind.Given(`^a scripted Kiwi gateway whose requests time out$`, w.requestsTimeOut)
	bind.When(`^the caller runs a read and then a write$`, w.runsAReadAndThenAWrite)
	bind.Then(`^the read reports a timeout$`, w.readReportsATimeout)
	bind.Given(`^a scripted Kiwi gateway whose read reply is over 10 MiB$`, w.theReadReplyIsTooLarge)
	bind.Then(`^the read is refused as a reply that is too large$`, w.failsAsTooLarge)
	bind.Given(`^a scripted Kiwi gateway whose write reply is over 10 MiB$`, w.theWriteReplyIsTooLarge)
	bind.Given(`^a scripted Kiwi gateway and two concurrent calls$`, w.sample)
	bind.When(`^the caller makes both calls at once$`, w.makesBothCallsAtOnce)
	bind.Then(`^the requests go out one at a time$`, w.requestsGoOutOneAtATime)
	bind.Given(`^a scripted Kiwi gateway on a fake clock$`, w.aPacedGateway)
	bind.Then(`^the second request waits the full 100 ms$`, w.secondRequestWaitsThePacingDelay)
}

// registerRateLimitSteps binds the retries, and the faults of a connection.
func (w *world) registerRateLimitSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that answers 429 with a short Retry-After and then succeeds$`, w.rateLimitedOnce)
	bind.Then(`^the request is sent again after the wait$`, w.sentAgainAfterTheWait)
	bind.Then(`^the call succeeds$`, w.callSucceeds)
	bind.Given(`^a scripted Kiwi gateway that keeps answering 429 with a short Retry-After$`, w.keepsRateLimiting)
	bind.Then(`^exactly four requests are sent$`, w.fourRequestsAreSent)
	bind.Given(`^a scripted Kiwi gateway that answers 429 with a Retry-After of more than 60 seconds$`, w.asksForATooLongWait)
	bind.Given(`^a scripted Kiwi gateway that answers 429 with (no Retry-After|an unusable value)$`, w.rateLimitsWithoutAUsableWait)
	bind.Given(`^a scripted Kiwi gateway that answers a write with 429 once and then succeeds$`, w.rateLimitsAWriteOnce)
	bind.When(`^the caller makes the write$`, w.makesTheWrite)
	bind.Then(`^the write is sent again after the wait and succeeds$`, w.writeIsSentAgain)
	bind.Given(`^a scripted Kiwi gateway that answers 429 and a pending wait that the caller cancels$`, w.theWaitIsCancelled)
	bind.Then(`^the call returns the cancellation fault$`, w.returnsTheCancellation)
	bind.Then(`^no retry is sent$`, w.noRetryIsSent)
	bind.Given(`^a scripted Kiwi gateway that answers a read with a status and then breaks the body$`, w.theReadBodyBreaks)
	bind.Given(`^a scripted Kiwi gateway whose connection fails its TLS handshake$`, w.anUntrustedServer)
	bind.When(`^the caller runs a write over that connection$`, w.runsAWriteOverTheConnection)
	bind.Then(`^no request reaches the gateway$`, w.noRequestIsSent)
}

// makesTwoCalls reads the product list twice, and keeps the failures.
func (w *world) makesTwoCalls(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		first := listProducts(ctx, subject.gw)
		subject.err = errors.Join(first, listProducts(ctx, subject.gw))
		return nil
	})
}

// requestsAre runs check on each of the two requests that the server of two successful calls received.
func (w *world) requestsAre(check func(kiwistub.Request) error) error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.server.Stub.Requests()
		if len(requests) != 2 {
			return fmt.Errorf("%d requests were sent, want 2", len(requests))
		}
		for _, request := range requests {
			if err := check(request); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *world) eachCallIsOnePOST() error {
	return w.requestsAre(func(q kiwistub.Request) error {
		if q.Verb != http.MethodPost || q.Path != kiwistub.Endpoint || q.Host != testHost {
			return fmt.Errorf("the request is %s %s to host %q", q.Verb, q.Path, q.Host)
		}
		return nil
	})
}

func (w *world) eachRequestCarriesTheKey() error {
	return w.requestsAre(func(q kiwistub.Request) error {
		if !q.AuthOK {
			return errors.New("the server did not accept the Bearer key")
		}
		return nil
	})
}

// aCallThatFails adds a trial whose stub has the fault that set installs, and fails with want.
func (w *world) aCallThatFails(ctx context.Context, want error, send func(context.Context, *kiwi.Gateway) error, set func(*kiwistub.Stub)) error {
	subject, err := w.served(ctx, "faulted", sampleDataset())
	if err != nil {
		return err
	}
	set(subject.server.Stub)
	subject.want = want
	subject.run = func(ctx context.Context) error { return send(ctx, subject.gw) }
	return nil
}

func (w *world) answersWithARedirect(ctx context.Context) error {
	return w.aCallThatFails(ctx, contract.ErrRedirected, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Redirect: true})
	})
}

func (w *world) callIsRefused() error {
	return w.each(func(subject *trial) error { return subject.refused() })
}

// theReplySetsACookie makes the first call, so the reply that sets the cookie is already received.
func (w *world) theReplySetsACookie(ctx context.Context) error {
	setCookie := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, r *http.Request) {
			writer.Header().Set("Set-Cookie", "session=abc123; Path=/")
			next.ServeHTTP(writer, r)
		})
	}
	subject, err := w.wrapped(ctx, "cookie", sampleDataset(), setCookie)
	if err != nil {
		return err
	}
	return listProducts(ctx, subject.gw)
}

func (w *world) secondRequestCarriesNoCookie() error {
	return w.succeeded(func(subject *trial) error {
		seen := subject.server.Log.all()
		if len(seen) != 2 {
			return fmt.Errorf("%d requests reached the server, want 2", len(seen))
		}
		if seen[1].Cookie != "" {
			return fmt.Errorf("the second request carries the Cookie header %q", seen[1].Cookie)
		}
		return nil
	})
}

// requestsTimeOut never answers the read nor the write, and gives the gateway a short time limit.
func (w *world) requestsTimeOut(ctx context.Context) error {
	subject, err := w.served(ctx, "time-out", sampleDataset())
	if err != nil {
		return err
	}
	subject.server.Stub.SetMethodFault("Product.filter", kiwistub.Fault{Never: true})
	subject.server.Stub.SetMethodFault("TestPlan.add_case", kiwistub.Fault{Never: true})
	subject.gw, err = gatewayAt(subject.server, staticCreds{}, kiwi.WithTimeout(requestTimeout))
	return err
}

func (w *world) runsAReadAndThenAWrite(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.readErr = listProducts(ctx, subject.gw)
		subject.err = addCase(ctx, subject.gw)
		return nil
	})
}

func (w *world) readReportsATimeout() error {
	return w.each(func(subject *trial) error {
		if !errors.Is(subject.readErr, contract.ErrTimedOut) {
			return fmt.Errorf("the read failed with %s, want the timed-out error", describe(subject.readErr))
		}
		return nil
	})
}

func (w *world) theReadReplyIsTooLarge(ctx context.Context) error {
	return w.aCallThatFails(ctx, contract.ErrReplyTooLarge, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Oversize: true})
	})
}

func (w *world) failsAsTooLarge() error { return w.fails(contract.ErrReplyTooLarge) }

func (w *world) theWriteReplyIsTooLarge(ctx context.Context) error {
	return w.aCallThatFails(ctx, contract.ErrWriteOutcomeUnknown, addCase, func(stub *kiwistub.Stub) {
		stub.SetMethodFault("TestPlan.add_case", kiwistub.Fault{Oversize: true})
	})
}

func (w *world) makesBothCallsAtOnce(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		var waitGroup sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			waitGroup.Go(func() { errs[i] = listProducts(ctx, subject.gw) })
		}
		waitGroup.Wait()
		subject.err = errors.Join(errs...)
		return nil
	})
}

func (w *world) requestsGoOutOneAtATime() error {
	return w.succeeded(func(subject *trial) error {
		if peak := subject.server.Stub.PeakInFlight(); peak != 1 {
			return fmt.Errorf("%d requests were in flight at once, want 1", peak)
		}
		return nil
	})
}

// aPacedGateway adds a trial with the default pacing delay and the real clock of the gateway, so the gap is measured at
// the server. The fake clock of the sentence is the unit level's.
func (w *world) aPacedGateway(ctx context.Context) error {
	srv, err := w.serve(ctx, sampleDataset(), nil)
	if err != nil {
		return err
	}
	gateway, err := newGateway(srv.Base, srv.Client, staticCreds{})
	if err != nil {
		return err
	}
	w.add(&trial{name: "paced", gw: gateway, server: srv})
	return nil
}

func (w *world) secondRequestWaitsThePacingDelay() error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.server.Stub.Requests()
		if len(requests) != 2 {
			return fmt.Errorf("%d requests were sent, want 2", len(requests))
		}
		if gap := requests[1].At.Sub(requests[0].At); gap < 100*time.Millisecond {
			return fmt.Errorf("the second request came %v after the first, want at least 100ms", gap)
		}
		return nil
	})
}

// recording adds a trial whose gateway records each wait and returns at once. The server has the fault that set
// installs.
func (w *world) recording(ctx context.Context, want error, send func(context.Context, *kiwi.Gateway) error, set func(*kiwistub.Stub)) (*trial, error) {
	srv, err := w.serve(ctx, sampleDataset(), nil)
	if err != nil {
		return nil, err
	}
	set(srv.Stub)
	waits := &recorder{}
	gateway, err := gatewayAt(srv, staticCreds{}, kiwi.WithSleep(waits.Sleep))
	if err != nil {
		return nil, err
	}
	return w.add(&trial{
		name: "recorded waits", gw: gateway, server: srv, waits: waits, want: want,
		run: func(ctx context.Context) error { return send(ctx, gateway) },
	}), nil
}

func (w *world) rateLimitedOnce(ctx context.Context) error {
	_, err := w.recording(ctx, nil, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFaultFirst(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	})
	return err
}

func (w *world) sentAgainAfterTheWait() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 2 {
			return fmt.Errorf("%d requests were sent, want 2", n)
		}
		if got := subject.waits.Waits(); !slices.Equal(got, []time.Duration{time.Second}) {
			return fmt.Errorf("the waits are %v, want one wait of 1s", got)
		}
		return nil
	})
}

func (w *world) callSucceeds() error {
	return w.succeeded(func(*trial) error { return nil })
}

func (w *world) keepsRateLimiting(ctx context.Context) error {
	_, err := w.recording(ctx, contract.ErrSourceRateLimited, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	})
	return err
}

func (w *world) fourRequestsAreSent() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 4 {
			return fmt.Errorf("%d requests were sent, want 4", n)
		}
		if got := subject.waits.Waits(); len(got) != 3 {
			return fmt.Errorf("the waits are %v, want three", got)
		}
		return nil
	})
}

// rateLimited adds a trial whose server answers every request with 429 and the given Retry-After.
func (w *world) rateLimited(ctx context.Context, want error, retryAfter string) error {
	return w.aCallThatFails(ctx, want, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: retryAfter})
	})
}

func (w *world) asksForATooLongWait(ctx context.Context) error {
	return w.rateLimited(ctx, contract.ErrRetryAfterTooLong, "61")
}

func (w *world) rateLimitsWithoutAUsableWait(ctx context.Context, retryAfter string) error {
	value := ""
	if retryAfter == "an unusable value" {
		value = "soon"
	}
	return w.rateLimited(ctx, contract.ErrSourceRateLimited, value)
}

// rateLimitsAWriteOnce also keeps a second gateway whose write is answered 503, which is not retried: the scenario
// says that a write is retried for a 429 reply and for no other status.
func (w *world) rateLimitsAWriteOnce(ctx context.Context) error {
	_, err := w.recording(ctx, nil, addCase, func(stub *kiwistub.Stub) {
		stub.SetMethodFaultFirst("TestPlan.add_case", kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	})
	if err != nil {
		return err
	}
	other := &world{}
	w.control, err = other.recording(ctx, contract.ErrWriteOutcomeUnknown, addCase, func(stub *kiwistub.Stub) {
		stub.SetMethodFault("TestPlan.add_case", kiwistub.Fault{Status: http.StatusServiceUnavailable})
	})
	w.closers = append(w.closers, other.close)
	return err
}

func (w *world) makesTheWrite(ctx context.Context) error {
	if w.control == nil {
		return errors.New("the scenario prepared no write with another status")
	}
	w.control.err = w.control.run(ctx)
	return w.perform(ctx)
}

func (w *world) writeIsSentAgain() error {
	if err := w.callSucceeds(); err != nil {
		return err
	}
	if err := w.sentAgainAfterTheWait(); err != nil {
		return err
	}
	if err := w.control.asExpected(); err != nil {
		return fmt.Errorf("the 503 write: %w", err)
	}
	if n := w.control.sent(); n != 1 {
		return fmt.Errorf("a 503 write sent %d requests, want 1 with no retry", n)
	}
	return nil
}

// theWaitIsCancelled prepares a call whose wait before the retry cancels the caller's context.
func (w *world) theWaitIsCancelled(ctx context.Context) error {
	subject, err := w.served(ctx, "cancelled wait", sampleDataset())
	if err != nil {
		return err
	}
	subject.server.Stub.SetFault(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	var cancel context.CancelFunc
	cancelWait := func(waitCtx context.Context, _ time.Duration) error {
		cancel()
		return waitCtx.Err()
	}
	gateway, err := gatewayAt(subject.server, staticCreds{}, kiwi.WithSleep(cancelWait))
	if err != nil {
		return err
	}
	subject.gw = gateway
	subject.run = func(ctx context.Context) error {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		cancel = stop
		return listProducts(ctx, gateway)
	}
	return nil
}

func (w *world) returnsTheCancellation() error { return w.fails(context.Canceled) }

func (w *world) noRetryIsSent() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 1 {
			return fmt.Errorf("%d requests were sent, want 1 with no retry", n)
		}
		return nil
	})
}

func (w *world) theReadBodyBreaks(ctx context.Context) error {
	subject, err := w.wrapped(ctx, "broken body", sampleDataset(), breakBody)
	if err != nil {
		return err
	}
	subject.run = func(ctx context.Context) error { return listProducts(ctx, subject.gw) }
	return nil
}

func (w *world) runsAWriteOverTheConnection(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.err = addCase(ctx, subject.gw)
		return nil
	})
}
