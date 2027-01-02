//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/registry"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// sourcesCase is the export that a scenario prepared, and what it gave back.
type sourcesCase struct {
	service sources.Service
	// dir is the folder the sink writes into.
	dir      string
	location string
}

// serveDocument makes the service over the one outline source of the ID, whose gateway answers one document.
func (w *world) serveDocument(id string, gateway docsGateway) error {
	source, err := outlineSource(id)
	if err != nil {
		return err
	}
	catalog, err := contract.NewCatalog([]contract.Source{source})
	if err != nil {
		return fmt.Errorf("NewCatalog: %w", err)
	}
	w.sources.service = sources.Service{
		Catalog: catalog,
		Gateways: registry.New(map[contract.SourceKind]registry.Builder{
			contract.KindOutline: func(contract.Source) (ports.SourceGateway, error) { return gateway, nil },
		}),
	}
	return nil
}

func (w *world) registerSourceSteps(bind *bddsuite.Binder) {
	bind.Given(`^the outline source "([^"]*)" with the document "([^"]*)" titled "([^"]*)" and the body "([^"]*)"$`,
		func(id, document, title, body string) error {
			w.sources.dir = w.tempDir()
			return w.serveDocument(id, docsGateway{document: document, title: title, markdown: body})
		})
	bind.Given(`^the outline source "([^"]*)" with the document "([^"]*)" and a sink that cannot write$`, w.cannotWrite)
	bind.When(`^the caller exports the document "([^"]*)"$`, func(ctx context.Context, document string) {
		w.sources.location, w.err = sources.ExportDocument(ctx, w.sources.service, realSink(w.sources.dir),
			contract.KindOutline, nil, document)
	})
	bind.Then(`^the file "([^"]*)" holds the body "([^"]*)"$`, func(name, body string) error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if want := filepath.Join(w.sources.dir, name); w.sources.location != want {
			return fmt.Errorf("location = %q, want %q", w.sources.location, want)
		}
		return fileHolds(filepath.Join(w.sources.dir, name), body)
	})
}

// cannotWrite prepares an export whose folder cannot be created, so the sink's folder step fails on the real disk.
func (w *world) cannotWrite(sourceID, document string) error {
	blocker, err := w.blockingFile()
	if err != nil {
		return err
	}
	w.sources.dir = filepath.Join(blocker, "exports")
	w.judge = exportWriteFailure
	return w.serveDocument(sourceID, docsGateway{document: document, title: "Notes", markdown: "# Notes"})
}

// exportWriteFailure reports whether err is the export write error, whose text starts with message.
func exportWriteFailure(err error, message string) error {
	if !errors.Is(err, contract.ErrExportWriteFailed) {
		return fmt.Errorf("error = %w, want the export write error", err)
	}
	if !strings.HasPrefix(err.Error(), message) {
		return fmt.Errorf("error text = %q, want it to start with %q", err.Error(), message)
	}
	return nil
}
