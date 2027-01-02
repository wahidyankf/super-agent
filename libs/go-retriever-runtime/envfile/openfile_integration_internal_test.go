//go:build integration

package envfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// newReal builds Credentials over the real files, the way the composition root does: os.DirFS of the env file's folder
// and os.SameFile. The lookup holds only the variables of values, so no variable of the caller's environment reaches a
// test.
func newReal(path string, values map[string]string) (*Credentials, error) {
	return NewWithFiles(path, envOf(values), Files{FS: os.DirFS(filepath.Dir(path)), SameFile: os.SameFile})
}

// envOf returns a lookup that holds only the variables of values.
func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// TestAMissingRealFolderIsAMissingKey checks the real files on a path that does not exist: the key is reported as
// missing, with no error from the file calls and no value.
func TestAMissingRealFolderIsAMissingKey(t *testing.T) {
	t.Parallel()

	c, err := newReal("/nonexistent-retriever-test-folder/.env.local", nil)
	if err != nil {
		t.Fatalf("newReal error = %v", err)
	}
	_, err = c.APIKey(outlineKeyRef(t))
	if _, ok := errors.AsType[contract.MissingKeyError](err); !ok {
		t.Fatalf("APIKey error = %v, want a MissingKeyError", err)
	}
}
