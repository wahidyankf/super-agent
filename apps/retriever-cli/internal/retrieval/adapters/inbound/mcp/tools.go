package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// binder adds one hand-written tool to a server. It is built from a use case by bind.
type binder func(server *sdk.Server, meta *sdk.Tool, c caller)

// tool is one hand-written row: its name, what it does, whether it calls a
// wiki, and how it is bound to its use case. Only a tool that is not an operation of the catalog is written here; every
// operation of the catalog becomes a tool in operation_tools.go.
type tool struct {
	name        string
	description string
	effect      contract.Effect
	opensWorld  bool
	bind        binder
}

// handWrittenTools is the table of the tools the catalog does not generate. list_sources reads the catalog itself, not
// a wiki, so it is not an operation.
//
//nolint:gochecknoglobals // a read-only table; a test passes its own table to serveWith and registeredTools.
var handWrittenTools = []tool{
	{
		name:        "list_sources",
		description: "Lists the configured wiki sources with their kind and tags. Filter by kind and by tags; a source must have every tag given. The endpoint and the credential name are never shown. The answer names the active profile.",
		effect:      contract.EffectRead,
		opensWorld:  false,
		bind:        bindListSources,
	},
}

// caller carries what every handler needs: the source service, the logger, and the clock that times each call.
type caller struct {
	svc sources.Service
	log *slog.Logger
	now func() time.Time
}

// register adds every hand-written tool of the table. A table that names one tool twice is an error. It returns the names
// it added.
func register(server *sdk.Server, svc sources.Service, log *slog.Logger, now func() time.Time, table []tool) ([]string, error) {
	clr := caller{svc: svc, log: log, now: now}
	seen := map[string]bool{}
	var names []string
	for _, tdef := range table {
		if seen[tdef.name] {
			return nil, fmt.Errorf("tool %s %w", tdef.name, errListedTwice)
		}
		seen[tdef.name] = true
		meta := &sdk.Tool{
			Name:        tdef.name,
			Description: describe(tdef.description),
			Annotations: annotationsOf(tdef.effect, tdef.opensWorld),
		}
		tdef.bind(server, meta, clr)
		names = append(names, tdef.name)
	}
	return names, nil
}

// RegisteredTools returns the names of every tool a server built over svc offers for the named resources (nil for every
// resource), the hand-written ones first. A sync test compares it with the catalog and the command tree.
func RegisteredTools(svc sources.Service, resources []string) ([]string, error) {
	return registeredTools(svc, resources, handWrittenTools)
}

// registeredTools is RegisteredTools over the given hand-written table, so a test can offer a table that the production
// one never is, such as one that names a tool twice.
func registeredTools(svc sources.Service, resources []string, table []tool) ([]string, error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "retriever"}, nil)
	names, err := register(server, svc, slog.New(slog.DiscardHandler), time.Now, table)
	if err != nil {
		return nil, err
	}
	return append(names, registerOperations(server, svc, slog.New(slog.DiscardHandler), time.Now, newResourceSet(resources))...), nil
}

// describe ends a tool description with the untrusted-data sentence.
func describe(text string) string {
	return text + " " + untrustedSentence
}

// annotationsOf derives the hints of a read tool from its effect, and of a hand-written tool. The hints of a generated
// write row come from rowAnnotations, which reads the row's own flags. Every pointer is set, because the SDK defaults a
// nil DestructiveHint to true, and a read tool must not be announced as a writer. The hints are advice from the server:
// the control is the use case, not the annotation.
func annotationsOf(e contract.Effect, opensWorld bool) *sdk.ToolAnnotations {
	world := opensWorld
	switch e { //nolint:exhaustive // the default gives every effect but a read the most cautious hints.
	case contract.EffectRead:
		return &sdk.ToolAnnotations{
			ReadOnlyHint:    true,
			IdempotentHint:  true,
			DestructiveHint: new(false),
			OpenWorldHint:   &world,
		}
	default:
		// Only the read effect is annotated here. Any other effect gets the most cautious hints, so an effect that is
		// not yet annotated is never announced as read-only.
		return &sdk.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: &world}
	}
}

// bind adds one hand-written tool built from a use case. The use case returns the answer, the resolved source ID for the
// log line ("" when none was resolved), and an error.
func bind[In, Out any](use func(context.Context, sources.Service, In) (Out, string, error)) binder {
	return func(server *sdk.Server, meta *sdk.Tool, c caller) {
		sdk.AddTool(server, meta, handler(c, meta.Name, use))
	}
}

// handler turns a use case into an SDK handler. It times the call, writes one log line, and returns a failure as an
// error whose text is the public text only. The SDK sends that text to the model as a tool error. A panic in the use
// case becomes the unexpected error, so no panic value reaches the model, the log, or the process exit.
func handler[In, Out any](clr caller, name string, use func(context.Context, sources.Service, In) (Out, string, error)) sdk.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
		start := clr.now()
		out, source, panicType, err := guarded(ctx, clr.svc, in, use)
		if panicType != "" {
			var zero Out
			clr.record(name, source, outcomeUnexpected, start, "panic_type", panicType)
			return nil, zero, errUnexpected
		}
		if err != nil {
			var zero Out
			class, public := publicError(err)
			clr.record(name, source, class, start)
			return nil, zero, public
		}
		clr.record(name, source, outcomeOK, start)
		return nil, out, nil
	}
}

// guarded runs one use case and recovers its panic. A recovered panic is reported by the type of its value only,
// because the value can carry anything, a key included. Its text is never kept.
//
//nolint:nonamedreturns // the deferred recover sets the results of a call that panicked.
func guarded[In, Out any](ctx context.Context, svc sources.Service, input In, use func(context.Context, sources.Service, In) (Out, string, error)) (out Out, source, panicType string, err error) {
	defer func() {
		if r := recover(); r != nil {
			var zero Out
			out, source, panicType, err = zero, "", fmt.Sprintf("%T", r), nil
		}
	}()
	out, source, err = use(ctx, svc, input)
	return out, source, "", err
}

// outcomeOK and outcomeUnexpected are the outcome classes of a successful call and of an error the adapter does not
// know, in the log line.
const (
	outcomeOK         = "ok"
	outcomeUnexpected = "unexpected"
	// outcomeBadArguments is the class of a call whose arguments are not an object, or name an input the tool lacks.
	outcomeBadArguments = "bad arguments"
)

// record writes the one log line of a tool call: the tool, the resolved source when there is one, the outcome class,
// the duration in milliseconds, and any extra pairs. It never holds an argument, a result, or a message from an
// upstream service.
func (c caller) record(name, source, outcome string, start time.Time, extra ...any) {
	attrs := []any{"tool", name}
	if source != "" {
		attrs = append(attrs, "source", source)
	}
	attrs = append(attrs, "outcome", outcome, "duration_ms", c.now().Sub(start).Milliseconds())
	attrs = append(attrs, extra...)
	c.log.Info("tool call", attrs...)
}

// --- list_sources ---------------------------------------------------------------

type listSourcesIn struct {
	Kind *string  `json:"kind,omitempty" jsonschema:"the source kind to keep, such as outline"`
	Tags []string `json:"tags,omitempty" jsonschema:"tags a source must all have to be listed"`
}

type listSourcesOut struct {
	Profile   string      `json:"profile"`
	Sources   []sourceOut `json:"sources"`
	Count     int         `json:"count"`
	Truncated bool        `json:"truncated"`
}

type sourceOut struct {
	ID   string   `json:"id"`
	Kind string   `json:"kind"`
	Tags []string `json:"tags"`
}

// tagsOrEmpty returns the tags of a source, or an empty list when it has none, so the answer shows [] and never null.
func tagsOrEmpty(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// bindListSources adds the list_sources tool to the server. It refuses a profile argument as an unknown input, like
// the generated tools refuse undeclared inputs: a run has one profile from its process, and no tool call selects
// another. The kind and tags inputs pass through to the use case.
func bindListSources(server *sdk.Server, meta *sdk.Tool, c caller) {
	inner := handler(c, meta.Name, listSources)
	sdk.AddTool(server, meta, func(ctx context.Context, req *sdk.CallToolRequest, input listSourcesIn) (*sdk.CallToolResult, listSourcesOut, error) {
		start := c.now()
		if _, err := checkListArgs(req); err != nil {
			c.record(meta.Name, "", outcomeBadArguments, start)
			return nil, listSourcesOut{}, err
		}
		return inner(ctx, req, input)
	})
}

// checkListArgs decodes the raw arguments of a list_sources call and refuses inputs the tool does not list, before
// anything is bound. A malformed object and an unlisted input are both bad arguments, like the generated tools report.
func checkListArgs(req *sdk.CallToolRequest) (map[string]any, error) {
	args, err := decodeArgs(req)
	if err != nil {
		return nil, errArgsNotObject
	}
	if err := refuseUnknownListArgs(args); err != nil {
		return nil, err
	}
	return args, nil
}

// refuseUnknownListArgs refuses a list_sources call that names an input the tool does not list, before anything is
// bound. The tool lists only kind and tags: a profile argument is an unknown argument, even though the SDK schema
// usually refuses it first.
func refuseUnknownListArgs(args map[string]any) error {
	for key := range args {
		if key != "kind" && key != "tags" {
			return errUnknownInput
		}
	}
	return nil
}

// listSources returns the catalog rows that match the filter, with the active profile. It reads the catalog only.
func listSources(_ context.Context, svc sources.Service, in listSourcesIn) (listSourcesOut, string, error) {
	filter, err := contract.NewSourceFilter(in.Kind, in.Tags...)
	if err != nil {
		return listSourcesOut{}, "", err
	}
	summaries := sources.ListSources(svc.Catalog, filter)
	rows := make([]sourceOut, 0, len(summaries))
	for _, r := range summaries {
		rows = append(rows, sourceOut{ID: r.ID, Kind: r.Kind, Tags: tagsOrEmpty(r.Tags)})
	}
	kept, truncated := fitPlainRows(rows, func(kept []sourceOut, tr bool) any {
		return listSourcesOut{Profile: svc.Profile, Sources: kept, Count: len(kept), Truncated: tr}
	})
	return listSourcesOut{Profile: svc.Profile, Sources: kept, Count: len(kept), Truncated: truncated}, "", nil
}

// errors the adapter adds to the public set. Their texts are fixed and carry no value.
var (
	errNegativeOffset = errors.New("offset must not be negative")
	errBadOffset      = errors.New("offset must be a whole number of bytes")
	errOffsetPastEnd  = errors.New("offset is past the end of the document")
	errUnexpected     = errors.New("unexpected error")
	errBadSource      = errors.New("the source must be text")
	errArgsNotObject  = errors.New("arguments must be a JSON object")
	errListedTwice    = errors.New("is listed twice")
)

// missingKeyText replaces the variable name of a missing key. The name of a credential is never shown to a model.
const missingKeyText = "the API key for this source is not set"

// invalidIdentityText replaces the variable name of a malformed e-mail address, for the same reason as missingKeyText.
const invalidIdentityText = "the e-mail address for this source is not valid"

// publicTextError is an error whose text is a fixed text the model may see. The adapter builds it from a typed error of the
// use case, with the parts that are safe to show.
type publicTextError string

// Error returns the text.
func (p publicTextError) Error() string { return string(p) }

// publicError maps a use-case error onto one fixed outcome class for the log line and the error the model may see.
// Only fixed texts and the names of the source IDs the catalog validated reach the model. A value that comes from
// the upstream service never does.
func publicError(err error) (string, error) {
	if class, public, ok := sourcePublicError(err); ok {
		return class, public
	}
	return fixedPublicError(err)
}

// sourcePublicError maps the typed errors about a source, its key, its identity, and its operations. ok is false for any
// other error.
func sourcePublicError(err error) (string, publicTextError, bool) {
	if _, ok := errors.AsType[contract.MissingKeyError](err); ok {
		return "missing key", publicTextError(missingKeyText), true
	}
	if _, ok := errors.AsType[contract.InvalidIdentityError](err); ok {
		// The variable name is never shown to a model, as for a missing key.
		return "invalid identity", publicTextError(invalidIdentityText), true
	}
	if unknown, ok := errors.AsType[contract.UnknownSourceError](err); ok {
		return "unknown source", publicTextError(fmt.Sprintf("unknown source %q", unknown.ID)), true
	}
	if ambiguous, ok := errors.AsType[contract.AmbiguousSourceError](err); ok {
		text := fmt.Sprintf("more than one %s source exists (%s); pass the source argument",
			ambiguous.Kind, strings.Join(ambiguous.IDs, ", "))
		return "ambiguous source", publicTextError(text), true
	}
	if unavailable, ok := errors.AsType[contract.OperationUnavailableError](err); ok {
		return "operation unavailable", publicTextError(unavailable.Error()), true
	}
	if noSource, ok := errors.AsType[contract.NoSourceOfKindError](err); ok {
		return "no source of kind", publicTextError(noSource.Error()), true
	}
	return "", "", false
}

// fixedPublicError maps the sentinels with a fixed text: the raw no-source sentinel, the offset errors of the adapter,
// a kind-named error whose kind has a public text, and the public sentinels of the domain. Any other error is the
// unexpected error.
func fixedPublicError(err error) (string, error) {
	if errors.Is(err, contract.ErrNoSourceOfKind) {
		// A raw sentinel names no kind, so it gets the default kind's text.
		return "no source of kind", publicTextError("no outline source is configured")
	}
	for _, typed := range []error{errNegativeOffset, errBadOffset, errOffsetPastEnd} {
		if errors.Is(err, typed) {
			return typed.Error(), typed
		}
	}
	if kindErr, ok := errors.AsType[contract.KindError](err); ok {
		if text, ok := kindErr.PublicText(); ok {
			return text, publicTextError(text)
		}
	}
	for _, typed := range contract.PublicErrors() {
		if errors.Is(err, typed) {
			return typed.Error(), typed
		}
	}
	return outcomeUnexpected, errUnexpected
}
