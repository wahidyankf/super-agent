//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// sinkCase is the export that a scenario prepared, and what the write of it gave back. The paths that a feature file
// names stand under root, a temporary folder of the scenario.
type sinkCase struct {
	root, dir, name string
	data            string
	// blocker is the regular file that keeps the export folder from being created.
	blocker string
	path    string
}

func (w *world) registerExportSinkSteps(bind *bddsuite.Binder) {
	w.registerSinkGivens(bind)
	w.registerSinkWhens(bind)
	w.registerSinkWriteThens(bind)
	w.registerSinkRefusalThens(bind)
}

// nameFolder gives the export folder its path under a fresh root, and makes the folder at exists, which is named in the
// same way.
func (w *world) nameFolder(dir, exists string) error {
	w.sink.root = w.tempDir()
	w.sink.dir = filepath.Join(w.sink.root, dir)
	if err := os.MkdirAll(filepath.Join(w.sink.root, exists), 0o750); err != nil {
		return fmt.Errorf("make the folder %s: %w", exists, err)
	}
	return nil
}

func (w *world) registerSinkGivens(bind *bddsuite.Binder) {
	bind.Given(`^an export folder "([^"]*)" and the file name "([^"]*)" with the bytes "([^"]*)"$`,
		func(dir, name, data string) error {
			w.sink.name, w.sink.data = name, data
			return w.nameFolder(dir, dir)
		})
	bind.Given(`^an export folder "([^"]*)" that does not exist and the file name "([^"]*)"$`,
		func(dir, name string) error {
			w.sink.name, w.sink.data = name, "# Notes"
			return w.nameFolder(dir, filepath.Dir(dir))
		})
	bind.Given(`^an export folder "([^"]*)" with the file "([^"]*)" that holds "([^"]*)"$`,
		func(dir, name, data string) error {
			if err := w.nameFolder(dir, dir); err != nil {
				return err
			}
			return writeFiles(w.sink.dir, map[string]string{name: data})
		})
	bind.Given(`^an export folder "([^"]*)" and the file name "([^"]*)"$`, func(dir, name string) error {
		w.sink.name = name
		return w.nameFolder(dir, filepath.Dir(dir))
	})
	bind.Given(`^an export folder that cannot be created$`, func() error {
		blocker, err := w.blockingFile()
		if err != nil {
			return err
		}
		w.sink.blocker, w.sink.dir = blocker, filepath.Join(blocker, "exports")
		return nil
	})
}

func (w *world) registerSinkWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller writes the export$`, func(ctx context.Context) { w.writeExport(ctx) })
	bind.When(`^the caller writes the export of "([^"]*)"$`, func(ctx context.Context, name string) {
		w.sink.name = name
		w.writeExport(ctx)
	})
	bind.When(`^the caller writes the export of "([^"]*)" with the bytes "([^"]*)"$`,
		func(ctx context.Context, name, data string) {
			w.sink.name, w.sink.data = name, data
			w.writeExport(ctx)
		})
}

func (w *world) registerSinkWriteThens(bind *bddsuite.Binder) {
	bind.Then(`^the file "([^"]*)" holds the bytes "([^"]*)" and the path "([^"]*)" is returned$`,
		func(file, data, returned string) error {
			if err := w.succeeded(); err != nil {
				return err
			}
			if want := filepath.Join(w.sink.root, returned); w.sink.path != want {
				return fmt.Errorf("path = %q, want %q", w.sink.path, want)
			}
			return fileHolds(filepath.Join(w.sink.root, file), data)
		})
	bind.Then(`^the folder is created and the file holds the bytes$`, func() error {
		if err := w.succeeded(); err != nil {
			return err
		}
		return fileHolds(filepath.Join(w.sink.dir, w.sink.name), w.sink.data)
	})
	bind.Then(`^the file "([^"]*)" holds "([^"]*)" and no temporary file is left in the folder$`,
		func(name, data string) error {
			if err := w.succeeded(); err != nil {
				return err
			}
			if err := fileHolds(filepath.Join(w.sink.dir, name), data); err != nil {
				return err
			}
			return noTempFile(w.sink.dir)
		})
}

func (w *world) registerSinkRefusalThens(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "([^"]*)" and nothing is written$`, func(message string) error {
		// The export folder did not exist, and a refused name must not create it.
		if err := absent(w.sink.dir); err != nil {
			return err
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns an error that starts with "([^"]*)" and nothing is written$`, func(start string) error {
		if w.err == nil || !strings.HasPrefix(w.err.Error(), start) {
			return fmt.Errorf("error = %w, want one that starts with %q", w.err, start)
		}
		info, err := os.Lstat(w.sink.blocker)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("the file in the way of the folder changed: %w", err)
		}
		return fileHolds(w.sink.blocker, "not a folder")
	})
}

func (w *world) writeExport(ctx context.Context) {
	w.sink.path, w.err = realSink(w.sink.dir).Write(ctx, w.sink.name, []byte(w.sink.data))
}
