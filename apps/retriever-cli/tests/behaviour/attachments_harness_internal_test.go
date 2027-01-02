package behaviour

import (
	"errors"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/outlineattach"
)

// errNoAttachmentNetwork reports that a level without an Outline seam has no network for an attachment.
var errNoAttachmentNetwork = errors.New("the attachment store has no Outline seam at this level")

// harnessAttachments gives the attachment store of each Outline source the way the composition root does: with the seam on,
// the store sends to the seam base with the level's client.
type harnessAttachments struct {
	creds *envfile.Credentials
	seam  seamConfig
}

// Store returns the attachment store of one source. A source of another kind is contract.ErrUnsupportedSource.
func (h harnessAttachments) Store(src contract.Source) (ports.AttachmentStore, error) {
	if src.Kind() != contract.KindOutline {
		return nil, contract.ErrUnsupportedSource
	}
	if !h.seam.on || h.seam.client == nil {
		return nil, errNoAttachmentNetwork
	}
	store, err := outlineattach.New(src, h.creds, outlineattach.Options{
		Base: h.seam.base, Client: h.seam.client, Timeout: h.seam.timeout, Redirect: h.seam.redirect,
	})
	if err != nil {
		return nil, err
	}
	return store, nil
}
