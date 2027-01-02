package catalog

import (
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// errFault is the fault a test makes one file step return.
var errFault = errors.New("injected file fault")

// fakeStatInfo is a file description with a fixed mode. It is not an os file, so os.SameFile never treats it as the
// same file as another description.
type fakeStatInfo struct {
	mode fs.FileMode
}

func (i fakeStatInfo) Name() string       { return "sources.yml" }
func (i fakeStatInfo) Size() int64        { return 0 }
func (i fakeStatInfo) Mode() fs.FileMode  { return i.mode }
func (i fakeStatInfo) ModTime() time.Time { return time.Time{} }
func (i fakeStatInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fakeStatInfo) Sys() any           { return nil }

// fakeOpened is an open catalog file whose reads, description, and close are set by the test.
type fakeOpened struct {
	r       io.Reader
	info    fs.FileInfo
	statErr error
}

func (f *fakeOpened) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *fakeOpened) Stat() (fs.FileInfo, error) { return f.info, f.statErr }
func (f *fakeOpened) Close() error               { return nil }

// failingReader is a reader that always fails, so the read of a catalog file can fail on demand.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errFault }

// fakeFS is an in-memory fs.FS whose calls are fakes. The check of a load is fs.Lstat, which falls back to Stat for an
// FS with no link support, so Stat answers the check and Open answers the open. A unit test reads no real file.
type fakeFS struct {
	info    fs.FileInfo
	statErr error
	file    fs.File
	openErr error
}

func (f fakeFS) Stat(string) (fs.FileInfo, error) { return f.info, f.statErr }
func (f fakeFS) Open(string) (fs.File, error)     { return f.file, f.openErr }

// sameFake reports whether two fake descriptions are the same file. os.SameFile matches only real descriptions, so a unit
// test compares its fake descriptions by value instead.
func sameFake(a, b fs.FileInfo) bool { return a == b }

// loadFaultCase is one failing file step of a load: the file calls that fail it and the rule the error must name.
type loadFaultCase struct {
	name  string
	files Files
	want  string
}

// loadFaultCases returns a case for each file step of a load that can fail.
func loadFaultCases() []loadFaultCase {
	regular := fakeStatInfo{mode: 0o644}
	same := fakeStatInfo{mode: 0o600}
	return []loadFaultCase{
		{
			name: "a check that fails for a reason other than a missing file is reported",
			files: Files{
				FS:       fakeFS{statErr: errFault},
				SameFile: nil,
			},
			want: "could not check the file",
		},
		{
			name: "a file that cannot be opened is reported",
			files: Files{
				FS:       fakeFS{info: regular, openErr: errFault},
				SameFile: nil,
			},
			want: "could not open the file",
		},
		{
			name: "a file whose description fails after it opens is reported",
			files: Files{
				FS:       fakeFS{info: regular, file: &fakeOpened{r: strings.NewReader("a: 1"), info: regular, statErr: errFault}},
				SameFile: nil,
			},
			want: "could not check the file",
		},
		{
			name: "a file that changes between the check and the open is reported",
			files: Files{
				FS:       fakeFS{info: regular, file: &fakeOpened{r: strings.NewReader("a: 1"), info: fakeStatInfo{mode: 0o640}}},
				SameFile: nil,
			},
			want: "changed while it was being opened",
		},
		{
			name: "a file that cannot be read is reported",
			files: Files{
				FS:       fakeFS{info: same, file: &fakeOpened{r: failingReader{}, info: same}},
				SameFile: nil,
			},
			want: "could not read the file",
		},
		{
			name: "a path that names a folder is refused before any file opens",
			files: Files{
				FS:       fakeFS{info: fakeStatInfo{mode: fs.ModeDir | 0o755}},
				SameFile: nil,
			},
			want: "must be a regular file, not a symlink or a folder",
		},
	}
}

// TestALoadFaultIsReportedAsACatalogErrorNamingItsStep checks that each file step that fails returns a catalog error that
// names the step and never the file, so a path or a value never reaches the message.
func TestALoadFaultIsReportedAsACatalogErrorNamingItsStep(t *testing.T) {
	t.Parallel()

	tests := loadFaultCases()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			files := testCase.files
			files.SameFile = sameFake
			loader := &Loader{path: "/work/project/sources.yml", files: files, kinds: contract.BuiltinKinds(), digests: nil, pinned: nil, profile: ""}
			_, err := loader.Load()
			var catalogErr contract.CatalogError
			if !errors.As(err, &catalogErr) || catalogErr.Message != "sources catalog: "+testCase.want {
				t.Fatalf("Load error = %v; want the catalog rule %q", err, testCase.want)
			}
		})
	}
}

// TestAFaultInTheCatalogRuleIsNamedAsAnInvalidSource checks the fallback texts of the rule maps. A rule that no case
// names must say so, and never pass a wrong rule through.
func TestAFaultInTheCatalogRuleIsNamedAsAnInvalidSource(t *testing.T) {
	t.Parallel()

	if got := fieldRule(errFault); got != "invalid" {
		t.Fatalf("fieldRule of an unknown fault = %q, want %q", got, "invalid")
	}
	if got := invariantRule(errFault); got != "invalid" {
		t.Fatalf("invariantRule of an unknown fault = %q, want %q", got, "invalid")
	}
	if got := catalogFault(errFault); got.Error() != "sources catalog: sources: invalid" {
		t.Fatalf("catalogFault of an unknown fault = %q, want the generic invalid rule", got.Error())
	}
	if got := catalogFault(contract.ErrTooManySources); got.Error() != "sources catalog: sources: "+contract.ErrTooManySources.Error() {
		t.Fatalf("catalogFault of too many sources = %q", got.Error())
	}
}
