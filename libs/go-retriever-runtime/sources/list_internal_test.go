package sources

import (
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
)

// listCatalog holds two outline sources, one with tags company and wiki, one with engineering and wiki.
func listCatalog(t *testing.T) domain.Catalog {
	t.Helper()
	cat, err := domain.NewCatalog([]domain.Source{
		listSource(t, "outline", "https://docs.example.com", "COMPANY_API_KEY", "company", "wiki"),
		listSource(t, "outline-engineering", "https://wiki.example.com", "ENGINEERING_API_KEY", "engineering", "wiki"),
	})
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return cat
}

// listSource returns one outline source, failing the test when a value breaks its rule.
func listSource(t *testing.T, id, endpoint, key string, tags ...string) domain.Source {
	t.Helper()
	ident, err := domain.NewSourceID(id)
	if err != nil {
		t.Fatalf("NewSourceID(%q): %v", id, err)
	}
	host, err := domain.NewEndpoint(endpoint)
	if err != nil {
		t.Fatalf("NewEndpoint(%q): %v", endpoint, err)
	}
	ref, err := domain.NewCredentialRef(key)
	if err != nil {
		t.Fatalf("NewCredentialRef(%q): %v", key, err)
	}
	return domain.NewSource(ident, domain.KindOutline, mustTagSet(t, tags...), host, ref)
}

func TestListSourcesReturnsIDKindAndTags(t *testing.T) {
	t.Parallel()

	got := ListSources(listCatalog(t), domain.SourceFilter{Tags: mustTagSet(t)})
	if len(got) != 2 || got[0].ID != "outline" || got[1].ID != "outline-engineering" {
		t.Fatalf("ListSources = %+v", got)
	}
	if strings.Join(got[1].Tags, ",") != "engineering,wiki" {
		t.Fatalf("tags = %v", got[1].Tags)
	}
}

func TestListSourcesAppliesKindAndAllOfTags(t *testing.T) {
	t.Parallel()

	outline := domain.KindOutline
	cases := []struct {
		name   string
		filter domain.SourceFilter
		want   string
	}{
		{name: "no filter", filter: domain.SourceFilter{Tags: mustTagSet(t)}, want: "outline,outline-engineering"},
		{name: "the kind only", filter: domain.SourceFilter{Kind: &outline, Tags: mustTagSet(t)}, want: "outline,outline-engineering"},
		{name: "one tag", filter: domain.SourceFilter{Tags: mustTagSet(t, "wiki")}, want: "outline,outline-engineering"},
		{name: "two tags, all of them", filter: domain.SourceFilter{Tags: mustTagSet(t, "wiki", "engineering")}, want: "outline-engineering"},
		{name: "two tags, no source has both", filter: domain.SourceFilter{Tags: mustTagSet(t, "company", "engineering")}, want: ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var ids []string
			for _, s := range ListSources(listCatalog(t), testCase.filter) {
				ids = append(ids, s.ID)
			}
			if got := strings.Join(ids, ","); got != testCase.want {
				t.Fatalf("ids = %q, want %q", got, testCase.want)
			}
		})
	}
}
