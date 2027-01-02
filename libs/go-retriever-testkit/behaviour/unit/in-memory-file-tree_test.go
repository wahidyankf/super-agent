package unit_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/memfs"
)

// listing is what a list of the files of one folder answered.
type listing struct {
	files map[string][]byte
	err   error
}

// treeState is the file tree of one scenario, the files its Given wrote, and what its When got back.
type treeState struct {
	tree  *memfs.FS
	wrote map[string]string
	// file is the last file that the Given wrote.
	file     string
	got      []byte
	err      error
	infos    map[string]fs.FileInfo
	view     fs.FS
	walked   map[string][]byte
	listings map[string]listing
}

// newTree gives the scenario an empty tree.
func (w *world) newTree() {
	w.tree.tree = memfs.New()
	w.tree.wrote = map[string]string{}
	w.tree.infos = map[string]fs.FileInfo{}
	w.tree.listings = map[string]listing{}
}

// addFile writes a file with its folders into the tree of the scenario.
func (w *world) addFile(name, content string) error {
	if err := w.tree.tree.MkdirAll(path.Dir(name)); err != nil {
		return fmt.Errorf("make the folder of %s: %w", name, err)
	}
	if err := w.tree.tree.WriteFile(name, []byte(content)); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	w.tree.wrote[name], w.tree.file = content, name
	return nil
}

// newTreeWith gives the scenario a tree with the folders and the files, whose contents are their places in the list.
func (w *world) newTreeWith(folders []string, files ...string) error {
	w.newTree()
	for _, folder := range folders {
		if err := w.tree.tree.MkdirAll(folder); err != nil {
			return fmt.Errorf("make the folder %s: %w", folder, err)
		}
	}
	for i, name := range files {
		if err := w.addFile(name, strconv.Itoa(i+1)); err != nil {
			return err
		}
	}
	return nil
}

// registerTreeSteps binds the steps of the in-memory file tree.
func (w *world) registerTreeSteps(bind *bddsuite.Binder) {
	w.registerTreeGivens(bind)
	w.registerTreeWhens(bind)
	w.registerTreeThens(bind)
}

func (w *world) registerTreeGivens(bind *bddsuite.Binder) {
	bind.Given(`^a new in-memory file tree$`, w.newTree)
	bind.Given(`^a tree with the folder "([^"]*)"$`, func(folder string) error { return w.newTreeWith([]string{folder}) })
	bind.Given(`^a tree with the file "([^"]*)" that holds "([^"]*)"$`, func(name, content string) error {
		w.newTree()
		return w.addFile(name, content)
	})
	bind.Given(`^a tree with the file "([^"]*)"$`, func(name string) error {
		w.newTree()
		return w.addFile(name, "keep")
	})
	bind.Given(`^a tree with the folder "([^"]*)" and the file "([^"]*)"$`, func(folder, name string) error {
		return w.newTreeWith([]string{folder}, name)
	})
	bind.Given(`^a tree with the files "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		return w.newTreeWith(nil, first, second)
	})
	bind.Given(`^a tree with the files "([^"]*)" and "([^"]*)" and the folder "([^"]*)"$`, func(first, second, folder string) error {
		return w.newTreeWith([]string{folder}, first, second)
	})
}

func (w *world) registerTreeWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller describes the root folder$`, func() error { return w.describes("/") })
	bind.When(`^the caller writes the file "([^"]*)" with the bytes "([^"]*)" and reads it back$`, w.writesAndReadsBack)
	bind.When(`^the caller writes the file "([^"]*)" with the bytes "([^"]*)"$`, w.writes)
	bind.When(`^the caller reads the path "([^"]*)"$`, w.reads)
	bind.When(`^the caller reads the file "([^"]*)"$`, w.reads)
	bind.When(`^the caller reads the link information of "([^"]*)" and of "([^"]*)"$`, func(first, second string) error {
		return errors.Join(w.describes(first), w.describes(second))
	})
	bind.When(`^the caller walks the root$`, func() error { return w.walks("/") })
	bind.When(`^the caller walks the root "([^"]*)"$`, w.walks)
	bind.When(`^the caller reads the folder "([^"]*)" as a file system$`, func(folder string) {
		w.tree.view = w.tree.tree.Folder(folder)
	})
	bind.When(`^the caller lists the files of "([^"]*)"$`, w.lists)
	bind.When(`^the caller lists the files of "([^"]*)" and of "([^"]*)"$`, func(first, second string) {
		w.lists(first)
		w.lists(second)
	})
	bind.When(`^the caller compares the descriptions of the two files$`, func() error {
		return errors.Join(w.describes("/work/a.yml"), w.describes("/work/b.yml"))
	})
}

func (w *world) registerTreeThens(bind *bddsuite.Binder) {
	bind.Then(`^the root folder exists and it is a folder$`, func() error { return w.isFolder("/") })
	bind.Then(`^the bytes read back are "([^"]*)"$`, w.bytesReadBackAre)
	bind.Then(`^the file holds "([^"]*)"$`, w.theFileHolds)
	bind.Then(`^the call returns an error and no bytes$`, w.failsWithNoBytes)
	bind.Then(`^the call returns an error that matches not exist$`, w.failsAsNotExisting)
	bind.Then(`^the call returns an error and the folder is unchanged$`, w.failsAndKeepsTheFolder)
	bind.Then(`^the call returns an error and the file is unchanged$`, w.failsAndKeepsTheFile)
	bind.Then(`^"([^"]*)" is not a regular file and "([^"]*)" is a regular file$`, w.isNotRegularAndIsRegular)
	bind.Then(`^the walk returns "([^"]*)" and "([^"]*)" only$`, w.walkReturnsOnly)
	bind.Then(`^the walk returns no entries$`, w.walkReturnsNothing)
	bind.Then(`^"([^"]*)" and "([^"]*)" are regular files and "([^"]*)" is a folder$`, w.viewNames)
	bind.Then(`^no entry is read$`, w.viewReadsNothing)
	bind.Then(`^the list holds "([^"]*)" and does not hold "([^"]*)"$`, w.listHoldsAndDoesNot)
	bind.Then(`^the list of "([^"]*)" is empty and the list of "([^"]*)" is an error$`, w.listIsEmptyAndListIsError)
	bind.Then(`^the descriptions are not the same file$`, w.descriptionsDiffer)
}

// describes reads the description of name in the tree.
func (w *world) describes(name string) error {
	info, err := w.tree.tree.Lstat(name)
	if err != nil {
		return fmt.Errorf("describe %s: %w", name, err)
	}
	w.tree.infos[name] = info
	return nil
}

func (w *world) writes(name, content string) {
	w.tree.err = w.tree.tree.WriteFile(name, []byte(content))
}

func (w *world) writesAndReadsBack(name, content string) error {
	if err := w.tree.tree.WriteFile(name, []byte(content)); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	got, err := w.tree.tree.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read back: %w", err)
	}
	w.tree.got = got
	return nil
}

func (w *world) reads(name string) { w.tree.got, w.tree.err = w.tree.tree.ReadFile(name) }

func (w *world) walks(root string) error {
	walked, err := w.tree.tree.Walk(root)
	if err != nil {
		return fmt.Errorf("walk %s: %w", root, err)
	}
	w.tree.walked = walked
	return nil
}

func (w *world) lists(folder string) {
	files, err := w.tree.tree.Files(folder)
	w.tree.listings[folder] = listing{files: files, err: err}
}

func (w *world) bytesReadBackAre(want string) error {
	if string(w.tree.got) != want {
		return fmt.Errorf("bytes read back = %q, want %q", w.tree.got, want)
	}
	return nil
}

// theFileHolds reads the one file the Given wrote, after the write of the When.
func (w *world) theFileHolds(want string) error {
	if w.tree.err != nil {
		return fmt.Errorf("replace: %w", w.tree.err)
	}
	got, err := w.tree.tree.ReadFile(w.tree.file)
	if err != nil {
		return fmt.Errorf("read %s: %w", w.tree.file, err)
	}
	if string(got) != want {
		return fmt.Errorf("the file holds %q, want %q", got, want)
	}
	return nil
}

func (w *world) failsWithNoBytes() error {
	if w.tree.err == nil {
		return errors.New("the read returned no error")
	}
	if w.tree.got != nil {
		return fmt.Errorf("the read returned bytes %q with its error", w.tree.got)
	}
	return nil
}

func (w *world) failsAsNotExisting() error {
	if !errors.Is(w.tree.err, fs.ErrNotExist) {
		return fmt.Errorf("error %s does not match not exist", errorText(w.tree.err))
	}
	return nil
}

// isFolder reports whether the tree holds a folder at name.
func (w *world) isFolder(name string) error {
	info, err := w.tree.tree.Lstat(name)
	if err != nil {
		return fmt.Errorf("describe %s: %w", name, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", name)
	}
	return nil
}

func (w *world) failsAndKeepsTheFolder() error {
	if w.tree.err == nil {
		return errors.New("writing a file over a folder returned no error")
	}
	return w.isFolder("/work")
}

func (w *world) failsAndKeepsTheFile() error {
	if w.tree.err == nil {
		return errors.New("writing a child under a file returned no error")
	}
	name := w.tree.file
	got, err := w.tree.tree.ReadFile(name)
	if err != nil || string(got) != w.tree.wrote[name] {
		return fmt.Errorf("the file %s changed: %q, error %s", name, got, errorText(err))
	}
	return nil
}

// described returns the description that the When read of name.
func (w *world) described(name string) (fs.FileInfo, error) {
	info, ok := w.tree.infos[name]
	if !ok {
		return nil, fmt.Errorf("the description of %s was not read", name)
	}
	return info, nil
}

func (w *world) isNotRegularAndIsRegular(folder, file string) error {
	folderInfo, err := w.described(folder)
	if err != nil {
		return err
	}
	fileInfo, err := w.described(file)
	if err != nil {
		return err
	}
	if folderInfo.Mode().IsRegular() {
		return fmt.Errorf("%s is a regular file", folder)
	}
	if !fileInfo.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", file)
	}
	return nil
}

// walkReturnsOnly checks that the walk returned the two files with the bytes the Given wrote, and nothing else.
func (w *world) walkReturnsOnly(first, second string) error {
	got := w.tree.walked
	for _, name := range []string{first, second} {
		data, returned := got[name]
		content, written := w.tree.wrote["/"+name]
		if !returned || !written || string(data) != content {
			return fmt.Errorf("walk returned %v, want %s with its bytes", got, name)
		}
	}
	if len(got) != 2 {
		return fmt.Errorf("walk returned %v, want %s and %s only", got, first, second)
	}
	return nil
}

func (w *world) walkReturnsNothing() error {
	if len(w.tree.walked) != 0 {
		return fmt.Errorf("walk returned %v, want no entries", w.tree.walked)
	}
	return nil
}

func (w *world) viewNames(first, second, folder string) error {
	for _, name := range []string{first, second} {
		info, err := fs.Stat(w.tree.view, name)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file: %s", name, errorText(err))
		}
	}
	info, err := fs.Stat(w.tree.view, folder)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder: %s", folder, errorText(err))
	}
	return nil
}

func (w *world) viewReadsNothing() error {
	if _, err := fs.Stat(w.tree.view, "a.yml"); err == nil {
		return errors.New("a file of a missing folder was read")
	}
	if _, err := w.tree.view.Open("a.yml"); err == nil {
		return errors.New("a file of a missing folder was opened")
	}
	return nil
}

func (w *world) listHoldsAndDoesNot(held, absent string) error {
	got := w.tree.listings["/work"]
	if got.err != nil {
		return fmt.Errorf("list: %w", got.err)
	}
	if _, ok := got.files[held]; !ok {
		return fmt.Errorf("the list does not hold %s", held)
	}
	if _, ok := got.files[absent]; ok {
		return fmt.Errorf("the list holds %s, which is in a sub folder", absent)
	}
	return nil
}

func (w *world) listIsEmptyAndListIsError(empty, failed string) error {
	if got := w.tree.listings[empty]; got.err != nil || len(got.files) != 0 {
		return fmt.Errorf("list of %s = %v, error %s; want empty and no error", empty, got.files, errorText(got.err))
	}
	if got := w.tree.listings[failed]; got.err == nil {
		return fmt.Errorf("listing the file %s returned no error", failed)
	}
	return nil
}

func (w *world) descriptionsDiffer() error {
	first, firstErr := w.described("/work/a.yml")
	second, secondErr := w.described("/work/b.yml")
	if err := errors.Join(firstErr, secondErr); err != nil {
		return err
	}
	if w.tree.tree.SameFile(first, second) {
		return errors.New("two files that were written apart are the same file")
	}
	return nil
}
