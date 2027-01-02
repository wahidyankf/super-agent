package engine

import (
	"context"
	"maps"
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// The engine serves the write port of the contract.
var _ ports.SourceWriter = (*Engine)(nil)

// Write runs one write or admin operation of the spec with its validated arguments. It binds the arguments with the
// catalog's rules, resolves each declared name to its ID with one read, and then sends the write once. A failure before
// the request leaves is a known failure. A failure after it is an unknown outcome, which is never retried, except that a
// 429 reply is waited out and sent again, as a read is. A reply that reads as a success but holds no mappable field is an
// unknown outcome too, as the Go connectors decide it.
func (e *Engine) Write(ctx context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	operation, ok := e.ops[op]
	if !ok {
		return contract.Record{}, contract.ErrUnsupportedOperation
	}
	if operation.Access == accessRead {
		return contract.Record{}, contract.ErrWrongOperationClass
	}
	if err := unsupportedWrite(operation); err != nil {
		return contract.Record{}, err
	}
	raw := args.Values()
	bound, err := operations.Bind(rowOf(operation), raw)
	if err != nil {
		return contract.Record{}, err
	}
	vals, err := e.resolveNames(ctx, operation, raw, bound.Values())
	if err != nil {
		return contract.Record{}, err
	}
	req, err := renderRequest(e.model.Endpoint.BasePath, operation, contract.NewArgs(vals), nil)
	if err != nil {
		return contract.Record{}, err
	}
	root, err := e.send(ctx, operation, req)
	if err != nil {
		return contract.Record{}, err
	}
	budget := e.maxReply
	rec, err := mapReply(operation, contract.NewArgs(vals), root, &budget, e.base)
	if err != nil {
		return contract.Record{}, contract.ErrWriteOutcomeUnknown
	}
	return rec, nil
}

// unsupportedWrite refuses a write that the engine does not serve. A write takes one request, so a paging rule on it would
// do nothing and is refused. A reply that needs the unserved HTML converter is refused too.
func unsupportedWrite(o spec.Operation) error {
	if pagingStyle(o) != pagingNone {
		return contract.ErrUnsupportedOperation
	}
	return converterUnsupported(o)
}

// resolveNames replaces the name of each parameter that declares a lookup with the ID that the lookup finds for it. A
// parameter that the caller left out has no name to resolve. The lookups run in parameter order, and the first failure
// stops them, so no write is sent after a failed lookup.
func (e *Engine) resolveNames(ctx context.Context, o spec.Operation, raw, vals map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(vals))
	maps.Copy(out, vals)
	for _, param := range o.Params {
		if param.Resolve == nil {
			continue
		}
		name, given := vals[param.Name]
		if !given {
			continue
		}
		id, err := e.lookup(ctx, param.Resolve, raw, textOf(name))
		if err != nil {
			return nil, err
		}
		out[param.Name] = id
	}
	return out, nil
}

// lookup finds the ID of the one entry that a read names by a name. The read runs once through the engine, with the
// caller's arguments that the read declares, and with the name under the parameter of the field's own name when the read
// declares one. An entry of the reply is a match when its field equals the name exactly. Only one match gives an ID, so
// zero matches and two matches both fail with the unresolved-name error, and the write is never sent.
func (e *Engine) lookup(ctx context.Context, resolve *spec.Resolve, raw map[string]any, name string) (any, error) {
	read, ok := e.ops[contract.OperationID(resolve.Operation)]
	if !ok || !lookupServable(read, resolve.Field) {
		return nil, contract.ErrUnsupportedOperation
	}
	rec, err := e.Read(ctx, contract.OperationID(read.ID), contract.NewArgs(lookupArgs(read, resolve, raw, name)))
	if err != nil {
		return nil, err
	}
	return matchedID(rec, resolve.Field, name)
}

// lookupArgs returns the arguments of the lookup read: each of its parameters that the write was given, and the name
// in the field it matches on when the read declares that field.
func lookupArgs(read spec.Operation, resolve *spec.Resolve, raw map[string]any, name string) map[string]any {
	args := make(map[string]any)
	for _, p := range read.Params {
		if v, set := raw[p.Name]; set {
			args[p.Name] = v
		}
	}
	if declares(read, resolve.Field) {
		args[resolve.Field] = name
	}
	return args
}

// matchedID returns the ID of the one item of a lookup reply whose field holds the name. No match or more than one
// leaves the name unresolved, and an ID that is not usable is an unexpected response.
func matchedID(rec contract.Record, field, name string) (any, error) {
	var matches []contract.Record
	for _, item := range rec.Items() {
		if item.Str(field) == name {
			matches = append(matches, item)
		}
	}
	if len(matches) != 1 {
		return nil, contract.ErrUnresolvedName
	}
	id, _ := matches[0].Get("id")
	if !usableID(id) {
		return nil, contract.ErrUnexpectedResponse
	}
	return id, nil
}

// lookupServable reports whether a read can resolve a name. The read is a read whose reply is a list, it names the field
// that the name must match and an ID field, and it is not paged. A paged read can hide a second match past its last page,
// so the engine never resolves a name over one.
func lookupServable(read spec.Operation, field string) bool {
	return read.Access == accessRead && read.Response.Items != "" && pagingStyle(read) == pagingNone &&
		hasField(read, field) && hasField(read, "id")
}

// declares reports whether an operation declares a parameter of the name.
func declares(o spec.Operation, name string) bool {
	for _, p := range o.Params {
		if p.Name == name {
			return true
		}
	}
	return false
}

// hasField reports whether the reply of an operation maps an output field of the name.
func hasField(o spec.Operation, name string) bool {
	_, ok := o.Response.Fields[name]
	return ok
}

// usableID reports whether a value can serve as an ID in a write: a positive whole number, or a text that is not empty.
func usableID(v any) bool {
	switch x := v.(type) {
	case int:
		return x > 0
	case string:
		return x != ""
	}
	return false
}

// unusableWriteReply reports whether a reply to a write says nothing usable about the change: a status below 300, which is
// no final answer or a 2xx that the client cannot read, or a 5xx. A 3xx, a 4xx, and a 429 are answers that the source gave
// about the request, so each keeps its own error.
func unusableWriteReply(status int) bool {
	return status < http.StatusMultipleChoices || status >= http.StatusInternalServerError
}
