//go:build integration

package host

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestOpenersBuildTheReadersWithoutReadingTheDisk checks the real openers on absolute paths. Building a reader or a loader
// reads nothing: the file is read only when a lookup or a load runs, so this test touches no file. The real openers call
// package os, so the test carries the integration tag.
func TestOpenersBuildTheReadersWithoutReadingTheDisk(t *testing.T) {
	t.Parallel()
	if _, err := OpenCatalog("/work/project/sources.yml", contract.BuiltinKinds()); err != nil {
		t.Fatalf("OpenCatalog error = %v, want nil", err)
	}
	if _, err := OpenEnvFile("/work/project/.env.local", func(string) string { return "" }); err != nil {
		t.Fatalf("OpenEnvFile error = %v, want nil", err)
	}
}

// TestRealDiskPathChecksAgreeWithTheWorkingTree checks the three path checks against the real disk: a missing path is none
// of them, a folder is a folder and not a file or a link, and a file is a file. The checks read the disk through their
// stat seams, and the default seams are the real calls, so this test is the one that reads the working tree.
func TestRealDiskPathChecksAgreeWithTheWorkingTree(t *testing.T) {
	t.Parallel()
	if RegularFileExists("definitely-not-a-retriever-file") || RegularFileExists(".") {
		t.Fatal("RegularFileExists accepts a missing path or a folder on the real disk")
	}
	if !RealDirExists(".") || RealDirExists("definitely-not-a-retriever-file") || RealDirExists("disk_open_internal_test.go") {
		t.Fatal("RealDirExists accepts only the working folder on the real disk")
	}
	if RealSymlinkExists(".") || RealSymlinkExists("disk_open_internal_test.go") || RealSymlinkExists("definitely-not-a-retriever-file") {
		t.Fatal("RealSymlinkExists accepts a folder, a file, or a missing path on the real disk")
	}
}
