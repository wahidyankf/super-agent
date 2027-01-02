package contract

import (
	"errors"
	"testing"
)

func TestCheckPageAcceptsTheRangeAndRefusesTheRest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		offset int
		limit  int
		want   error
	}{
		{name: "the first page of the default size", offset: 0, limit: 25},
		{name: "the largest page", offset: 50, limit: 100},
		{name: "a negative offset", offset: -1, limit: 25, want: ErrInvalidOffset},
		{name: "a zero limit", offset: 0, limit: 0, want: ErrInvalidLimit},
		{name: "a limit above one hundred", offset: 0, limit: 101, want: ErrInvalidLimit},
		{name: "a negative limit", offset: 0, limit: -5, want: ErrInvalidLimit},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := CheckPage(testCase.offset, testCase.limit)
			if !errors.Is(got, testCase.want) && (got != nil || testCase.want != nil) {
				t.Fatalf("CheckPage(%d, %d) = %v, want %v", testCase.offset, testCase.limit, got, testCase.want)
			}
		})
	}
}

func TestNewSearchQueryRefusesBlankText(t *testing.T) {
	t.Parallel()

	if _, err := NewSearchQuery(""); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("empty query error = %v, want ErrInvalidQuery", err)
	}
	if _, err := NewSearchQuery(" \t "); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("blank query error = %v, want ErrInvalidQuery", err)
	}
	got, err := NewSearchQuery(" setup ")
	if err != nil || got != " setup " {
		t.Fatalf("NewSearchQuery = %q, %v; want the text unchanged", got, err)
	}
}

func TestOperationUnavailableErrorNamesTheMethodAndMatchesTheSentinel(t *testing.T) {
	t.Parallel()

	err := OperationUnavailableError{Method: "documents.search"}
	want := "this Outline server does not offer documents.search; its version may be older than v1.12.0"
	if err.Error() != want {
		t.Fatalf("Error = %q, want %q", err.Error(), want)
	}
	if !errors.Is(err, ErrOperationUnavailable) {
		t.Fatal("the error does not match ErrOperationUnavailable")
	}
	if errors.Is(err, ErrDocumentNotFound) {
		t.Fatal("the error matches an unrelated sentinel")
	}
}
