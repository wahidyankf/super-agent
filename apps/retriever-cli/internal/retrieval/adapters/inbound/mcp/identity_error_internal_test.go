package mcp

import (
	"fmt"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestInvalidIdentityGivesAFixedTextForTheModel checks that a malformed e-mail variable reaches a model with a fixed text
// that names no variable, because the name of a credential or an identity is never shown to a model.
func TestInvalidIdentityGivesAFixedTextForTheModel(t *testing.T) {
	t.Parallel()
	const want = "the e-mail address for this source is not valid"
	err := contract.InvalidIdentityError{Variable: "EXAMPLE_JIRA_EMAIL"}
	for _, e := range []error{err, fmt.Errorf("load: %w", err)} {
		class, public := publicError(e)
		if public == nil || public.Error() != want {
			t.Fatalf("publicError(%v) = %v, want %q", e, public, want)
		}
		if class != "invalid identity" {
			t.Fatalf("outcome class = %q, want invalid identity", class)
		}
		if strings.Contains(public.Error(), "EXAMPLE_JIRA_EMAIL") {
			t.Fatal("the public error names the variable")
		}
	}
}
