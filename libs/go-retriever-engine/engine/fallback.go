package engine

import (
	"context"
	"slices"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// runWithFallback runs a read with a declared fallback. Both requests run under one shared time limit, so the pair
// never takes longer than the limit of one request, and both run through the same engine, so the target keeps the
// host, the key, the redirect refusal, and the caps of the first request. The target is picked from the document,
// never from reply data, and at most one fallback request runs per call, because the target has no fallback of its
// own and this function never calls itself. A first reply the mapper refuses ends the read with that failure: a
// failed read is never retried through the fallback.
func (e *Engine) runWithFallback(ctx context.Context, operation spec.Operation, args contract.Args, budget *int) (contract.Record, error) {
	fallback := operation.Fallback
	fctx, cancel := e.ports.Clock.WithTimeout(ctx, e.timeout)
	defer cancel()
	root, status, err := e.fetchFull(fctx, operation, args, nil)
	if err != nil {
		if status != 0 && triggersOnStatus(fallback, status) {
			return e.runFallbackTarget(fctx, operation, args, contract.Record{}, false, budget)
		}
		return contract.Record{}, err
	}
	if triggersOnStatus(fallback, status) {
		return e.runFallbackTarget(fctx, operation, args, contract.Record{}, false, budget)
	}
	rec, err := mapReply(operation, args, root, budget, e.base)
	if err != nil {
		return contract.Record{}, err
	}
	if fallback.When.Empty != "" {
		v, _ := rec.Get(fallback.When.Empty)
		if v == nil || v == "" {
			return e.runFallbackTarget(fctx, operation, args, rec, true, budget)
		}
	}
	return rec, nil
}

// triggersOnStatus reports whether the trigger of the fallback lists the status of the first reply. A fallback with
// the empty trigger lists no status, so it never fires here.
func triggersOnStatus(fb *spec.Fallback, status int) bool {
	return slices.Contains(fb.When.Status, status)
}

// runFallbackTarget runs the one fallback request of a read and fills the named output fields with its values. The
// target declares only parameters the first operation also declares, and it receives their values; when it needs a
// value the caller gave none, the read fails with the missing argument. The output keeps the shape and the other
// fields of the first record when the first reply mapped, and null fields otherwise. When the fallback fails, the
// read fails with the fallback's error.
func (e *Engine) runFallbackTarget(ctx context.Context, operation spec.Operation, args contract.Args, first contract.Record, hasFirst bool, budget *int) (contract.Record, error) {
	target, ok := e.ops[contract.OperationID(operation.Fallback.Operation)]
	if !ok {
		return contract.Record{}, contract.ErrUnsupportedOperation
	}
	if err := unsupported(target); err != nil {
		return contract.Record{}, err
	}
	bound, err := operations.Bind(rowOf(target), fallbackArgs(target, args))
	if err != nil {
		return contract.Record{}, err
	}
	root, _, err := e.fetchFull(ctx, target, bound, nil)
	if err != nil {
		return contract.Record{}, err
	}
	trec, err := mapReply(target, bound, root, budget, e.base)
	if err != nil {
		return contract.Record{}, err
	}
	out := first
	if !hasFirst {
		out = emptyRecordOf(operation)
	}
	return fillFallback(out, operation.Fallback.Fill, trec, budget)
}

// fallbackArgs returns the arguments of the call that the fallback target takes: each of its parameters that the
// caller gave.
func fallbackArgs(target spec.Operation, args contract.Args) map[string]any {
	vals := args.Values()
	targs := make(map[string]any, len(target.Params))
	for _, p := range target.Params {
		if v, given := vals[p.Name]; given {
			targs[p.Name] = v
		}
	}
	return targs
}

// fillFallback sets each named field of the record to its value in the fallback record, charged to the shared budget.
func fillFallback(out contract.Record, names []string, from contract.Record, budget *int) (contract.Record, error) {
	for _, name := range names {
		v, _ := from.Get(name)
		filled, err := withComputedField(out, name, v, budget)
		if err != nil {
			return contract.Record{}, err
		}
		out = filled
	}
	return out, nil
}

// emptyRecordOf returns a record with one null field for each declared field of the operation, so a fallback that
// fires on a status carries the shape of the first read with the fill fields set and every other field null.
func emptyRecordOf(o spec.Operation) contract.Record {
	names := sortedKeys(o.Response.Fields)
	fields := make([]contract.Field, 0, len(names))
	for _, name := range names {
		fields = append(fields, contract.Field{Name: name, Value: nil})
	}
	return contract.NewRecord(fields...)
}
