//go:build integration

package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
)

// specSizeLimit is the most bytes one spec file may hold: 256 KiB, the limit of a spec document.
const specSizeLimit = 256 << 10

// specsCase is the spec folder that a scenario prepared, and what the read of it gave back.
type specsCase struct {
	folder string
	// content holds the bytes that the Given put in each file of the folder.
	content map[string]string
	files   []specfolder.File
}

// digestOf returns the lower-case hex SHA-256 of text.
func digestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// holdSpecs writes one file for each entry of content into a fresh folder.
func (w *world) holdSpecs(content map[string]string) error {
	w.specs.folder, w.specs.content = w.tempDir(), content
	return writeFiles(w.specs.folder, content)
}

// holdNamed writes one file for each name. Its content names the file, so no two files hold the same bytes.
func (w *world) holdNamed(names ...string) error {
	content := map[string]string{}
	for _, name := range names {
		stem := strings.TrimSuffix(name, path.Ext(name))
		if path.Ext(name) == ".yml" || path.Ext(name) == ".yaml" {
			content[name] = "kind: " + stem + "\n"
			continue
		}
		content[name] = stem
	}
	return w.holdSpecs(content)
}

func (w *world) registerSpecFolderSteps(bind *bddsuite.Binder) {
	w.registerSpecFolderGivens(bind)
	w.registerBrokenFolderGivens(bind)
	bind.When(`^the caller reads the connector spec folder$`, func() {
		w.specs.files, w.err = specfolder.Read(os.DirFS(w.specs.folder), specSizeLimit)
	})
	w.registerSpecFolderThens(bind)
}

func (w *world) registerSpecFolderGivens(bind *bddsuite.Binder) {
	bind.Given(`^a folder with the spec files "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		return w.holdNamed(first, second)
	})
	bind.Given(`^a folder with the spec file "([^"]*)" and the entries "([^"]*)" and "([^"]*)"$`,
		func(spec, first, second string) error { return w.holdNamed(spec, first, second) })
	bind.Given(`^an empty connector spec folder$`, func() error { return w.holdNamed() })
	bind.Given(`^a folder with the spec entry "([^"]*)" that is a "([^"]*)"$`, func(name, kind string) error {
		w.specs.folder = w.tempDir()
		return makeThing(filepath.Join(w.specs.folder, name), kind, "real.yml", "kind: a\n")
	})
	bind.Given(`^a folder with the spec file "([^"]*)" of more than the size limit$`, func(name string) error {
		return w.holdSpecs(map[string]string{name: strings.Repeat("x", specSizeLimit+1)})
	})
	bind.Given(`^a folder with the spec file "([^"]*)" of exactly the size limit$`, func(name string) error {
		return w.holdSpecs(map[string]string{name: strings.Repeat("x", specSizeLimit)})
	})
}

func (w *world) registerBrokenFolderGivens(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec folder that does not exist$`, func() {
		w.specs.folder = filepath.Join(w.tempDir(), "connectors")
	})
	bind.Given(`^a connector spec folder that exists and cannot be read$`, func() error {
		// A regular file where the folder should be exists, and it cannot be listed as a folder.
		w.specs.folder = filepath.Join(w.tempDir(), "connectors")
		return writeFiles(filepath.Dir(w.specs.folder), map[string]string{"connectors": "not a folder"})
	})
}

func (w *world) registerSpecFolderThens(bind *bddsuite.Binder) {
	bind.Then(`^the files are returned in the order "([^"]*)", "([^"]*)" and each holds its bytes and its SHA-256 digest$`,
		w.returnsSpecsInOrder)
	bind.Then(`^only "([^"]*)" is returned$`, w.returnsOnlyTheSpec)
	bind.Then(`^the file "([^"]*)" is returned$`, w.returnsOnlyTheSpec)
	bind.Then(`^no files are returned and no error is returned$`, func() error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if len(w.specs.files) != 0 {
			return fmt.Errorf("files = %+v, want none", w.specs.files)
		}
		return nil
	})
	bind.Then(`^the call returns the error "([^"]*)" and no files$`, func(message string) error {
		if w.specs.files != nil {
			return fmt.Errorf("files = %+v, want none", w.specs.files)
		}
		return holds(w.err, message)
	})
	bind.Then(`^the call returns the error "([^"]*)" and the error holds no path$`, func(message string) error {
		if err := exactly(w.err, message); err != nil {
			return err
		}
		return omits(w.err, w.specs.folder)
	})
}

func (w *world) returnsSpecsInOrder(first, second string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	files := w.specs.files
	if len(files) != 2 || files[0].Name != first || files[1].Name != second {
		return fmt.Errorf("files = %+v, want %s then %s", files, first, second)
	}
	for _, file := range files {
		want := w.specs.content[file.Name]
		if want == "" || string(file.Data) != want {
			return fmt.Errorf("%s holds %q, want its bytes", file.Name, file.Data)
		}
		if file.Digest != digestOf(want) {
			return fmt.Errorf("%s digest = %s, want the SHA-256 of its bytes", file.Name, file.Digest)
		}
	}
	return nil
}

func (w *world) returnsOnlyTheSpec(name string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if len(w.specs.files) != 1 || w.specs.files[0].Name != name {
		return fmt.Errorf("files = %+v, want only %s", w.specs.files, name)
	}
	return nil
}
