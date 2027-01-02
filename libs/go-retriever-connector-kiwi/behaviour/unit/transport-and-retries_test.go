package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// registerTransportSteps binds the POST call, the base address, the replies, and the pacing of
// transport-and-retries.feature.
func (w *world) registerTransportSteps(bind *bddsuite.Binder) {
	bind.Given(`^a Kiwi gateway with a configured endpoint and key$`, w.sample)
	bind.When(`^the caller makes two calls$`, w.makesTwoCalls)
	bind.Then(`^each call is one POST to the one endpoint path of the endpoint host$`, w.eachCallIsOnePOST)
	bind.Then(`^each request carries the Bearer key$`, w.eachRequestCarriesTheKey)
	bind.Given(`^a base address of (.+)$`, w.aBaseAddress)
	bind.When(`^the caller builds a gateway with that base$`, w.buildsAGatewayWithTheBase)
	bind.Then(`^the construction fails as an invalid base$`, w.refusedWithNoRequest)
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
	bind.Given(`^a scripted Kiwi gateway on a fake clock whose pacing gap has already passed$`, w.thePacingGapHasPassed)
	bind.Then(`^the second request goes out with no wait$`, w.secondRequestDoesNotWait)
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
		requests := subject.stub.Requests()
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

func (w *world) aBaseAddress(description string) error {
	bases := map[string]string{
		"an address with plain HTTP":       "http://kiwi.example.test",
		"an address with user information": "https://user@kiwi.example.test",
		"an address that does not parse":   "https://%zz",
		"an address with no host":          "https:///json-rpc/",
	}
	base, known := bases[description]
	if !known {
		return fmt.Errorf("no base address is known as %q", description)
	}
	w.base = base
	// A refused base builds no gateway, so the trial holds only what the construction returned.
	subject := w.add(&trial{name: description, server: &scripted{}})
	if strings.HasPrefix(base, "http://") {
		subject.want = contract.ErrHTTPSRequired
	}
	return nil
}

func (w *world) buildsAGatewayWithTheBase() error {
	source, err := kiwiSource()
	if err != nil {
		return err
	}
	return w.each(func(subject *trial) error {
		subject.gw, subject.err = kiwi.NewWithBase(source, w.base, &http.Client{Transport: subject.server}, staticCreds{})
		return nil
	})
}

// refusedWithNoRequest checks the refusal of a construction: it returns no gateway, and it sends nothing.
func (w *world) refusedWithNoRequest() error {
	return w.each(func(subject *trial) error {
		if subject.gw != nil {
			return fmt.Errorf("the base %q was accepted", w.base)
		}
		if n := subject.sent(); n != 0 {
			return fmt.Errorf("%d requests were sent, want none", n)
		}
		return subject.refused()
	})
}

// aCallThatFails adds a trial whose stub has the fault that set installs, and fails with want.
func (w *world) aCallThatFails(want error, call func(context.Context, *kiwi.Gateway) error, set func(*kiwistub.Stub)) error {
	subject, err := w.stubbed("faulted", sampleDataset())
	if err != nil {
		return err
	}
	set(subject.stub)
	subject.want = want
	subject.run = func(ctx context.Context) error { return call(ctx, subject.gw) }
	return nil
}

func (w *world) answersWithARedirect() error {
	return w.aCallThatFails(contract.ErrRedirected, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Redirect: true})
	})
}

func (w *world) callIsRefused() error {
	return w.each(func(subject *trial) error { return subject.refused() })
}

// theReplySetsACookie makes the first call, so the reply that sets the cookie is already received.
func (w *world) theReplySetsACookie(ctx context.Context) error {
	subject, err := w.served("cookie", func(req *http.Request, c call) (*http.Response, error) {
		return rpcReply(req, c, "[]", http.Header{"Set-Cookie": []string{"session=abc123; Path=/"}}), nil
	})
	if err != nil {
		return err
	}
	return listProducts(ctx, subject.gw)
}

func (w *world) secondRequestCarriesNoCookie() error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.server.requests()
		if len(requests) != 2 {
			return fmt.Errorf("%d requests were sent, want 2", len(requests))
		}
		if requests[1].cookie != "" {
			return fmt.Errorf("the second request carries the Cookie header %q", requests[1].cookie)
		}
		return nil
	})
}

func (w *world) requestsTimeOut() error {
	_, err := w.served("time-out", func(*http.Request, call) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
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

// aHugeReply adds a trial whose server answers every request with more than 10 MiB.
func (w *world) aHugeReply(send func(context.Context, *kiwi.Gateway) error) (*trial, error) {
	big := `{"jsonrpc":"2.0","id":1,"result":"` + strings.Repeat("x", 10<<20) + `"}`
	subject, err := w.served("over 10 MiB", func(req *http.Request, _ call) (*http.Response, error) {
		return httpResponse(req, http.StatusOK, nil, big), nil
	})
	if err != nil {
		return nil, err
	}
	subject.run = func(ctx context.Context) error { return send(ctx, subject.gw) }
	return subject, nil
}

func (w *world) theReadReplyIsTooLarge() error {
	_, err := w.aHugeReply(listProducts)
	return err
}

func (w *world) failsAsTooLarge() error { return w.fails(contract.ErrReplyTooLarge) }

func (w *world) theWriteReplyIsTooLarge() error {
	subject, err := w.aHugeReply(addCase)
	if err != nil {
		return err
	}
	subject.want = contract.ErrWriteOutcomeUnknown
	return nil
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
		if peak := subject.stub.PeakInFlight(); peak != 1 {
			return fmt.Errorf("%d requests were in flight at once, want 1", peak)
		}
		return nil
	})
}

// aPacedGateway adds a trial with the default pacing delay, whose stamps and waits go to the fake clock.
func (w *world) aPacedGateway() error {
	clock := newFakeClock()
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()), kiwistub.WithClock(clock.Now))
	gateway, err := gatewayOver(stub.RoundTripper(), staticCreds{}, kiwi.WithClock(clock.Now), kiwi.WithSleep(clock.Sleep))
	if err != nil {
		return err
	}
	w.add(&trial{name: "paced", gw: gateway, stub: stub, clock: clock})
	return nil
}

// waitsAre reports an error unless the clock of every successful trial recorded exactly want.
func (w *world) waitsAre(want ...time.Duration) error {
	return w.succeeded(func(subject *trial) error {
		if got := subject.clock.Sleeps(); !slices.Equal(got, want) {
			return fmt.Errorf("the waits are %v, want %v", got, want)
		}
		return nil
	})
}

func (w *world) secondRequestWaitsThePacingDelay() error {
	return w.waitsAre(100 * time.Millisecond)
}

// thePacingGapHasPassed makes the first call, then moves the clock past the pacing delay.
func (w *world) thePacingGapHasPassed(ctx context.Context) error {
	if err := w.aPacedGateway(); err != nil {
		return err
	}
	subject, err := w.one()
	if err != nil {
		return err
	}
	if err := listProducts(ctx, subject.gw); err != nil {
		return err
	}
	subject.clock.Advance(200 * time.Millisecond)
	return nil
}

func (w *world) secondRequestDoesNotWait() error {
	return w.waitsAre()
}

func (w *world) rateLimitedOnce() error {
	return w.aCallThatFails(nil, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFaultFirst(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	})
}

func (w *world) sentAgainAfterTheWait() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 2 {
			return fmt.Errorf("%d requests were sent, want 2", n)
		}
		if got := subject.clock.Sleeps(); len(got) != 1 || got[0] != time.Second {
			return fmt.Errorf("the waits are %v, want one wait of 1s", got)
		}
		return nil
	})
}

func (w *world) callSucceeds() error {
	return w.succeeded(func(*trial) error { return nil })
}

// rateLimited adds a trial whose server answers every request with 429 and the given Retry-After.
func (w *world) rateLimited(want error, retryAfter string) error {
	return w.aCallThatFails(want, listProducts, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: retryAfter})
	})
}

func (w *world) keepsRateLimiting() error {
	return w.rateLimited(contract.ErrSourceRateLimited, "1")
}

func (w *world) fourRequestsAreSent() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 4 {
			return fmt.Errorf("%d requests were sent, want 4", n)
		}
		return nil
	})
}

func (w *world) asksForATooLongWait() error {
	return w.rateLimited(contract.ErrRetryAfterTooLong, "61")
}

func (w *world) rateLimitsWithoutAUsableWait(retryAfter string) error {
	value := ""
	if retryAfter == "an unusable value" {
		value = "soon"
	}
	return w.rateLimited(contract.ErrSourceRateLimited, value)
}

// rateLimitsAWriteOnce also keeps a second gateway whose write is answered 503, which is not retried: the scenario
// says that a write is retried for a 429 reply and for no other status.
func (w *world) rateLimitsAWriteOnce() error {
	err := w.aCallThatFails(nil, addCase, func(stub *kiwistub.Stub) {
		stub.SetMethodFaultFirst("TestPlan.add_case", kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	})
	if err != nil {
		return err
	}
	other := &world{}
	err = other.aCallThatFails(contract.ErrWriteOutcomeUnknown, addCase, func(stub *kiwistub.Stub) {
		stub.SetMethodFault("TestPlan.add_case", kiwistub.Fault{Status: http.StatusServiceUnavailable})
	})
	if err != nil {
		return err
	}
	w.control, err = other.one()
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
func (w *world) theWaitIsCancelled() error {
	var cancel context.CancelFunc
	cancelWait := func(ctx context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	}
	clock := newFakeClock()
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()), kiwistub.WithClock(clock.Now))
	stub.SetFault(kiwistub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "1"})
	gateway, err := hermeticGateway(stub.RoundTripper(), staticCreds{}, clock, kiwi.WithSleep(cancelWait))
	if err != nil {
		return err
	}
	w.add(&trial{name: "cancelled wait", gw: gateway, stub: stub, clock: clock, run: func(ctx context.Context) error {
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		cancel = stop
		return listProducts(ctx, gateway)
	}})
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

func (w *world) theReadBodyBreaks() error {
	subject, err := w.served("broken body", func(req *http.Request, _ call) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: &brokenBody{}, Request: req}, nil
	})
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
