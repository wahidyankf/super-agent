package registry

import (
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestReaderReportsABuildFailure checks that a source which cannot be built is reported by Reader, not hidden as a missing
// capability.
func TestReaderReportsABuildFailure(t *testing.T) {
	t.Parallel()

	src := sourceAt(t, "outline", "docs.example.com", "A_API_KEY")
	if _, err := New(map[contract.SourceKind]Builder{}).Reader(src); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("Reader error = %v, want ErrUnsupportedSource", err)
	}
}
