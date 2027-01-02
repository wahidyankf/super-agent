package graphql

import (
	"fmt"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestInvalidIdentityIsPublicWithItsVariableNameOnly checks the GraphQL text of a malformed e-mail variable: the variable name, never the value, directly or wrapped.
func TestInvalidIdentityIsPublicWithItsVariableNameOnly(t *testing.T) {
	t.Parallel()
	const want = "EXAMPLE_JIRA_EMAIL is not a valid e-mail address"
	err := contract.InvalidIdentityError{Variable: "EXAMPLE_JIRA_EMAIL"}
	for _, e := range []error{err, fmt.Errorf("load: %w", err)} {
		got, ok := publicMessage(e)
		if !ok || got != want {
			t.Fatalf("publicMessage(%v) = %q, %v; want %q, true", e, got, ok, want)
		}
	}
}
