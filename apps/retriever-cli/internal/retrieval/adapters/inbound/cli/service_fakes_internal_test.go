package cli

import (
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// fixedResolver serves one gateway for every source. It stands in for the registry in the CLI tests.
type fixedResolver struct {
	gw ports.SourceGateway
}

// For returns the fixed gateway, or ErrUnsupportedSource when none was given.
func (r fixedResolver) For(contract.Source) (ports.SourceGateway, error) {
	if r.gw == nil {
		return nil, contract.ErrUnsupportedSource
	}
	return r.gw, nil
}

// Reader returns the fixed gateway as a reader, when the gateway can read operations.
func (r fixedResolver) Reader(contract.Source) (ports.SourceReader, error) {
	reader, ok := r.gw.(ports.SourceReader)
	if !ok {
		return nil, contract.ErrUnsupportedSource
	}
	return reader, nil
}

// Writer returns the fixed gateway as a writer, when the gateway can write operations.
func (r fixedResolver) Writer(contract.Source) (ports.SourceWriter, error) {
	writer, ok := r.gw.(ports.SourceWriter)
	if !ok {
		return nil, contract.ErrUnsupportedSource
	}
	return writer, nil
}

// oneOutlineService returns a service whose only source is the outline source, served by gw.
func oneOutlineService(gateway ports.SourceGateway) sources.Service {
	srcID, err := contract.NewSourceID("outline")
	if err != nil {
		panic(err)
	}
	endpoint, err := contract.NewEndpoint("https://docs.example.test")
	if err != nil {
		panic(err)
	}
	ref, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		panic(err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		panic(err)
	}
	cat, err := contract.NewCatalog([]contract.Source{
		contract.NewSource(srcID, contract.KindOutline, tags, endpoint, ref),
	})
	if err != nil {
		panic(err)
	}
	return sources.Service{Catalog: cat, Gateways: fixedResolver{gw: gateway}}
}
