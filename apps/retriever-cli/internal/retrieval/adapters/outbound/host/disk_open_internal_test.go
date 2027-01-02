package host

import (
	"io/fs"
	"testing"
	"testing/fstest"
	"time"
)

// diskOf is the file tree of the path checks. The checks read it through the stat and lstat seams, so no test reads the
// working tree. The real disk is checked at the integration level, in disk_open_integration_internal_test.go.
//
//nolint:gochecknoglobals // a read-only fixture table the tests share; nothing assigns it after package load.
var diskOf = fstest.MapFS{
	"plain.txt": {Data: []byte("text")},
	"folder":    {Mode: fs.ModeDir | 0o755},
	"link":      {Mode: fs.ModeSymlink | 0o777, Data: []byte("plain.txt")},
}

// useDisk points the path checks at diskOf for the rest of the test.
func useDisk(t *testing.T) {
	t.Helper()
	oldStat, oldLstat := statPath, lstatPath
	statPath = func(name string) (fs.FileInfo, error) { return fs.Stat(diskOf, name) }
	lstatPath = lstatOf
	t.Cleanup(func() { statPath, lstatPath = oldStat, oldLstat })
}

// lstatOf describes the entry of diskOf itself, as os.Lstat describes a link: it never follows one. fstest.MapFS follows a
// link in Stat, so the entry is read from the map.
func lstatOf(name string) (fs.FileInfo, error) {
	f, ok := diskOf[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return entryInfo{name: name, f: f}, nil
}

// entryInfo is the fs.FileInfo of one entry of diskOf.
type entryInfo struct {
	name string
	f    *fstest.MapFile
}

func (e entryInfo) Name() string       { return e.name }
func (e entryInfo) Size() int64        { return int64(len(e.f.Data)) }
func (e entryInfo) Mode() fs.FileMode  { return e.f.Mode }
func (e entryInfo) ModTime() time.Time { return e.f.ModTime }
func (e entryInfo) IsDir() bool        { return e.f.Mode.IsDir() }
func (e entryInfo) Sys() any           { return nil }

// TestRegularFileExistsReportsOnlyRegularFiles checks the path test: a missing path is not a regular file, and neither is
// a folder or a link.
//
//nolint:paralleltest // it replaces the package seam statPath, which a parallel test would race on.
func TestRegularFileExistsReportsOnlyRegularFiles(t *testing.T) {
	useDisk(t)
	if !RegularFileExists("plain.txt") {
		t.Fatal("RegularFileExists() of a regular file is false")
	}
	if RegularFileExists("definitely-not-a-retriever-file") {
		t.Fatal("RegularFileExists() of a missing path is true")
	}
	if RegularFileExists("folder") {
		t.Fatal("RegularFileExists() of a folder is true")
	}
}

// TestRealDirExistsReportsOnlyRealFolders checks the folder check the profile resolution uses: a missing path, a file, and
// a link are not folders. The check describes the link itself, following nothing.
//
//nolint:paralleltest // it replaces the package seam statPath, which a parallel test would race on.
func TestRealDirExistsReportsOnlyRealFolders(t *testing.T) {
	useDisk(t)
	if !RealDirExists("folder") {
		t.Fatal("RealDirExists() of a folder is false")
	}
	if RealDirExists("definitely-not-a-retriever-file") {
		t.Fatal("RealDirExists() of a missing path is true")
	}
	if RealDirExists("plain.txt") {
		t.Fatal("RealDirExists() of a file is true")
	}
	if RealDirExists("link") {
		t.Fatal("RealDirExists() of a link is true")
	}
}

// TestRealSymlinkExistsReportsOnlyLinks checks the link check the profile resolution uses: a folder, a file, and a missing
// path are not links.
//
//nolint:paralleltest // it replaces the package seam statPath, which a parallel test would race on.
func TestRealSymlinkExistsReportsOnlyLinks(t *testing.T) {
	useDisk(t)
	if !RealSymlinkExists("link") {
		t.Fatal("RealSymlinkExists() of a link is false")
	}
	if RealSymlinkExists("folder") {
		t.Fatal("RealSymlinkExists() of a folder is true")
	}
	if RealSymlinkExists("plain.txt") {
		t.Fatal("RealSymlinkExists() of a file is true")
	}
	if RealSymlinkExists("definitely-not-a-retriever-file") {
		t.Fatal("RealSymlinkExists() of a missing path is true")
	}
}
