package cli

import (
	"fmt"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// driftSentinel stands in for a raw secret that an upstream error could carry. No terminal text may hold it.
const driftSentinel = "sentinel-key-drift-guard"

// TestEveryPublicErrorShowsItsFixedTextInTheCLI is the drift guard of the safe-error list for the terminal. Every
// sentinel of contract.PublicErrors(), wrapped with a raw secret, must print as its own fixed text.
func TestEveryPublicErrorShowsItsFixedTextInTheCLI(t *testing.T) {
	t.Parallel()
	for _, sentinel := range contract.PublicErrors() {
		t.Run(sentinel.Error(), func(t *testing.T) {
			t.Parallel()
			got := publicMessage(fmt.Errorf("%s: %w", driftSentinel, sentinel))
			if got != sentinel.Error() {
				t.Fatalf("publicMessage = %q, want the fixed text %q", got, sentinel.Error())
			}
			if strings.Contains(got, driftSentinel) {
				t.Fatalf("publicMessage %q carries the raw secret", got)
			}
		})
	}
}
