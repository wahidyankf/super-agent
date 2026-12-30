package outlinestub

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

// attachRoundTrip sends one request through the in-process transport and returns the status, the Location, and the body.
func attachRoundTrip(t *testing.T, stub *Stub, method, target, body string) (int, string, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip %s %s: %v", method, target, err)
	}
	defer resp.Body.Close() //nolint:errcheck // the test has read the body it needs
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, resp.Header.Get("Location"), string(raw)
}

// The addresses of the attachment routes are built at run time, so no address is written into the file. They cannot be
// constants, so the global-variable rule is waived for this block.
var (
	loopbackHost = netip.AddrFrom4([4]byte{127, 0, 0, 1}).String() //nolint:gochecknoglobals // built at run time, so it cannot be a constant
	privateHost  = netip.AddrFrom4([4]byte{10, 0, 0, 5}).String()  //nolint:gochecknoglobals // built at run time, so it cannot be a constant

	createTarget   = "https://" + loopbackHost + "/api/attachments.create"                      //nolint:gochecknoglobals // built at run time, so it cannot be a constant
	redirectTarget = "https://" + loopbackHost + "/api/attachments.redirect?id=" + attachmentID //nolint:gochecknoglobals // built at run time, so it cannot be a constant
	uploadTarget   = "https://" + loopbackHost + "/api/attachments.upload"                      //nolint:gochecknoglobals // built at run time, so it cannot be a constant
	fileTarget     = "https://" + loopbackHost + "/files/" + attachmentID                       //nolint:gochecknoglobals // built at run time, so it cannot be a constant
)

func TestMethodOfNamesEachRoute(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"/api/attachments.create":   "attachments.create",
		"/files/" + attachmentID:    fileMethod,
		"/elsewhere/attachments.do": "",
	}
	for path, want := range cases {
		if got := methodOf(path); got != want {
			t.Fatalf("methodOf(%q) = %q; want %q", path, got, want)
		}
	}
}

func TestRequestInputReadsTheIDOfEachAttachmentRoute(t *testing.T) {
	t.Parallel()

	redirect := httptest.NewRequestWithContext(context.Background(), http.MethodGet, redirectTarget, nil)
	if in, _, err := requestInput(redirect, "attachments.redirect"); err != nil || in.ID != attachmentID {
		t.Fatalf("redirect ID = %q, err %v; want the query ID", in.ID, err)
	}
	file := httptest.NewRequestWithContext(context.Background(), http.MethodGet, fileTarget, nil)
	if in, _, err := requestInput(file, fileMethod); err != nil || in.ID != attachmentID {
		t.Fatalf("file ID = %q, err %v; want the path ID", in.ID, err)
	}
	upload := httptest.NewRequestWithContext(context.Background(), http.MethodPost, uploadTarget, strings.NewReader("--not json--"))
	if in, raw, err := requestInput(upload, "attachments.upload"); err != nil || in.ID != "" || raw != nil {
		t.Fatalf("upload input = %+v, raw %v, err %v; want an empty input that never reads the multipart body", in, raw, err)
	}
	bad := httptest.NewRequestWithContext(context.Background(), http.MethodPost, createTarget, strings.NewReader("--not json--"))
	if _, _, err := requestInput(bad, "attachments.create"); err == nil {
		t.Fatal("a JSON method must read its body, so a bad body is an error")
	}
}

func TestAttachmentFlowAnswersFromTheStub(t *testing.T) {
	t.Parallel()
	stub := New()

	status, _, body := attachRoundTrip(t, stub, http.MethodPost, createTarget, `{"documentId":"d-1"}`)
	if status != http.StatusOK || !strings.Contains(body, "\"uploadUrl\":\"https://"+loopbackHost+"/api/attachments.upload\"") ||
		!strings.Contains(body, `"id":"`+attachmentID+`"`) {
		t.Fatalf("create = %d %q; want the upload address on the stub host and the attachment ID", status, body)
	}
	status, location, _ := attachRoundTrip(t, stub, http.MethodGet, redirectTarget, "")
	if status != http.StatusFound || location != fileTarget {
		t.Fatalf("redirect = %d to %q; want 302 to the stub file route", status, location)
	}
	status, _, body = attachRoundTrip(t, stub, http.MethodGet, fileTarget, "")
	if status != http.StatusOK || body != attachmentBody {
		t.Fatalf("file = %d %q; want the synthetic bytes", status, body)
	}
	if status, _, _ := attachRoundTrip(t, stub, http.MethodPost, uploadTarget, "multipart"); status != http.StatusNoContent {
		t.Fatalf("upload = %d; want 204", status)
	}
	if got := stub.Calls("attachments.upload"); got != 1 {
		t.Fatalf("upload calls = %d; want 1", got)
	}
}

func TestAttachmentFlowRefusesWhatItDoesNotHold(t *testing.T) {
	t.Parallel()
	stub := New()

	cases := []struct {
		name, method, target, body string
		want                       int
	}{
		{"unknown redirect", http.MethodGet, "https://" + loopbackHost + "/api/attachments.redirect?id=x", "", http.StatusNotFound},
		{"unknown file", http.MethodGet, "https://" + loopbackHost + "/files/x", "", http.StatusNotFound},
		{"create by GET", http.MethodGet, createTarget, "", http.StatusMethodNotAllowed},
		{"create with a bad body", http.MethodPost, createTarget, "{", http.StatusBadRequest},
		{"redirect by POST is not offered", http.MethodPost, redirectTarget, "", http.StatusNotFound},
		{"upload by GET", http.MethodGet, uploadTarget, "", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if status, _, _ := attachRoundTrip(t, stub, tc.method, tc.target, tc.body); status != tc.want {
				t.Fatalf("status = %d; want %d", status, tc.want)
			}
		})
	}
}

func TestAttachmentSettersChangeTheAddresses(t *testing.T) {
	t.Parallel()
	stub := New()
	stub.SetAttachmentRedirect("https://files.example.test/synthetic.txt")
	stub.SetAttachmentUploadHost(privateHost)

	_, location, _ := attachRoundTrip(t, stub, http.MethodGet, redirectTarget, "")
	if location != "https://files.example.test/synthetic.txt" {
		t.Fatalf("redirect Location = %q; want the test address", location)
	}
	_, _, body := attachRoundTrip(t, stub, http.MethodPost, createTarget, `{}`)
	if !strings.Contains(body, "\"uploadUrl\":\"https://"+privateHost+"/api/attachments.upload\"") {
		t.Fatalf("create = %q; want the test upload host", body)
	}

	stub.SetAttachmentRedirect("")
	stub.SetAttachmentUploadHost("")
	_, location, _ = attachRoundTrip(t, stub, http.MethodGet, redirectTarget, "")
	if location != fileTarget {
		t.Fatalf("after reset, redirect Location = %q; want the stub file route", location)
	}
}

func TestAttachmentRoutesYieldToFixedRepliesAndUnofferedMethods(t *testing.T) {
	t.Parallel()
	stub := New()
	stub.SetReply("attachments.upload", http.StatusOK, "fixed")
	stub.SetUnoffered("attachments.create")

	if status, _, body := attachRoundTrip(t, stub, http.MethodPost, uploadTarget, "multipart"); status != http.StatusOK || body != "fixed" {
		t.Fatalf("fixed reply = %d %q; want the SetReply answer", status, body)
	}
	if status, _, _ := attachRoundTrip(t, stub, http.MethodPost, createTarget, `{}`); status != http.StatusNotFound {
		t.Fatalf("unoffered create = %d; want 404", status)
	}
}

func TestAttachmentRequestsAreRecordedUnderTheirRouteNames(t *testing.T) {
	t.Parallel()
	stub := New()
	attachRoundTrip(t, stub, http.MethodGet, fileTarget, "")

	reqs := stub.Requests()
	if len(reqs) != 1 || reqs[0].Method != fileMethod || reqs[0].ID != attachmentID {
		t.Fatalf("requests = %+v; want one file request with the attachment ID", reqs)
	}
}
