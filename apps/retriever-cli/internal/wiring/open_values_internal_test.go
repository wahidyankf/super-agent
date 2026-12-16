package wiring

import (
	"io"
	"testing"
)

// TestOpenValuesFileOpensAFileAndRefusesAMissingOne checks the opener of --values. It reads run.go, which sits in the
// package folder, so the test writes no file and uses no operating-system call of its own.
func TestOpenValuesFileOpensAFileAndRefusesAMissingOne(t *testing.T) {
	t.Parallel()

	file, err := openValuesFile("run.go")
	if err != nil {
		t.Fatalf("openValuesFile(run.go) = %v", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, 16))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil || len(raw) != 16 {
		t.Fatalf("read %d bytes, read %v, close %v; want 16 bytes", len(raw), readErr, closeErr)
	}
	if _, err := openValuesFile("no-such-values-file.json"); err == nil {
		t.Fatal("a missing file opened without error")
	}
}
