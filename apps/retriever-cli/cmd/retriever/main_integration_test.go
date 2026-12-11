//go:build integration

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// exampleCatalog is the example sources catalog of the app, relative to this package.
const exampleCatalog = "../../examples/sources.example.yml"

// TestMainExitsWithTheStatusOfRun checks the process boundary: the binary exits 0 for --version. The test runs itself
// as a child process, so os.Exit does not end the test run.
func TestMainExitsWithTheStatusOfRun(t *testing.T) {
	t.Parallel()
	if os.Getenv("RETRIEVER_MAIN_CHILD") == "1" {
		os.Args = []string{"retriever", "--version"}
		main()
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMainExitsWithTheStatusOfRun$")
	cmd.Env = append(os.Environ(),
		"RETRIEVER_MAIN_CHILD=1",
		"RETRIEVER_CATALOG="+absPath(t, exampleCatalog),
		"RETRIEVER_ENV_FILE="+filepath.Join(t.TempDir(), ".env.local"),
	)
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
