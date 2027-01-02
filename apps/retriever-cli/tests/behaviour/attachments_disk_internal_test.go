//go:build integration || e2e

package behaviour

import (
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// attachmentFiles returns the attachment disk of the disk levels: the host's real files, which resolve a name against the
// working directory that the level sets.
func (d *diskBackend) attachmentFiles() ports.AttachmentFiles {
	return oshost.NewAttachmentFiles()
}
