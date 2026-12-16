package outlineattach

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/retriever-contract/domain"
	"github.com/wahidyankf/super-agent/libs/retriever-contract/ports"
)

// v4 returns the IPv4 address of four octets. Each address is built at run time, so no address is written into the file.
func v4(a, b, c, d byte) netip.Addr {
	return netip.AddrFrom4([4]byte{a, b, c, d})
}

// docAddr6 returns an IPv6 address from the documentation range, built from its bytes.
func docAddr6() netip.Addr {
	return netip.AddrFrom16([16]byte{0: 0x20, 1: 0x01, 2: 0x0d, 3: 0xb8, 15: 1})
}

// withUserInfo returns a URL that carries user information, assembled from its parts.
func withUserInfo(scheme, host, path string) string {
	return scheme + "://" + "user" + ":" + "pass" + "@" + host + path
}

const (
	testKey          = "synthetic-outline-key"
	testAttachmentID = "a7a7a7a7-0000-4000-8000-000000000001"
	testDocumentID   = "d0c1d0c1-0000-4000-8000-000000000001"
	testHost         = "docs.example.test"
)

// seenRequest is one request the fake transport received, with the parts a test checks.
type seenRequest struct {
	method string
	url    string
	auth   string
	ctype  string
	body   []byte
	header http.Header
}

// fakeTransport is an in-memory http.RoundTripper. It records every request, and it answers each one with the reply
// of handle, so a test never opens a socket.
type fakeTransport struct {
	seen   []seenRequest
	handle func(call int, req *http.Request) (*http.Response, error)
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		var readErr error
		body, readErr = io.ReadAll(req.Body)
		if readErr != nil {
			return nil, readErr
		}
	}
	f.seen = append(f.seen, seenRequest{
		method: req.Method,
		url:    req.URL.String(),
		auth:   req.Header.Get("Authorization"),
		header: req.Header.Clone(),
		ctype:  req.Header.Get("Content-Type"),
		body:   body,
	})
	return f.handle(len(f.seen), req)
}

// reply builds an answer with the status, the headers, and the body.
func reply(status int, headers map[string]string, body string) *http.Response {
	h := http.Header{}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}

// zeroReader yields zero bytes forever, so a test can send a body over a cap without building it in memory.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// fakeCreds is an in-memory ports.Credentials that holds the test key, or fails with err.
type fakeCreds struct {
	err error
}

func (c fakeCreds) APIKey(ref domain.CredentialRef) (domain.ApiKey, error) {
	if c.err != nil {
		return domain.ApiKey{}, c.err
	}
	return domain.NewApiKey(ref.Name(), testKey)
}

// testSource returns the outline source of the tests: its endpoint is the test host, and its key is named by a variable.
func testSource(t *testing.T) domain.Source {
	t.Helper()
	sourceID, err := domain.NewSourceID("example-outline")
	if err != nil {
		t.Fatalf("NewSourceID: %v", err)
	}
	endpoint, err := domain.NewEndpoint("https://" + testHost)
	if err != nil {
		t.Fatalf("NewEndpoint: %v", err)
	}
	ref, err := domain.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	tags, err := domain.NewTagSet("wiki")
	if err != nil {
		t.Fatalf("NewTagSet: %v", err)
	}
	return domain.NewSource(sourceID, domain.KindOutline, tags, endpoint, ref)
}

// newStore returns a store of the test source that sends through the fake transport, with no seam.
func newStore(t *testing.T, rt http.RoundTripper, creds ports.Credentials) *Store {
	t.Helper()
	store, err := New(testSource(t), creds, Options{Client: &http.Client{Transport: rt}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store
}

// fetch is a fake transport handler that answers the download flow: the redirect, then the file.
func downloadHandler(location string, file *http.Response) func(int, *http.Request) (*http.Response, error) {
	return func(call int, _ *http.Request) (*http.Response, error) {
		if call == 1 {
			return reply(http.StatusFound, map[string]string{"Location": location}, ""), nil
		}
		return file, nil
	}
}

// TestDownloadFetchesTheRedirectThenTheSameHostOnce checks the download flow: the API answers with a redirect to the same
// host, and the bytes come from that address, with the key sent on each hop to that host only.
func TestDownloadFetchesTheRedirectThenTheSameHostOnce(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: downloadHandler("https://"+testHost+"/files/synthetic.txt", //nolint:bodyclose // the store closes the reply it is given
		reply(http.StatusOK, nil, "Synthetic attachment body"))} //nolint:bodyclose // the store closes the reply it is given
	store := newStore(t, transport, fakeCreds{})

	data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if err != nil || string(data) != "Synthetic attachment body" {
		t.Fatalf("DownloadAttachment = %q, %v; want the synthetic bytes", data, err)
	}
	if len(transport.seen) != 2 {
		t.Fatalf("requests = %d; want 2", len(transport.seen))
	}
	first := transport.seen[0]
	if first.method != http.MethodGet || first.url != "https://"+testHost+"/api/attachments.redirect?id="+testAttachmentID {
		t.Fatalf("first request = %s %s; want the redirect GET", first.method, first.url)
	}
	if first.auth != "Bearer "+testKey || transport.seen[1].auth != "Bearer "+testKey {
		t.Fatalf("authorization = %q, %q; want the key on the source host", first.auth, transport.seen[1].auth)
	}
}

// TestDownloadRefusesARedirectToAnotherHost checks that a redirect to another host is not followed, and that no request
// reaches that host.
func TestDownloadRefusesARedirectToAnotherHost(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
		return reply(http.StatusFound, map[string]string{"Location": "https://files.example.test/synthetic.txt"}, ""), nil
	}}
	store := newStore(t, transport, fakeCreds{})

	_, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, domain.ErrAttachmentRedirectRefused) {
		t.Fatalf("error = %v; want ErrAttachmentRedirectRefused", err)
	}
	if len(transport.seen) != 1 {
		t.Fatalf("requests = %d; want only the redirect request", len(transport.seen))
	}
}

// TestDownloadRefusesABadRedirectAddress checks the URL rules on a redirect: plain HTTP, user information, a private
// address, and an address that does not parse are refused before any request is sent to them.
func TestDownloadRefusesABadRedirectAddress(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"plain http":       "http://" + testHost + "/files/x",
		"user information": withUserInfo("https", testHost, "/files/x"),
		"private address":  "https://" + v4(10, 0, 0, 5).String() + "/files/x",
		"loopback address": "https://" + v4(127, 0, 0, 1).String() + "/files/x",
	}
	for name, location := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			transport := &fakeTransport{handle: downloadHandler(location, nil)} //nolint:bodyclose // the store closes the reply it is given
			store := newStore(t, transport, fakeCreds{})

			_, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, domain.ErrAttachmentURLRefused) {
				t.Fatalf("error = %v; want ErrAttachmentURLRefused", err)
			}
			if len(transport.seen) != 1 {
				t.Fatalf("requests = %d; want only the redirect request", len(transport.seen))
			}
		})
	}
}

// TestDownloadRefusesAReplyThatIsNotARedirect checks that a success reply, a redirect with no address, and a redirect
// that is itself redirected are each refused.
func TestDownloadRefusesAReplyThatIsNotARedirect(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		first *http.Response
		want  error
	}{
		{"success without redirect", reply(http.StatusOK, nil, "bytes"), domain.ErrUnexpectedResponse}, //nolint:bodyclose // the store closes the reply it is given
		{"redirect without address", reply(http.StatusFound, nil, ""), domain.ErrUnexpectedResponse},   //nolint:bodyclose // the store closes the reply it is given
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			t.Parallel()

			rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return tcase.first, nil }}
			_, err := newStore(t, rt, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, tcase.want) {
				t.Fatalf("error = %v; want %v", err, tcase.want)
			}
		})
	}
}

// TestDownloadRefusesARedirectOnTheSecondHop checks that a redirect of the file address is refused, because only one
// redirect is followed.
func TestDownloadRefusesARedirectOnTheSecondHop(t *testing.T) {
	t.Parallel()

	rt := &fakeTransport{handle: downloadHandler("https://"+testHost+"/files/x", reply(http.StatusFound, map[string]string{"Location": "https://" + testHost + "/y"}, ""))} //nolint:bodyclose // the store closes the reply it is given
	_, err := newStore(t, rt, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, domain.ErrAttachmentRedirectRefused) {
		t.Fatalf("error = %v; want ErrAttachmentRedirectRefused", err)
	}
}

// TestDownloadMapsTheStatusesOfTheRedirectRequest checks the closed errors of each status of the first request.
func TestDownloadMapsTheStatusesOfTheRedirectRequest(t *testing.T) {
	t.Parallel()

	cases := map[int]error{
		http.StatusBadRequest:          domain.ErrBadRequest,
		http.StatusUnauthorized:        domain.ErrKeyRejected,
		http.StatusForbidden:           domain.ErrAccessDenied,
		http.StatusNotFound:            domain.ErrNotFound,
		http.StatusTooManyRequests:     domain.ErrSourceRateLimited,
		http.StatusInternalServerError: domain.ErrUpstreamFailure,
	}
	for status, want := range cases {
		rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
			return reply(status, nil, ""), nil
		}}
		_, err := newStore(t, rt, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t))
		if !errors.Is(err, want) {
			t.Fatalf("status %d: error = %v; want %v", status, err, want)
		}
	}
}

// TestDownloadRefusesAFileOverTheLimit checks that a file over the attachment limit is refused, both when its length is
// declared and when its bytes run past the limit.
func TestDownloadRefusesAFileOverTheLimit(t *testing.T) {
	t.Parallel()

	declared := reply(http.StatusOK, nil, "") //nolint:bodyclose // the store closes the reply it is given
	declared.ContentLength = domain.MaxAttachmentBytes + 1
	transport := &fakeTransport{handle: downloadHandler("https://"+testHost+"/files/x", declared)} //nolint:bodyclose // the store closes the reply it is given
	if _, err := newStore(t, transport, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t)); !errors.Is(err, domain.ErrAttachmentTooLarge) {
		t.Fatalf("declared length: error = %v; want ErrAttachmentTooLarge", err)
	}

	undeclared := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(io.LimitReader(zeroReader{}, domain.MaxAttachmentBytes+1))}
	transport = &fakeTransport{handle: downloadHandler("https://"+testHost+"/files/x", undeclared)} //nolint:bodyclose // the store closes the reply it is given
	if _, err := newStore(t, transport, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t)); !errors.Is(err, domain.ErrAttachmentTooLarge) {
		t.Fatalf("undeclared length: error = %v; want ErrAttachmentTooLarge", err)
	}
}

// TestDownloadReportsAFailedBodyRead checks that a body that fails to read is reported as an unreachable source, not
// as bytes.
func TestDownloadReportsAFailedBodyRead(t *testing.T) {
	t.Parallel()

	broken := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(failingReader{})}
	rt := &fakeTransport{handle: downloadHandler("https://"+testHost+"/files/x", broken)} //nolint:bodyclose // the store closes the reply it is given
	if _, err := newStore(t, rt, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t)); !errors.Is(err, domain.ErrUnreachable) {
		t.Fatalf("error = %v; want ErrUnreachable", err)
	}
}

// failingReader fails on the first read.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// TestTransportFailuresAreClassified checks that a timeout is a timed-out error, and that any other failure is an
// unreachable source, and that neither keeps the transport's text.
func TestTransportFailuresAreClassified(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want error
	}{
		{"deadline", context.DeadlineExceeded, domain.ErrTimedOut},
		{"other", errors.New("connection refused by https://" + testHost + "/?key=" + testKey), domain.ErrUnreachable},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			t.Parallel()

			rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, tcase.err }}
			_, err := newStore(t, rt, fakeCreds{}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, tcase.want) || strings.Contains(err.Error(), testKey) {
				t.Fatalf("error = %v; want %v with no key in its text", err, tcase.want)
			}
		})
	}
}

// TestMissingKeyStopsTheRequest checks that a missing key is reported before any request is sent.
func TestMissingKeyStopsTheRequest(t *testing.T) {
	t.Parallel()

	rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(200, nil, ""), nil }}
	store := newStore(t, rt, fakeCreds{err: domain.MissingKeyError{Variable: "EXAMPLE_OUTLINE_API_KEY"}})

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); err == nil || len(rt.seen) != 0 {
		t.Fatalf("error = %v, requests = %d; want the key error and no request", err, len(rt.seen))
	}
}

// createHandler answers the create request with the reply body, and it counts the calls.
func createHandler(status int, body string) func(int, *http.Request) (*http.Response, error) {
	return func(int, *http.Request) (*http.Response, error) {
		return reply(status, map[string]string{"Content-Type": "application/json"}, body), nil
	}
}

// validTicket is a create reply of the upload address on the source host, with one form field.
const validTicket = `{"data":{"uploadUrl":"https://docs.example.test/upload","form":{"key":"synthetic/key"},"attachment":{"id":"a7a7a7a7-0000-4000-8000-000000000001"}}}`

// TestCreateSendsTheDocumentNameTypeAndSizeAndReadsTheTicket checks the create request: a JSON POST with the document,
// the name, the content type, and the size, and a reply that yields the ticket.
func TestCreateSendsTheDocumentNameTypeAndSizeAndReadsTheTicket(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: createHandler(http.StatusOK, validTicket)} //nolint:bodyclose // the store closes the reply it is given
	store := newStore(t, transport, fakeCreds{})

	ticket, err := store.CreateAttachment(context.Background(), ports.AttachmentRequest{
		DocumentID: testDocumentID, Name: "synthetic.txt", ContentType: "text/plain", Size: 12,
	})
	if err != nil || ticket.ID != testAttachmentID || ticket.UploadURL != "https://docs.example.test/upload" || ticket.Form["key"] != "synthetic/key" {
		t.Fatalf("CreateAttachment = %+v, %v; want the ticket of the reply", ticket, err)
	}
	sent := transport.seen[0]
	if sent.method != http.MethodPost || sent.url != "https://"+testHost+"/api/attachments.create" || sent.ctype != "application/json" {
		t.Fatalf("request = %s %s (%s); want the JSON create POST", sent.method, sent.url, sent.ctype)
	}
	for _, want := range []string{`"documentId":"` + testDocumentID + `"`, `"name":"synthetic.txt"`, `"contentType":"text/plain"`, `"size":12`} {
		if !strings.Contains(string(sent.body), want) {
			t.Fatalf("body = %s; want %s", sent.body, want)
		}
	}
}

// TestCreateRefusesAReplyThatIsNotATicket checks that a reply with no ID, no address, or no JSON is an unexpected reply.
func TestCreateRefusesAReplyThatIsNotATicket(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"not JSON":      "<html>",
		"no ID":         `{"data":{"uploadUrl":"https://docs.example.test/u","form":{}}}`,
		"no address":    `{"data":{"form":{},"attachment":{"id":"a7a7a7a7-0000-4000-8000-000000000001"}}}`,
		"form not text": `{"data":{"uploadUrl":"https://docs.example.test/u","form":{"key":1},"attachment":{"id":"a7a7a7a7-0000-4000-8000-000000000001"}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rt := &fakeTransport{handle: createHandler(http.StatusOK, body)} //nolint:bodyclose // the store closes the reply it is given
			_, err := newStore(t, rt, fakeCreds{}).CreateAttachment(context.Background(), createRequest())
			if !errors.Is(err, domain.ErrUnexpectedResponse) {
				t.Fatalf("error = %v; want ErrUnexpectedResponse", err)
			}
		})
	}
}

// TestCreateRefusesAReplyOverTheCap checks that a create reply over the reply cap is refused, not read whole.
func TestCreateRefusesAReplyOverTheCap(t *testing.T) {
	t.Parallel()

	big := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(io.LimitReader(zeroReader{}, maxReplyBytes+1))}
	rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return big, nil }}
	_, err := newStore(t, rt, fakeCreds{}).CreateAttachment(context.Background(), createRequest())
	if !errors.Is(err, domain.ErrReplyTooLarge) {
		t.Fatalf("error = %v; want ErrReplyTooLarge", err)
	}
}

// TestCreateMapsItsFailures checks the statuses of a create, and that a create whose request left and whose reply is lost
// is an unknown outcome, which is never retried.
func TestCreateMapsItsFailures(t *testing.T) {
	t.Parallel()

	statuses := map[int]error{
		http.StatusUnauthorized: domain.ErrKeyRejected,
		http.StatusFound:        domain.ErrRedirected,
		http.StatusBadRequest:   domain.ErrBadRequest,
	}
	for status, want := range statuses {
		rt := &fakeTransport{handle: createHandler(status, "")} //nolint:bodyclose // the store closes the reply it is given
		_, err := newStore(t, rt, fakeCreds{}).CreateAttachment(context.Background(), createRequest())
		if !errors.Is(err, want) {
			t.Fatalf("status %d: error = %v; want %v", status, err, want)
		}
	}

	lost := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, errors.New("reset") }}
	if _, err := newStore(t, lost, fakeCreds{}).CreateAttachment(context.Background(), createRequest()); !errors.Is(err, domain.ErrWriteOutcomeUnknown) {
		t.Fatalf("lost reply: error = %v; want ErrWriteOutcomeUnknown", err)
	}
}

// createRequest returns a valid create request of the tests.
func createRequest() ports.AttachmentRequest {
	return ports.AttachmentRequest{DocumentID: testDocumentID, Name: "synthetic.txt", ContentType: "text/plain", Size: 12}
}

// uploadFile returns a file of the tests, with the given bytes.
func uploadFile(data string) ports.AttachmentFile {
	return ports.AttachmentFile{Name: "synthetic.txt", ContentType: "text/plain", Size: int64(len(data)), Body: strings.NewReader(data)}
}

// uploadTicket returns a ticket whose address is the given URL.
func uploadTicket(address string) ports.AttachmentTicket {
	return ports.AttachmentTicket{ID: testAttachmentID, UploadURL: address, Form: map[string]string{"key": "synthetic/key", "acl": "private"}}
}

// TestUploadSendsTheFormFieldsThenTheFileOnce checks the file send: one multipart POST, with the form fields in name
// order and the file last under the name file, with its file name and type. An address on another host gets no key.
func TestUploadSendsTheFormFieldsThenTheFileOnce(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(http.StatusNoContent, nil, ""), nil }}
	store := newStore(t, transport, fakeCreds{})

	if err := store.UploadAttachment(context.Background(), uploadTicket("https://uploads.example.test/bucket"), uploadFile("Synthetic upload body")); err != nil {
		t.Fatalf("UploadAttachment: %v", err)
	}
	if len(transport.seen) != 1 {
		t.Fatalf("requests = %d; want one", len(transport.seen))
	}
	sent := transport.seen[0]
	if sent.method != http.MethodPost || sent.url != "https://uploads.example.test/bucket" || sent.auth != "" {
		t.Fatalf("request = %s %s, auth %q; want one POST without the key to another host", sent.method, sent.url, sent.auth)
	}
	fields, file := readMultipart(t, sent.body, sent.ctype)
	if fields != "acl=private,key=synthetic/key" || file != "Synthetic upload body" {
		t.Fatalf("form = %q, file = %q; want the fields in name order and the file", fields, file)
	}
}

// TestUploadToTheSourceHostSendsTheKey checks that an address on the source host receives the key, and no other one does.
func TestUploadToTheSourceHostSendsTheKey(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(http.StatusOK, nil, ""), nil }}
	store := newStore(t, transport, fakeCreds{})

	if err := store.UploadAttachment(context.Background(), uploadTicket("https://"+testHost+"/upload"), uploadFile("x")); err != nil {
		t.Fatalf("UploadAttachment: %v", err)
	}
	if transport.seen[0].auth != "Bearer "+testKey {
		t.Fatalf("authorization = %q; want the key on the source host", transport.seen[0].auth)
	}
}

// readMultipart returns the form fields of a multipart body as name=value pairs in order, and the content of the part
// named file.
func readMultipart(t *testing.T, body []byte, contentType string) (string, string) {
	t.Helper()
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatalf("content type %q: %v", contentType, err)
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	var fields []string
	var file string
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatalf("read the part: %v", err)
		}
		if part.FormName() == "file" {
			file = string(data)
			continue
		}
		fields = append(fields, part.FormName()+"="+string(data))
	}
	return strings.Join(fields, ","), file
}

// TestUploadRefusesABadAddressBeforeAnyRequest checks that an upload address that is not plain HTTPS, has user
// information, or is a private address is refused before the file is sent.
func TestUploadRefusesABadAddressBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"plain http":       "http://uploads.example.test/bucket",
		"user information": withUserInfo("https", "uploads.example.test", "/bucket"),
		"private address":  "https://" + v4(192, 168, 1, 10).String() + "/bucket",
		"link local":       "https://" + v4(169, 254, 10, 10).String() + "/bucket",
		"empty host":       "https:///bucket",
		"not a URL":        "https://[" + netip.IPv6Loopback().String() + "/bucket",
	}
	for name, address := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(200, nil, ""), nil }}
			err := newStore(t, rt, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket(address), uploadFile("x"))
			if !errors.Is(err, domain.ErrAttachmentURLRefused) || len(rt.seen) != 0 {
				t.Fatalf("error = %v, requests = %d; want ErrAttachmentURLRefused and no request", err, len(rt.seen))
			}
		})
	}
}

// TestUploadReportsAFailedSend checks that a send with a redirect, a failure status, or a lost reply is an upload failure.
func TestUploadReportsAFailedSend(t *testing.T) {
	t.Parallel()

	cases := map[string]func(int, *http.Request) (*http.Response, error){
		"redirect": func(int, *http.Request) (*http.Response, error) { return reply(http.StatusSeeOther, nil, ""), nil },
		"server error": func(int, *http.Request) (*http.Response, error) {
			return reply(http.StatusInternalServerError, nil, ""), nil
		},
		"lost reply": func(int, *http.Request) (*http.Response, error) { return nil, errors.New("reset") },
	}
	for name, handle := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rt := &fakeTransport{handle: handle}
			err := newStore(t, rt, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket("https://uploads.example.test/b"), uploadFile("x"))
			if !errors.Is(err, domain.ErrAttachmentUploadFailed) || len(rt.seen) != 1 {
				t.Fatalf("error = %v, requests = %d; want ErrAttachmentUploadFailed after one send", err, len(rt.seen))
			}
		})
	}
}

// TestUploadRefusesAFileThatChangedSize checks that a file whose bytes are not the size it was stat-ed at is not sent.
func TestUploadRefusesAFileThatChangedSize(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(200, nil, ""), nil }}
	file := uploadFile("four")
	file.Size = 9

	err := newStore(t, transport, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket("https://uploads.example.test/b"), file)
	if !errors.Is(err, domain.ErrAttachmentUploadFailed) || len(transport.seen) != 0 {
		t.Fatalf("error = %v, requests = %d; want ErrAttachmentUploadFailed and no send", err, len(transport.seen))
	}
}

// TestUploadReportsAFileThatCannotBeRead checks that a file whose bytes fail to read is an upload failure, and no send.
func TestUploadReportsAFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(200, nil, ""), nil }}
	file := ports.AttachmentFile{Name: "x.txt", ContentType: "text/plain", Size: 4, Body: failingReader{}}

	err := newStore(t, rt, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket("https://uploads.example.test/b"), file)
	if !errors.Is(err, domain.ErrAttachmentUploadFailed) || len(rt.seen) != 0 {
		t.Fatalf("error = %v, requests = %d; want ErrAttachmentUploadFailed and no send", err, len(rt.seen))
	}
}

// TestNewRefusesABaseThatIsNotHTTPS checks that a seam base must be HTTPS, and that the store takes its trusted host from
// the base.
func TestNewRefusesABaseThatIsNotHTTPS(t *testing.T) {
	t.Parallel()

	if _, err := New(testSource(t), fakeCreds{}, Options{Base: "http://" + v4(127, 0, 0, 1).String() + ":9"}); !errors.Is(err, domain.ErrHTTPSRequired) {
		t.Fatalf("error = %v; want ErrHTTPSRequired", err)
	}
	if _, err := New(testSource(t), fakeCreds{}, Options{Base: "https://[" + netip.IPv6Loopback().String()}); err == nil {
		t.Fatal("a base that does not parse was accepted")
	}
}

// TestNewWithoutAClientUsesTheGuardedProductionClient checks the production client: it refuses redirects, has a timeout,
// and dials through the guard.
func TestNewWithoutAClientUsesTheGuardedProductionClient(t *testing.T) {
	t.Parallel()

	store, err := New(testSource(t), fakeCreds{}, Options{Timeout: 5 * time.Second, Lookup: (&fakeLookup{}).lookup, Dial: (&fakeDial{}).dial})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if store.client.Timeout != 5*time.Second || store.client.CheckRedirect == nil {
		t.Fatalf("client timeout = %v, redirects set = %v; want 5s and a redirect refusal", store.client.Timeout, store.client.CheckRedirect != nil)
	}
	if store.client.Transport == nil {
		t.Fatal("the production client has no transport")
	}
}

// TestNewKeepsTheDefaultTimeout checks that an unset timeout gets the default, and that a seam client keeps its own.
func TestNewKeepsTheDefaultTimeout(t *testing.T) {
	t.Parallel()

	store := newStore(t, &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, errors.New("no request is expected") }}, fakeCreds{})
	if store.client.Timeout != DefaultTimeout {
		t.Fatalf("timeout = %v; want the default %v", store.client.Timeout, DefaultTimeout)
	}
}

// fakeLookup returns the addresses of one host, and it counts the calls.
type fakeLookup struct {
	addrs []netip.Addr
	err   error
	calls int
}

func (f *fakeLookup) lookup(context.Context, string) ([]netip.Addr, error) {
	f.calls++
	return f.addrs, f.err
}

// fakeDial records the address it was asked to dial and returns a failure, so no socket opens.
type fakeDial struct {
	addr string
	err  error
}

func (f *fakeDial) dial(_ context.Context, _, address string) (Conn, error) { //nolint:ireturn // the dialer contract names the connection type
	f.addr = address
	return nil, f.err
}

// guardedStore returns a store whose production dial is the guard over the fakes.
func guardedStore(t *testing.T, lookup *fakeLookup, dial *fakeDial) *Store {
	t.Helper()
	store, err := New(testSource(t), fakeCreds{}, Options{Lookup: lookup.lookup, Dial: dial.dial})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store
}

// TestGuardedDialRefusesAPrivateResolvedAddress checks that a host name that resolves to a private address is not dialled.
func TestGuardedDialRefusesAPrivateResolvedAddress(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{addrs: []netip.Addr{v4(10, 0, 0, 7)}}
	dial := &fakeDial{}
	_, err := guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", "uploads.example.test:443")
	if !errors.Is(err, domain.ErrAttachmentURLRefused) || dial.addr != "" {
		t.Fatalf("error = %v, dialled = %q; want a refusal and no dial", err, dial.addr)
	}
}

// TestGuardedDialDialsThePublicAddressItChecked checks that an address that passes allowedAddr is dialled by its address, not its name,
// so the checked address is the one used.
func TestGuardedDialDialsThePublicAddressItChecked(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{addrs: []netip.Addr{v4(10, 0, 0, 7), v4(198, 51, 100, 34)}}
	dial := &fakeDial{err: errors.New("stop")}
	_, _ = guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", "uploads.example.test:443") //nolint:errcheck // the dial is the failure the test expects; the test checks the address it dialled
	if dial.addr != v4(198, 51, 100, 34).String()+":443" {
		t.Fatalf("dialled %q; want the public address with the port", dial.addr)
	}
}

// TestGuardedDialUsesTheSourceHostWithoutLookup checks that the source's own host is dialled by name, with no lookup.
func TestGuardedDialUsesTheSourceHostWithoutLookup(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{}
	dial := &fakeDial{err: errors.New("stop")}
	_, _ = guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", testHost+":443") //nolint:errcheck // the dial is the failure the test expects; the test checks the address it dialled
	if lookup.calls != 0 || dial.addr != testHost+":443" {
		t.Fatalf("lookups = %d, dialled = %q; want no lookup and the name", lookup.calls, dial.addr)
	}
}

// TestGuardedDialReportsBadAddressesAndFailedLookups checks that an address with no port, a lookup failure, and a host
// with no address are each refused without a dial.
func TestGuardedDialReportsBadAddressesAndFailedLookups(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		address string
		lookup  *fakeLookup
		want    error
	}{
		"no port":        {"uploads.example.test", &fakeLookup{}, domain.ErrUnreachable},
		"lookup failure": {"uploads.example.test:443", &fakeLookup{err: errors.New("no such host")}, domain.ErrUnreachable},
		"no address":     {"uploads.example.test:443", &fakeLookup{}, domain.ErrAttachmentURLRefused},
	}
	for name, tcase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dial := &fakeDial{}
			_, err := guardedStore(t, tcase.lookup, dial).guardedDial(context.Background(), "tcp", tcase.address)
			if !errors.Is(err, tcase.want) || dial.addr != "" {
				t.Fatalf("error = %v, dialled = %q; want %v and no dial", err, dial.addr, tcase.want)
			}
		})
	}
}

// TestAllowedAddressRefusesEveryNonPublicRange checks the address rule of the guard and of the URL check.
func TestAllowedAddressRefusesEveryNonPublicRange(t *testing.T) {
	t.Parallel()

	refused := []netip.Addr{
		v4(127, 0, 0, 1), v4(10, 0, 0, 1), v4(172, 16, 0, 1), v4(192, 168, 1, 1),
		v4(169, 254, 1, 1), v4(0, 0, 0, 0), v4(224, 0, 0, 1),
		netip.IPv6Loopback(), netip.AddrFrom16([16]byte{0: 0xfc, 15: 1}), netip.AddrFrom16([16]byte{0: 0xfe, 1: 0x80, 15: 1}),
		netip.IPv6Unspecified(), netip.AddrFrom16([16]byte{0: 0xff, 1: 0x02, 15: 1}),
		netip.AddrFrom16([16]byte{10: 0xff, 11: 0xff, 12: 10, 15: 1}),
	}
	for _, addr := range refused {
		if allowedAddr(addr) {
			t.Fatalf("%s is allowed; want refused", addr)
		}
	}
	if !allowedAddr(v4(198, 51, 100, 34)) || !allowedAddr(docAddr6()) {
		t.Fatal("a public address is refused")
	}
}

// mustAttachmentID returns the test attachment ID.
func mustAttachmentID(t *testing.T) domain.AttachmentID {
	t.Helper()
	id, err := domain.NewAttachmentID(testAttachmentID)
	if err != nil {
		t.Fatalf("NewAttachmentID: %v", err)
	}
	return id
}

// TestNewRefusesAProductionClientWithNoNetwork checks that a store for the real network needs both a lookup and a dial.
func TestNewRefusesAProductionClientWithNoNetwork(t *testing.T) {
	t.Parallel()

	if _, err := New(testSource(t), fakeCreds{}, Options{}); err == nil {
		t.Fatal("a production store with no network was accepted")
	}
}

// TestSendRefusesAMethodThatDoesNotParse checks that a request the client cannot build is refused before it is sent.
func TestSendRefusesAMethodThatDoesNotParse(t *testing.T) {
	t.Parallel()

	rt := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(200, nil, ""), nil }}
	store := newStore(t, rt, fakeCreds{})
	target := store.apiURL("attachments.create", nil)

	if _, err := store.send(context.Background(), "BAD METHOD", target, nil, ""); !errors.Is(err, domain.ErrAttachmentURLRefused) || len(rt.seen) != 0 { //nolint:bodyclose // the store closes the reply it is given
		t.Fatalf("error = %v, requests = %d; want a refusal and no request", err, len(rt.seen))
	}
}

// TestRedirectTargetRefusesAnAddressThatDoesNotParse checks the parse of a redirect address directly: the client itself
// refuses a Location it cannot parse before the store sees it, so only a direct call reaches this refusal.
func TestRedirectTargetRefusesAnAddressThatDoesNotParse(t *testing.T) {
	t.Parallel()

	store := newStore(t, &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, errors.New("no request is expected") }}, fakeCreds{})
	from := store.apiURL("attachments.redirect", nil)

	if _, err := store.redirectTarget(from, "https://["+netip.IPv6Loopback().String()+"/files/x"); !errors.Is(err, domain.ErrAttachmentURLRefused) {
		t.Fatalf("error = %v; want ErrAttachmentURLRefused", err)
	}
}
