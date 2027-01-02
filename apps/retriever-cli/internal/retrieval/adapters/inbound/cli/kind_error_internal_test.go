package cli

import (
	"errors"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestKindErrorCodesCarryTheKindName checks that the JSON error code of a non-Outline kind names that kind, and that the
// rest of the code is the code the Outline error has.
func TestKindErrorCodesCarryTheKindName(t *testing.T) {
	t.Parallel()
	for _, tcase := range errorReasons {
		if errors.Is(tcase.err, errNotConfigured) {
			continue
		}
		outline := errorCode(tcase.err, "outline")
		kiwi := errorCode(contract.KindError{Kind: contract.KindKiwi, Err: tcase.err}, "outline")
		want := strings.Replace(outline, "retriever.outline.", "retriever.kiwi.", 1)
		if kiwi != want {
			t.Errorf("errorCode(KindError kiwi %q) = %q, want %q", tcase.err, kiwi, want)
		}
	}
}

// TestKindErrorCodeForAMissingKeyNamesTheKind checks that a missing key on a kiwi source carries the kiwi prefix.
func TestKindErrorCodeForAMissingKeyNamesTheKind(t *testing.T) {
	t.Parallel()
	err := contract.KindError{Kind: contract.KindKiwi, Err: contract.MissingKeyError{Variable: "EXAMPLE_KIWI_API_KEY"}}
	if got := errorCode(err, "outline"); got != "retriever.kiwi.key_missing" {
		t.Fatalf("errorCode = %q, want retriever.kiwi.key_missing", got)
	}
	if got := errorCode(contract.MissingKeyError{Variable: "EXAMPLE_OUTLINE_API_KEY"}, "outline"); got != "retriever.outline.key_missing" {
		t.Fatalf("Outline errorCode = %q, want retriever.outline.key_missing", got)
	}
}

// TestEveryPublicErrorIsShownWithTheKindNameInTheCLI checks that a non-Outline kind prints the sentinel text with its
// own name, and never the word Outline.
func TestEveryPublicErrorIsShownWithTheKindNameInTheCLI(t *testing.T) {
	t.Parallel()
	for _, sentinel := range contract.PublicErrors() {
		err := contract.KindError{Kind: contract.KindKiwi, Err: sentinel}
		got := publicMessage(err)
		if got != err.Error() {
			t.Errorf("publicMessage(kiwi %q) = %q, want %q", sentinel, got, err.Error())
		}
		if strings.Contains(got, "Outline") {
			t.Errorf("publicMessage(kiwi %q) = %q names Outline", sentinel, got)
		}
	}
}

// TestKindErrorKeepsTheKeyRejectedText checks the owner's case: a rejected Kiwi key is reported for Kiwi.
func TestKindErrorKeepsTheKeyRejectedText(t *testing.T) {
	t.Parallel()
	err := contract.KindError{Kind: contract.KindKiwi, Err: contract.ErrKeyRejected}
	if got := publicMessage(err); got != "Kiwi rejected the API key" {
		t.Fatalf("publicMessage = %q, want %q", got, "Kiwi rejected the API key")
	}
}

// TestNoSourceOfKindNamesItsKind checks that the no-source text comes from the error, so a kiwi command never says
// "no outline source".
func TestNoSourceOfKindNamesItsKind(t *testing.T) {
	t.Parallel()
	err := contract.NoSourceOfKindError{Kind: contract.KindKiwi}
	if got := publicMessage(err); got != "no kiwi source is configured" {
		t.Fatalf("publicMessage = %q, want %q", got, "no kiwi source is configured")
	}
	if !errors.Is(err, contract.ErrNoSourceOfKind) {
		t.Fatalf("NoSourceOfKindError does not match ErrNoSourceOfKind")
	}
	outline := contract.NoSourceOfKindError{Kind: contract.KindOutline}
	if got := publicMessage(outline); got != "no outline source is configured" {
		t.Fatalf("Outline publicMessage = %q, want %q", got, "no outline source is configured")
	}
}
