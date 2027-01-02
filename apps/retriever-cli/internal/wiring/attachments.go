package wiring

import (
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/outlineattach"
)

// attachmentResolver gives the attachment store of each Outline source. It takes the seam and the network of the Outline
// gateway: with the seam on, the store sends to the seam base with the seam client; otherwise it reaches the source endpoint
// through the real network. Only an Outline source has attachments.
type attachmentResolver struct {
	creds *envfile.Credentials
	seam  seamConfig
	eng   engineSeam
}

// Store returns the attachment store of one source. A source of another kind is contract.ErrUnsupportedSource.
func (r attachmentResolver) Store(src contract.Source) (ports.AttachmentStore, error) {
	if src.Kind() != contract.KindOutline {
		return nil, contract.ErrUnsupportedSource
	}
	opts := outlineattach.Options{Lookup: r.eng.network.Lookup, Dial: r.eng.network.Dial, Redirect: r.seam.redirect}
	if r.seam.on && r.seam.client != nil {
		opts.Base, opts.Client, opts.Timeout = r.seam.base, r.seam.client, r.seam.timeout
	}
	store, err := outlineattach.New(src, r.creds, opts)
	if err != nil {
		return nil, err
	}
	return store, nil
}
