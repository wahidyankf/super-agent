package kiwi

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// Write runs one of the three Kiwi write operations and returns the Record of its reply. The use case
// has checked the source before it calls a writer.
func (g *Gateway) Write(ctx context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	rec, err := g.write(ctx, op, args)
	if err != nil {
		return contract.Record{}, kindErr(err)
	}
	return rec, nil
}

// write binds the arguments with the catalog's rules and runs the operation. A name is turned into an ID before the one
// write is sent, so a name that matches nothing, or too much, sends no write at all.
func (g *Gateway) write(ctx context.Context, operation contract.OperationID, args contract.Args) (contract.Record, error) {
	row, ok := operations.Lookup(operation)
	if !ok {
		return contract.Record{}, contract.ErrUnsupportedOperation
	}
	if row.Effect == contract.EffectRead {
		return contract.Record{}, contract.ErrWrongOperationClass
	}
	bound, err := operations.Bind(row, args.Values())
	if err != nil {
		return contract.Record{}, err
	}
	switch operation { //nolint:exhaustive // the Kiwi write rows only; the default refuses every other operation
	case contract.OpKiwiTestCasesCreate:
		return g.createCase(ctx, bound)
	case contract.OpKiwiTestCasesUpdate:
		return g.updateCase(ctx, bound)
	case contract.OpKiwiPlansAddCase:
		return g.addCase(ctx, bound)
	}
	return contract.Record{}, contract.ErrUnsupportedOperation
}

// createCase resolves the category, priority, and optional status names inside the product, then creates the case. Its
// reply must name the new case, or the outcome is unknown.
func (g *Gateway) createCase(ctx context.Context, args contract.Args) (contract.Record, error) {
	product, err := parseProductID(args.String("product"))
	if err != nil {
		return contract.Record{}, err
	}
	category, err := g.categoryID(ctx, product, args.String("category"))
	if err != nil {
		return contract.Record{}, err
	}
	priority, err := g.priorityID(ctx, args.String("priority"))
	if err != nil {
		return contract.Record{}, err
	}
	values := map[string]any{"summary": args.String("summary"), "category": category, "priority": priority}
	if args.Has("status") {
		status, statusErr := g.statusID(ctx, args.String("status"))
		if statusErr != nil {
			return contract.Record{}, statusErr
		}
		values["case_status"] = status
	}
	if args.Has("text") {
		values["text"] = args.String("text")
	}
	raw, err := g.call(ctx, methodTestCaseCreate, map[string]any{"values": values})
	if err != nil {
		return contract.Record{}, err
	}
	reply, err := decodeOne[wireWrite](raw)
	if err != nil || !validNumber(reply.ID) {
		return contract.Record{}, contract.ErrWriteOutcomeUnknown
	}
	return contract.NewRecord(
		field("id", caseID(reply.ID)),
		field("title", title(args.String("summary"))),
		field("url", g.caseURL(reply.ID)),
	), nil
}

// categoryID resolves a category name inside one product to its one ID.
func (g *Gateway) categoryID(ctx context.Context, product int, name string) (int, error) {
	return resolveName[wireCategory](ctx, g, methodCategoryFilter,
		map[string]any{"product": product, nameKey: name},
		func(r wireCategory) int { return r.ID })
}

// priorityID resolves a priority value to its one ID.
func (g *Gateway) priorityID(ctx context.Context, value string) (int, error) {
	return resolveName[wirePriority](ctx, g, methodPriorityFilter,
		map[string]any{"value": value},
		func(r wirePriority) int { return r.ID })
}

// statusID resolves a case status name to its one ID.
func (g *Gateway) statusID(ctx context.Context, name string) (int, error) {
	return resolveName[wireStatus](ctx, g, methodTestCaseStatusFilter,
		map[string]any{nameKey: name},
		func(r wireStatus) int { return r.ID })
}

// nameKey is the filter key of a name lookup.
const nameKey = "name"

// updateCase changes the named fields of one case. The case must exist, and a name must resolve to one ID, before the
// write is sent. The reply must name the same case, or the outcome is unknown.
func (g *Gateway) updateCase(ctx context.Context, args contract.Args) (contract.Record, error) {
	caseNumber, err := parseCaseID(args.String("documentId"))
	if err != nil {
		return contract.Record{}, err
	}
	existing, err := filterRows[wireCase](ctx, g, methodTestCaseFilter, map[string]any{"id": caseNumber})
	if err != nil {
		return contract.Record{}, err
	}
	if len(existing) == 0 {
		return contract.Record{}, contract.ErrDocumentNotFound
	}
	values, err := g.caseChanges(ctx, args)
	if err != nil {
		return contract.Record{}, err
	}
	summary := existing[0].Summary
	if args.Has("summary") {
		summary = args.String("summary")
	}
	raw, err := g.call(ctx, methodTestCaseUpdate, map[string]any{"case_id": caseNumber, "values": values})
	if err != nil {
		return contract.Record{}, err
	}
	reply, err := decodeOne[wireWrite](raw)
	if err != nil || reply.ID != caseNumber {
		return contract.Record{}, contract.ErrWriteOutcomeUnknown
	}
	return contract.NewRecord(
		field("id", caseID(caseNumber)),
		field("title", title(summary)),
		field("url", g.caseURL(caseNumber)),
	), nil
}

// caseChanges returns the fields of a case update: the summary and the text as given, and the status and the priority
// resolved to their IDs, in that order.
func (g *Gateway) caseChanges(ctx context.Context, args contract.Args) (map[string]any, error) {
	values := map[string]any{}
	if args.Has("summary") {
		values["summary"] = args.String("summary")
	}
	if args.Has("text") {
		values["text"] = args.String("text")
	}
	if args.Has("status") {
		status, err := g.statusID(ctx, args.String("status"))
		if err != nil {
			return nil, err
		}
		values["case_status"] = status
	}
	if args.Has("priority") {
		priority, err := g.priorityID(ctx, args.String("priority"))
		if err != nil {
			return nil, err
		}
		values["priority"] = priority
	}
	return values, nil
}

// addCase adds one case to one plan. Kiwi's reply is only checked for its presence, since the names of both ends are the
// request's own.
func (g *Gateway) addCase(ctx context.Context, a contract.Args) (contract.Record, error) {
	planNo, err := parsePlanID(a.String("planId"))
	if err != nil {
		return contract.Record{}, err
	}
	caseNo, err := parseCaseID(a.String("caseId"))
	if err != nil {
		return contract.Record{}, err
	}
	if _, err = g.call(ctx, methodTestPlanAddCase, map[string]any{"plan_id": planNo, "case_id": caseNo}); err != nil {
		return contract.Record{}, err
	}
	return contract.NewRecord(
		field("planId", planID(planNo)),
		field("caseId", caseID(caseNo)),
	), nil
}
