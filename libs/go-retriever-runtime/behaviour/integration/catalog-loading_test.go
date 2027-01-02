//go:build integration

package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
)

// catalogCase is the catalog file that a scenario prepared, and what its load gave back. The file stands in a temporary
// folder, under the name of the path that the scenario gives.
type catalogCase struct {
	dir, name string
	loaded    contract.Catalog
}

// catalogAt prepares a temporary folder for the catalog file that the sentence names.
func (w *world) catalogAt(file string) string {
	w.catalog.dir, w.catalog.name = w.tempDir(), filepath.Base(file)
	return filepath.Join(w.catalog.dir, w.catalog.name)
}

// writeCatalog writes content as the catalog file.
func (w *world) writeCatalog(content string) error {
	w.catalogAt("sources.yml")
	return writeFiles(w.catalog.dir, map[string]string{w.catalog.name: content})
}

// padToSize returns the YAML with a comment that fills it to exactly size bytes. The parser ignores a comment.
func padToSize(yaml string, size int) string {
	base := yaml + "# "
	return base + strings.Repeat("x", size-len(base))
}

func (w *world) registerCatalogSteps(bind *bddsuite.Binder) {
	w.registerCatalogGivens(bind)
	bind.When(`^the caller loads the catalog$`, w.loadCatalog)
	w.registerCatalogThens(bind)
}

func (w *world) registerCatalogGivens(bind *bddsuite.Binder) {
	bind.Given(`^no catalog file at the path "([^"]*)"$`, func(file string) { w.catalogAt(file) })
	bind.Given(`^a catalog file with two outline sources "([^"]*)" and "([^"]*)"$`, w.twoOutlineSources)
	bind.Given(`^the catalog path "([^"]*)" that is a "([^"]*)"$`, func(file, kind string) error {
		return makeThing(w.catalogAt(file), kind, "real.yml", outlineDocsYAML)
	})
	bind.Given(`^a catalog file of "(\d+)" bytes$`, func(size int) error {
		return w.writeCatalog(padToSize(outlineDocsYAML, size))
	})
}

func (w *world) registerCatalogThens(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "(.*)" and no catalog$`, func(message string) error {
		if count := len(w.catalog.loaded.All()); count != 0 {
			return fmt.Errorf("catalog holds %d sources, want none", count)
		}
		return holds(w.err, message)
	})
	bind.Then(`^the catalog holds the sources "([^"]*)" and "([^"]*)" and no other$`, w.holdsTheSources)
	bind.Then(`^the result is "the catalog is loaded"$`, func() error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if count := len(w.catalog.loaded.All()); count != 1 {
			return fmt.Errorf("catalog holds %d sources, want 1", count)
		}
		return nil
	})
	bind.Then(`^the result is "the call returns an error that states "([^"]*)""$`, func(rule string) error {
		return holds(w.err, rule)
	})
}

func (w *world) twoOutlineSources(first, second string) error {
	return w.writeCatalog(`version: 1
sources:
  - id: ` + first + `
    kind: outline
    endpoint: https://docs.example.test
    credential_env: EXAMPLE_OUTLINE_API_KEY
  - id: ` + second + `
    kind: outline
    endpoint: https://wiki.example.test
    credential_env: EXAMPLE_WIKI_API_KEY
`)
}

// loadCatalog loads the prepared file over the real folder and the real file metadata.
func (w *world) loadCatalog() error {
	if w.catalog.dir == "" {
		return errors.New("the scenario prepared no catalog file")
	}
	loader, err := catalog.NewWithFiles(filepath.Join(w.catalog.dir, w.catalog.name),
		catalog.Files{FS: os.DirFS(w.catalog.dir), SameFile: os.SameFile}, contract.BuiltinKinds())
	if err != nil {
		return fmt.Errorf("make the loader: %w", err)
	}
	w.catalog.loaded, w.err = loader.Load()
	return nil
}

func (w *world) holdsTheSources(first, second string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	ids := make([]string, 0, len(w.catalog.loaded.All()))
	for _, source := range w.catalog.loaded.All() {
		ids = append(ids, source.ID().String())
	}
	if got := strings.Join(ids, ","); got != first+","+second {
		return fmt.Errorf("sources = %q, want %s and %s and no other", got, first, second)
	}
	return nil
}
