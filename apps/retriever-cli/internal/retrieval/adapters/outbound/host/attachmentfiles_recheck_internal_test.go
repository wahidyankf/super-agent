package host

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestWriteTargetRefusesATargetThatBecameALinkBeforeTheRename checks that a target swapped for a link after the command
// checked it is refused just before the rename: nothing is renamed, and the temporary file is removed.
func TestWriteTargetRefusesATargetThatBecameALinkBeforeTheRename(t *testing.T) {
	t.Parallel()
	disk := newAttachDisk()
	disk.lstatInfo = attachInfo{mode: fs.ModeSymlink | 0o777}
	disk.lstatErr = nil
	files := disk.files()

	_, err := files.WriteTarget(context.Background(), "out/notes.md", []byte("x"))
	if !errors.Is(err, contract.ErrLocalPathRefused) || disk.renamed != "" || disk.removed != disk.temp.name {
		t.Fatalf("error = %v, renamed = %q, removed = %q; want a refusal, no rename, and the temporary file removed",
			err, disk.renamed, disk.removed)
	}
}
