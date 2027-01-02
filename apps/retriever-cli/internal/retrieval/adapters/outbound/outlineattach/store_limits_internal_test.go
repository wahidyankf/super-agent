package outlineattach

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// thirdPartyHost is a storage host that is not the source's own, as a presigned upload address names.
const thirdPartyHost = "uploads.example.test"

// TestUploadRefusesAFileOverTheLimitBeforeReadingIt checks that the store refuses a file whose declared size is over the
// attachment limit. The body fails on its first read, so a read would show as another error, and no request is sent.
func TestUploadRefusesAFileOverTheLimitBeforeReadingIt(t *testing.T) {
	t.Parallel()
	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(http.StatusNoContent, nil, ""), nil }}
	file := ports.AttachmentFile{
		Name: "big.bin", ContentType: "application/octet-stream", Size: contract.MaxAttachmentBytes + 1, Body: failingReader{},
	}
	err := newStore(t, transport, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket("https://"+thirdPartyHost+"/bucket"), file)
	if !errors.Is(err, contract.ErrAttachmentTooLarge) || len(transport.seen) != 0 {
		t.Fatalf("error = %v, requests = %d; want ErrAttachmentTooLarge and no request", err, len(transport.seen))
	}
}

// TestUploadToAThirdPartyTicketHostSendsNoCredential checks that a ticket naming a host other than the source's own receives
// the file and its form fields, and no credential: no Authorization, no cookie, and no header that carries the key.
func TestUploadToAThirdPartyTicketHostSendsNoCredential(t *testing.T) {
	t.Parallel()
	transport := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return reply(http.StatusNoContent, nil, ""), nil }}
	err := newStore(t, transport, fakeCreds{}).UploadAttachment(context.Background(), uploadTicket("https://"+thirdPartyHost+"/bucket"), uploadFile("synthetic upload body"))
	if err != nil || len(transport.seen) != 1 {
		t.Fatalf("error = %v, requests = %d; want one send to the ticket host", err, len(transport.seen))
	}
	sent := transport.seen[0]
	if !strings.HasPrefix(sent.url, "https://"+thirdPartyHost+"/bucket") {
		t.Fatalf("send went to %q; want the ticket host", sent.url)
	}
	if sent.auth != "" || sent.header.Get("Cookie") != "" {
		t.Fatalf("authorization = %q, cookie = %q; want no credential on a third-party host", sent.auth, sent.header.Get("Cookie"))
	}
	for name, values := range sent.header {
		for _, value := range values {
			if strings.Contains(value, testKey) {
				t.Fatalf("header %s carries the key; want no key on a third-party host", name)
			}
		}
	}
}

// TestRedirectTargetFollowsARelativeLocationOnTheSourceHostOnly checks a Location with no host. It resolves against the URL
// that answered it: a path resolves to the source host and is followed, and a scheme-relative address that names another
// host is refused.
func TestRedirectTargetFollowsARelativeLocationOnTheSourceHostOnly(t *testing.T) {
	t.Parallel()
	store := newStore(t, &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, errors.New("no request is expected") }}, fakeCreds{})
	from := store.apiURL("attachments.redirect", nil)

	next, err := store.redirectTarget(from, "/files/synthetic.txt")
	if err != nil || next.String() != "https://"+testHost+"/files/synthetic.txt" {
		t.Fatalf("relative path: url %v, error %v; want the path on the source host", next, err)
	}
	if next, err := store.redirectTarget(from, "//"+thirdPartyHost+"/files/synthetic.txt"); err != nil || next.Hostname() != thirdPartyHost {
		t.Fatalf("scheme-relative: url %v, error %v; want another host over https", next, err)
	}
}
