package unit_test

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// This file holds the doubles that the unit bindings share. It has no scenario of its own. Each double answers from memory,
// so no test reads a disk, a variable, a clock, or a process.

// sameByName reports whether two descriptions name the same file. An in-memory folder holds one entry per name, so the name
// is enough to tell that the file was not swapped while it was opened.
func sameByName(a, b fs.FileInfo) bool { return a.Name() == b.Name() }

// lookup returns a getenv over the given variables. A variable that is not in the map reads as "", as an unset process
// variable does.
func lookup(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// countingLookup returns a getenv over vars that also counts each read into reads.
func countingLookup(vars map[string]string, reads *[]string) func(string) string {
	return func(name string) string {
		*reads = append(*reads, name)
		return vars[name]
	}
}

// fileSet returns an in-memory folder holding one regular file for each entry of files.
func fileSet(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, content := range files {
		out[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return out
}

// credentialFor returns the credential variable of the source with the ID given. Each source has its own variable, because
// the catalog lets one credential serve one host only, and each test source sits on its own host.
func credentialFor(id string) string {
	return "EXAMPLE_" + strings.ToUpper(strings.ReplaceAll(id, "-", "_")) + "_API_KEY"
}

// outlineSource returns an outline source with the ID and tags given.
func outlineSource(id string, tags ...string) (contract.Source, error) {
	return source(id, contract.KindOutline, credentialFor(id), tags...)
}

// kiwiSource returns a Kiwi source with the ID and tags given.
func kiwiSource(id string, tags ...string) (contract.Source, error) {
	return source(id, contract.KindKiwi, credentialFor(id), tags...)
}

// source builds one source of the kind, on the example host of its ID.
func source(ident string, kind contract.SourceKind, credential string, tags ...string) (contract.Source, error) {
	sid, err := contract.NewSourceID(ident)
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewSourceID(%q): %w", ident, err)
	}
	endpoint, err := contract.NewEndpoint("https://" + ident + ".example.test")
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewEndpoint: %w", err)
	}
	ref, err := contract.NewCredentialRef(credential)
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewCredentialRef: %w", err)
	}
	set, err := contract.NewTagSet(tags...)
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewTagSet: %w", err)
	}
	return contract.NewSource(sid, kind, set, endpoint, ref), nil
}

// objectReply returns one object reply that holds every field the operation's row declares, each with the value given.
func objectReply(op contract.OperationID, value any) (contract.Record, error) {
	row, ok := operations.BuiltinCatalog().Lookup(op)
	if !ok {
		return contract.Record{}, fmt.Errorf("the built-in catalog has no operation %q", op)
	}
	fields := make([]contract.Field, 0, len(row.Fields))
	for _, name := range row.Fields {
		fields = append(fields, contract.Field{Name: name, Value: value})
	}
	return contract.NewRecord(fields...), nil
}

// listReply returns one list reply of count items, each holding every field the operation's row declares.
func listReply(op contract.OperationID, count int) (contract.Record, error) {
	items := make([]contract.Record, 0, count)
	for range count {
		item, err := objectReply(op, "value")
		if err != nil {
			return contract.Record{}, err
		}
		items = append(items, item)
	}
	return contract.NewList(items), nil
}

// wiki is a source gateway that counts each call in asked, under its own ID. Each function it is given answers the calls of
// its kind. A nil function means the gateway was not given that answer, which fails the scenario that reached it.
type wiki struct {
	id    string
	asked *[]string
	read  func(contract.OperationID, contract.Args) (contract.Record, error)
	write func(contract.OperationID, contract.Args) (contract.Record, error)
	fetch func(contract.DocumentID) (contract.SourceDocument, error)
}

func (w *wiki) ask() { *w.asked = append(*w.asked, w.id) }

// ListCollections returns no collections, and counts the call.
func (w *wiki) ListCollections(context.Context) ([]contract.Collection, error) {
	w.ask()
	return nil, nil
}

// CollectionTree returns no nodes, and counts the call.
func (w *wiki) CollectionTree(context.Context, contract.CollectionID) ([]contract.TreeNode, error) {
	w.ask()
	return nil, nil
}

// Document answers with the fetch function, and counts the call.
func (w *wiki) Document(_ context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	w.ask()
	return w.fetch(id)
}

// Read answers with the read function, and counts the call.
func (w *wiki) Read(_ context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	w.ask()
	return w.read(op, args)
}

// Write answers with the write function, and counts the call.
func (w *wiki) Write(_ context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	w.ask()
	return w.write(op, args)
}

// plainGateway serves only the three document calls, so it has no reader and no writer.
type plainGateway struct{ w *wiki }

// ListCollections forwards to the wiki.
func (p plainGateway) ListCollections(ctx context.Context) ([]contract.Collection, error) {
	return p.w.ListCollections(ctx)
}

// CollectionTree forwards to the wiki.
func (p plainGateway) CollectionTree(ctx context.Context, id contract.CollectionID) ([]contract.TreeNode, error) {
	return p.w.CollectionTree(ctx, id)
}

// Document forwards to the wiki.
func (p plainGateway) Document(ctx context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	return p.w.Document(ctx, id)
}

// sinkRecorder is an export sink that keeps each file it is given. A non-nil fail makes every write return that error.
type sinkRecorder struct {
	written map[string][]byte
	fail    error
}

var _ ports.ExportSink = (*sinkRecorder)(nil)

// Write keeps the bytes under the name, or returns the failure the sink was given.
func (s *sinkRecorder) Write(_ context.Context, name string, data []byte) (string, error) {
	if s.fail != nil {
		return "", s.fail
	}
	if s.written == nil {
		s.written = map[string][]byte{}
	}
	s.written[name] = data
	return "/exports/" + name, nil
}

// builderFor returns a registry builder that hands out the gateway for every source of its kind.
func builderFor(gw ports.SourceGateway) func(contract.Source) (ports.SourceGateway, error) {
	return func(contract.Source) (ports.SourceGateway, error) { return gw, nil }
}
