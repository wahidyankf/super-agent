// Package host holds the outbound adapters of the process: the real disk, the real clock, and the real network. They
// are the only place where the operating system reaches the libraries; the composition root passes them in as functions
// and values, so no library or use case calls the operating system on its own.
package host

import (
	"io/fs"
	"os"
	"path/filepath"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
)

// The functions in this file are the only place the real disk and the process environment reach the libraries. A
// library receives an fs.FS rooted at the folder of its file, and the file's name is the base of its path, so opening a
// loader or a reader reads nothing: the file is read only when a load or a key lookup runs.

// OpenEnvFile returns the credentials reader of the local env file at path, over the real files. The credential names
// are read through getenv, which the composition root passes from its environment.
func OpenEnvFile(path string, getenv func(string) string) (*envfile.Credentials, error) {
	return envfile.NewWithFiles(path, getenv, envfile.Files{FS: os.DirFS(filepath.Dir(path)), SameFile: os.SameFile})
}

// OpenCatalog returns the loader of the sources catalog at path, over the real files, for the kinds the root registered.
func OpenCatalog(path string, kinds contract.KindSet) (*catalog.Loader, error) {
	return catalog.NewWithFiles(path, catalog.Files{FS: os.DirFS(filepath.Dir(path)), SameFile: os.SameFile}, kinds)
}

// OpenConnectorsFolder returns the connectors folder at dir as a file system. Nothing is read until the folder is listed.
func OpenConnectorsFolder(dir string) fs.FS {
	return os.DirFS(dir)
}

// ExportFolder returns the export sink over the real folder dir, with the calls of package os.
func ExportFolder(dir string) *markdownfiles.Sink {
	return markdownfiles.New(dir, createTemp, markdownfiles.Folder{MkdirAll: os.MkdirAll, Rename: os.Rename, Remove: os.Remove})
}

// createTemp is the real temporary file creator of the export sink. A failed creation returns a typed nil in the
// interface, which the sink never uses, because it checks the error first.
func createTemp(dir, pattern string) (markdownfiles.TempFile, error) {
	return os.CreateTemp(dir, pattern) //nolint:wrapcheck // the sink reports the os error as it is, as with its other file calls.
}
