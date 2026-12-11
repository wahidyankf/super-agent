package main

import (
	"os"
	"slices"
	"testing"
)

// TestMainRunsTheCommandLineAndExitsWithItsStatus checks that main hands the arguments after the program name to the
// composition root, and exits with the status the root returns. It replaces the exit and the start seams, so the test
// process does not end and no command runs.
//
// It swaps the package's seams, so it runs alone.
//
//nolint:paralleltest // it replaces the package seam exit, which a parallel test would race on.
func TestMainRunsTheCommandLineAndExitsWithItsStatus(t *testing.T) {
	savedExit, savedStart := exit, start
	t.Cleanup(func() { exit, start = savedExit, savedStart })

	var gotArgs []string
	start = func(argv []string, getenv func(string) string) int {
		gotArgs = argv
		if getenv == nil {
			t.Error("main passed no environment lookup")
		}
		return 7
	}
	status := -1
	exit = func(code int) { status = code }

	main()

	if !slices.Equal(gotArgs, os.Args[1:]) {
		t.Fatalf("main passed %q, want the arguments after the program name %q", gotArgs, os.Args[1:])
	}
	if status != 7 {
		t.Fatalf("main exited with %d, want the status 7 that the root returned", status)
	}
}
