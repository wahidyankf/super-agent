package unit_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
)

// memDisk is an in-memory export folder. It holds the files by their full path and the folders it was asked to make. Its
// calls are the ones the sink makes: a temporary file, a write, a mode change, a close, a rename, a remove, and a folder
// make. Each call can be made to fail through failStep, which a real folder cannot do on demand.
type memDisk struct {
	files    map[string]string
	dirs     map[string]bool
	failStep string
	counter  rune
}

// newMemDisk returns an empty in-memory folder.
func newMemDisk() *memDisk {
	return &memDisk{files: map[string]string{}, dirs: map[string]bool{}}
}

// stepError is the failure of one named step.
func stepError(step string) error { return errors.New(step + " failed") }

// create makes a temporary file in dir, as os.CreateTemp does.
func (d *memDisk) create(dir, _ string) (markdownfiles.TempFile, error) {
	if d.failStep == "create" {
		return nil, stepError("create")
	}
	d.counter++
	name := dir + "/.export-" + string('a'+d.counter) + ".tmp"
	d.files[name] = ""
	return &memTemp{disk: d, name: name}, nil
}

// mkdirAll makes the folder and its parents, as os.MkdirAll does.
func (d *memDisk) mkdirAll(path string, _ fs.FileMode) error {
	if d.failStep == "mkdir" {
		return stepError("mkdir")
	}
	d.dirs[path] = true
	return nil
}

// rename moves a file, as os.Rename does.
func (d *memDisk) rename(oldpath, newpath string) error {
	if d.failStep == "rename" {
		return stepError("rename")
	}
	d.files[newpath] = d.files[oldpath]
	delete(d.files, oldpath)
	return nil
}

// remove deletes a file, as os.Remove does.
func (d *memDisk) remove(name string) error {
	delete(d.files, name)
	return nil
}

// memTemp is a temporary file of memDisk. Its writes accumulate in the folder under its own name.
type memTemp struct {
	disk *memDisk
	name string
}

// Write appends the bytes to the file, or fails at the write step.
func (m *memTemp) Write(p []byte) (int, error) {
	if m.disk.failStep == "write" {
		return 0, stepError("write")
	}
	m.disk.files[m.name] += string(p)
	return len(p), nil
}

// Name returns the path of the temporary file.
func (m *memTemp) Name() string { return m.name }

// Chmod changes nothing, or fails at the mode step.
func (m *memTemp) Chmod(fs.FileMode) error {
	if m.disk.failStep == "chmod" {
		return stepError("chmod")
	}
	return nil
}

// Close ends the file, or fails at the close step.
func (m *memTemp) Close() error {
	if m.disk.failStep == "close" {
		return stepError("close")
	}
	return nil
}

// sinkOn returns the export sink over the in-memory folder, for the folder dir.
func sinkOn(d *memDisk, dir string) *markdownfiles.Sink {
	return markdownfiles.New(dir, d.create, markdownfiles.Folder{
		MkdirAll: d.mkdirAll,
		Rename:   d.rename,
		Remove:   d.remove,
	})
}

// hasTemp reports whether the folder holds a temporary export file.
func hasTemp(d *memDisk) bool {
	for name := range d.files {
		if strings.Contains(name, ".export-") {
			return true
		}
	}
	return false
}

// sinkCase is the export that a scenario prepared, and what the write of it gave back.
type sinkCase struct {
	disk      *memDisk
	dir, name string
	data      string
	path      string
}

// newSinkCase returns an export of some bytes over an empty folder that has not been named yet.
func newSinkCase() sinkCase {
	return sinkCase{disk: newMemDisk(), data: "x"}
}

// exportFolder names the export folder and makes it exist.
func (w *world) exportFolder(dir string) {
	w.sink.dir = dir
	w.sink.disk.dirs[dir] = true
}

func (w *world) registerExportSinkSteps(bind *bddsuite.Binder) {
	w.registerSinkGivens(bind)
	w.registerBrokenSinkGivens(bind)
	w.registerSinkWhens(bind)
	w.registerSinkWriteThens(bind)
	w.registerSinkRefusalThens(bind)
}

func (w *world) registerSinkGivens(bind *bddsuite.Binder) {
	bind.Given(`^an export folder "([^"]*)" and the file name "([^"]*)" with the bytes "([^"]*)"$`,
		func(dir, name, data string) {
			w.exportFolder(dir)
			w.sink.name, w.sink.data = name, data
		})
	bind.Given(`^an export folder "([^"]*)" that does not exist and the file name "([^"]*)"$`, func(dir, name string) {
		w.sink.dir, w.sink.name, w.sink.data = dir, name, "# Notes"
	})
	bind.Given(`^an export folder "([^"]*)" with the file "([^"]*)" that holds "([^"]*)"$`,
		func(dir, name, data string) {
			w.exportFolder(dir)
			w.sink.disk.files[dir+"/"+name] = data
		})
	bind.Given(`^an export folder "([^"]*)" and the file name "([^"]*)"$`, func(dir, name string) {
		w.sink.dir, w.sink.name = dir, name
	})
}

func (w *world) registerBrokenSinkGivens(bind *bddsuite.Binder) {
	bind.Given(`^a sink with no export folder$`, func() { w.sink.dir = "" })
	bind.Given(`^an export folder that cannot be created$`, func() {
		w.sink.dir = "/exports"
		w.sink.disk.failStep = "mkdir"
	})
	bind.Given(`^an export folder "([^"]*)" where the step "([^"]*)" fails$`, func(dir, step string) error {
		steps := map[string]string{
			"create the temporary file": "create",
			"write the bytes":           "write",
			"set the mode":              "chmod",
			"close the file":            "close",
			"rename into place":         "rename",
		}
		failStep, known := steps[step]
		if !known {
			return fmt.Errorf("unknown step %q", step)
		}
		w.exportFolder(dir)
		w.sink.disk.failStep = failStep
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
			if err := w.fileHolds(file, data); err != nil {
				return err
			}
			if w.sink.path != returned {
				return fmt.Errorf("path = %q, want %q", w.sink.path, returned)
			}
			return nil
		})
	bind.Then(`^the folder is created and the file holds the bytes$`, func() error {
		if !w.sink.disk.dirs[w.sink.dir] {
			return errors.New("the folder was not created")
		}
		return w.fileHolds(w.sink.dir+"/"+w.sink.name, w.sink.data)
	})
	bind.Then(`^the file "([^"]*)" holds "([^"]*)" and no temporary file is left in the folder$`,
		func(name, data string) error {
			if hasTemp(w.sink.disk) {
				return errors.New("a temporary file was left in the folder")
			}
			return w.fileHolds(w.sink.dir+"/"+name, data)
		})
}

func (w *world) registerSinkRefusalThens(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "([^"]*)" and nothing is written$`, func(message string) error {
		if len(w.sink.disk.files) != 0 || len(w.sink.disk.dirs) != 0 {
			return fmt.Errorf("the folder was touched: files %v, folders %v", w.sink.disk.files, w.sink.disk.dirs)
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns an error that starts with "([^"]*)" and nothing is written$`, func(start string) error {
		if w.err == nil || !strings.HasPrefix(w.err.Error(), start) {
			return fmt.Errorf("error = %w, want one that starts with %q", w.err, start)
		}
		if len(w.sink.disk.files) != 0 {
			return fmt.Errorf("files = %v, want nothing written", w.sink.disk.files)
		}
		return nil
	})
	bind.Then(`^the call returns an error and the folder holds no file "([^"]*)" and no temporary file$`,
		func(name string) error {
			if w.err == nil {
				return errors.New("write error = nil, want the failed step")
			}
			if _, placed := w.sink.disk.files[w.sink.dir+"/"+name]; placed {
				return fmt.Errorf("the export %s was placed although a step failed", name)
			}
			if hasTemp(w.sink.disk) {
				return errors.New("a temporary file was left after a step failed")
			}
			return nil
		})
}

func (w *world) writeExport(ctx context.Context) {
	w.sink.path, w.err = sinkOn(w.sink.disk, w.sink.dir).Write(ctx, w.sink.name, []byte(w.sink.data))
}

// fileHolds reports whether the write succeeded and the file holds data.
func (w *world) fileHolds(file, data string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if got, present := w.sink.disk.files[file]; !present || got != data {
		return fmt.Errorf("%s holds %q, want %q", file, got, data)
	}
	return nil
}
