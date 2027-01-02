package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/sourcecontract"
)

// memSink is an in-memory ports.ExportSink. It keeps the file names and bodies a test exports, and can fail every write.
type memSink struct {
	dir    string
	names  []string
	bodies map[string][]byte
	err    error
}

func newMemSink() *memSink {
	return &memSink{bodies: map[string][]byte{}}
}

func (s *memSink) Write(_ context.Context, name string, data []byte) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	s.names = append(s.names, name)
	s.bodies[name] = data
	return s.dir + "/" + name, nil
}

// countingGateway counts the calls made through it, so a test can prove a refused request never reached the source.
type countingGateway struct {
	inner sourcecontract.Gateway
	calls int
}

func (g *countingGateway) ListCollections(ctx context.Context) ([]contract.Collection, error) {
	g.calls++
	return g.inner.ListCollections(ctx)
}

func (g *countingGateway) CollectionTree(ctx context.Context, id contract.CollectionID) ([]contract.TreeNode, error) {
	g.calls++
	return g.inner.CollectionTree(ctx, id)
}

func (g *countingGateway) Document(ctx context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	g.calls++
	return g.inner.Document(ctx, id)
}

func (g *countingGateway) Read(ctx context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	g.calls++
	return g.inner.Read(ctx, op, args)
}

// failingGateway answers every call with one fixed error.
type failingGateway struct {
	err error
}

func (g failingGateway) ListCollections(context.Context) ([]contract.Collection, error) {
	return nil, g.err
}

func (g failingGateway) CollectionTree(context.Context, contract.CollectionID) ([]contract.TreeNode, error) {
	return nil, g.err
}

func (g failingGateway) Document(context.Context, contract.DocumentID) (contract.SourceDocument, error) {
	return contract.SourceDocument{}, g.err
}

func (g failingGateway) Read(context.Context, contract.OperationID, contract.Args) (contract.Record, error) {
	return contract.Record{}, g.err
}

// outlineSetup is the wiring a test gives the CLI in place of the composition root's.
type outlineSetup struct {
	service  sources.Service
	sink     *memSink
	files    ports.AttachmentFiles
	setupErr error
	serve    ServeFunc
	// ctx is the parent context of serve and mcp. A test ends a serve command as a signal would, by cancelling it with
	// SignalCause. Nil means Background.
	ctx context.Context //nolint:containedctx // the context of the one fake run this struct describes.
	// notify and stop are the signal source of serve and mcp. Nil means the hermetic noSignals and noStop, which register
	// nothing, so a unit test never touches the process's own signal handling. An integration test that sends a real
	// signal sets both to os/signal.
	notify func(chan<- os.Signal, ...os.Signal)
	stop   func(chan<- os.Signal)
}

// wikiWith returns a setup whose Outline gateway serves dataset and whose export sink is empty.
func wikiWith(dataset sourcecontract.Dataset) (outlineSetup, *countingGateway) {
	gw := &countingGateway{inner: sourcecontract.NewFake(sourcecontract.Wiring{Dataset: dataset, Fault: sourcecontract.FaultNone})}
	return outlineSetup{
		service: oneOutlineService(gw),
		sink:    newMemSink(),
	}, gw
}

// runRetriever runs argv through Run against setup, and returns the exit code and the two output streams.
func runRetriever(t *testing.T, argv []string, setup outlineSetup) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	deps := Deps{
		Ports:           ports.Ports{FS: stubFS{}},
		Stdout:          &stdout,
		Stderr:          &stderr,
		Getenv:          func(string) string { return "" },
		Now:             func() time.Time { return fixedNow },
		Notify:          noSignals,
		Stop:            noStop,
		Service:         setup.service,
		Serve:           setup.serve,
		SetupErr:        setup.setupErr,
		Context:         setup.ctx,
		AttachmentFiles: setup.files,
	}
	if setup.notify != nil {
		deps.Notify, deps.Stop = setup.notify, setup.stop
	}
	if setup.sink != nil {
		deps.Sink = func(dir string) ports.ExportSink {
			setup.sink.dir = dir
			return setup.sink
		}
	}
	code := Run(argv, deps)
	return code, stdout.String(), stderr.String()
}

// indentOf returns the leading spaces of the first output line that contains text, or -1 when no line does.
func indentOf(out, text string) int {
	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, text) {
			return len(line) - len(strings.TrimLeft(line, " "))
		}
	}
	return -1
}

// treeDataset is one collection with a three-level tree: Getting Started, Setup under it, Install under Setup.
//
//nolint:gochecknoglobals // a read-only fixture table the tests share; nothing assigns it after package load.
var treeDataset = sourcecontract.Dataset{
	Collections: []sourcecontract.Collection{{ID: "col-1", Name: "Engineering"}, {ID: "col-empty", Name: "Empty"}},
	Documents: []sourcecontract.Document{
		{ID: "doc-1", CollectionID: "col-1", Title: "Getting Started", URL: "/doc/getting-started", Markdown: "# Getting Started\n\nWelcome to the wiki.\n", ParentID: ""},
		{ID: "doc-2", CollectionID: "col-1", ParentID: "doc-1", Title: "Setup", URL: "/doc/setup", Markdown: "# Setup\n"},
		{ID: "doc-3", CollectionID: "col-1", ParentID: "doc-2", Title: "Install", URL: "/doc/install", Markdown: "# Install\n"},
	},
}
