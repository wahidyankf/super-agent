package unit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/registry"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// sourcesCase is the call that a scenario prepared, and what it gave back.
type sourcesCase struct {
	service sources.Service
	// asked holds the ID of each gateway that answered a call.
	asked []string

	// The call as prepared.
	operation contract.OperationID
	source    *string
	arguments map[string]any

	// The export as prepared: the sink, and how many fetches its refusal allows.
	sink    *sinkRecorder
	fetches int

	// What the When got back.
	reply    contract.Record
	location string
	listed   []contract.SourceSummary
}

// outlineService makes the service over the catalog of the sources given, whose outline gateway is gateway for every
// source.
func (w *world) outlineService(gateway ports.SourceGateway, list ...contract.Source) error {
	catalog, err := contract.NewCatalog(list)
	if err != nil {
		return fmt.Errorf("NewCatalog: %w", err)
	}
	w.sources.service = sources.Service{
		Catalog: catalog,
		Gateways: registry.New(map[contract.SourceKind]registry.Builder{
			contract.KindOutline: builderFor(gateway),
		}),
	}
	return nil
}

// counting returns a gateway that counts each call it answers under the ID.
func (w *world) counting(id string) *wiki { return &wiki{id: id, asked: &w.sources.asked} }

// serveOne makes the service over the one outline source of the ID, whose gateway is gateway.
func (w *world) serveOne(id string, gateway ports.SourceGateway) error {
	source, err := outlineSource(id)
	if err != nil {
		return err
	}
	return w.outlineService(gateway, source)
}

// outlineSources returns one outline source for each ID.
func outlineSources(ids ...string) ([]contract.Source, error) {
	list := make([]contract.Source, 0, len(ids))
	for _, id := range ids {
		source, err := outlineSource(id)
		if err != nil {
			return nil, err
		}
		list = append(list, source)
	}
	return list, nil
}

// createArgs returns the arguments of a valid outline document create.
func createArgs() map[string]any {
	return map[string]any{
		"title":        "Notes",
		"collectionId": "550e8400-e29b-41d4-a716-446655440000",
		"text":         "Body",
	}
}

// prepareRead keeps the arguments of a read of the document.
func (w *world) prepareRead(document string) {
	w.sources.operation = contract.OpDocumentsGet
	w.sources.arguments = map[string]any{"documentId": document}
}

func (w *world) registerSourceSteps(bind *bddsuite.Binder) {
	w.registerReadGivens(bind)
	w.registerSelectionGivens(bind)
	w.registerWriteGivens(bind)
	w.registerExportGivens(bind)
	w.registerListGivens(bind)
	w.registerSourceWhens(bind)
	w.registerReadThens(bind)
	w.registerExportThens(bind)
	w.registerListThens(bind)
}

func (w *world) registerReadGivens(bind *bddsuite.Binder) {
	bind.Given(`^the read of "outline documents get" with the arguments "bogus set to "([^"]*)""$`,
		func(value string) error { return w.readWith(map[string]any{"bogus": value}) })
	bind.Given(`^the read of "outline documents get" with the arguments "no document"$`, func() error {
		return w.readWith(map[string]any{})
	})
	bind.Given(`^the read of "outline documents get" with the arguments "document "([^"]*)""$`,
		func(document string) error { return w.readWith(map[string]any{"documentId": document}) })
	bind.Given(`^the read of "outline documents get" with the document "([^"]*)" and the source "([^"]*)"$`,
		func(document, named string) error {
			w.prepareRead(document)
			w.sources.source = new(named)
			return w.serveOne("docs", w.counting("docs"))
		})
	bind.Given(`^the outline source "([^"]*)" whose reply to the read does not have the shape of its operation$`,
		func(sourceID string) error {
			w.prepareRead("doc-1")
			gateway := w.counting(sourceID)
			gateway.read = func(contract.OperationID, contract.Args) (contract.Record, error) {
				return contract.NewRecord(contract.Field{Name: "unrelated", Value: "x"}), nil
			}
			return w.serveOne(sourceID, gateway)
		})
	bind.Given(`^a composed catalog with one row for the kind kiwi and the source "([^"]*)"$`, w.composedCatalog)
	bind.Given(`^the operation "([^"]*)" and the source "([^"]*)"$`, func(operation, id string) error {
		w.sources.operation = contract.OperationID(operation)
		w.sources.source = new(id)
		return w.serveOne(id, w.counting(id))
	})
}

func (w *world) registerSelectionGivens(bind *bddsuite.Binder) {
	bind.Given(`^the outline sources "([^"]*)" and "([^"]*)" and the read of "outline documents get" with the `+
		`document "([^"]*)" and the source "([^"]*)"$`, w.twoSourcesOneNamed)
	bind.Given(`^the sources "([^"]*)" of the kind outline and the read of "outline collections list" with no source$`,
		w.listCollectionsOver)
	bind.Given(`^the outline source "([^"]*)" and the kiwi source "([^"]*)" and the read of "outline documents get" `+
		`with the source "([^"]*)"$`, func(outline, kiwi, named string) error {
		w.prepareRead("doc-1")
		w.sources.source = new(named)
		first, err := outlineSource(outline)
		if err != nil {
			return err
		}
		second, err := kiwiSource(kiwi)
		if err != nil {
			return err
		}
		return w.outlineService(w.counting(outline), first, second)
	})
}

func (w *world) registerWriteGivens(bind *bddsuite.Binder) {
	bind.Given(`^the read operation "outline documents get" and the source "([^"]*)"$`, func(id string) error {
		w.prepareRead("doc-1")
		w.sources.source = new(id)
		return w.serveOne(id, w.counting(id))
	})
	bind.Given(`^the write of "outline documents create" with the title "([^"]*)", the collection "([^"]*)", `+
		`and the text "([^"]*)" and no source$`, func(title, collection, text string) error {
		w.sources.operation = contract.OpDocumentsCreate
		w.sources.arguments = map[string]any{"title": title, "collectionId": collection, "text": text}
		return w.serveOne("docs", w.counting("docs"))
	})
	bind.Given(`^the outline source "([^"]*)" whose reply to the write does not have the shape of its operation$`,
		func(id string) error {
			return w.writerAnswers(id, func(contract.OperationID, contract.Args) (contract.Record, error) {
				return contract.NewRecord(contract.Field{Name: "unrelated", Value: "x"}), nil
			})
		})
	bind.Given(`^the outline source "([^"]*)" whose writer answers the write with the document "([^"]*)"$`,
		func(id, document string) error {
			return w.writerAnswers(id, func(op contract.OperationID, _ contract.Args) (contract.Record, error) {
				return objectReply(op, document)
			})
		})
}

func (w *world) registerExportGivens(bind *bddsuite.Binder) {
	bind.Given(`^the outline source "([^"]*)" with the document "([^"]*)" titled "([^"]*)" and the body "([^"]*)"$`,
		func(id, document, title, body string) error {
			return w.exports(id, func(asked contract.DocumentID) (contract.SourceDocument, error) {
				if asked.String() != document {
					return contract.SourceDocument{}, contract.ErrNotFound
				}
				return contract.SourceDocument{ID: document, Title: title, Markdown: body, URL: "", CollectionID: ""}, nil
			})
		})
	bind.Given(`^the outline source "([^"]*)"$`, func(id string) error {
		// The export of this source is refused before any fetch, so the fetch function answers nothing useful.
		return w.exports(id, func(asked contract.DocumentID) (contract.SourceDocument, error) {
			return contract.SourceDocument{ID: asked.String(), Title: "", Markdown: "", URL: "", CollectionID: ""}, nil
		})
	})
	bind.Given(`^the outline source "([^"]*)" whose fetch of the document "([^"]*)" fails with "not found"$`,
		func(id, document string) error {
			w.sources.fetches = 1
			return w.exports(id, func(asked contract.DocumentID) (contract.SourceDocument, error) {
				if asked.String() != document {
					return contract.SourceDocument{}, fmt.Errorf("the fetch asked for %s, want %s", asked, document)
				}
				return contract.SourceDocument{}, contract.ErrNotFound
			})
		})
	bind.Given(`^the outline source "([^"]*)" with the document "([^"]*)" and a sink that cannot write$`, w.cannotWrite)
}

func (w *world) registerListGivens(bind *bddsuite.Binder) {
	bind.Given(`^the sources "([^"]*)" \(outline, tags "([^"]*)"\) and "([^"]*)" \(kiwi, tags "([^"]*)"\)$`,
		func(first, firstTag, second, secondTag string) error {
			outline, err := outlineSource(first, firstTag)
			if err != nil {
				return err
			}
			kiwi, err := kiwiSource(second, secondTag)
			if err != nil {
				return err
			}
			return w.outlineService(w.counting(first), outline, kiwi)
		})
	bind.Given(`^the sources "([^"]*)" \(outline, tags "([^"]*)" and "([^"]*)"\), "([^"]*)" \(outline, tag "([^"]*)"\), `+
		`and "([^"]*)" \(kiwi, tags "([^"]*)" and "([^"]*)"\)$`, w.threeTaggedSources)
}

func (w *world) registerSourceWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller runs the read$`, w.read)
	bind.When(`^the caller runs the composed operation through the source "([^"]*)"$`,
		func(ctx context.Context, id string) {
			w.sources.source = new(id)
			w.read(ctx)
		})
	bind.When(`^the caller runs the write$`, w.write)
	bind.When(`^the caller runs the write with the source "([^"]*)"$`, func(ctx context.Context, id string) {
		w.sources.source = new(id)
		w.write(ctx)
	})
	bind.When(`^the caller exports the document "([^"]*)"$`, func(ctx context.Context, document string) {
		w.sources.location, w.err = sources.ExportDocument(ctx, w.sources.service, w.sources.sink, contract.KindOutline,
			nil, document)
	})
	bind.When(`^the caller lists the sources with no filter$`, func() {
		w.sources.listed = sources.ListSources(w.sources.service.Catalog, contract.SourceFilter{})
	})
	bind.When(`^the caller lists the sources with the kind "([^"]*)" and the tags "([^"]*)"$`, w.listFiltered)
}

func (w *world) registerReadThens(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "([^"]*)" and no source is asked$`, w.refusesBeforeAsking)
	bind.Then(`^the call returns the error "([^"]*)" and no reader is asked$`, w.refusesBeforeAsking)
	bind.Then(`^the result is "the error "([^"]*)""$`, w.refusesBeforeAsking)
	bind.Then(`^the result is "the source "([^"]*)" is asked"$`, w.onlyAsked)
	bind.Then(`^only the source "([^"]*)" is asked and the document is returned$`, func(id string) error {
		if err := w.onlyAsked(id); err != nil {
			return err
		}
		return w.replyIs("doc-1")
	})
	bind.Then(`^the call returns the error "([^"]*)" and no result$`, func(message string) error {
		if w.sources.reply.Str("id") != "" || len(w.sources.reply.Fields()) != 0 {
			return fmt.Errorf("result = %+v, want no result", w.sources.reply)
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the result is the reply of the writer$`, func() error { return w.replyIs("doc-1") })
	bind.Then(`^the reader of the kind kiwi answers the operation$`, func() error {
		if err := w.replyIs("1"); err != nil {
			return err
		}
		if len(w.sources.asked) != 1 {
			return fmt.Errorf("asked %v, want the kiwi reader to answer once", w.sources.asked)
		}
		return nil
	})
}

func (w *world) registerExportThens(bind *bddsuite.Binder) {
	bind.Then(`^the file "([^"]*)" holds the body "([^"]*)"$`, func(name, body string) error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if got := string(w.sources.sink.written[name]); got != body {
			return fmt.Errorf("file %s holds %q, want %q", name, got, body)
		}
		if w.sources.location != "/exports/"+name {
			return fmt.Errorf("location = %q, want the sink's location", w.sources.location)
		}
		return nil
	})
	bind.Then(`^the call returns the error "([^"]*)" and no file is written$`, func(message string) error {
		if len(w.sources.sink.written) != 0 || len(w.sources.asked) != w.sources.fetches {
			return fmt.Errorf("written %d files and asked %v, want no file and %d fetches",
				len(w.sources.sink.written), w.sources.asked, w.sources.fetches)
		}
		return exactly(w.err, message)
	})
}

func (w *world) registerListThens(bind *bddsuite.Binder) {
	bind.Then(`^the list holds "([^"]*)" with the kind "([^"]*)" and the tag "([^"]*)", and "([^"]*)" with the `+
		`kind "([^"]*)" and the tag "([^"]*)", and no endpoint or credential name$`,
		func(first, firstKind, firstTag, second, secondKind, secondTag string) error {
			want := []contract.SourceSummary{
				{ID: first, Kind: firstKind, Tags: []string{firstTag}},
				{ID: second, Kind: secondKind, Tags: []string{secondTag}},
			}
			return w.listHolds(want)
		})
	bind.Then(`^the sources listed are "([^"]*)"$`, func(listed string) error {
		ids := make([]string, 0, len(w.sources.listed))
		for _, summary := range w.sources.listed {
			ids = append(ids, summary.ID)
		}
		if got := strings.Join(ids, ", "); got != listed {
			return fmt.Errorf("listed = %q, want %q", got, listed)
		}
		return nil
	})
}

func (w *world) readWith(arguments map[string]any) error {
	w.sources.operation = contract.OpDocumentsGet
	w.sources.arguments = arguments
	return w.serveOne("docs", w.counting("docs"))
}

func (w *world) twoSourcesOneNamed(first, second, document, named string) error {
	w.prepareRead(document)
	w.sources.source = new(named)
	list, err := outlineSources(first, second)
	if err != nil {
		return err
	}
	catalog, err := contract.NewCatalog(list)
	if err != nil {
		return fmt.Errorf("NewCatalog: %w", err)
	}
	w.sources.service = sources.Service{
		Catalog: catalog,
		Gateways: registry.New(map[contract.SourceKind]registry.Builder{
			contract.KindOutline: func(source contract.Source) (ports.SourceGateway, error) {
				gateway := w.counting(source.ID().String())
				if gateway.id == named {
					gateway.read = func(op contract.OperationID, _ contract.Args) (contract.Record, error) {
						return objectReply(op, document)
					}
				}
				return gateway, nil
			},
		}),
	}
	return nil
}

// listCollectionsOver prepares the read of the collection list over the outline sources that ids names, which commas
// separate. The word none leaves a catalog with no outline source.
func (w *world) listCollectionsOver(ids string) error {
	w.sources.operation = contract.OpCollectionsList
	gateway := w.counting("docs")
	gateway.read = func(op contract.OperationID, _ contract.Args) (contract.Record, error) { return listReply(op, 1) }
	if ids == "none" {
		other, err := kiwiSource("tests")
		if err != nil {
			return err
		}
		return w.outlineService(gateway, other)
	}
	list, err := outlineSources(strings.Split(ids, ", ")...)
	if err != nil {
		return err
	}
	return w.outlineService(gateway, list...)
}

func (w *world) composedCatalog(sourceID string) error {
	composed, err := operations.NewCatalog(contract.BuiltinKinds(), []operations.Row{{
		ID:     contract.OpKiwiProductsList,
		CLI:    "kiwi products list",
		Effect: contract.EffectRead,
		Fields: []string{"id"},
	}})
	if err != nil {
		return fmt.Errorf("NewCatalog: %w", err)
	}
	source, err := kiwiSource(sourceID)
	if err != nil {
		return err
	}
	catalog, err := contract.NewCatalog([]contract.Source{source})
	if err != nil {
		return fmt.Errorf("NewCatalog: %w", err)
	}
	reader := w.counting(sourceID)
	reader.read = func(contract.OperationID, contract.Args) (contract.Record, error) {
		return contract.NewRecord(contract.Field{Name: "id", Value: "1"}), nil
	}
	w.sources.operation = contract.OpKiwiProductsList
	w.sources.service = sources.Service{
		Catalog: catalog,
		Gateways: registry.New(map[contract.SourceKind]registry.Builder{
			contract.KindKiwi: builderFor(reader),
		}),
		Operations: &composed,
	}
	return nil
}

func (w *world) writerAnswers(id string, write func(contract.OperationID, contract.Args) (contract.Record, error)) error {
	w.sources.operation = contract.OpDocumentsCreate
	w.sources.arguments = createArgs()
	gateway := w.counting(id)
	gateway.write = write
	return w.serveOne(id, gateway)
}

// exports prepares the export of a document of the source, into a sink that keeps what it is given.
func (w *world) exports(id string, fetch func(contract.DocumentID) (contract.SourceDocument, error)) error {
	w.sources.sink = &sinkRecorder{}
	gateway := w.counting(id)
	gateway.fetch = fetch
	return w.serveOne(id, gateway)
}

func (w *world) cannotWrite(id, document string) error {
	if err := w.exports(id, func(asked contract.DocumentID) (contract.SourceDocument, error) {
		if asked.String() != document {
			return contract.SourceDocument{}, contract.ErrNotFound
		}
		return contract.SourceDocument{ID: document, Title: "", Markdown: "# Notes", URL: "", CollectionID: ""}, nil
	}); err != nil {
		return err
	}
	w.sources.sink.fail = errors.New("disk is full")
	w.judge = exportWriteFailure
	return nil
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

func (w *world) threeTaggedSources(first, firstTag, otherTag, second, secondTag, third, thirdTag, lastTag string) error {
	one, err := outlineSource(first, firstTag, otherTag)
	if err != nil {
		return err
	}
	two, err := outlineSource(second, secondTag)
	if err != nil {
		return err
	}
	three, err := kiwiSource(third, thirdTag, lastTag)
	if err != nil {
		return err
	}
	return w.outlineService(w.counting(first), one, two, three)
}

func (w *world) read(ctx context.Context) {
	w.sources.reply, w.err = sources.Read(ctx, w.sources.service, w.sources.operation, w.sources.source,
		w.sources.arguments)
}

func (w *world) write(ctx context.Context) {
	w.sources.reply, w.err = sources.Write(ctx, w.sources.service, w.sources.operation, w.sources.source,
		w.sources.arguments)
}

func (w *world) listFiltered(kind, tags string) error {
	filter, err := contract.NewSourceFilter(new(kind), strings.Split(tags, ", ")...)
	if err != nil {
		return fmt.Errorf("NewSourceFilter: %w", err)
	}
	w.sources.listed = sources.ListSources(w.sources.service.Catalog, filter)
	return nil
}

func (w *world) refusesBeforeAsking(message string) error {
	if len(w.sources.asked) != 0 {
		return fmt.Errorf("source asked %v, want none", w.sources.asked)
	}
	return exactly(w.err, message)
}

// onlyAsked reports whether the call succeeded and the source of the ID alone answered it, once.
func (w *world) onlyAsked(id string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if !slices.Equal(w.sources.asked, []string{id}) {
		return fmt.Errorf("sources asked = %v, want only %s", w.sources.asked, id)
	}
	return nil
}

func (w *world) replyIs(id string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if got := w.sources.reply.Str("id"); got != id {
		return fmt.Errorf("reply id = %q, want %q", got, id)
	}
	return nil
}

// listHolds reports whether the list holds exactly the summaries of want, and no address or credential variable.
func (w *world) listHolds(want []contract.SourceSummary) error {
	same := func(a, b contract.SourceSummary) bool {
		return a.ID == b.ID && a.Kind == b.Kind && slices.Equal(a.Tags, b.Tags)
	}
	if !slices.EqualFunc(w.sources.listed, want, same) {
		return fmt.Errorf("list = %+v, want %+v", w.sources.listed, want)
	}
	encoded, err := json.Marshal(w.sources.listed)
	if err != nil {
		return fmt.Errorf("encode the list: %w", err)
	}
	for _, text := range []string{string(encoded), fmt.Sprintf("%#v", w.sources.listed)} {
		for _, hidden := range []string{"https://", "example.test", "_API_KEY"} {
			if strings.Contains(text, hidden) {
				return fmt.Errorf("the list %q holds %q", text, hidden)
			}
		}
	}
	return nil
}
