package outlineattach

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestNewRefusesABaseWithUserInfoOrNoHost checks that a seam base with user information, or with no host, is refused before
// any request, because only a plain HTTPS host can receive the key.
func TestNewRefusesABaseWithUserInfoOrNoHost(t *testing.T) {
	t.Parallel()
	for _, base := range []string{withUserInfo(v4(127, 0, 0, 1).String(), ""), "https:///files"} {
		_, err := New(testSource(t), fakeCreds{}, Options{Base: base, Client: &http.Client{}})
		if !errors.Is(err, contract.ErrInvalidEndpoint) {
			t.Fatalf("New(%q) error = %v; want ErrInvalidEndpoint", base, err)
		}
	}
}

// TestCreatePassesARefusedURLOfTheTransportThrough checks that a refusal of the address is returned as it is, not as an
// unknown outcome, because the request never left.
func TestCreatePassesARefusedURLOfTheTransportThrough(t *testing.T) {
	t.Parallel()
	ft := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
		return nil, contract.ErrAttachmentURLRefused
	}}
	store := newStore(t, ft, fakeCreds{})

	_, err := store.CreateAttachment(context.Background(), createRequest())
	if !errors.Is(err, contract.ErrAttachmentURLRefused) {
		t.Fatalf("error = %v; want ErrAttachmentURLRefused", err)
	}
}

// TestCreateReportsAReplyThatCannotBeReadAsAnUnknownOutcome checks that a reply cut off while it is read is an unknown
// outcome, so the caller never repeats the create.
func TestCreateReportsAReplyThatCannotBeReadAsAnUnknownOutcome(t *testing.T) {
	t.Parallel()
	ft := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(failingReader{})}, nil
	}}
	store := newStore(t, ft, fakeCreds{})

	_, err := store.CreateAttachment(context.Background(), createRequest())
	if !errors.Is(err, contract.ErrWriteOutcomeUnknown) {
		t.Fatalf("error = %v; want ErrWriteOutcomeUnknown", err)
	}
}

// TestUploadPassesARefusedURLOfTheTransportThrough checks that a refused upload address is returned as it is.
func TestUploadPassesARefusedURLOfTheTransportThrough(t *testing.T) {
	t.Parallel()
	ft := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
		return nil, contract.ErrAttachmentURLRefused
	}}
	store := newStore(t, ft, fakeCreds{})

	err := store.UploadAttachment(context.Background(), uploadTicket("https://docs.example.test/up"), uploadFile("x"))
	if !errors.Is(err, contract.ErrAttachmentURLRefused) {
		t.Fatalf("error = %v; want ErrAttachmentURLRefused", err)
	}
}

// TestDownloadReportsAFailedFileRequest checks that a file request that fails before any reply is reported as the
// network failure, and no bytes are returned.
func TestDownloadReportsAFailedFileRequest(t *testing.T) {
	t.Parallel()
	transport := &fakeTransport{handle: func(call int, _ *http.Request) (*http.Response, error) {
		if call == 1 {
			return reply(http.StatusFound, map[string]string{"Location": "https://docs.example.test/files/x"}, ""), nil
		}
		return nil, errors.New("connection refused")
	}}
	store := newStore(t, transport, fakeCreds{})

	data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, contract.ErrUnreachable) || data != nil {
		t.Fatalf("data %q, error %v; want no data and ErrUnreachable", data, err)
	}
}

// TestDownloadMapsAServerErrorOfTheFile checks that a 5xx reply to the file request is an upstream failure.
func TestDownloadMapsAServerErrorOfTheFile(t *testing.T) {
	t.Parallel()
	transport := &fakeTransport{handle: func(call int, _ *http.Request) (*http.Response, error) {
		if call == 1 {
			return reply(http.StatusFound, map[string]string{"Location": "https://docs.example.test/files/x"}, ""), nil
		}
		return reply(http.StatusInternalServerError, nil, ""), nil
	}}
	store := newStore(t, transport, fakeCreds{})

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); !errors.Is(err, contract.ErrUpstreamFailure) {
		t.Fatalf("error = %v; want ErrUpstreamFailure", err)
	}
}

// TestReadCappedReportsAFailedRead checks that a read that fails is returned, with no bytes.
func TestReadCappedReportsAFailedRead(t *testing.T) {
	t.Parallel()
	data, err := readCapped(failingReader{}, 10)
	if err == nil || data != nil {
		t.Fatalf("data %q, error %v; want no data and an error", data, err)
	}
}

// TestTransportErrorPassesARefusedURLThrough checks the refusal of an address, which no network failure replaces.
func TestTransportErrorPassesARefusedURLThrough(t *testing.T) {
	t.Parallel()
	if err := transportError(contract.ErrAttachmentURLRefused); !errors.Is(err, contract.ErrAttachmentURLRefused) {
		t.Fatalf("transportError = %v; want ErrAttachmentURLRefused", err)
	}
}
