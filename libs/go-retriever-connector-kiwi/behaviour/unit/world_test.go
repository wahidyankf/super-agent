package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// trial is one case of a scenario: the gateway its Given built, what the Given prepared, and what the When got back. A
// scenario whose text names several cases holds one trial for each.
type trial struct {
	name   string
	gw     *kiwi.Gateway
	stub   *kiwistub.Stub
	server *scripted
	clock  *fakeClock

	// run is the call, the read, or the write that the Given prepared.
	run func(context.Context) error
	// want is the failure that the Given's fixture leads to. It is nil when the Given names none.
	want error
	// alsoRefused is a second way to see the refusal, when the scenario has one.
	alsoRefused func() error

	// What the When got back. readErr is set only by the step that runs a read and then a write.
	err, readErr error
	record       contract.Record
	collections  []contract.Collection
	nodes        []contract.TreeNode
	document     contract.SourceDocument
}

// sent returns how many requests left the adapter.
func (subject *trial) sent() int {
	if subject.server != nil {
		return len(subject.server.requests())
	}
	return len(subject.stub.Requests())
}

// calls returns how many requests named the method.
func (subject *trial) calls(method string) int {
	if subject.server != nil {
		return countMethod(subject.server.requests(), method)
	}
	return subject.stub.Calls(method)
}

// asExpected reports an error unless the trial ended as its Given set it up: with the failure it names, or with none.
func (subject *trial) asExpected() error {
	if subject.want == nil && subject.err != nil {
		return fmt.Errorf("the call failed with %w, want no error", subject.err)
	}
	if subject.want != nil && !errors.Is(subject.err, subject.want) {
		return fmt.Errorf("the call failed with %s, want %w", describe(subject.err), subject.want)
	}
	return nil
}

// refused reports an error unless the trial failed, and with the failure its Given names when it names one.
func (subject *trial) refused() error {
	if subject.err == nil {
		return errors.New("the call was not refused")
	}
	if subject.alsoRefused != nil {
		if err := subject.alsoRefused(); err != nil {
			return err
		}
	}
	if subject.want == nil {
		return nil
	}
	return subject.asExpected()
}

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	trials []*trial
	// control is a second gateway whose run the scenario contrasts with its own.
	control *trial

	// What the Given named: an identifier, a base address, or the method table.
	id      string
	base    string
	allowed []string
	listed  []string

	// The test seam: the certificate the caller has, the base addresses, and the clients built from them.
	certificate []byte
	bases       []string
	builds      []build
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerSharedSteps(bind)
	w.registerTextSteps(bind)
	w.registerDocumentSteps(bind)
	w.registerIdentifierSteps(bind)
	w.registerFormatterSteps(bind)
	w.registerMethodSteps(bind)
	w.registerErrorSteps(bind)
	w.registerListSteps(bind)
	w.registerTreeSteps(bind)
	w.registerReadSteps(bind)
	w.registerSeamSteps(bind)
	w.registerTLSSteps(bind)
	w.registerTransportSteps(bind)
	w.registerRateLimitSteps(bind)
	w.registerCreateSteps(bind)
	w.registerUpdateSteps(bind)
	w.registerAddSteps(bind)
	w.registerWriteFailureSteps(bind)
}

// registerSharedSteps binds the steps that several feature files share.
func (w *world) registerSharedSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that holds no (plan|case) with the asked ID$`, w.holdsNoDocument)
	bind.When(`^the caller makes the call$`, w.perform)
	bind.When(`^the caller runs the read$`, w.perform)
	bind.When(`^the caller runs the write$`, w.perform)
	bind.Then(`^the call is refused and no request is sent$`, w.refusedWithNothingSent)
	bind.Then(`^exactly one request is sent$`, w.exactlyOneRequest)
	bind.Then(`^the read fails as not found$`, w.failsAsTheGivenSays)
	bind.Then(`^the (?:read|write) fails as unreachable$`, w.failsAsUnreachable)
	bind.Then(`^the (?:write|create|add) reports an unknown outcome$`, w.reportsAnUnknownOutcome)
}

// add keeps one more trial.
func (w *world) add(subject *trial) *trial {
	w.trials = append(w.trials, subject)
	return subject
}

// stubbed adds a trial over an in-process Kiwi stub of the dataset, with a fake clock.
func (w *world) stubbed(name string, dataset kiwistub.Dataset) (*trial, error) {
	clock := newFakeClock()
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(dataset), kiwistub.WithClock(clock.Now))
	gateway, err := hermeticGateway(stub.RoundTripper(), staticCreds{}, clock)
	if err != nil {
		return nil, err
	}
	return w.add(&trial{name: name, gw: gateway, stub: stub, clock: clock}), nil
}

// over adds a trial whose connection is transport. Its stub is one the connection may or may not reach.
func (w *world) over(name string, transport http.RoundTripper, creds ports.Credentials, stub *kiwistub.Stub) (*trial, error) {
	clock := newFakeClock()
	gateway, err := hermeticGateway(transport, creds, clock)
	if err != nil {
		return nil, err
	}
	return w.add(&trial{name: name, gw: gateway, stub: stub, clock: clock}), nil
}

// served adds a trial over a scripted server.
func (w *world) served(name string, serve func(*http.Request, call) (*http.Response, error)) (*trial, error) {
	server := &scripted{serve: serve}
	subject, err := w.over(name, server, staticCreds{}, nil)
	if err != nil {
		return nil, err
	}
	subject.server = server
	return subject, nil
}

// sample adds a trial over the sample dataset. It is the Given of every scenario that the sample server satisfies.
func (w *world) sample() error {
	_, err := w.stubbed("sample server", sampleDataset())
	return err
}

// one returns the only trial of a scenario that holds a single case.
func (w *world) one() (*trial, error) {
	if len(w.trials) != 1 {
		return nil, fmt.Errorf("the scenario prepared %d cases, want 1", len(w.trials))
	}
	return w.trials[0], nil
}

// each runs check on every trial, and fails when the scenario prepared none, so no step passes over nothing.
func (w *world) each(check func(*trial) error) error {
	if len(w.trials) == 0 {
		return errors.New("the scenario prepared no case")
	}
	for _, subject := range w.trials {
		if err := check(subject); err != nil {
			return fmt.Errorf("%s: %w", subject.name, err)
		}
	}
	return nil
}

// succeeded runs check on every trial after it showed that the call of the trial failed with nothing.
func (w *world) succeeded(check func(*trial) error) error {
	return w.each(func(subject *trial) error {
		if subject.err != nil {
			return fmt.Errorf("the call failed with %w, want no error", subject.err)
		}
		return check(subject)
	})
}

// fails reports an error unless every trial failed with want.
func (w *world) fails(want error) error {
	return w.each(func(subject *trial) error {
		if !errors.Is(subject.err, want) {
			return fmt.Errorf("the call failed with %s, want %w", describe(subject.err), want)
		}
		return nil
	})
}

// perform runs what the Given prepared, and keeps the result of each trial.
func (w *world) perform(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		if subject.run == nil {
			return errors.New("the scenario prepared no operation")
		}
		subject.err = subject.run(ctx)
		return nil
	})
}

func (w *world) holdsNoDocument(kind string) error {
	w.id = kind + "-99"
	subject, err := w.stubbed("no such "+kind, sampleDataset())
	if err != nil {
		return err
	}
	subject.want = contract.ErrDocumentNotFound
	return nil
}

func (w *world) refusedWithNothingSent() error {
	return w.each(func(subject *trial) error {
		if err := subject.refused(); err != nil {
			return err
		}
		if n := subject.sent(); n != 0 {
			return fmt.Errorf("%d requests were sent, want none", n)
		}
		return nil
	})
}

func (w *world) exactlyOneRequest() error {
	return w.each(func(subject *trial) error {
		if err := subject.asExpected(); err != nil {
			return err
		}
		if n := subject.sent(); n != 1 {
			return fmt.Errorf("%d requests were sent, want 1", n)
		}
		return nil
	})
}

// failsAsTheGivenSays checks a failure whose sentence does not say which of the errors it is: the Given does.
func (w *world) failsAsTheGivenSays() error {
	return w.each(func(subject *trial) error {
		if subject.want == nil {
			return errors.New("the Given names no failure")
		}
		return subject.asExpected()
	})
}

func (w *world) failsAsUnreachable() error { return w.fails(contract.ErrUnreachable) }

func (w *world) reportsAnUnknownOutcome() error { return w.fails(contract.ErrWriteOutcomeUnknown) }
