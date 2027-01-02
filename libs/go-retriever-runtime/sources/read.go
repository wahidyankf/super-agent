package sources

import (
	"context"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// Read runs one operation of the catalog against the selected source of the row's kind. The order is fixed: the row and
// its kind are looked up, and an operation its kind does not support is refused; the raw arguments are bound and
// validated; the source is selected by the default rule for the kind; and the reader is called last. A refused or
// invalid call makes no request to the wiki.
func Read(ctx context.Context, svc Service, operation contract.OperationID, source *string, raw map[string]any) (contract.Record, error) {
	row, kind, err := rowOf(svc, operation)
	if err != nil {
		return contract.Record{}, err
	}
	args, err := operations.Bind(row, raw)
	if err != nil {
		return contract.Record{}, err
	}
	src, err := selectSource(svc, kind, source)
	if err != nil {
		return contract.Record{}, err
	}
	reader, err := svc.Gateways.Reader(src)
	if err != nil {
		return contract.Record{}, err
	}
	reply, err := reader.Read(ctx, operation, args)
	if err != nil {
		return contract.Record{}, err
	}
	if !matchesRow(row, reply) {
		return contract.Record{}, contract.ErrUnexpectedResponse
	}
	return withPage(row, args, reply), nil
}

// withPage returns a paged list with the continuation of its page, from the offset and the limit the call asked for and
// the number of rows the reply holds. A row without an offset and a limit, or a reply that is not a list, is returned as
// it is.
func withPage(row operations.Row, args contract.Args, reply contract.Record) contract.Record {
	if !reply.IsList() {
		return reply
	}
	_, hasOffset := row.Param("offset")
	_, hasLimit := row.Param("limit")
	if !hasOffset || !hasLimit {
		return reply
	}
	return reply.WithPage(contract.NewPage(args.Int("offset"), args.Int("limit"), len(reply.Items())))
}

// matchesRow reports whether a reply has the shape its row declares: a list for a list row, and an object that holds
// every declared field for any other row. A reader that returns a part of the wrong shape, or with a field missing,
// is a defect the caller must not see as a nil value.
func matchesRow(row operations.Row, reply contract.Record) bool {
	if row.IsList() != reply.IsList() {
		return false
	}
	if reply.IsList() {
		for _, item := range reply.Items() {
			if !holdsFields(item, row.Fields) {
				return false
			}
		}
		return true
	}
	return holdsFields(reply, row.Fields)
}

// holdsFields reports whether an object record holds every one of the named fields.
func holdsFields(rec contract.Record, names []string) bool {
	for _, name := range names {
		if _, ok := rec.Get(name); !ok {
			return false
		}
	}
	return true
}
