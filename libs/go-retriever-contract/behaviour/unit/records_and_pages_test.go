package unit_test

import (
	"fmt"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
)

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: A bound argument is read by name, and an unset one reads as zero
func TestRecordsReadBoundArgumentByNameAndUnsetOneReadsAsZero(t *testing.T) {
	t.Parallel()

	args := domain.NewArgs(map[string]any{"limit": 25, "query": "install"})
	cases := []struct {
		name  string
		kind  string
		value any
	}{
		{"limit", "number", 25},
		{"query", "text", "install"},
		{"offset", "number", 0},
		{"missing", "text", ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var got any
			if testCase.kind == "number" {
				got = args.Int(testCase.name)
			} else {
				got = args.String(testCase.name)
			}
			if got != testCase.value {
				t.Errorf("argument %q as %s = %v, want %v", testCase.name, testCase.kind, got, testCase.value)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: Changing the input map later does not change the arguments
func TestRecordsChangingInputMapLaterDoesNotChangeArguments(t *testing.T) {
	t.Parallel()

	input := map[string]any{"query": "install"}
	args := domain.NewArgs(input)
	input["query"] = "other"
	if got := args.String("query"); got != "install" {
		t.Errorf("query = %q, want %q", got, "install")
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: Changing a returned list does not change the arguments
func TestRecordsChangingReturnedListDoesNotChangeArguments(t *testing.T) {
	t.Parallel()

	args := domain.NewArgs(map[string]any{"tags": []string{"a", "b"}})
	readBack := args.Strings("tags")
	if len(readBack) != 2 {
		t.Fatalf("tags = %v, want two items", readBack)
	}
	readBack[0] = "x"
	if got, want := args.Strings("tags"), []string{"a", "b"}; !sameStrings(got, want) {
		t.Errorf("tags = %v, want %v", got, want)
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: A page reports whether more rows follow and where the next one starts
func TestRecordsPageReportsWhetherMoreRowsFollowAndNextOffset(t *testing.T) {
	t.Parallel()

	cases := []struct {
		offset, limit, count int
		more                 bool
		next                 int
	}{
		{0, 2, 2, true, 2},
		{0, 2, 1, false, 1},
		{0, 0, 5, false, 5},
		{10, 25, 25, true, 35},
	}
	for _, testCase := range cases {
		t.Run(fmt.Sprintf("offset %d limit %d count %d", testCase.offset, testCase.limit, testCase.count), func(t *testing.T) {
			t.Parallel()

			record := domain.NewList(nil).WithPage(domain.NewPage(testCase.offset, testCase.limit, testCase.count))
			page, ok := record.Page()
			if !ok {
				t.Fatalf("the record holds no page")
			}
			if page.HasMore != testCase.more {
				t.Errorf("more rows may follow = %v, want %v", page.HasMore, testCase.more)
			}
			if page.NextOffset != testCase.next {
				t.Errorf("next offset = %d, want %d", page.NextOffset, testCase.next)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: A list record keeps the page it was given
func TestRecordsListRecordKeepsPageItWasGiven(t *testing.T) {
	t.Parallel()

	items := []domain.Record{
		domain.NewRecord(domain.Field{Name: "name", Value: "Engineering"}),
		domain.NewRecord(domain.Field{Name: "name", Value: "Support"}),
	}
	list := domain.NewList(items).WithPage(domain.NewPage(0, 2, 2))
	page, ok := list.Page()
	if !ok {
		t.Fatalf("the page is absent, want it present")
	}
	if page.Offset != 0 {
		t.Errorf("page offset = %d, want 0", page.Offset)
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: A record that is not a list reports no page
func TestRecordsRecordThatIsNotListReportsNoPage(t *testing.T) {
	t.Parallel()

	record := domain.NewRecord(domain.Field{Name: "name", Value: "Engineering"})
	if _, ok := record.Page(); ok {
		t.Errorf("a page is present, want none")
	}
}

// @scenario specs/libs/go-retriever-contract/behaviours/records-and-pages.feature: A record field is read by name, and a missing field is absent
func TestRecordsFieldIsReadByNameAndMissingFieldIsAbsent(t *testing.T) {
	t.Parallel()

	record := domain.NewRecord(
		domain.Field{Name: "name", Value: "Engineering"},
		domain.Field{Name: "count", Value: 3},
	)
	cases := []struct {
		name   string
		want   any
		absent bool
	}{
		{"name", "Engineering", false},
		{"count", 3, false},
		{"owner", nil, true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			value, found := record.Get(testCase.name)
			if testCase.absent {
				if found {
					t.Errorf("field %q is present with %v, want absent", testCase.name, value)
				}
				return
			}
			if !found || value != testCase.want {
				t.Errorf("field %q = %v (present %v), want %v", testCase.name, value, found, testCase.want)
			}
		})
	}
}
