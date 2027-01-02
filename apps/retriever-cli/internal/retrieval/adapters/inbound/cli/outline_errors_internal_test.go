package cli

import (
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// genericCode is the code of an error that no entry names. A public error must never fall back to it (finding M1).
const genericCode = "retriever.outline.failed"

// TestEveryPublicErrorHasItsOwnCode checks that each public error has a JSON error code of its own, and that none of
// them falls back to the generic code.
func TestEveryPublicErrorHasItsOwnCode(t *testing.T) {
	t.Parallel()
	seen := map[string]error{}
	for _, err := range contract.PublicErrors() {
		code := errorCode(err, "outline")
		if code == genericCode {
			t.Errorf("%q has the generic code %s; add it to errorReasons", err, genericCode)
		}
		if other, dup := seen[code]; dup {
			t.Errorf("%q and %q share the code %s", err, other, code)
		}
		seen[code] = err
	}
}

// TestEveryPublicErrorIsShownWithItsOwnText checks that a public error reaches the terminal with its fixed text, and
// never with the generic text.
func TestEveryPublicErrorIsShownWithItsOwnText(t *testing.T) {
	t.Parallel()
	for _, err := range contract.PublicErrors() {
		if got := publicMessage(err); got != err.Error() {
			t.Errorf("publicMessage(%q) = %q, want the error's own text", err, got)
		}
	}
}

// TestEveryReasonNamesAPublicError checks that the reason table holds no error the domain does not list as public,
// so a table entry can never be shown while the public list hides it.
func TestEveryReasonNamesAPublicError(t *testing.T) {
	t.Parallel()
	public := map[error]bool{}
	for _, err := range contract.PublicErrors() {
		public[err] = true
	}
	for _, entry := range errorReasons {
		if errors.Is(entry.err, errNotConfigured) || errors.Is(entry.err, errConfirmRequired) || errors.Is(entry.err, errConfirmMismatch) {
			// The CLI owns these refusals, so the domain does not list them.
			continue
		}
		if !public[entry.err] {
			t.Errorf("errorReasons names %q, which contract.PublicErrors does not list", entry.err)
		}
	}
}
