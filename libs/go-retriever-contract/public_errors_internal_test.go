package contract

import (
	"errors"
	"testing"
)

// TestPublicErrorsAreDistinctNonEmptySentinels checks the shared list: every entry has a fixed, non-empty text, no
// entry is listed twice, and a caller that changes its copy does not change the next one.
func TestPublicErrorsAreDistinctNonEmptySentinels(t *testing.T) {
	t.Parallel()

	list := PublicErrors()
	if len(list) == 0 {
		t.Fatal("PublicErrors is empty")
	}
	seen := map[error]bool{}
	for _, entry := range list {
		if entry == nil || entry.Error() == "" {
			t.Fatalf("PublicErrors holds an empty entry: %v", entry)
		}
		if seen[entry] {
			t.Fatalf("PublicErrors lists %q twice", entry)
		}
		seen[entry] = true
	}
	list[0] = errors.New("changed by the caller")
	if PublicErrors()[0] == list[0] { //nolint:errorlint // the test checks that the slice is a copy, by identity.
		t.Fatal("PublicErrors returns a shared slice")
	}
}
