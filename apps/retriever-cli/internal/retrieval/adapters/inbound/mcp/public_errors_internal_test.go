package mcp

import (
	"bytes"
	"fmt"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestEveryPublicErrorReachesTheModelAsItsFixedText is the drift guard of the safe-error list. Every sentinel of
// contract.PublicErrors(), wrapped with a raw secret, must reach the model as its own fixed text, and the secret must
// reach neither the answer nor the log line. A sentinel added to the list is covered here without a new test.
func TestEveryPublicErrorReachesTheModelAsItsFixedText(t *testing.T) {
	t.Parallel()
	for _, sentinel := range contract.PublicErrors() {
		t.Run(sentinel.Error(), func(t *testing.T) {
			t.Parallel()
			wrapped := fmt.Errorf("%s: %w", sentinelKey, sentinel)
			var logs bytes.Buffer
			cs := connect(t, serviceWith(t, &fakeGateway{err: wrapped}, mustSource(t, "outline")), &logs)
			text, isErr := call(t, cs, "list_collections", nil)
			if !isErr || text != sentinel.Error() {
				t.Fatalf("answer is (%v, %q), want the fixed text %q", isErr, text, sentinel.Error())
			}
			assertNoSentinel(t, text, logs.String())
		})
	}
}
