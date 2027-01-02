package sources

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

const (
	testAttachmentID = "a7a7a7a7-0000-4000-8000-000000000001"
	testDocumentID   = "d0c1d0c1-0000-4000-8000-000000000001"
)

// attachStore is an in-memory ports.AttachmentStore. It records each call in order, so a test can prove that a refused
// call never reached it, and that an upload created the attachment before it sent the file.
type attachStore struct {
	calls      []string
	createErr  error
	uploadErr  error
	downErr    error
	download   []byte
	ticket     ports.AttachmentTicket
	gotRequest ports.AttachmentRequest
	gotName    string
	gotType    string
	gotSize    int64
	gotBody    []byte
	gotTicket  ports.AttachmentTicket
	gotID      string
}

func (s *attachStore) CreateAttachment(_ context.Context, req ports.AttachmentRequest) (ports.AttachmentTicket, error) {
	s.calls = append(s.calls, "create")
	s.gotRequest = req
	if s.createErr != nil {
		return ports.AttachmentTicket{}, s.createErr
	}
	return s.ticket, nil
}

func (s *attachStore) UploadAttachment(_ context.Context, ticket ports.AttachmentTicket, file ports.AttachmentFile) error {
	s.calls = append(s.calls, "upload")
	s.gotTicket = ticket
	s.gotName, s.gotType, s.gotSize = file.Name, file.ContentType, file.Size
	if file.Body != nil {
		body, err := io.ReadAll(file.Body)
		if err != nil {
			return err
		}
		s.gotBody = body
	}
	return s.uploadErr
}

func (s *attachStore) DownloadAttachment(_ context.Context, id contract.AttachmentID) ([]byte, error) {
	s.calls = append(s.calls, "download")
	s.gotID = id.String()
	if s.downErr != nil {
		return nil, s.downErr
	}
	return s.download, nil
}

// attachFiles is an in-memory ports.AttachmentFiles. Each method records its call, and each error field makes the
// method fail.
type attachFiles struct {
	calls     []string
	checkErr  error
	writeErr  error
	sizeErr   error
	openErr   error
	size      int64
	body      []byte
	written   []byte
	writtenTo string
	closed    bool
}

func (f *attachFiles) CheckTarget(path string) error {
	f.calls = append(f.calls, "check:"+path)
	return f.checkErr
}

func (f *attachFiles) WriteTarget(_ context.Context, path string, data []byte) (string, error) {
	f.calls = append(f.calls, "write:"+path)
	f.writtenTo = path
	f.written = data
	if f.writeErr != nil {
		return "", f.writeErr
	}
	return path, nil
}

func (f *attachFiles) Size(path string) (int64, error) {
	f.calls = append(f.calls, "size:"+path)
	if f.sizeErr != nil {
		return 0, f.sizeErr
	}
	return f.size, nil
}

func (f *attachFiles) Open(path string) (io.ReadCloser, error) {
	f.calls = append(f.calls, "open:"+path)
	if f.openErr != nil {
		return nil, f.openErr
	}
	return &attachClose{Reader: bytes.NewReader(f.body), owner: f}, nil
}

// attachClose is the file that Open returns. Close records that the caller released it.
type attachClose struct {
	*bytes.Reader

	owner *attachFiles
}

func (c *attachClose) Close() error {
	c.owner.closed = true
	return nil
}

// attachResolver is an in-memory ports.AttachmentResolver. It serves one store, or fails with err.
type attachResolver struct {
	store *attachStore
	err   error
	asked int
}

func (r *attachResolver) Store(contract.Source) (ports.AttachmentStore, error) {
	r.asked++
	if r.err != nil {
		return nil, r.err
	}
	return r.store, nil
}

// attachmentService returns a Service over one outline source named "outline", with the attachment resolver r.
func attachmentService(t *testing.T, r ports.AttachmentResolver) Service {
	t.Helper()
	return Service{Catalog: testCatalog(t, "outline"), Attachments: r}
}

// uploadInput returns a valid upload of one file, which each test changes where it needs to.
func uploadInput() UploadInput {
	return UploadInput{Path: "in/synthetic.txt", DocumentID: testDocumentID, Name: "synthetic.txt", ContentType: "text/plain"}
}

// outlineSource is the source name that attachmentService gives the one outline source.
func outlineSource() *string {
	name := "outline"
	return &name
}

// TestDownloadAttachmentWritesTheBytesAndReturnsTheLocation checks that a download fetches the attachment once, and
// writes its bytes to the path the caller gave.
func TestDownloadAttachmentWritesTheBytesAndReturnsTheLocation(t *testing.T) {
	t.Parallel()

	store := &attachStore{download: []byte("Synthetic attachment body")}
	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{store: store})

	got, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out/synthetic.txt")
	if err != nil || got != "out/synthetic.txt" {
		t.Fatalf("DownloadAttachment = %q, %v; want out/synthetic.txt", got, err)
	}
	if string(files.written) != "Synthetic attachment body" || files.writtenTo != "out/synthetic.txt" {
		t.Fatalf("written = %q to %q; want the bytes to out/synthetic.txt", files.written, files.writtenTo)
	}
	if store.gotID != testAttachmentID || len(store.calls) != 1 {
		t.Fatalf("store calls = %v, id = %q; want one download of the ID", store.calls, store.gotID)
	}
}

// TestDownloadAttachmentRefusesABadTargetBeforeAnyRequest checks that a refused local path stops the download before
// the source is looked up and before any request.
func TestDownloadAttachmentRefusesABadTargetBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	resolver := &attachResolver{store: store}
	files := &attachFiles{checkErr: contract.ErrLocalPathRefused}
	svc := attachmentService(t, resolver)

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out")
	if !errors.Is(err, contract.ErrLocalPathRefused) {
		t.Fatalf("error = %v; want ErrLocalPathRefused", err)
	}
	if resolver.asked != 0 || len(store.calls) != 0 || len(files.calls) != 1 {
		t.Fatalf("asked = %d, store = %v, files = %v; want no source lookup and no request", resolver.asked, store.calls, files.calls)
	}
}

// TestDownloadAttachmentRefusesABadIDBeforeAnyRequest checks that a malformed attachment ID stops the download before the
// source is selected.
func TestDownloadAttachmentRefusesABadIDBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	resolver := &attachResolver{store: store}
	files := &attachFiles{}
	svc := attachmentService(t, resolver)

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), "not-a-uuid", "out/x.bin")
	if !errors.Is(err, contract.ErrInvalidAttachmentID) {
		t.Fatalf("error = %v; want ErrInvalidAttachmentID", err)
	}
	if resolver.asked != 0 || len(store.calls) != 0 || len(files.written) != 0 {
		t.Fatalf("store = %v, written = %q; want nothing", store.calls, files.written)
	}
}

// TestDownloadAttachmentStopsWhenTheDownloadFails checks that a failed download writes no file and keeps the error.
func TestDownloadAttachmentStopsWhenTheDownloadFails(t *testing.T) {
	t.Parallel()

	store := &attachStore{downErr: contract.ErrAttachmentRedirectRefused}
	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out/x.bin")
	if !errors.Is(err, contract.ErrAttachmentRedirectRefused) {
		t.Fatalf("error = %v; want ErrAttachmentRedirectRefused", err)
	}
	for _, call := range files.calls {
		if call == "write:out/x.bin" {
			t.Fatalf("file calls = %v; want no write after a failed download", files.calls)
		}
	}
}

// TestDownloadAttachmentReturnsTheWriteError checks that a failed write keeps the file's error.
func TestDownloadAttachmentReturnsTheWriteError(t *testing.T) {
	t.Parallel()

	store := &attachStore{download: []byte("x")}
	files := &attachFiles{writeErr: contract.ErrAttachmentWriteFailed}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out/x.bin")
	if !errors.Is(err, contract.ErrAttachmentWriteFailed) {
		t.Fatalf("error = %v; want ErrAttachmentWriteFailed", err)
	}
}

// TestDownloadAttachmentRefusesASourceWithNoStore checks that a source the resolver cannot serve is refused, and that
// the resolver's error is kept.
func TestDownloadAttachmentRefusesASourceWithNoStore(t *testing.T) {
	t.Parallel()

	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{err: contract.ErrUnsupportedSource})

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out/x.bin")
	if !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("error = %v; want ErrUnsupportedSource", err)
	}
}

// TestAttachmentStoreRefusesAServiceWithNoResolver checks that a service built without an attachment resolver refuses
// the attachment commands, before any file is read.
func TestAttachmentStoreRefusesAServiceWithNoResolver(t *testing.T) {
	t.Parallel()

	files := &attachFiles{}
	svc := attachmentService(t, nil)

	_, err := DownloadAttachment(context.Background(), svc, files, outlineSource(), testAttachmentID, "out/x.bin")
	if !errors.Is(err, contract.ErrUnsupportedSource) {
		t.Fatalf("error = %v; want ErrUnsupportedSource", err)
	}
}

// TestUploadFileRefusesReadOnlyBeforeAnyLookup checks that a read-only service refuses an upload before the file, the
// source, or the store is touched.
func TestUploadFileRefusesReadOnlyBeforeAnyLookup(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	resolver := &attachResolver{store: store}
	files := &attachFiles{}
	svc := attachmentService(t, resolver)
	svc.ReadOnly = true

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrReadOnly) {
		t.Fatalf("error = %v; want ErrReadOnly", err)
	}
	if resolver.asked != 0 || len(store.calls) != 0 || len(files.calls) != 0 {
		t.Fatalf("store = %v, files = %v; want nothing", store.calls, files.calls)
	}
}

// TestUploadFileRefusesAMissingSourceBeforeAnyRequest checks that an upload that names no source is refused, because a
// change always names where it goes.
func TestUploadFileRefusesAMissingSourceBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, nil, uploadInput())
	if !errors.Is(err, contract.ErrSourceRequired) {
		t.Fatalf("error = %v; want ErrSourceRequired", err)
	}
	if len(store.calls) != 0 {
		t.Fatalf("store calls = %v; want none", store.calls)
	}
}

// TestUploadFileRefusesBadInputBeforeAnyRequest checks that a malformed document ID, name, or content type each stop
// the upload before the file is stat-ed or any request is sent.
func TestUploadFileRefusesBadInputBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		change func(*UploadInput)
		want   error
	}{
		{"document ID", func(in *UploadInput) { in.DocumentID = "doc-1" }, contract.ErrInvalidDocumentID},
		{"name", func(in *UploadInput) { in.Name = "" }, contract.ErrInvalidName},
		{"content type", func(in *UploadInput) { in.ContentType = "text" }, contract.ErrInvalidContentType},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			t.Parallel()

			store := &attachStore{}
			files := &attachFiles{}
			svc := attachmentService(t, &attachResolver{store: store})
			in := uploadInput()
			tcase.change(&in)

			_, err := UploadFile(context.Background(), svc, files, outlineSource(), in)
			if !errors.Is(err, tcase.want) {
				t.Fatalf("error = %v; want %v", err, tcase.want)
			}
			if len(store.calls) != 0 || len(files.calls) != 0 {
				t.Fatalf("store = %v, files = %v; want nothing", store.calls, files.calls)
			}
		})
	}
}

// TestUploadFileRefusesAnOversizeFileBeforeAnyRequest checks that a file over the attachment limit is refused by its size
// before the file is opened or any request is sent.
func TestUploadFileRefusesAnOversizeFileBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{size: contract.MaxAttachmentBytes + 1}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrAttachmentTooLarge) {
		t.Fatalf("error = %v; want ErrAttachmentTooLarge", err)
	}
	if len(store.calls) != 0 || len(files.calls) != 1 {
		t.Fatalf("store = %v, files = %v; want one stat and no request", store.calls, files.calls)
	}
}

// TestUploadFileAcceptsTheLimitExactly checks that a file of exactly the limit is sent.
func TestUploadFileAcceptsTheLimitExactly(t *testing.T) {
	t.Parallel()

	store := &attachStore{ticket: ports.AttachmentTicket{ID: testAttachmentID}}
	files := &attachFiles{size: contract.MaxAttachmentBytes, body: []byte("x")}
	svc := attachmentService(t, &attachResolver{store: store})

	if _, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput()); err != nil {
		t.Fatalf("UploadFile at the limit: %v", err)
	}
}

// TestUploadFileRefusesAMissingFileBeforeAnyRequest checks that a file the disk cannot stat stops the upload before any
// request.
func TestUploadFileRefusesAMissingFileBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{sizeErr: contract.ErrLocalFileUnavailable}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("error = %v; want ErrLocalFileUnavailable", err)
	}
	if len(store.calls) != 0 {
		t.Fatalf("store calls = %v; want none", store.calls)
	}
}

// TestUploadFileCreatesTheAttachmentThenSendsTheFileOnce checks the order of an upload: the attachment is created first,
// then the file is sent once with its name, type, size, and bytes, and the ticket is returned.
func TestUploadFileCreatesTheAttachmentThenSendsTheFileOnce(t *testing.T) {
	t.Parallel()

	ticket := ports.AttachmentTicket{ID: testAttachmentID, UploadURL: "https://docs.example.test/upload", Form: map[string]string{"key": "k"}}
	store := &attachStore{ticket: ticket}
	files := &attachFiles{size: 4, body: []byte("data")}
	svc := attachmentService(t, &attachResolver{store: store})

	got, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if err != nil || got.ID != testAttachmentID {
		t.Fatalf("UploadFile = %+v, %v; want the created attachment", got, err)
	}
	assertUploaded(t, store, files, ticket)
}

// assertUploaded checks what the store and the disk saw of one upload: two calls in order, the request, the upload, the
// ticket, and the closed file.
func assertUploaded(t *testing.T, store *attachStore, files *attachFiles, ticket ports.AttachmentTicket) {
	t.Helper()
	if len(store.calls) != 2 || store.calls[0] != "create" || store.calls[1] != "upload" {
		t.Fatalf("store calls = %v; want create then upload", store.calls)
	}
	assertUploadedFields(t, store)
	if store.gotTicket.ID != testAttachmentID || store.gotTicket.UploadURL != ticket.UploadURL {
		t.Fatalf("upload ticket = %+v; want the ticket of the create call", store.gotTicket)
	}
	if !files.closed {
		t.Fatal("the file was not closed after the upload")
	}
}

// TestUploadFileStopsWhenOpenFails checks that a file that cannot be opened stops the upload before the attachment is
// created.
func TestUploadFileStopsWhenOpenFails(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{size: 4, openErr: contract.ErrLocalFileUnavailable}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("error = %v; want ErrLocalFileUnavailable", err)
	}
	if len(store.calls) != 0 {
		t.Fatalf("store calls = %v; want none", store.calls)
	}
}

// TestUploadFileStopsWhenTheAttachmentIsNotCreated checks that a failed create sends no file.
func TestUploadFileStopsWhenTheAttachmentIsNotCreated(t *testing.T) {
	t.Parallel()

	store := &attachStore{createErr: contract.ErrKeyRejected}
	files := &attachFiles{size: 4, body: []byte("data")}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrKeyRejected) {
		t.Fatalf("error = %v; want ErrKeyRejected", err)
	}
	if len(store.calls) != 1 || !files.closed {
		t.Fatalf("store = %v, closed = %v; want one create and a closed file", store.calls, files.closed)
	}
}

// TestUploadFileReturnsTheUploadError checks that a failed file send keeps its error.
func TestUploadFileReturnsTheUploadError(t *testing.T) {
	t.Parallel()

	store := &attachStore{uploadErr: contract.ErrAttachmentUploadFailed, ticket: ports.AttachmentTicket{ID: testAttachmentID}}
	files := &attachFiles{size: 4, body: []byte("data")}
	svc := attachmentService(t, &attachResolver{store: store})

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrAttachmentUploadFailed) {
		t.Fatalf("error = %v; want ErrAttachmentUploadFailed", err)
	}
}

// TestPlanUploadWorksInReadOnlyModeAndSendsNothing checks that a plan of an upload runs in read-only mode, returns the
// source and the size, and calls no store.
func TestPlanUploadWorksInReadOnlyModeAndSendsNothing(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{size: 12}
	svc := attachmentService(t, &attachResolver{store: store})
	svc.ReadOnly = true

	plan, err := PlanUpload(svc, files, outlineSource(), uploadInput())
	if err != nil || plan.Source != "outline" || plan.Size != 12 {
		t.Fatalf("PlanUpload = %+v, %v; want the source and the size", plan, err)
	}
	if len(store.calls) != 0 {
		t.Fatalf("store calls = %v; want none", store.calls)
	}
}

// TestPlanUploadRefusesWhatAnUploadRefuses checks that a plan refuses an oversize file, a missing file, and a missing
// source with the same errors as the upload.
func TestPlanUploadRefusesWhatAnUploadRefuses(t *testing.T) {
	t.Parallel()

	svc := attachmentService(t, &attachResolver{store: &attachStore{}})

	if _, err := PlanUpload(svc, &attachFiles{size: contract.MaxAttachmentBytes + 1}, outlineSource(), uploadInput()); !errors.Is(err, contract.ErrAttachmentTooLarge) {
		t.Fatalf("oversize plan error = %v; want ErrAttachmentTooLarge", err)
	}
	if _, err := PlanUpload(svc, &attachFiles{sizeErr: contract.ErrLocalFileUnavailable}, outlineSource(), uploadInput()); !errors.Is(err, contract.ErrLocalFileUnavailable) {
		t.Fatalf("missing-file plan error = %v; want ErrLocalFileUnavailable", err)
	}
	if _, err := PlanUpload(svc, &attachFiles{}, nil, uploadInput()); !errors.Is(err, contract.ErrSourceRequired) {
		t.Fatalf("no-source plan error = %v; want ErrSourceRequired", err)
	}
}

// TestDownloadAttachmentRefusesAnUnknownSource checks that a source name the catalog does not hold stops the download
// before any request.
func TestDownloadAttachmentRefusesAnUnknownSource(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{store: store})
	missing := "missing"

	_, err := DownloadAttachment(context.Background(), svc, files, &missing, testAttachmentID, "out/x.bin")
	if err == nil || len(store.calls) != 0 {
		t.Fatalf("error = %v, store = %v; want an unknown-source refusal and no request", err, store.calls)
	}
}

// TestUploadFileRefusesAnUnknownSourceBeforeAnyRequest checks that an upload that names a source the catalog does not
// hold is refused before the file is stat-ed.
func TestUploadFileRefusesAnUnknownSourceBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	store := &attachStore{}
	files := &attachFiles{}
	svc := attachmentService(t, &attachResolver{store: store})
	missing := "missing"

	_, err := UploadFile(context.Background(), svc, files, &missing, uploadInput())
	if err == nil || len(store.calls) != 0 || len(files.calls) != 0 {
		t.Fatalf("error = %v, store = %v, files = %v; want an unknown-source refusal and nothing else", err, store.calls, files.calls)
	}
}

// TestUploadFileRefusesAServiceWithNoResolver checks that an upload in a run with no attachment resolver is refused
// after the file is checked and before the attachment is created.
func TestUploadFileRefusesAServiceWithNoResolver(t *testing.T) {
	t.Parallel()

	files := &attachFiles{size: 4, body: []byte("data")}
	svc := attachmentService(t, nil)

	_, err := UploadFile(context.Background(), svc, files, outlineSource(), uploadInput())
	if !errors.Is(err, contract.ErrUnsupportedSource) || files.closed {
		t.Fatalf("error = %v, closed = %v; want ErrUnsupportedSource and no open file", err, files.closed)
	}
}

// assertUploadedFields checks the fields that the create request and the upload carried.
func assertUploadedFields(t *testing.T, store *attachStore) {
	t.Helper()
	if store.gotRequest.DocumentID != testDocumentID || store.gotRequest.Name != "synthetic.txt" ||
		store.gotRequest.ContentType != "text/plain" || store.gotRequest.Size != 4 {
		t.Fatalf("create request = %+v; want the document, name, type, and size", store.gotRequest)
	}
	if store.gotName != "synthetic.txt" || store.gotType != "text/plain" || store.gotSize != 4 || string(store.gotBody) != "data" {
		t.Fatalf("upload = %q %q %d %q; want the file as read", store.gotName, store.gotType, store.gotSize, store.gotBody)
	}
}
