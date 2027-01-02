package unit_test

import (
	"context"
	"errors"
	"fmt"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// registerMethodSteps binds the method table and the argument guard of methods-and-errors.feature.
func (w *world) registerMethodSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi method table of the adapter$`, w.theMethodTable)
	bind.When(`^the caller lists the allowed methods$`, w.listsTheAllowedMethods)
	bind.When(`^the caller lists the methods that change Kiwi$`, w.listsTheWriteMethods)
	bind.Then(`^the list holds exactly ten methods$`, w.listHoldsTenMethods)
	bind.Then(`^no method that removes, deletes, or authenticates is in the list$`, w.listHoldsNoRemovalOrAuth)
	bind.Then(`^the list holds the three write methods and each of them is in the allowed list$`, w.listHoldsTheWriteMethods)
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
	bind.Then(`^each call fails with the error of its code$`, w.eachFailsWithTheErrorOfItsCode)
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

func (w *world) theMethodTable() {
	w.allowed = kiwi.TestSeamAllowedMethods()
}

func (w *world) listsTheAllowedMethods() {
	w.listed = kiwi.TestSeamAllowedMethods()
}

func (w *world) listsTheWriteMethods() {
	w.listed = kiwi.TestSeamWriteMethods()
}

func (w *world) listHoldsTenMethods() error {
	if len(w.listed) != 10 {
		return fmt.Errorf("the table holds %d methods, want 10: %v", len(w.listed), w.listed)
	}
	return nil
}

func (w *world) listHoldsNoRemovalOrAuth() error {
	if len(w.listed) == 0 {
		return errors.New("the caller listed no method")
	}
	for _, method := range w.listed {
		for _, bad := range []string{"remove", "delete", "auth", "login", "token"} {
			if strings.Contains(strings.ToLower(method), bad) {
				return fmt.Errorf("the table holds %q, which names %q", method, bad)
			}
		}
	}
	return nil
}

func (w *world) listHoldsTheWriteMethods() error {
	if len(w.listed) != 3 {
		return fmt.Errorf("the write list holds %d methods, want 3: %v", len(w.listed), w.listed)
	}
	allowed, listed := setOf(w.allowed), setOf(w.listed)
	for _, method := range []string{"TestCase.create", "TestCase.update", "TestPlan.add_case"} {
		if !listed[method] {
			return fmt.Errorf("the write list does not hold %s", method)
		}
		if !allowed[method] {
			return fmt.Errorf("the write method %s is not in the allowed list", method)
		}
	}
	return nil
}

// aRawCall prepares a call of one method with params, as only the test seam of the library can.
func (w *world) aRawCall(method string, params map[string]any) (*trial, error) {
	subject, err := w.stubbed(method, sampleDataset())
	if err != nil {
		return nil, err
	}
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.TestSeamCall(ctx, method, params)
		return err
	}
	return subject, nil
}

func (w *world) aCallOutsideTheTable() error {
	_, err := w.aRawCall("TestCase.remove", map[string]any{"query": map[string]any{}})
	return err
}

// aCallWithAForbiddenKey also asks the guard on its own, so the refusal is seen to be the guard's.
func (w *world) aCallWithAForbiddenKey() error {
	params := map[string]any{"query": map[string]any{"deep": []any{map[string]any{"token": "x"}}}}
	subject, err := w.aRawCall("TestCase.filter", params)
	if err != nil {
		return err
	}
	subject.want = contract.ErrBadRequest
	subject.alsoRefused = func() error {
		if err := kiwi.TestSeamGuardArguments(params); !errors.Is(err, contract.ErrBadRequest) {
			return fmt.Errorf("the guard did not refuse the nested key: %s", describe(err))
		}
		return nil
	}
	return nil
}

func (w *world) aCallJSONCannotHold() error {
	_, err := w.aRawCall("Product.filter", map[string]any{"query": map[string]any{"when": func() {}}})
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
		requests := subject.stub.Requests()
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

func (w *world) answersWithAStatus(kind string, status int) error {
	subject, err := w.stubbed(fmt.Sprintf("%d %s", status, kind), sampleDataset())
	if err != nil {
		return err
	}
	subject.stub.SetFault(kiwistub.Fault{Status: status})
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
func (w *world) aListingThatFails(name string, want error, set func(*kiwistub.Stub)) error {
	subject, err := w.stubbed(name, sampleDataset())
	if err != nil {
		return err
	}
	set(subject.stub)
	subject.want = want
	subject.run = func(ctx context.Context) error { return listProducts(ctx, subject.gw) }
	return nil
}

func (w *world) answersWithEachErrorCode() error {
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
		err := w.aListingThatFails(row.message, row.want, func(stub *kiwistub.Stub) {
			stub.SetMethodError("Product.filter", row.code, row.message)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *world) eachFailsWithTheErrorOfItsCode() error {
	return w.failsAsTheGivenSays()
}

// echoesTheKey prepares the two replies that can echo the key: a JSON-RPC error and an HTTP error.
func (w *world) echoesTheKey() error {
	jsonRPC := w.aListingThatFails("the JSON-RPC error", nil, func(stub *kiwistub.Stub) {
		stub.SetMethodError("Product.filter", -32603, "authentication failed for "+sentinelKey)
	})
	status := w.aListingThatFails("the HTTP error", nil, func(stub *kiwistub.Stub) {
		stub.SetFault(kiwistub.Fault{Status: 500, EchoKey: true})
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

func (w *world) theKeyIsNotSet() error {
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
	_, err := w.over("missing key", stub.RoundTripper(), missingCreds{}, stub)
	return err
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
func (w *world) failsEachKindOfCall() error {
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
	stub.SetFault(kiwistub.Fault{Status: 500})
	gateway, err := hermeticGateway(stub.RoundTripper(), staticCreds{}, newFakeClock())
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
		w.add(&trial{name: c.name, gw: gateway, stub: stub, run: c.run})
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
