package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/sourcecontract"
)

// recorder is a sourcecontract.Reporter that keeps each mismatch, so a check can fail without failing this test.
type recorder struct {
	reports []string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.reports = append(r.reports, fmt.Sprintf(format, args...))
}

// referenceGateway builds the reference fake for a Wiring.
func referenceGateway(w sourcecontract.Wiring) ports.SourceGateway { //nolint:ireturn // the suite opens each gateway through its port
	return sourcecontract.NewFake(w)
}

// defectiveGateway is the reference fake with one defect: its collection list drops the last collection.
type defectiveGateway struct {
	sourcecontract.Gateway
}

func (g defectiveGateway) ListCollections(ctx context.Context) ([]contract.Collection, error) {
	cs, err := g.Gateway.ListCollections(ctx)
	if err != nil || len(cs) == 0 {
		return cs, err
	}
	return cs[:len(cs)-1], nil
}

func defectiveReferenceGateway(w sourcecontract.Wiring) ports.SourceGateway { //nolint:ireturn // the suite opens each gateway through its port
	return defectiveGateway{Gateway: sourcecontract.NewFake(w)}
}

// contractState is the gateway a scenario runs, and what its calls or its checks returned.
type contractState struct {
	gateway sourcecontract.Gateway
	record  contract.Record
	err     error
	passed  bool
	// built counts the gateways the whole suite asked for, so a suite that ran no check is seen.
	built      atomic.Int64
	defective  func(sourcecontract.Wiring) ports.SourceGateway
	reports    []string
	checks     int
	shown      any
	nested     contract.Record
	collection string
}

// referenceFake gives the scenario the reference fake over the standard dataset.
func (w *world) referenceFake() {
	w.contract.gateway = sourcecontract.NewFake(sourcecontract.Wiring{
		Dataset: sourcecontract.StandardDataset(), Fault: sourcecontract.FaultNone,
	})
}

// registerContractSteps binds the steps of the shared source contract suite.
func (w *world) registerContractSteps(bind *bddsuite.Binder) {
	bind.Given(`^the reference fake gateway$`, w.referenceFake)
	bind.Given(`^the reference fake gateway with the documents of two collections$`, w.referenceFake)
	bind.Given(`^a gateway with one defect in a check$`, func() { w.contract.defective = defectiveReferenceGateway })
	bind.Given(`^a record with a nested record and a list of fields$`, w.aNestedRecord)
	bind.When(`^the suite runs against the fake gateway$`, w.theContractSuiteRuns)
	bind.When(`^the suite runs against that gateway$`, func() error { return w.runsEachCheck(w.contract.defective) })
	bind.When(`^each check of the suite runs on its own against the fake gateway$`, func() error {
		return w.runsEachCheck(referenceGateway)
	})
	bind.When(`^the caller reads an operation that the fake does not serve$`, func() {
		w.readsOperation("users.list", contract.NewArgs(nil))
	})
	bind.When(`^the caller reads the documents of the collection "([^"]*)"$`, func(collection string) {
		w.readsOperation(contract.OpCollectionsDocuments, contract.NewArgs(map[string]any{"collectionId": collection}))
	})
	bind.When(`^the caller reads the documents of one collection$`, w.readsOneCollection)
	bind.When(`^the caller shows the record as a value$`, func() { w.contract.shown = sourcecontract.PlainValue(w.contract.nested) })
	w.registerContractThens(bind)
}

func (w *world) registerContractThens(bind *bddsuite.Binder) {
	bind.Then(`^every check of the suite passes$`, w.theContractSuitePassed)
	bind.Then(`^every check passes$`, w.everyCheckPassed)
	bind.Then(`^the defect is reported once$`, w.theDefectIsReportedOnce)
	bind.Then(`^the call returns an error and no reply$`, w.refusesWithNoReply)
	bind.Then(`^the call returns the error "([^"]*)"$`, w.returnsCollectionNotFound)
	bind.Then(`^only the documents of that collection are returned$`, w.onlyThatCollectionIsReturned)
	bind.Then(`^the nested record is shown as plain values$`, w.theRecordIsShownAsPlainValues)
}

// theContractSuiteRuns runs the whole suite in a subtest. Its name starts with the scenario's, so a run that selects
// the scenario by name selects the checks too.
func (w *world) theContractSuiteRuns() {
	name := "The reference fake gateway passes the whole source contract suite: checks"
	w.contract.passed = w.t.Run(name, func(t *testing.T) {
		sourcecontract.Run(t, func(_ *testing.T, wiring sourcecontract.Wiring) ports.SourceGateway {
			w.contract.built.Add(1)
			return referenceGateway(wiring)
		})
	})
}

// runsEachCheck runs each check of the Outline profile on its own over the gateway, and keeps what the checks report.
func (w *world) runsEachCheck(gateway func(sourcecontract.Wiring) ports.SourceGateway) error {
	profile := sourcecontract.OutlineProfile()
	names := sourcecontract.CheckNames(profile)
	if len(names) == 0 {
		return errors.New("the contract has no checks")
	}
	rec := &recorder{reports: nil}
	for _, name := range names {
		if !sourcecontract.RunCheck(rec, profile, name, gateway) {
			return fmt.Errorf("the contract has no check named %q", name)
		}
		w.contract.checks++
	}
	w.contract.reports = rec.reports
	return nil
}

// readsOperation reads one operation of the gateway.
func (w *world) readsOperation(operation contract.OperationID, args contract.Args) {
	w.contract.record, w.contract.err = w.contract.gateway.Read(context.Background(), operation, args)
}

func (w *world) readsOneCollection() {
	w.contract.collection = "col-tree"
	w.readsOperation(contract.OpDocumentsList, contract.NewArgs(map[string]any{
		"collectionId": w.contract.collection, "offset": 0, "limit": 50,
	}))
}

func (w *world) aNestedRecord() {
	w.contract.nested = contract.NewRecord(
		contract.Field{Name: "outer", Value: contract.NewRecord(contract.Field{Name: "inner", Value: "x"})},
		contract.Field{Name: "list", Value: contract.NewList([]contract.Record{
			contract.NewRecord(contract.Field{Name: "id", Value: "a"}),
		})},
	)
}

func (w *world) theContractSuitePassed() error {
	if w.contract.built.Load() == 0 {
		return errors.New("no check of the suite ran")
	}
	if !w.contract.passed {
		return errors.New("a check of the suite failed on the fake")
	}
	return nil
}

func (w *world) everyCheckPassed() error {
	if w.contract.checks == 0 || len(w.contract.reports) != 0 {
		return fmt.Errorf("%d checks ran and reported %v on the fake", w.contract.checks, w.contract.reports)
	}
	return nil
}

func (w *world) theDefectIsReportedOnce() error {
	if len(w.contract.reports) != 1 {
		return fmt.Errorf("the defect was reported %d times: %v", len(w.contract.reports), w.contract.reports)
	}
	return nil
}

func (w *world) refusesWithNoReply() error {
	if !errors.Is(w.contract.err, contract.ErrUnsupportedOperation) {
		return fmt.Errorf("error = %s, want unsupported operation", errorText(w.contract.err))
	}
	if w.contract.record.IsList() || len(w.contract.record.Fields()) > 0 {
		return fmt.Errorf("the refused read returned a reply: %+v", w.contract.record)
	}
	return nil
}

func (w *world) returnsCollectionNotFound(text string) error {
	if !errors.Is(w.contract.err, contract.ErrCollectionNotFound) {
		return fmt.Errorf("error = %s, want collection not found", errorText(w.contract.err))
	}
	if w.contract.err.Error() != text {
		return fmt.Errorf("error text = %q, want %q", w.contract.err.Error(), text)
	}
	return nil
}

func (w *world) onlyThatCollectionIsReturned() error {
	if w.contract.err != nil {
		return fmt.Errorf("read: %w", w.contract.err)
	}
	items := w.contract.record.Items()
	if len(items) != 5 {
		return fmt.Errorf("the read returned %d documents, want the 5 of %s", len(items), w.contract.collection)
	}
	for _, item := range items {
		if got := item.Str("collectionId"); got != w.contract.collection {
			return fmt.Errorf("a document of collection %q was returned", got)
		}
	}
	return nil
}

func (w *world) theRecordIsShownAsPlainValues() error {
	got, err := json.Marshal(w.contract.shown)
	if err != nil {
		return fmt.Errorf("encode the plain value: %w", err)
	}
	const want = `{"list":[{"id":"a"}],"outer":{"inner":"x"}}`
	if string(got) != want {
		return fmt.Errorf("plain value = %s, want %s", got, want)
	}
	return nil
}
