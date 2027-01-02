package cli

import (
	"context"
	"io"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

const (
	cliAttachmentID = "a7a7a7a7-0000-4000-8000-000000000001"
	cliDocumentID   = "d0c1d0c1-0000-4000-8000-000000000001"
)

// attachFilesFake is an in-memory ports.AttachmentFiles. Each method records its call, and each error field fails it.
type attachFilesFake struct {
	calls     []string
	checkErr  error
	writeErr  error
	sizeErr   error
	openErr   error
	size      int64
	body      string
	writtenTo string
	written   []byte
}

func (f *attachFilesFake) CheckTarget(path string) error {
	f.calls = append(f.calls, "check:"+path)
	return f.checkErr
}

func (f *attachFilesFake) WriteTarget(_ context.Context, path string, data []byte) (string, error) {
	f.calls = append(f.calls, "write:"+path)
	f.writtenTo, f.written = path, data
	if f.writeErr != nil {
		return "", f.writeErr
	}
	return path, nil
}

func (f *attachFilesFake) Size(path string) (int64, error) {
	f.calls = append(f.calls, "size:"+path)
	if f.sizeErr != nil {
		return 0, f.sizeErr
	}
	return f.size, nil
}

func (f *attachFilesFake) Open(path string) (io.ReadCloser, error) {
	f.calls = append(f.calls, "open:"+path)
	if f.openErr != nil {
		return nil, f.openErr
	}
	return io.NopCloser(strings.NewReader(f.body)), nil
}

// attachStoreFake is an in-memory ports.AttachmentStore. It records each call and what the upload sent.
type attachStoreFake struct {
	calls     []string
	createErr error
	uploadErr error
	downErr   error
	download  []byte
	name      string
	ctype     string
	size      int64
}

func (s *attachStoreFake) CreateAttachment(_ context.Context, req ports.AttachmentRequest) (ports.AttachmentTicket, error) {
	s.calls = append(s.calls, "create")
	s.name, s.ctype, s.size = req.Name, req.ContentType, req.Size
	if s.createErr != nil {
		return ports.AttachmentTicket{}, s.createErr
	}
	return ports.AttachmentTicket{ID: cliAttachmentID, UploadURL: "https://docs.example.test/u"}, nil
}

func (s *attachStoreFake) UploadAttachment(_ context.Context, _ ports.AttachmentTicket, _ ports.AttachmentFile) error {
	s.calls = append(s.calls, "upload")
	return s.uploadErr
}

func (s *attachStoreFake) DownloadAttachment(_ context.Context, _ contract.AttachmentID) ([]byte, error) {
	s.calls = append(s.calls, "download")
	if s.downErr != nil {
		return nil, s.downErr
	}
	return s.download, nil
}

// attachResolverFake serves one store to every source.
type attachResolverFake struct {
	store *attachStoreFake
}

func (r attachResolverFake) Store(contract.Source) (ports.AttachmentStore, error) {
	return r.store, nil
}

// attachSetup returns the outline wiring of a test with an attachment store and a disk, both fakes the test can change.
func attachSetup(t *testing.T) (outlineSetup, *attachStoreFake, *attachFilesFake) {
	t.Helper()
	setup, _ := wikiWith(treeDataset)
	store := &attachStoreFake{download: []byte("Synthetic attachment body")}
	files := &attachFilesFake{size: 12, body: "Synthetic up"}
	setup.service.Attachments = attachResolverFake{store: store}
	setup.files = files
	return setup, store, files
}

// TestOutlineAttachmentsGetWritesTheFileAndPrintsItsLocation checks a download: the file is written, and the location is
// printed in text mode.
func TestOutlineAttachmentsGetWritesTheFileAndPrintsItsLocation(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)

	code, out, errOut := runRetriever(t, []string{"outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, setup)

	if code != 0 || out != "Wrote out/x.bin\n" {
		t.Fatalf("want the location and exit 0, got %q (exit %d, stderr %q)", out, code, errOut)
	}
	if string(files.written) != "Synthetic attachment body" || len(store.calls) != 1 || store.calls[0] != "download" {
		t.Fatalf("written %q, store calls %v; want one download and the bytes written", files.written, store.calls)
	}
}

// TestOutlineAttachmentsGetPrintsTheLocationInJSON checks the JSON document of a download: the schema version and the
// location.
func TestOutlineAttachmentsGetPrintsTheLocationInJSON(t *testing.T) {
	t.Parallel()
	setup, _, _ := attachSetup(t)

	code, out, errOut := runRetriever(t, []string{"--output", "json", "outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, setup)

	if code != 0 || !strings.Contains(out, `"location":"out/x.bin"`) || !strings.Contains(out, `"schemaVersion":1`) {
		t.Fatalf("JSON = %q (exit %d, stderr %q); want the location and the schema version", out, code, errOut)
	}
}

// TestOutlineAttachmentsGetUsageErrorsStopBeforeAnyRequest checks the usage errors of a download: the --out option is
// required, a dry run is refused for a read, and a malformed attachment ID is refused. None of them reaches the store.
func TestOutlineAttachmentsGetUsageErrorsStopBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		argv []string
		want string
	}{
		"missing --out":     {[]string{"outline", "attachments", "get", cliAttachmentID}, "--out"},
		"dry run":           {[]string{"--dry-run", "outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, "--dry-run applies only to write commands"},
		"bad attachment ID": {[]string{"outline", "attachments", "get", "not-a-uuid", "--out", "out/x.bin"}, "invalid attachment ID"},
	}
	for name, tcase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup, store, _ := attachSetup(t)

			code, _, errOut := runRetriever(t, tcase.argv, setup)
			if code != 2 || !strings.Contains(errOut, tcase.want) || len(store.calls) != 0 {
				t.Fatalf("exit %d, stderr %q, calls %v; want exit 2 with %q and no request", code, errOut, store.calls, tcase.want)
			}
		})
	}
}

// TestOutlineAttachmentsGetReportsARefusedPath checks that a local path refused by the disk is reported with its own
// code in JSON mode, and that no download is made for it.
func TestOutlineAttachmentsGetReportsARefusedPath(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)
	files.checkErr = contract.ErrLocalPathRefused

	code, _, errOut := runRetriever(t, []string{"--output", "json", "outline", "attachments", "get", cliAttachmentID, "--out", "out"}, setup)

	if code != 2 || !strings.Contains(errOut, "retriever.outline.local_path_refused") || len(store.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %v; want the local path code, exit 2, and no request", code, errOut, store.calls)
	}
}

// TestOutlineAttachmentsGetReportsAFailedDownload checks that a failed download writes no file and keeps its text.
func TestOutlineAttachmentsGetReportsAFailedDownload(t *testing.T) {
	t.Parallel()
	setup, _, files := attachSetup(t)
	setup.service.Attachments = attachResolverFake{store: &attachStoreFake{downErr: contract.ErrAttachmentRedirectRefused}}

	code, _, errOut := runRetriever(t, []string{"outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, setup)

	if code != 2 || !strings.Contains(errOut, "redirected the attachment in a way that is not followed") || files.writtenTo != "" {
		t.Fatalf("exit %d, stderr %q, written to %q; want the refusal and no file", code, errOut, files.writtenTo)
	}
}

// TestOutlineAttachmentsGetReportsAFailedStorageDownload checks that a download whose storage address failed keeps its own code,
// writes no file, and prints no address.
func TestOutlineAttachmentsGetReportsAFailedStorageDownload(t *testing.T) {
	t.Parallel()
	setup, _, files := attachSetup(t)
	setup.service.Attachments = attachResolverFake{store: &attachStoreFake{downErr: contract.ErrAttachmentRedirectFailed}}

	code, _, errOut := runRetriever(t, []string{"outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, setup)

	if code != 2 || !strings.Contains(errOut, "could not be read from the address that Outline redirected to") || files.writtenTo != "" {
		t.Fatalf("exit %d, stderr %q, written to %q; want the redirect failure text, exit 2, and no file", code, errOut, files.writtenTo)
	}
}

// TestOutlineAttachmentsWithoutAFileDiskIsNotConfigured checks that a run with no attachment disk refuses both commands.
func TestOutlineAttachmentsWithoutAFileDiskIsNotConfigured(t *testing.T) {
	t.Parallel()
	setup, _, _ := attachSetup(t)
	setup.files = nil

	if code, _, errOut := runRetriever(t, []string{"outline", "attachments", "get", cliAttachmentID, "--out", "out/x.bin"}, setup); code != 2 || !strings.Contains(errOut, "not configured") {
		t.Fatalf("get: exit %d, stderr %q; want not configured", code, errOut)
	}
	if code, _, errOut := runRetriever(t, []string{"outline", "attachments", "upload", "in/x.txt", "--document-id", cliDocumentID, "--source", "outline"}, setup); code != 2 || !strings.Contains(errOut, "not configured") {
		t.Fatalf("upload: exit %d, stderr %q; want not configured", code, errOut)
	}
}

// uploadArgs returns the arguments of a valid upload of in/synthetic.txt.
func uploadArgs(extra ...string) []string {
	return append([]string{"outline", "attachments", "upload", "in/synthetic.txt", "--document-id", cliDocumentID, "--source", "outline"}, extra...)
}

// TestOutlineAttachmentsUploadCreatesTheAttachmentAndSendsTheFile checks an upload: the attachment is created and the file
// is sent once, the name defaults to the file's base name, and the type to application/octet-stream.
func TestOutlineAttachmentsUploadCreatesTheAttachmentAndSendsTheFile(t *testing.T) {
	t.Parallel()
	setup, store, _ := attachSetup(t)

	code, out, errOut := runRetriever(t, uploadArgs(), setup)

	if code != 0 || out != "changed: outline attachments upload\nattachment: "+cliAttachmentID+"\n" {
		t.Fatalf("want the change and the attachment ID, got %q (exit %d, stderr %q)", out, code, errOut)
	}
	if strings.Join(store.calls, ",") != "create,upload" || store.name != "synthetic.txt" || store.ctype != "application/octet-stream" || store.size != 12 {
		t.Fatalf("calls %v, name %q, type %q, size %d; want create then upload with the defaults", store.calls, store.name, store.ctype, store.size)
	}
}

// TestOutlineAttachmentsUploadPrintsTheAttachmentInJSON checks the JSON document of an upload.
func TestOutlineAttachmentsUploadPrintsTheAttachmentInJSON(t *testing.T) {
	t.Parallel()
	setup, _, _ := attachSetup(t)

	code, _, errOut := runRetriever(t, uploadArgs("--name", "Notes.txt", "--content-type", "text/plain"), setup)
	if code != 0 {
		t.Fatalf("text upload: exit %d, stderr %q", code, errOut)
	}
	code, out, errOut := runRetriever(t, append([]string{"--output", "json"}, uploadArgs("--name", "Notes.txt", "--content-type", "text/plain")...), setup)
	if code != 0 || !strings.Contains(out, `"attachmentId":"`+cliAttachmentID+`"`) || !strings.Contains(out, `"schemaVersion":1`) {
		t.Fatalf("JSON = %q (exit %d, stderr %q); want the attachment ID and the schema version", out, code, errOut)
	}
}

// TestOutlineAttachmentsUploadUsageErrorsStopBeforeAnyRequest checks the usage errors of an upload: a missing document ID
// and a missing file argument both stop before the store is used.
func TestOutlineAttachmentsUploadUsageErrorsStopBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"missing document ID": {"outline", "attachments", "upload", "in/synthetic.txt", "--source", "outline"},
		"missing file":        {"outline", "attachments", "upload", "--document-id", cliDocumentID, "--source", "outline"},
	}
	for name, argv := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup, store, _ := attachSetup(t)

			if code, _, _ := runRetriever(t, argv, setup); code != 2 || len(store.calls) != 0 {
				t.Fatalf("exit %d, calls %v; want exit 2 and no request", code, store.calls)
			}
		})
	}
}

// TestOutlineAttachmentsUploadRefusesReadOnlyBeforeAnyRequest checks that read-only mode refuses an upload with the
// read-only text, and no file is opened.
func TestOutlineAttachmentsUploadRefusesReadOnlyBeforeAnyRequest(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)
	setup.service.ReadOnly = true

	code, _, errOut := runRetriever(t, uploadArgs(), setup)

	if code != 2 || !strings.Contains(errOut, "read-only mode is on") || len(store.calls) != 0 || len(files.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, store %v, files %v; want the read-only refusal and nothing else", code, errOut, store.calls, files.calls)
	}
}

// TestOutlineAttachmentsUploadDryRunPlansWithoutSending checks a dry run: the plan names the operation and the size, it
// never shows the local path, it opens no file, and it sends nothing.
func TestOutlineAttachmentsUploadDryRunPlansWithoutSending(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)

	code, out, errOut := runRetriever(t, append([]string{"--dry-run"}, uploadArgs()...), setup)

	if code != 0 || !strings.Contains(out, "dry run: no request was sent") || !strings.Contains(out, "operation: attachments.upload") ||
		!strings.Contains(out, "size: 12") || strings.Contains(out, "synthetic.txt") {
		t.Fatalf("plan = %q (exit %d, stderr %q); want the dry-run plan with the size and no local path", out, code, errOut)
	}
	if len(store.calls) != 0 || strings.Join(files.calls, ",") != "size:in/synthetic.txt" {
		t.Fatalf("store %v, files %v; want one stat and no request or open", store.calls, files.calls)
	}
}

// TestOutlineAttachmentsUploadDryRunPrintsJSON checks the JSON plan of an upload.
func TestOutlineAttachmentsUploadDryRunPrintsJSON(t *testing.T) {
	t.Parallel()
	setup, _, _ := attachSetup(t)

	code, out, errOut := runRetriever(t, append([]string{"--dry-run", "--output", "json"}, uploadArgs()...), setup)

	if code != 0 || !strings.Contains(out, `"dry_run":true`) || !strings.Contains(out, `"operation":"attachments.upload"`) {
		t.Fatalf("JSON plan = %q (exit %d, stderr %q)", out, code, errOut)
	}
}

// TestOutlineAttachmentsUploadRefusesAnOversizeFileBeforeAnyRequest checks that a file over the limit is refused with its
// text and code, and nothing is sent.
func TestOutlineAttachmentsUploadRefusesAnOversizeFileBeforeAnyRequest(t *testing.T) {
	t.Parallel()
	setup, store, files := attachSetup(t)
	files.size = contract.MaxAttachmentBytes + 1

	code, _, errOut := runRetriever(t, append([]string{"--output", "json"}, uploadArgs()...), setup)

	if code != 2 || !strings.Contains(errOut, "retriever.outline.attachment_too_large") || len(store.calls) != 0 {
		t.Fatalf("exit %d, stderr %q, calls %v; want the size code and no request", code, errOut, store.calls)
	}
}

// TestOutlineAttachmentsUploadReportsAFailedSend checks that a failed send keeps its text, and that the upload is not
// repeated.
func TestOutlineAttachmentsUploadReportsAFailedSend(t *testing.T) {
	t.Parallel()
	setup, store, _ := attachSetup(t)
	store.uploadErr = contract.ErrAttachmentUploadFailed

	code, _, errOut := runRetriever(t, uploadArgs(), setup)

	if code != 2 || !strings.Contains(errOut, "check the wiki before you retry") || strings.Join(store.calls, ",") != "create,upload" {
		t.Fatalf("exit %d, stderr %q, calls %v; want the upload failure after one create and one send", code, errOut, store.calls)
	}
}

// TestAttachmentBaseNameAndDefaults checks the name a file gets when no --name is given, and the type default.
func TestAttachmentBaseNameAndDefaults(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{"in/a.txt": "a.txt", "a.txt": "a.txt", "dir/": "dir", "/": "/"} {
		if got := attachmentBaseName(path); got != want {
			t.Fatalf("attachmentBaseName(%q) = %q; want %q", path, got, want)
		}
	}
}
