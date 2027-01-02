package wiring

import (
	"errors"
	"net/http"
	"net/netip"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// attachmentSource returns an Outline source for the resolver tests, or a source of kind when kind is given.
func attachmentSource(t *testing.T, kind contract.SourceKind) contract.Source {
	t.Helper()
	sourceID, err := contract.NewSourceID("outline")
	if err != nil {
		t.Fatalf("source ID: %v", err)
	}
	endpoint, err := contract.NewEndpoint("https://docs.example.test")
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}
	ref, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatalf("credential: %v", err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		t.Fatalf("tags: %v", err)
	}
	return contract.NewSource(sourceID, kind, tags, endpoint, ref)
}

func TestAttachmentResolverRefusesASourceOfAnotherKind(t *testing.T) {
	t.Parallel()
	r := attachmentResolver{creds: &envfile.Credentials{}, eng: engineSeam{network: oshost.Network()}}

	if _, err := r.Store(attachmentSource(t, contract.KindKiwi)); !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("error = %v; want ErrUnsupportedSource", err)
	}
}

func TestAttachmentResolverWithoutANetworkOrSeamRefusesTheStore(t *testing.T) {
	t.Parallel()
	r := attachmentResolver{creds: &envfile.Credentials{}}

	if store, err := r.Store(attachmentSource(t, contract.KindOutline)); err == nil || store != nil {
		t.Fatalf("store %v, error %v; want no store and an error", store, err)
	}
}

func TestAttachmentResolverWithTheSeamUsesItsBase(t *testing.T) {
	t.Parallel()
	r := attachmentResolver{
		creds: &envfile.Credentials{},
		seam:  seamConfig{base: "https://" + netip.AddrFrom4([4]byte{127, 0, 0, 1}).String() + ":9", client: &http.Client{}, on: true},
	}

	store, err := r.Store(attachmentSource(t, contract.KindOutline))
	if err != nil || store == nil {
		t.Fatalf("store %v, error %v; want a store on the seam base", store, err)
	}
}

func TestAttachmentResolverWithTheNetworkBuildsAStore(t *testing.T) {
	t.Parallel()
	r := attachmentResolver{creds: &envfile.Credentials{}, eng: engineSeam{network: oshost.Network()}}

	store, err := r.Store(attachmentSource(t, contract.KindOutline))
	if err != nil || store == nil {
		t.Fatalf("store %v, error %v; want a store on the real network", store, err)
	}
}
