package cli

import (
	"fmt"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestInvalidIdentityIsShownWithItsVariableNameOnly checks the terminal text of a malformed e-mail variable: the variable name, and never the value, directly or wrapped.
func TestInvalidIdentityIsShownWithItsVariableNameOnly(t *testing.T) {
	t.Parallel()
	const want = "EXAMPLE_JIRA_EMAIL is not a valid e-mail address"
	err := contract.InvalidIdentityError{Variable: "EXAMPLE_JIRA_EMAIL"}
	if got := publicMessage(err); got != want {
		t.Fatalf("publicMessage = %q, want %q", got, want)
	}
	if got := publicMessage(fmt.Errorf("load: %w", err)); got != want {
		t.Fatalf("publicMessage(wrapped) = %q, want %q", got, want)
	}
}

// TestInvalidIdentityHasItsOwnErrorCode checks that a malformed e-mail variable has a JSON error code of its own, distinct
// from the missing-key code.
func TestInvalidIdentityHasItsOwnErrorCode(t *testing.T) {
	t.Parallel()
	if got := errorCode(contract.InvalidIdentityError{Variable: "EXAMPLE_JIRA_EMAIL"}, "outline"); got != "retriever.outline.identity_invalid" {
		t.Fatalf("errorCode = %q, want retriever.outline.identity_invalid", got)
	}
}
