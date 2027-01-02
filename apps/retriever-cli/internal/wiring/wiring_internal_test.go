package wiring

import (
	"bytes"
	"os"
	"slices"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// emptyEnv reads every variable as unset, so no test seam is on.
func emptyEnv(string) string { return "" }

// TestReadSeamsIsOffWhenNothingIsSet checks that an unset environment turns every test seam off, so each source uses its own
// endpoint.
func TestReadSeamsIsOffWhenNothingIsSet(t *testing.T) {
	t.Parallel()
	seams, err := seamsFromEnv(emptyEnv)
	if err != nil {
		t.Fatalf("seamsFromEnv: %v", err)
	}
	for _, kind := range seamTestKinds {
		if seams[kind].on {
			t.Fatalf("the %s seam is on with an empty environment", kind)
		}
	}
	if err := checkSeams(seams); err != nil {
		t.Fatalf("checkSeams with every seam off: %v", err)
	}
}

// TestStartupFailureWritesOneLineAndExitsTwo checks that a failure before the CLI runs goes to standard error only, and
// that its status is 2, the status of every failure that is not a result (CLI convention 001).
func TestStartupFailureWritesOneLineAndExitsTwo(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	code := startupFailure(&stderr, []string{"sources", "list"}, os.ErrInvalid)
	if code != 2 || stderr.String() != "retriever: "+os.ErrInvalid.Error()+"\n" {
		t.Fatalf("startupFailure = %d with %q, want 2 and one line", code, stderr.String())
	}
}

// TestSourceKindsHaveAStableOrder checks the order the seams are read in, which the startup error reports first.
func TestSourceKindsHaveAStableOrder(t *testing.T) {
	t.Parallel()
	results := oshost.EnvironmentOf(emptyEnv).Seams()
	got := make([]contract.SourceKind, 0, len(results))
	for _, result := range results {
		got = append(got, result.Kind)
	}
	if !slices.Equal(got, seamTestKinds) {
		t.Fatalf("the adapter checks the seams in the order %v, want %v", got, seamTestKinds)
	}
}
