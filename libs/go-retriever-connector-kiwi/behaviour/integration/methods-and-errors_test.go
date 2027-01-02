//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// registerMethodSteps binds the argument guard of methods-and-errors.feature.
func (w *world) registerMethodSteps(bind *bddsuite.Binder) {
	bind.Given(`^a call that names a method outside the allowed list$`, w.aCallOutsideTheTable)
	bind.Given(`^a call with a forbidden argument key at a nested depth$`, w.aCallWithAForbiddenKey)
	bind.Given(`^a call with an argument value that JSON cannot encode$`, w.aCallJSONCannotHold)
	bind.Then(`^the call is refused and no request reaches the network$`, w.refusedWithNothingSent)
	bind.Given(`^a scripted gateway through which every request path of the adapter runs$`, w.sample)
	bind.When(`^the caller runs every path$`, w.runsEveryPath)
	bind.Then(`^every recorded request passes the argument guard$`, w.everyRequestPassesTheGuard)
	bind.Then(`^every allowed method is exercised$`, w.everyAllowedMethodRan)
}

// registerErrorSteps binds the error mapping of methods-and-errors.feature.
func (w *world) registerErrorSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that answers a (read|write) call with HTTP status (\d+)$`, w.answersWithAStatus)
	bind.Then(`^the call fails with the (key-rejected|access-denied|unexpected-response|upstream-failure|unknown-outcome|rate-limit|too-long wait) error$`, w.failsWithTheNamedError)
	bind.Given(`^a scripted Kiwi gateway that answers with each JSON-RPC error code in the table$`, w.answersWithEachErrorCode)
	bind.When(`^the caller makes a call for each code$`, w.perform)
	bind.Then(`^each call fails with the error of its code$`, w.failsAsTheGivenSays)
	bind.Given(`^a scripted Kiwi gateway whose error reply echoes the key$`, w.echoesTheKey)
	bind.Then(`^the error text holds no key$`, w.errorTextHoldsNoKey)
	bind.Given(`^a gateway whose key variable is not set$`, w.theKeyIsNotSet)
	bind.When(`^the caller makes a call$`, w.makesACall)
	bind.Then(`^the error names the key variable$`, w.errorNamesTheKeyVariable)
	bind.Then(`^no request is sent$`, w.noRequestIsSent)
	bind.Given(`^a scripted Kiwi gateway that fails each kind of call$`, w.failsEachKindOfCall)
	bind.When(`^the caller makes each call$`, w.perform)
	bind.Then(`^each failure names Kiwi as its kind$`, w.eachFailureNamesKiwi)
}

// aRawCall prepares a call of one method with params, as only the test seam of the library can.
func (w *world) aRawCall(ctx context.Context, method string, params map[string]any) (*trial, error) {
	subject, err := w.served(ctx, method, sampleDataset())
	if err != nil {
		return nil, err
	}
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.TestSeamCall(ctx, method, params)
		return err
	}
	return subject, nil
}

func (w *world) aCallOutsideTheTable(ctx context.Context) error {
	_, err := w.aRawCall(ctx, "TestCase.remove", map[string]any{"query": map[string]any{}})
	return err
}

func (w *world) aCallWithAForbiddenKey(ctx context.Context) error {
	params := map[string]any{"query": map[string]any{"deep": []any{map[string]any{"token": "x"}}}}
	subject, err := w.aRawCall(ctx, "TestCase.filter", params)
	if err != nil {
		return err
	}
	subject.want = contract.ErrBadRequest
	return nil
}

func (w *world) aCallJSONCannotHold(ctx context.Context) error {
	_, err := w.aRawCall(ctx, "Product.filter", map[string]any{"query": map[string]any{"when": func() {}}})
	return err
}

// runsEveryPath runs each read and each write of the adapter once, and keeps every failure.
func (w *world) runsEveryPath(ctx context.Context) error {
	subject, err := w.one()
	if err != nil {
		return err
	}
	write := func(operation contract.OperationID, args map[string]any) func() error {
		return func() error {
			_, err := subject.gw.Write(ctx, operation, contract.NewArgs(args))
			return err
		}
	}
	paths := []func() error{
		func() error { return listProducts(ctx, subject.gw) },
		func() error { _, err := treeOf(ctx, subject.gw, "product-1"); return err },
		func() error { _, err := docOf(ctx, subject.gw, "plan-2"); return err },
		func() error { _, err := docOf(ctx, subject.gw, "case-12"); return err },
		write(contract.OpKiwiTestCasesCreate, map[string]any{
			"summary": "New case", "product": "product-1", "category": "Functional", "priority": "P1", "status": "CONFIRMED", "text": "Body",
		}),
		write(contract.OpKiwiTestCasesUpdate, map[string]any{"documentId": "case-12", "summary": "Renamed"}),
		write(contract.OpKiwiPlansAddCase, map[string]any{"planId": "plan-1", "caseId": "case-13"}),
	}
	for _, path := range paths {
		subject.err = errors.Join(subject.err, path())
	}
	return nil
}

func (w *world) everyRequestPassesTheGuard() error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.server.Stub.Requests()
		if len(requests) == 0 {
			return errors.New("no request was recorded")
		}
		for _, request := range requests {
			if err := kiwi.TestSeamGuardArguments(request.Params); err != nil {
				return fmt.Errorf("the %s request was refused by the guard: %w", request.Method, err)
			}
		}
		return nil
	})
}

func (w *world) everyAllowedMethodRan() error {
	return w.succeeded(func(subject *trial) error {
		for _, method := range kiwi.TestSeamAllowedMethods() {
			if subject.calls(method) == 0 {
				return fmt.Errorf("the allowed method %s was never sent", method)
			}
		}
		return nil
	})
}

func (w *world) answersWithAStatus(ctx context.Context, kind string, status int) error {
	subject, err := w.served(ctx, fmt.Sprintf("%d %s", status, kind), sampleDataset())
	if err != nil {
		return err
	}
	subject.server.Stub.SetFault(kiwistub.Fault{Status: status})
	call := listProducts
	if kind == "write" {
		call = addCase
	}
	subject.run = func(ctx context.Context) error { return call(ctx, subject.gw) }
	return nil
}

func (w *world) failsWithTheNamedError(name string) error {
	return w.fails(map[string]error{
		"key-rejected":        contract.ErrKeyRejected,
		"access-denied":       contract.ErrAccessDenied,
		"unexpected-response": contract.ErrUnexpectedResponse,
		"upstream-failure":    contract.ErrUpstreamFailure,
		"unknown-outcome":     contract.ErrWriteOutcomeUnknown,
		"rate-limit":          contract.ErrSourceRateLimited,
		"too-long wait":       contract.ErrRetryAfterTooLong,
	}[name])
}

// aListingThatFails adds a trial whose product list meets the fault that set installs, and fails with want.
func (w *world) aListingThatFails(ctx context.Context, name string, want error, set func(*kiwistub.Stub)) error {
	subject, err := w.served(ctx, name, sampleDataset())
	if err != nil {
		return err
	}
	set(subject.server.Stub)
	subject.want = want
	subject.run = func(ctx context.Context) error { return listProducts(ctx, subject.gw) }
	return nil
}

func (w *world) answersWithEachErrorCode(ctx context.Context) error {
	rows := []struct {
		code    int
		message string
		want    error
	}{
		{-32600, "Invalid Request", contract.ErrBadRequest},
		{-32601, "Method not found", contract.ErrBadRequest},
		{-32602, "Invalid params", contract.ErrBadRequest},
		{-32603, "authentication credentials were not provided", contract.ErrKeyRejected},
		{-32603, "You do not have permission to read products", contract.ErrAccessDenied},
		{-32603, "Product matching query does not exist.", contract.ErrCollectionNotFound},
		{-32603, "This field is required: name.", contract.ErrBadRequest},
		{-32603, "the server had a fault", contract.ErrUpstreamFailure},
	}
	for _, row := range rows {
		err := w.aListingThatFails(ctx, row.message, row.want, func(stub *kiwistub.Stub) {
			stub.SetMethodError("Product.filter", row.code, row.message)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// echoesTheKey prepares the two replies that can echo the key: a JSON-RPC error and an HTTP error.
func (w *world) echoesTheKey(ctx context.Context) error {
	jsonRPC := w.aListingThatFails(ctx, "the JSON-RPC error", nil, func(stub *kiwistub.Stub) {
		stub.SetMethodError("Product.filter", -32603, "authentication failed for "+sentinelKey)
	})
	status := w.aListingThatFails(ctx, "the HTTP error", nil, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Status: http.StatusInternalServerError, EchoKey: true})
	})
	return errors.Join(jsonRPC, status)
}

func (w *world) errorTextHoldsNoKey() error {
	return w.each(func(subject *trial) error {
		if subject.err == nil || strings.Contains(subject.err.Error(), sentinelKey) {
			return fmt.Errorf("the error text is %s, want no key", describe(subject.err))
		}
		return nil
	})
}

func (w *world) theKeyIsNotSet(ctx context.Context) error {
	srv, err := w.serve(ctx, sampleDataset(), nil)
	if err != nil {
		return err
	}
	gateway, err := gatewayAt(srv, missingCreds{})
	if err != nil {
		return err
	}
	w.add(&trial{name: "missing key", gw: gateway, server: srv})
	return nil
}

func (w *world) makesACall(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.err = listProducts(ctx, subject.gw)
		return nil
	})
}

func (w *world) errorNamesTheKeyVariable() error {
	return w.each(func(subject *trial) error {
		missing, ok := errors.AsType[contract.MissingKeyError](subject.err)
		if !ok || missing.Variable != keyVariable {
			return fmt.Errorf("the error %s does not name the key variable %s", describe(subject.err), keyVariable)
		}
		return nil
	})
}

func (w *world) noRequestIsSent() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 0 {
			return fmt.Errorf("%d requests were sent, want none", n)
		}
		return nil
	})
}

// failsEachKindOfCall prepares five calls of one gateway whose server answers every request with a fault.
func (w *world) failsEachKindOfCall(ctx context.Context) error {
	srv, err := w.serve(ctx, sampleDataset(), nil)
	if err != nil {
		return err
	}
	srv.Stub.SetFault(kiwistub.Fault{Status: http.StatusInternalServerError})
	gateway, err := gatewayAt(srv, staticCreds{})
	if err != nil {
		return err
	}
	calls := []struct {
		name string
		run  func(context.Context) error
	}{
		{"the product list", func(ctx context.Context) error { return listProducts(ctx, gateway) }},
		{"the collection tree", func(ctx context.Context) error { _, err := treeOf(ctx, gateway, "product-1"); return err }},
		{"the document", func(ctx context.Context) error { _, err := docOf(ctx, gateway, "plan-2"); return err }},
		{"the unknown read", func(ctx context.Context) error {
			_, err := gateway.Read(ctx, "kiwi.unknown", contract.NewArgs(nil))
			return err
		}},
		{"the write", func(ctx context.Context) error { return addCase(ctx, gateway) }},
	}
	for _, c := range calls {
		w.add(&trial{name: c.name, gw: gateway, server: srv, run: c.run})
	}
	return nil
}

func (w *world) eachFailureNamesKiwi() error {
	return w.each(func(subject *trial) error {
		if subject.err == nil || !isKiwiKind(subject.err) {
			return fmt.Errorf("the failure %s does not name Kiwi as its kind", describe(subject.err))
		}
		return nil
	})
}
