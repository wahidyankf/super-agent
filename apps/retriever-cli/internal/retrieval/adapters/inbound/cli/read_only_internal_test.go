package cli

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestReadOnlyRefusalHasItsCodeExitStatusAndNoRetry checks the failure of a write in read-only mode: its code names the
// area and the reason, it exits 2, and it is not retryable, because only a change of setting lets it run.
func TestReadOnlyRefusalHasItsCodeExitStatusAndNoRetry(t *testing.T) {
	t.Parallel()

	if got := errorCode(contract.ErrReadOnly, "outline"); got != "retriever.outline.read_only" {
		t.Fatalf("errorCode = %q, want retriever.outline.read_only", got)
	}
	if got := exitStatusOf(contract.ErrReadOnly); got != exitFailed {
		t.Fatalf("exitStatusOf = %d, want %d", got, exitFailed)
	}
	if retryable(contract.ErrReadOnly) {
		t.Fatal("a read-only refusal is retryable, want not retryable")
	}
}
