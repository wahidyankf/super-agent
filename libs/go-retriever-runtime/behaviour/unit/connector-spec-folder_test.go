package unit_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing/fstest"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
)

// specSizeLimit is the most bytes one spec file may hold: 256 KiB, the limit of a spec document.
const specSizeLimit = 256 << 10

// specsCase is the spec folder that a scenario prepared, and what the read of it gave back.
type specsCase struct {
	folder fs.FS
	// content holds the bytes that the Given put in each file of the folder.
	content map[string]string
	files   []specfolder.File
}

// digestOf returns the lower-case hex SHA-256 of text.
func digestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// faultyFolder serves the folder it wraps, except for one file. That file cannot be opened when openFails is set, and it
// fails inside Read otherwise. These are the two faults of a real file that a folder cannot give on demand.
type faultyFolder struct {
	fs.FS

	name      string
	openFails bool
}

// Open refuses the faulty file when openFails is set, and returns the faulty file with a failing Read otherwise.
func (f faultyFolder) Open(name string) (fs.File, error) {
	if name != f.name {
		return f.FS.Open(name)
	}
	if f.openFails {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("permission denied")}
	}
	file, err := f.FS.Open(name)
	if err != nil {
		return nil, err
	}
	return failingRead{file}, nil
}

// failingRead is a file whose Read fails, as a disk does when it cannot give the bytes.
type failingRead struct{ fs.File }

// Read always fails.
func (failingRead) Read([]byte) (int, error) { return 0, errors.New("input/output error") }

// missingFolder is a folder that does not exist: opening it reports the not-exist error.
type missingFolder struct{}

// Open reports that the folder does not exist, with the path it was asked for.
func (missingFolder) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// unreadableFolder is a folder that exists and cannot be read: opening it reports a permission error.
type unreadableFolder struct{}

// Open reports that the folder cannot be read, with the path it was asked for.
func (unreadableFolder) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("permission denied")}
}

// holdSpecs fills the folder with one regular file for each name. Its content names the file, so no two files hold the
// same bytes.
func (w *world) holdSpecs(names ...string) {
	w.specs.content = map[string]string{}
	for _, name := range names {
		stem := strings.TrimSuffix(name, path.Ext(name))
		if path.Ext(name) == ".yml" || path.Ext(name) == ".yaml" {
			w.specs.content[name] = "kind: " + stem + "\n"
			continue
		}
		w.specs.content[name] = stem
	}
	w.specs.folder = fileSet(w.specs.content)
}

func (w *world) registerSpecFolderSteps(bind *bddsuite.Binder) {
	w.registerSpecFolderGivens(bind)
	w.registerFaultyFolderGivens(bind)
	bind.When(`^the caller reads the connector spec folder$`, func() {
		w.specs.files, w.err = specfolder.Read(w.specs.folder, specSizeLimit)
	})
	w.registerSpecFolderThens(bind)
}

func (w *world) registerSpecFolderGivens(bind *bddsuite.Binder) {
	bind.Given(`^a folder with the spec files "([^"]*)" and "([^"]*)"$`, func(first, second string) {
		w.holdSpecs(first, second)
	})
	bind.Given(`^a folder with the spec file "([^"]*)" and the entries "([^"]*)" and "([^"]*)"$`,
		func(spec, first, second string) { w.holdSpecs(spec, first, second) })
	bind.Given(`^an empty connector spec folder$`, func() { w.holdSpecs() })
	bind.Given(`^a folder with the spec entry "([^"]*)" that is a "([^"]*)"$`, w.specEntryThatIs)
	bind.Given(`^a folder with the spec file "([^"]*)" of more than the size limit$`, func(name string) {
		w.specs.folder = fileSet(map[string]string{name: strings.Repeat("x", specSizeLimit+1)})
	})
	bind.Given(`^a folder with the spec file "([^"]*)" of exactly the size limit$`, func(name string) {
		w.specs.folder = fileSet(map[string]string{name: strings.Repeat("x", specSizeLimit)})
	})
}

func (w *world) registerFaultyFolderGivens(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec folder that does not exist$`, func() { w.specs.folder = missingFolder{} })
	bind.Given(`^a connector spec folder that exists and cannot be read$`, func() { w.specs.folder = unreadableFolder{} })
	bind.Given(`^a folder with the spec file "([^"]*)" that "(cannot be opened|fails while it is being read)"$`,
		func(name, fault string) {
			w.specs.folder = faultyFolder{
				FS:        fileSet(map[string]string{name: "kind: a\n"}),
				name:      name,
				openFails: fault == "cannot be opened",
			}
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
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns the error "([^"]*)" and the error holds no path$`, func(message string) error {
		// Each folder of these scenarios reports its failure with the path it was asked for.
		if err := exactly(w.err, message); err != nil {
			return err
		}
		return omits(w.err, "/")
	})
}

func (w *world) specEntryThatIs(name, kind string) error {
	mode, err := modeOf(kind)
	if err != nil {
		return err
	}
	// A good spec file beside the entry shows that the whole read is refused.
	w.specs.folder = fstest.MapFS{
		"a.yml": &fstest.MapFile{Data: []byte("kind: a\n")},
		name:    &fstest.MapFile{Mode: mode},
	}
	return nil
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
