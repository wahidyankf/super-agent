package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// kindSource returns one source of the given kind, with the endpoint and key name of the catalog.
func kindSource(t *testing.T, kind, id, host, credential string) contract.Source {
	t.Helper()
	sid, err := contract.NewSourceID(id)
	if err != nil {
		t.Fatal(err)
	}
	knd, err := contract.NewSourceKind(kind)
	if err != nil {
		t.Fatal(err)
	}
	tags, err := contract.NewTagSet("testing")
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := contract.NewEndpoint("https://" + host)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := contract.NewCredentialRef(credential)
	if err != nil {
		t.Fatal(err)
	}
	return contract.NewSource(sid, knd, tags, endpoint, ref)
}

// threeKindService returns a catalog with an Outline source, a Kiwi source, and a Jira source with its identity name.
// Every gateway answers from gw.
func threeKindService(t *testing.T, gateway *fakeGateway) sources.Service {
	t.Helper()
	identity, err := contract.NewIdentityRef("EXAMPLE_JIRA_EMAIL")
	if err != nil {
		t.Fatal(err)
	}
	jira := kindSource(t, "jira", "jira", "jira.example.test", "EXAMPLE_JIRA_API_TOKEN").WithIdentity(identity)
	return serviceWith(t, gateway,
		mustSource(t, "outline"),
		kindSource(t, "kiwi", "kiwi", "kiwi.example.test", "EXAMPLE_KIWI_API_KEY"),
		jira,
	)
}

// TestKindsOtherThanOutlineAddNoTool checks that a catalog with Kiwi and Jira sources offers exactly the tools of an
// Outline-only catalog.
func TestKindsOtherThanOutlineAddNoTool(t *testing.T) {
	t.Parallel()
	outlineOnly := serviceWith(t, &fakeGateway{}, mustSource(t, "outline"))
	all := threeKindService(t, &fakeGateway{})
	want, err := RegisteredTools(outlineOnly, nil)
	if err != nil {
		t.Fatalf("RegisteredTools(outline only): %v", err)
	}
	got, err := RegisteredTools(all, nil)
	if err != nil {
		t.Fatalf("RegisteredTools(three kinds): %v", err)
	}
	if !slices.Equal(sortedNames(got), sortedNames(want)) {
		t.Fatalf("the three-kind catalog offers %v, want the outline tools %v", sortedNames(got), sortedNames(want))
	}
}

// TestListSourcesShowsTheKiwiAndJiraSources checks that list_sources lists every source with its kind and tags.
func TestListSourcesShowsTheKiwiAndJiraSources(t *testing.T) {
	t.Parallel()
	out, _, err := listSources(context.Background(), threeKindService(t, &fakeGateway{}), listSourcesIn{})
	if err != nil {
		t.Fatalf("list_sources: %v", err)
	}
	seen := map[string]string{}
	for _, row := range out.Sources {
		seen[row.ID] = row.Kind
	}
	if seen["kiwi"] != "kiwi" || seen["jira"] != "jira" || seen["outline"] != "outline" {
		t.Fatalf("list_sources kinds = %v, want outline, kiwi, and jira", seen)
	}
}

// TestOutlineToolRefusesAKiwiSource checks that an Outline tool given a Kiwi source is refused with the wrong-kind text,
// before any request.
func TestOutlineToolRefusesAKiwiSource(t *testing.T) {
	t.Parallel()
	row, ok := operations.Lookup(contract.OpCollectionsList)
	if !ok {
		t.Fatal("collections.list is not in the catalog")
	}
	gateway := &fakeGateway{}
	req := &sdk.CallToolRequest{Params: &sdk.CallToolParamsRaw{Arguments: json.RawMessage(`{"source":"kiwi"}`)}}
	_, _, _, public := runOperation(context.Background(), threeKindService(t, gateway), row, req) //nolint:dogsled // the test reads only the public error.
	if public == nil || public.Error() != "the source is of another kind" {
		t.Fatalf("public error = %v, want %q", public, "the source is of another kind")
	}
	if gateway.calls != 0 {
		t.Fatalf("the gateway was called %d times, want none", gateway.calls)
	}
}
