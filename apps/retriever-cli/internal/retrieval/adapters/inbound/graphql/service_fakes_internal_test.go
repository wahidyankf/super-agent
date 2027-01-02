package graphql

import (
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	usecases "github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// fixedResolver serves one gateway for every source, as the registry would for a single outline source.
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

// mustSource builds one outline source of the test catalogs. The constant inputs are valid, so a constructor
// failure is a programming error and panics.
func mustSource(id, host, credential string, tags []string) contract.Source {
	sid, err := contract.NewSourceID(id)
	if err != nil {
		panic(err)
	}
	endpoint, err := contract.NewEndpoint("https://" + host)
	if err != nil {
		panic(err)
	}
	ref, err := contract.NewCredentialRef(credential)
	if err != nil {
		panic(err)
	}
	set, err := contract.NewTagSet(tags...)
	if err != nil {
		panic(err)
	}
	return contract.NewSource(sid, contract.KindOutline, set, endpoint, ref)
}

// catalogServices returns the source service of a catalog with the given sources, served by gw.
func catalogServices(gw ports.SourceGateway, sources ...contract.Source) usecases.Service {
	cat, err := contract.NewCatalog(sources)
	if err != nil {
		panic(err)
	}
	return usecases.Service{Catalog: cat, Gateways: fixedResolver{gw: gw}}
}

// oneOutlineSources returns the source service of a catalog with the single outline source, served by gw.
func oneOutlineSources(gw ports.SourceGateway) usecases.Service {
	return catalogServices(gw, mustSource("outline", "docs.example.test", "EXAMPLE_OUTLINE_API_KEY",
		nil))
}

// twoOutlineSources returns the source service of the sources feature: a read source with tags company and wiki, and
// a write source with tags engineering and wiki. Both are served by gw.
func twoOutlineSources(gw ports.SourceGateway) usecases.Service {
	return catalogServices(gw,
		mustSource("outline", "docs.example.test", "EXAMPLE_OUTLINE_API_KEY",
			[]string{"company", "wiki"}),
		mustSource("outline-engineering", "wiki.engineering.example.com", "ENGINEERING_OUTLINE_API_KEY",
			[]string{"engineering", "wiki"}),
	)
}
