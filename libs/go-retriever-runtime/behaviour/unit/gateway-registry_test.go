package unit_test

import (
	"context"
	"errors"
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/registry"
)

// errBuild is the failure of a build that cannot make a gateway.
var errBuild = errors.New("the build failed")

// registryCase is the registry that a scenario prepared, and what each request of it gave back.
type registryCase struct {
	resolver *registry.Resolver
	builds   int
	// asked holds the ID of each gateway that answered a call.
	asked []string

	// The sources that the Given names, by ID.
	declared map[string]contract.Source
	// The gateway that the Given asked the registry to keep.
	kept ports.SourceGateway

	// The answers by source ID.
	gateways map[string]ports.SourceGateway
	failures map[string]error
	first    ports.SourceGateway
	reader   ports.SourceReader
	writer   ports.SourceWriter
}

// newRegistryCase returns a case with no registry and no answer.
func newRegistryCase() registryCase {
	return registryCase{
		declared: map[string]contract.Source{},
		gateways: map[string]ports.SourceGateway{},
		failures: map[string]error{},
	}
}

// outlineRegistry makes the registry with one builder, for the kind outline, that counts each build.
func (w *world) outlineRegistry(build registry.Builder) {
	w.registry.resolver = registry.New(map[contract.SourceKind]registry.Builder{
		contract.KindOutline: func(source contract.Source) (ports.SourceGateway, error) {
			w.registry.builds++
			return build(source)
		},
	})
}

// newWiki returns a fresh gateway of the source, which records each call it answers.
func (w *world) newWiki(source contract.Source) (ports.SourceGateway, error) {
	return &wiki{id: source.ID().String(), asked: &w.registry.asked}, nil
}

// declare adds one source of the constructor's kind for each ID that the Given names.
func (w *world) declare(build func(string, ...string) (contract.Source, error), ids ...string) error {
	for _, id := range ids {
		source, err := build(id)
		if err != nil {
			return err
		}
		w.registry.declared[id] = source
	}
	return nil
}

// registered returns the source that the Given declared under the ID.
func (w *world) registered(id string) (contract.Source, error) {
	source, known := w.registry.declared[id]
	if !known {
		return contract.Source{}, fmt.Errorf("the scenario declared no source %q", id)
	}
	return source, nil
}

func (w *world) registerRegistrySteps(bind *bddsuite.Binder) {
	w.registerRegistryGivens(bind)
	w.registerRegistryWhens(bind)
	w.registerRegistryThens(bind)
	w.registerRegistryRefusals(bind)
}

func (w *world) registerRegistryGivens(bind *bddsuite.Binder) {
	bind.Given(`^a registry with a builder for the kind outline and the source "([^"]*)"$`, func(id string) error {
		w.outlineRegistry(w.newWiki)
		return w.declare(outlineSource, id)
	})
	bind.Given(`^a registry with a builder for the kind outline and the sources "([^"]*)" and "([^"]*)"$`,
		func(first, second string) error {
			w.outlineRegistry(w.newWiki)
			return w.declare(outlineSource, first, second)
		})
	bind.Given(`^a registry with a builder for the kind outline only and the source "([^"]*)" of the kind kiwi$`,
		func(id string) error {
			w.outlineRegistry(w.newWiki)
			return w.declare(kiwiSource, id)
		})
	bind.Given(`^a registry with a builder that fails for "([^"]*)" and succeeds for "([^"]*)"$`, w.failsForOne)
	bind.Given(`^a registry whose gateway for "([^"]*)" cannot read operations$`, func(sourceID string) error {
		w.outlineRegistry(func(contract.Source) (ports.SourceGateway, error) {
			return plainGateway{w: &wiki{id: sourceID, asked: &w.registry.asked}}, nil
		})
		return w.declare(outlineSource, sourceID)
	})
	bind.Given(`^a registry whose gateway for "([^"]*)" writes operations$`, w.keepAWriter)
}

func (w *world) registerRegistryWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller asks the registry for the gateway of "([^"]*)" twice$`, func(id string) error {
		if err := w.askFor(id); err != nil {
			return err
		}
		w.registry.first = w.registry.gateways[id]
		return w.askFor(id)
	})
	bind.When(`^the caller asks the registry for the gateway of "([^"]*)" and of "([^"]*)"$`, w.askForBoth)
	bind.When(`^the caller asks the registry for the gateway of "([^"]*)" and then of "([^"]*)"$`, w.askForBoth)
	bind.When(`^the caller asks the registry for the gateway of "([^"]*)"$`, func(id string) error {
		if err := w.askFor(id); err != nil {
			return err
		}
		w.err = w.registry.failures[id]
		return nil
	})
	bind.When(`^the caller asks the registry for the reader of "([^"]*)"$`, func(id string) error {
		source, err := w.registered(id)
		if err != nil {
			return err
		}
		w.registry.reader, w.err = w.registry.resolver.Reader(source)
		return nil
	})
	bind.When(`^the caller asks the registry for the writer of "([^"]*)"$`, func(id string) error {
		source, err := w.registered(id)
		if err != nil {
			return err
		}
		w.registry.writer, w.err = w.registry.resolver.Writer(source)
		return nil
	})
}

func (w *world) registerRegistryThens(bind *bddsuite.Binder) {
	bind.Then(`^the builder runs once and both answers are the same gateway$`, w.buildsOnceAndKeeps)
	bind.Then(`^each source gets its own gateway$`, w.eachSourceHasItsOwnGateway)
	bind.Then(`^the request for "([^"]*)" returns the build error and the request for "([^"]*)" returns a gateway$`,
		func(failing, working string) error {
			if err := w.registry.failures[failing]; !errors.Is(err, errBuild) {
				return fmt.Errorf("request for %s error = %w, want the build error", failing, err)
			}
			if err := w.registry.failures[working]; err != nil || w.registry.gateways[working] == nil {
				return fmt.Errorf("request for %s = %v, %w; want a gateway", working, w.registry.gateways[working], err)
			}
			return nil
		})
	bind.Then(`^the writer is the gateway that the registry keeps for "([^"]*)"$`, w.writesThroughTheKeptGateway)
}

func (w *world) registerRegistryRefusals(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "([^"]*)" and no gateway$`, func(message string) error {
		for id, gateway := range w.registry.gateways {
			if gateway != nil {
				return fmt.Errorf("gateway of %s = %v, want none", id, gateway)
			}
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns the error "([^"]*)" and no reader$`, func(message string) error {
		if w.registry.reader != nil {
			return fmt.Errorf("reader = %v, want none", w.registry.reader)
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns the error "([^"]*)" and no writer$`, func(message string) error {
		if w.registry.writer != nil {
			return fmt.Errorf("writer = %v, want none", w.registry.writer)
		}
		return exactly(w.err, message)
	})
}

// keepAWriter makes a registry that already keeps the gateway of the source, which writes operations.
func (w *world) keepAWriter(sourceID string) error {
	w.outlineRegistry(w.newWiki)
	if err := w.declare(outlineSource, sourceID); err != nil {
		return err
	}
	source, err := w.registered(sourceID)
	if err != nil {
		return err
	}
	w.registry.kept, err = w.registry.resolver.For(source)
	if err != nil {
		return fmt.Errorf("keep the gateway of %s: %w", sourceID, err)
	}
	return nil
}

// failsForOne makes a registry whose builder fails for one source and succeeds for the other.
func (w *world) failsForOne(failing, working string) error {
	w.outlineRegistry(func(source contract.Source) (ports.SourceGateway, error) {
		if source.ID().String() == failing {
			return nil, errBuild
		}
		return w.newWiki(source)
	})
	return w.declare(outlineSource, failing, working)
}

func (w *world) writesThroughTheKeptGateway(sourceID string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	source, err := w.registered(sourceID)
	if err != nil {
		return err
	}
	kept, err := w.registry.resolver.For(source)
	if err != nil {
		return fmt.Errorf("the gateway of %s: %w", sourceID, err)
	}
	if w.registry.kept == nil || kept != w.registry.kept || any(w.registry.writer) != any(kept) {
		return errors.New("the writer is not the gateway that the registry keeps")
	}
	return nil
}

func (w *world) buildsOnceAndKeeps() error {
	if w.registry.builds != 1 {
		return fmt.Errorf("builder ran %d times, want once", w.registry.builds)
	}
	if w.registry.first == nil || len(w.registry.gateways) != 1 {
		return errors.New("the registry was not asked twice for one source")
	}
	for id, second := range w.registry.gateways {
		if err := w.registry.failures[id]; err != nil {
			return fmt.Errorf("request error = %w, want none", err)
		}
		if w.registry.first != second {
			return errors.New("the two answers are different gateways")
		}
	}
	return nil
}

// askFor asks the registry for the gateway of the source, and keeps the answer under its ID.
func (w *world) askFor(id string) error {
	source, err := w.registered(id)
	if err != nil {
		return err
	}
	w.registry.gateways[id], w.registry.failures[id] = w.registry.resolver.For(source)
	return nil
}

func (w *world) askForBoth(first, second string) error {
	if err := w.askFor(first); err != nil {
		return err
	}
	return w.askFor(second)
}

func (w *world) eachSourceHasItsOwnGateway(ctx context.Context) error {
	if err := errors.Join(w.registry.failures["docs"], w.registry.failures["wiki"]); err != nil {
		return fmt.Errorf("request error = %w, want none", err)
	}
	docs, other := w.registry.gateways["docs"], w.registry.gateways["wiki"]
	if docs == nil || other == nil || docs == other {
		return errors.New("docs and wiki share one gateway, want each its own")
	}
	if _, err := docs.ListCollections(ctx); err != nil {
		return fmt.Errorf("list the collections: %w", err)
	}
	if len(w.registry.asked) != 1 || w.registry.asked[0] != "docs" {
		return fmt.Errorf("the docs gateway answered %v, want only docs", w.registry.asked)
	}
	return nil
}
