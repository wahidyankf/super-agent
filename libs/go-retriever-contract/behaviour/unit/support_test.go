package unit_test

import (
	"fmt"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// The hosts, the credential names, and the plugin pin that the scenarios use.
const (
	outlineHost    = "docs.example.test"
	outlineKey     = "OUTLINE_API_KEY"
	kiwiHost       = "kiwi.example.test"
	kiwiKey        = "KIWI_API_KEY"
	collectionUUID = "550e8400-e29b-41d4-a716-446655440000"
	validPluginPin = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

// sourceSpec is the text that one valid source of a scenario is built from.
type sourceSpec struct {
	kind       contract.SourceKind
	id         string
	host       string
	credential string
	tags       []string
}

// outlineSpec returns the text of an outline source with the given ID, on the Outline host with its credential name.
func outlineSpec(id string, tags ...string) sourceSpec {
	return sourceSpec{kind: contract.KindOutline, id: id, host: outlineHost, credential: outlineKey, tags: tags}
}

// kiwiSpec returns the text of a Kiwi source with the given ID, on the Kiwi host with its credential name.
func kiwiSpec(id string, tags ...string) sourceSpec {
	return sourceSpec{kind: contract.KindKiwi, id: id, host: kiwiHost, credential: kiwiKey, tags: tags}
}

// source returns the source of the text, and fails when a value of it is refused.
func (s sourceSpec) source() (contract.Source, error) {
	var none contract.Source
	sourceID, err := contract.NewSourceID(s.id)
	if err != nil {
		return none, fmt.Errorf("source ID %q: %w", s.id, err)
	}
	tags, err := contract.NewTagSet(s.tags...)
	if err != nil {
		return none, fmt.Errorf("tags %v: %w", s.tags, err)
	}
	endpoint, err := contract.NewEndpoint("https://" + s.host)
	if err != nil {
		return none, fmt.Errorf("endpoint %q: %w", s.host, err)
	}
	credential, err := contract.NewCredentialRef(s.credential)
	if err != nil {
		return none, fmt.Errorf("credential %q: %w", s.credential, err)
	}
	return contract.NewSource(sourceID, s.kind, tags, endpoint, credential), nil
}

// sourcesOf returns the sources of the texts, in the order given.
func sourcesOf(specs ...sourceSpec) ([]contract.Source, error) {
	sources := make([]contract.Source, 0, len(specs))
	for _, spec := range specs {
		source, err := spec.source()
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// withIdentity returns source with the identity variable name raw.
func withIdentity(source contract.Source, raw string) (contract.Source, error) {
	identity, err := contract.NewIdentityRef(raw)
	if err != nil {
		return source, fmt.Errorf("identity %q: %w", raw, err)
	}
	return source.WithIdentity(identity), nil
}

// idsOf returns the source IDs of the sources, in the order given.
func idsOf(sources []contract.Source) []string {
	ids := make([]string, 0, len(sources))
	for _, src := range sources {
		ids = append(ids, src.ID().String())
	}
	return ids
}

// listOf splits a list that a sentence writes with commas, such as "docs, team". The word none is the empty list.
func listOf(text string) []string {
	if text == "none" {
		return nil
	}
	return strings.Split(text, ", ")
}

// sameList fails unless the two lists hold the same texts in the same order.
func sameList(what string, got, want []string) error {
	if !slices.Equal(got, want) {
		return fmt.Errorf("%s = %v, want %v", what, got, want)
	}
	return nil
}
