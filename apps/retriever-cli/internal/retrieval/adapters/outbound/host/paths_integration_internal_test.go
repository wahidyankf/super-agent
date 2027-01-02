//go:build integration

package host

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRegularFileExistsIsFalseForADirectoryAndTrueForAFile checks the existence rule the path resolution uses.
func TestRegularFileExistsIsFalseForADirectoryAndTrueForAFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "sources.yml")
	if RegularFileExists(dir) || RegularFileExists(file) {
		t.Fatal("a directory or a missing file must not count as a regular file")
	}
	if err := os.WriteFile(file, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !RegularFileExists(file) {
		t.Fatal("a regular file must count as present")
	}
}

// TestRealDirAndSymlinkChecks checks the folder checks the profile resolution uses: a folder counts, a file and a
// symbolic link do not, and only the link reports as a link.
func TestRealDirAndSymlinkChecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "sources.yml")
	if err := os.WriteFile(file, []byte("version: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if !RealDirExists(dir) || RealDirExists(file) || RealDirExists(link) || RealDirExists(filepath.Join(dir, "missing")) {
		t.Fatal("RealDirExists must accept only the folder")
	}
	if RealSymlinkExists(dir) || RealSymlinkExists(file) || !RealSymlinkExists(link) {
		t.Fatal("RealSymlinkExists must accept only the link")
	}
}
