package cli

import (
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestTypedFailuresKeepTheirTextAndTheirCode checks each typed failure that a command can return from a flag or a source
// lookup: its printed text is the typed text, and its JSON code names the reason.
func TestTypedFailuresKeepTheirTextAndTheirCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		text string
		code string
	}{
		{
			name: "usage",
			err:  usageError{msg: "the --port value is out of range"},
			text: "the --port value is out of range",
			code: "retriever.outline.usage_invalid_argument",
		},
		{
			name: "catalog",
			err:  contract.CatalogError{Message: "the source catalog is invalid", Cause: nil},
			text: "the source catalog is invalid",
			code: "retriever.outline.catalog_invalid",
		},
		{
			name: "unknown source",
			err:  contract.UnknownSourceError{ID: "example"},
			text: `unknown source "example"; run retriever sources list`,
			code: "retriever.outline.unknown_source",
		},
		{
			name: "ambiguous source",
			err:  contract.AmbiguousSourceError{Kind: contract.KindOutline, IDs: []string{"a", "b"}},
			text: "more than one outline source exists (a, b); pass --source <id>",
			code: "retriever.outline.ambiguous_source",
		},
	}
	for _, c := range cases {
		if got := publicMessage(c.err); got != c.text {
			t.Errorf("%s: publicMessage = %q, want %q", c.name, got, c.text)
		}
		if got := errorCode(c.err, "outline"); got != c.code {
			t.Errorf("%s: errorCode = %q, want %q", c.name, got, c.code)
		}
	}
}

// TestAnErrorThatNamesAKindKeepsIt checks that withKind does not wrap an error that already names its kind, and wraps a
// plain error of another kind so its text and code carry that kind.
func TestAnErrorThatNamesAKindKeepsIt(t *testing.T) {
	t.Parallel()
	named := contract.KindError{Kind: contract.KindKiwi, Err: errors.New("the case is missing")}
	if got := withKind(contract.KindJira, named); !errors.Is(got, named) {
		t.Fatalf("an error that names a kind must keep it, got %v", got)
	}
	plain := errors.New("the case is missing")
	wrapped := withKind(contract.KindKiwi, plain)
	var kindErr contract.KindError
	if !errors.As(wrapped, &kindErr) || kindErr.Kind != contract.KindKiwi {
		t.Fatalf("a plain error of kind kiwi must name the kind, got %v", wrapped)
	}
}
