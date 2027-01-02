package envfile

import (
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// outlineVariable is the variable that holds the Outline key in the test fixtures.
const outlineVariable = "EXAMPLE_OUTLINE_API_KEY"

// outlineRef returns the credential reference of the Outline key, failing the test when it is invalid.
func outlineRef(t *testing.T) contract.CredentialRef {
	t.Helper()
	ref, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	return ref
}
