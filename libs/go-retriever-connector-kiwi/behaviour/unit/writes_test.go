package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

// registerCreateSteps binds the creates of writes.feature.
func (w *world) registerCreateSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that holds the names of a product, a category, a status, and a priority$`, w.sample)
	bind.When(`^the caller creates a case with those names$`, w.createsACaseWithThoseNames)
	bind.Then(`^the create carries the IDs of those names$`, w.createCarriesTheIDs)
	bind.Then(`^exactly one create request is sent$`, w.exactlyOneCreateRequest)
	bind.Given(`^a scripted Kiwi gateway and a create that names a status and gives a text$`, w.aCreateWithStatusAndText)
	bind.When(`^the caller creates the case$`, w.perform)
	bind.Then(`^the create carries the status ID and the text$`, w.createCarriesStatusAndText)
	bind.Given(`^a scripted Kiwi gateway in which a name of the create matches (no row|several rows)$`, w.aNameThatDoesNotResolve)
	bind.Then(`^the create is refused and no write is sent$`, w.createRefusedWithNoWrite)
	bind.Given(`^a scripted Kiwi gateway whose name lookup of a create fails$`, w.theCreateLookupFails)
	bind.Then(`^the create returns the lookup fault$`, w.failsAsTheGivenSays)
	bind.Then(`^no create request is sent$`, w.noCreateRequest)
	bind.Given(`^a scripted Kiwi gateway whose create reply does not name the new case$`, w.theCreateReplyNamesNoCase)
}

// registerUpdateSteps binds the updates of writes.feature.
func (w *world) registerUpdateSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that holds a case$`, w.sample)
	bind.When(`^the caller updates the summary of the case$`, w.updatesTheSummary)
	bind.Then(`^the case is checked first$`, w.theCaseIsCheckedFirst)
	bind.Then(`^the update carries only the summary$`, w.updateCarriesOnlyTheSummary)
	bind.Given(`^a scripted Kiwi gateway that holds a case, a status, and a priority$`, w.sample)
	bind.When(`^the caller updates the status and the priority of the case$`, w.updatesStatusAndPriority)
	bind.Then(`^the update carries the status ID and the priority ID$`, w.updateCarriesStatusAndPriority)
	bind.When(`^the caller updates that case$`, w.updatesThatCase)
	bind.Then(`^the update fails before the update request and no update is sent$`, w.updateFailsBeforeTheRequest)
	bind.Given(`^an update that names a plan ID where a case ID is needed$`, w.anUpdateOfAPlanID)
	bind.When(`^the caller runs the update$`, w.perform)
	bind.Then(`^the update is refused and no request is sent$`, w.refusedWithNothingSent)
	bind.Given(`^a scripted Kiwi gateway whose (case lookup|status or priority lookup) of an update fails$`, w.aStepOfAnUpdateFails)
	bind.When(`^the caller updates the case$`, w.perform)
	bind.Then(`^the update returns the fault of that step$`, w.failsAsTheGivenSays)
	bind.Then(`^no update request is sent$`, w.noUpdateRequest)
}

// registerAddSteps binds the adds of a case to a plan.
func (w *world) registerAddSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that holds a plan and a case$`, w.sample)
	bind.When(`^the caller adds the case to the plan$`, w.addsTheCase)
	bind.Then(`^exactly one add request is sent$`, w.exactlyOneAddRequest)
	bind.Then(`^the add carries the plan ID and the case ID$`, w.addCarriesBothIDs)
	bind.When(`^the caller adds a case to that plan$`, w.addsACaseToThatPlan)
	bind.Then(`^the add fails as not found$`, w.failsAsNotFound)
	bind.Given(`^a scripted Kiwi gateway whose add-case exchange fails after the request left$`, w.theAddExchangeFails)
}

// registerWriteFailureSteps binds the writes that are refused, and the one whose reply breaks.
func (w *world) registerWriteFailureSteps(bind *bddsuite.Binder) {
	bind.Given(`^a write of an operation that is a read$`, w.aWriteOfARead)
	bind.Then(`^the write is refused and no request is sent$`, w.refusedWithNothingSent)
	bind.Given(`^a write of an operation that the catalog does not hold$`, w.aWriteOutsideTheCatalog)
	bind.Then(`^the write is unsupported and no request is sent$`, w.refusedWithNothingSent)
	bind.Given(`^a valid write of an operation that belongs to another connector$`, w.aWriteOfAnotherConnector)
	bind.Given(`^a scripted Kiwi gateway that answers a write with a status and then breaks the reply body$`, w.theWriteBodyBreaks)
}

// aWrite adds a trial that runs one write over the sample server, and fails with want.
func (w *world) aWrite(name string, want error, operation contract.OperationID, args contract.Args) (*trial, error) {
	subject, err := w.stubbed(name, sampleDataset())
	if err != nil {
		return nil, err
	}
	subject.want = want
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.Write(ctx, operation, args)
		return err
	}
	return subject, nil
}

// write runs one write on the only trial, and keeps its record and its failure.
func (w *world) write(ctx context.Context, operation contract.OperationID, args map[string]any) error {
	subject, err := w.one()
	if err != nil {
		return err
	}
	subject.record, subject.err = subject.gw.Write(ctx, operation, contract.NewArgs(args))
	return nil
}

// firstSent returns the params of the first request of a method that the server received.
func firstSent(stub *kiwistub.Stub, method string) (map[string]any, error) {
	for _, request := range stub.Requests() {
		if request.Method == method {
			return request.Params, nil
		}
	}
	return nil, fmt.Errorf("no %s request was sent", method)
}

// valuesOfThe runs check on the values object of the first request of a method, after the write succeeded.
func (w *world) valuesOfThe(method string, check func(values map[string]any) error) error {
	return w.succeeded(func(subject *trial) error {
		params, err := firstSent(subject.stub, method)
		if err != nil {
			return err
		}
		values, ok := params["values"].(map[string]any)
		if !ok {
			return fmt.Errorf("the %s request holds no values object", method)
		}
		return check(values)
	})
}

// callsAre reports an error unless every trial ended as its Given set it up and sent want requests of method.
func (w *world) callsAre(method string, want int) error {
	return w.each(func(subject *trial) error {
		if err := subject.asExpected(); err != nil {
			return err
		}
		if n := subject.calls(method); n != want {
			return fmt.Errorf("%d %s requests were sent, want %d", n, method, want)
		}
		return nil
	})
}

func (w *world) createsACaseWithThoseNames(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiTestCasesCreate, createArgs("Functional").Values())
}

func (w *world) createCarriesTheIDs() error {
	err := w.succeeded(func(subject *trial) error {
		if subject.record.Str("id") != "case-14" {
			return fmt.Errorf("the created case is %q, want case-14", subject.record.Str("id"))
		}
		return nil
	})
	if err != nil {
		return err
	}
	return w.valuesOfThe("TestCase.create", func(values map[string]any) error {
		if values["category"] != float64(1) || values["priority"] != float64(2) {
			return fmt.Errorf("the create carries category %v and priority %v, want the IDs 1 and 2", values["category"], values["priority"])
		}
		return nil
	})
}

func (w *world) exactlyOneCreateRequest() error { return w.callsAre("TestCase.create", 1) }

func (w *world) aCreateWithStatusAndText() error {
	_, err := w.aWrite("status and text", nil, contract.OpKiwiTestCasesCreate, contract.NewArgs(map[string]any{
		"summary": "New case", "product": "product-1", "category": "Functional", "priority": "P1", "status": "CONFIRMED", "text": "Body text",
	}))
	return err
}

func (w *world) createCarriesStatusAndText() error {
	return w.valuesOfThe("TestCase.create", func(values map[string]any) error {
		if values["case_status"] != float64(1) || values["text"] != "Body text" {
			return fmt.Errorf("the create carries status %v and text %v", values["case_status"], values["text"])
		}
		return nil
	})
}

func (w *world) aNameThatDoesNotResolve(matches string) error {
	category := "Missing"
	if matches == "several rows" {
		category = "Regression"
	}
	_, err := w.aWrite(matches, contract.ErrUnresolvedName, contract.OpKiwiTestCasesCreate, createArgs(category))
	return err
}

func (w *world) createRefusedWithNoWrite() error {
	return w.callsAre("TestCase.create", 0)
}

func (w *world) theCreateLookupFails() error {
	subject, err := w.aWrite("category lookup", contract.ErrUpstreamFailure, contract.OpKiwiTestCasesCreate, createArgs("Functional"))
	if err != nil {
		return err
	}
	subject.stub.SetMethodFault("Category.filter", kiwistub.Fault{Status: http.StatusInternalServerError})
	return nil
}

func (w *world) noCreateRequest() error { return w.callsAre("TestCase.create", 0) }

func (w *world) theCreateReplyNamesNoCase() error {
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
	subject, err := w.served("reply with no case", func(req *http.Request, c call) (*http.Response, error) {
		if c.method == "TestCase.create" {
			return rpcReply(req, c, "{}", nil), nil
		}
		return stub.RoundTripper().RoundTrip(req)
	})
	if err != nil {
		return err
	}
	subject.want = contract.ErrWriteOutcomeUnknown
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.Write(ctx, contract.OpKiwiTestCasesCreate, createArgs("Functional"))
		return err
	}
	return nil
}

func (w *world) updatesTheSummary(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiTestCasesUpdate, map[string]any{"documentId": "case-12", "summary": "Renamed"})
}

func (w *world) theCaseIsCheckedFirst() error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.stub.Requests()
		if len(requests) < 2 || requests[0].Method != "TestCase.filter" {
			return fmt.Errorf("the case was not checked first: %d requests", len(requests))
		}
		return nil
	})
}

func (w *world) updateCarriesOnlyTheSummary() error {
	return w.valuesOfThe("TestCase.update", func(values map[string]any) error {
		if len(values) != 1 || values["summary"] != "Renamed" {
			return fmt.Errorf("the update carries %v, want only the summary", values)
		}
		return nil
	})
}

func (w *world) updatesStatusAndPriority(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiTestCasesUpdate, map[string]any{"documentId": "case-12", "status": "DRAFT", "priority": "P1"})
}

func (w *world) updateCarriesStatusAndPriority() error {
	return w.valuesOfThe("TestCase.update", func(values map[string]any) error {
		if values["case_status"] != float64(2) || values["priority"] != float64(2) {
			return fmt.Errorf("the update carries status %v and priority %v, want the IDs 2 and 2", values["case_status"], values["priority"])
		}
		return nil
	})
}

func (w *world) updatesThatCase(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiTestCasesUpdate, map[string]any{"documentId": w.id, "summary": "Renamed"})
}

func (w *world) updateFailsBeforeTheRequest() error {
	if err := w.fails(contract.ErrDocumentNotFound); err != nil {
		return err
	}
	return w.noUpdateRequest()
}

func (w *world) noUpdateRequest() error {
	return w.each(func(subject *trial) error {
		if n := subject.calls("TestCase.update"); n != 0 {
			return fmt.Errorf("%d update requests were sent", n)
		}
		return nil
	})
}

func (w *world) anUpdateOfAPlanID() error {
	_, err := w.aWrite("plan ID", contract.ErrInvalidDocumentID, contract.OpKiwiTestCasesUpdate,
		contract.NewArgs(map[string]any{"documentId": "plan-2", "summary": "Renamed"}))
	return err
}

// aStepOfAnUpdateFails prepares an update whose lookup of the named step is answered with a fault.
func (w *world) aStepOfAnUpdateFails(step string) error {
	method, args := "TestCase.filter", map[string]any{"documentId": "case-12", "summary": "Renamed"}
	if step == "status or priority lookup" {
		method, args = "TestCaseStatus.filter", map[string]any{"documentId": "case-12", "status": "DRAFT"}
	}
	subject, err := w.aWrite(step, contract.ErrUpstreamFailure, contract.OpKiwiTestCasesUpdate, contract.NewArgs(args))
	if err != nil {
		return err
	}
	subject.stub.SetMethodFault(method, kiwistub.Fault{Status: http.StatusInternalServerError})
	return nil
}

func (w *world) addsTheCase(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiPlansAddCase, map[string]any{"planId": "plan-2", "caseId": "case-12"})
}

func (w *world) exactlyOneAddRequest() error { return w.callsAre("TestPlan.add_case", 1) }

func (w *world) addCarriesBothIDs() error {
	return w.succeeded(func(subject *trial) error {
		if subject.record.Str("planId") != "plan-2" || subject.record.Str("caseId") != "case-12" {
			return fmt.Errorf("the add holds plan %q and case %q", subject.record.Str("planId"), subject.record.Str("caseId"))
		}
		params, err := firstSent(subject.stub, "TestPlan.add_case")
		if err != nil {
			return err
		}
		if params["plan_id"] != float64(2) || params["case_id"] != float64(12) {
			return fmt.Errorf("the add carries plan %v and case %v", params["plan_id"], params["case_id"])
		}
		return nil
	})
}

func (w *world) addsACaseToThatPlan(ctx context.Context) error {
	return w.write(ctx, contract.OpKiwiPlansAddCase, map[string]any{"planId": w.id, "caseId": "case-12"})
}

func (w *world) failsAsNotFound() error { return w.fails(contract.ErrDocumentNotFound) }

func (w *world) theAddExchangeFails() error {
	subject, err := w.served("connection reset", func(*http.Request, call) (*http.Response, error) {
		return nil, errors.New("connection reset by peer")
	})
	if err != nil {
		return err
	}
	subject.want = contract.ErrWriteOutcomeUnknown
	return nil
}

func (w *world) aWriteOfARead() error {
	_, err := w.aWrite("a read", contract.ErrWrongOperationClass, contract.OpKiwiProductsList, contract.NewArgs(map[string]any{}))
	return err
}

func (w *world) aWriteOutsideTheCatalog() error {
	_, err := w.aWrite("unknown operation", contract.ErrUnsupportedOperation, "kiwi.unknown.write", contract.NewArgs(map[string]any{}))
	return err
}

func (w *world) aWriteOfAnotherConnector() error {
	_, err := w.aWrite("another connector", contract.ErrUnsupportedOperation, contract.OpDocumentsUpdate,
		contract.NewArgs(map[string]any{"documentId": "x", "title": "Renamed"}))
	return err
}

func (w *world) theWriteBodyBreaks() error {
	subject, err := w.served("broken body", func(req *http.Request, _ call) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: &brokenBody{}, Request: req}, nil
	})
	if err != nil {
		return err
	}
	subject.want = contract.ErrWriteOutcomeUnknown
	subject.run = func(ctx context.Context) error { return addCase(ctx, subject.gw) }
	return nil
}
