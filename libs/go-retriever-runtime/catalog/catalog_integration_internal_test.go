//go:build integration

package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// loadRealFile loads the catalog file at path from the real file system, through the folder FS the composition root
// passes: os.DirFS of the file's folder and os.SameFile.
func loadRealFile(t *testing.T, path string) (contract.Catalog, error) {
	t.Helper()
	l, err := NewWithFiles(path, Files{FS: os.DirFS(filepath.Dir(path)), SameFile: os.SameFile}, contract.BuiltinKinds())
	if err != nil {
		t.Fatalf("NewWithFiles(%q): %v", path, err)
	}
	return l.Load()
}

func TestSymlinkAndFolderAreRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere.yml")
	if err := os.WriteFile(target, []byte(oneSource), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}
	link := filepath.Join(dir, "sources.yml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := loadRealFile(t, link); err == nil || !strings.HasPrefix(err.Error(), catalogPrefix) {
		t.Fatalf("symlink error = %v", err)
	}

	folder := filepath.Join(t.TempDir(), "sources.yml")
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := loadRealFile(t, folder); err == nil || !strings.Contains(err.Error(), "must be a regular file") {
		t.Fatalf("folder error = %v", err)
	}
}

func TestUnreadableCatalogIsAnError(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "sources.yml")
	if err := os.WriteFile(file, []byte(oneSource), 0o600); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(file, 0o600); err != nil {
			t.Errorf("restore the mode: %v", err)
		}
	})
	if _, err := loadRealFile(t, file); err == nil || !strings.HasPrefix(err.Error(), catalogPrefix) {
		t.Fatalf("unreadable catalog error = %v", err)
	}
}
