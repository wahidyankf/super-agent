//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// exampleCatalog is the example sources catalog of the app, relative to this package.
const exampleCatalog = "../../examples/sources.example.yml"

// childArg marks the child run. It travels in the argument vector, so no variable of the caller's environment can make
// the test take the child's branch.
const childArg = "retriever-main-child"

// TestMainExitsWithTheStatusOfRun checks the process boundary: the binary exits 0 for --version. The test runs itself
// as a child process, so os.Exit does not end the test run. The child gets only the variables this test gives it.
func TestMainExitsWithTheStatusOfRun(t *testing.T) {
	t.Parallel()
	if slices.Contains(os.Args, childArg) {
		os.Args = []string{"retriever", "--version"}
		main()
		return
	}
	home := t.TempDir()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainExitsWithTheStatusOfRun$", "--", childArg)
	cmd.Env = []string{
		"HOME=" + home,
		"RETRIEVER_CATALOG=" + absPath(t, exampleCatalog),
		"RETRIEVER_ENV_FILE=" + filepath.Join(home, ".env.local"),
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("main child: %v\n%s", err, out)
	}
}

// absPath returns the absolute path of a repository file, so a test can pass it to the path rules.
func absPath(t *testing.T, rel string) string {
	t.Helper()
	abs, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}
