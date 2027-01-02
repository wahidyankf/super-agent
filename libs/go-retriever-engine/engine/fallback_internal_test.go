package engine

import (
	"context"
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// TestRunFallbackTargetWithoutATargetFailsClosed checks the defensive guard of the fallback target: an engine whose
// operations hold no target, which the loader refuses before any engine is built, still fails closed with
// unsupported operation instead of running a request it cannot render.
func TestRunFallbackTargetWithoutATargetFailsClosed(t *testing.T) {
	t.Parallel()

	eng := &Engine{ops: map[contract.OperationID]spec.Operation{}} //nolint:exhaustive // the engine holds no operation, so the fallback target is missing
	op := spec.Operation{
		ID:       "example-wiki.docs.meta",
		Fallback: &spec.Fallback{Operation: "example-wiki.docs.export", Fill: []string{"markdown"}, When: spec.FallbackWhen{}},
	}
	budget := 1024
	_, err := eng.runFallbackTarget(context.Background(), op, contract.NewArgs(nil), contract.Record{}, false, &budget)
	if !errors.Is(err, contract.ErrUnsupportedOperation) {
		t.Fatalf("err = %v, want ErrUnsupportedOperation", err)
	}
}
