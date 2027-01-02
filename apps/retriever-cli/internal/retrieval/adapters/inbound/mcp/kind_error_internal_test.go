package mcp

import (
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestEveryPublicErrorIsShownWithTheKindNameToTheModel checks that a Kiwi failure reaches the model with the kind's own
// name, and never with the word Outline.
func TestEveryPublicErrorIsShownWithTheKindNameToTheModel(t *testing.T) {
	t.Parallel()
	for _, sentinel := range contract.PublicErrors() {
		err := contract.KindError{Kind: contract.KindKiwi, Err: sentinel}
		_, got := publicError(err)
		if got == nil || got.Error() != err.Error() {
			t.Errorf("publicError(kiwi %q) = %v, want %q", sentinel, got, err.Error())
			continue
		}
		if strings.Contains(got.Error(), "Outline") {
			t.Errorf("publicError(kiwi %q) = %q names Outline", sentinel, got)
		}
	}
}

// TestNoSourceOfKindNamesItsKindToTheModel checks that the no-source text names the kind of the error.
func TestNoSourceOfKindNamesItsKindToTheModel(t *testing.T) {
	t.Parallel()
	_, got := publicError(contract.NoSourceOfKindError{Kind: contract.KindKiwi})
	if got == nil || got.Error() != "no kiwi source is configured" {
		t.Fatalf("publicError = %v, want %q", got, "no kiwi source is configured")
	}
}
