package outline

import (
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

func TestCollectionFlagReadsIDAndNameInListingOrder(t *testing.T) {
	t.Parallel()

	flags := collectionFlag{}

	for _, value := range []string{"c1=Engineering", "c2=R&D = Drafts"} {
		if err := flags.Set(value); err != nil {
			t.Fatalf("Set(%q): %v", value, err)
		}
	}

	want := []outlinestub.Collection{{ID: "c1", Name: "Engineering"}, {ID: "c2", Name: "R&D = Drafts"}}
	if len(flags) != len(want) || flags[0] != want[0] || flags[1] != want[1] {
		t.Fatalf("collections = %v, want %v", flags, want)
	}
}

func TestCollectionFlagRefusesAValueWithNoIDOrName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "no separator", value: "no-equals-sign", want: `-collection wants id=name, got "no-equals-sign"`},
		{name: "empty id", value: "=Engineering", want: `-collection wants id=name, got "=Engineering"`},
		{name: "empty name", value: "c1=", want: `-collection wants id=name, got "c1="`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			flags := collectionFlag{}
			err := flags.Set(testCase.value)
			if err == nil || err.Error() != testCase.want {
				t.Fatalf("Set(%q) returned %v, want %q", testCase.value, err, testCase.want)
			}
			if len(flags) != 0 {
				t.Fatalf("Set(%q) stored %v after refusing it", testCase.value, flags)
			}
		})
	}
}

func TestCollectionFlagPrintsItsCollectionsAsTheFlagValue(t *testing.T) {
	t.Parallel()

	flags := collectionFlag{{ID: "c1", Name: "Engineering"}}

	if got, want := flags.String(), "[{c1 Engineering}]"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
}
