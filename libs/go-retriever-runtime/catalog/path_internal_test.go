package catalog

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestNewWithFilesRefusesARelativePath checks that a loader is never built for a path that is not absolute, because the
// catalog folder is the root of the file calls.
func TestNewWithFilesRefusesARelativePath(t *testing.T) {
	t.Parallel()

	if _, err := NewWithFiles("sources.yml", Files{FS: fakeFS{}, SameFile: sameFake}, contract.BuiltinKinds()); err == nil {
		t.Fatal("NewWithFiles of a relative path returned no error")
	}
}
