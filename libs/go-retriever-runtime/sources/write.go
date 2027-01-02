package sources

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// Write runs one change of the catalog against the selected source of the row's kind. A change is any operation of a
// non-read effect, including the destructive and admin ones: the catalog does not rank them, and the wiki decides what
// the source's API token may do. The order is fixed: a service in read-only mode refuses the call first, before any
// lookup; the row and its kind are looked up, and an operation its kind does not support is refused; an operation of
// the read effect is refused, because it belongs to the read port; the raw arguments are bound and validated; a source
// is required and selected; and then the writer is called once. A refused or invalid call makes no request to the wiki.
// A reply of the wrong shape after the writer was called returns ErrWriteOutcomeUnknown.
func Write(ctx context.Context, svc Service, operation contract.OperationID, source *string, raw map[string]any) (contract.Record, error) {
	if svc.ReadOnly {
		return contract.Record{}, contract.ErrReadOnly
	}
	prep, err := prepare(svc, operation, source, raw)
	if err != nil {
		return contract.Record{}, err
	}
	writer, err := svc.Gateways.Writer(prep.src)
	if err != nil {
		return contract.Record{}, err
	}
	reply, err := writer.Write(ctx, operation, prep.args)
	if err != nil {
		return contract.Record{}, err
	}
	if !matchesRow(prep.row, reply) {
		// The request was sent, so the change may have run, and its reply is unusable: the outcome is unknown, as a reply
		// that the adapter could not read is. The write is never retried.
		return contract.Record{}, contract.ErrWriteOutcomeUnknown
	}
	return reply, nil
}

// WritePlan is the prepared change of a dry run: the operation, its effect, the source it would run against, and the
// arguments it would send. It is what Write would send, and nothing has been sent.
type WritePlan struct {
	Operation contract.OperationID
	Effect    contract.Effect
	Source    string
	Args      contract.Args
}

// PlanWrite prepares one change without running it. It takes the same steps as Write up to the writer, and refuses the
// same calls with the same errors, but it never asks for a gateway and never calls one. It works in read-only mode,
// because a plan changes nothing.
func PlanWrite(_ context.Context, svc Service, operation contract.OperationID, source *string, raw map[string]any) (WritePlan, error) {
	prep, err := prepare(svc, operation, source, raw)
	if err != nil {
		return WritePlan{}, err
	}
	return WritePlan{
		Operation: operation,
		Effect:    prep.row.Effect,
		Source:    prep.src.ID().String(),
		Args:      prep.args,
	}, nil
}

// prepared is a change that has passed every check before the writer: its row, its bound arguments, and its source.
type prepared struct {
	row  operations.Row
	args contract.Args
	src  contract.Source
}

// prepare runs the checks of a change that come before the writer, in the order Write documents.
func prepare(svc Service, operation contract.OperationID, source *string, raw map[string]any) (prepared, error) {
	row, kind, err := rowOf(svc, operation)
	if err != nil {
		return prepared{}, err
	}
	if row.Effect == contract.EffectRead {
		return prepared{}, contract.ErrWrongOperationClass
	}
	args, err := operations.Bind(row, raw)
	if err != nil {
		return prepared{}, err
	}
	if source == nil {
		return prepared{}, contract.ErrSourceRequired
	}
	src, err := selectSource(svc, kind, source)
	if err != nil {
		return prepared{}, err
	}
	return prepared{row: row, args: args, src: src}, nil
}
