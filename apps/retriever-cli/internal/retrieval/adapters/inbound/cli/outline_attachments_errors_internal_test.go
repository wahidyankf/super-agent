package cli

import (
	"errors"
	"testing"
)

// TestOutlineAttachmentsReportASetupFailure checks that a run whose wiring failed stops both attachment commands before any
// request, with exit 2.
func TestOutlineAttachmentsReportASetupFailure(t *testing.T) {
	t.Parallel()
	for name, argv := range map[string][]string{
		"get":    {"outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"},
		"upload": uploadArgs(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup, store, _ := attachSetup(t)
			setup.setupErr = errors.New("the catalog is broken")

			if code, _, _ := runRetriever(t, argv, setup); code != 2 || len(store.calls) != 0 {
				t.Fatalf("exit %d, calls %v; want exit 2 and no request", code, store.calls)
			}
		})
	}
}

// TestOutlineAttachmentsDryRunReportsAFileThatCannotBeSized checks that a dry run of an upload whose file cannot be sized
// plans nothing, exits 2, and sends no request.
func TestOutlineAttachmentsDryRunReportsAFileThatCannotBeSized(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)
	files.sizeErr = errors.New("no such file")

	code, out, errOut := runRetriever(t, append([]string{"--dry-run"}, uploadArgs()...), setup)

	if code != 2 || out != "" || len(store.calls) != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q, calls %v; want exit 2, no plan, and no request", code, out, errOut, store.calls)
	}
}
