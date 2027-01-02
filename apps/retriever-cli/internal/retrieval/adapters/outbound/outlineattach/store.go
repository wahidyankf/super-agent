// Package outlineattach is the outbound adapter of the Outline attachments. It sends the three requests of an attachment
// over HTTPS: the create request that asks for an upload address, the send of the file to that address, and the download
// redirect that names the bytes. The API key goes only to the source's own host. Every address that Outline sends is
// checked before a request is made to it. A download may follow one redirect to another host, anonymously, under the rules
// of redirect.go.
package outlineattach

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime/multipart"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// DefaultTimeout bounds one request of the attachment flow when the caller names no timeout. A send of a 25 MiB file
// needs more than an API call, so the bound is generous.
const DefaultTimeout = 2 * time.Minute

// maxReplyBytes caps the reply of the create request, the same cap as the engine's reply: 10 MiB.
const maxReplyBytes int64 = 10 << 20

// errNoNetwork refuses a store built for the real network with no dial or lookup function.
var errNoNetwork = errors.New("the attachment store has no network")

// LookupFunc returns the addresses of a host name. The composition root passes the real resolver.
type LookupFunc func(ctx context.Context, host string) ([]netip.Addr, error)

// Conn is the connection that a DialFunc returns.
type Conn = net.Conn

// DialFunc opens a connection to an address. The composition root passes the real dialer.
type DialFunc func(ctx context.Context, network, address string) (Conn, error)

// Options are the settings of one store. Base and Client come from the loopback test seam when it is on. Without a seam, the
// store reaches the source endpoint over HTTPS, and Lookup and Dial are the real network.
type Options struct {
	Base    string
	Client  *http.Client
	Timeout time.Duration
	Lookup  LookupFunc
	Dial    DialFunc
	// Redirect is the test-only seam of the download redirect. Production code leaves it nil: no environment variable sets it,
	// and a wiring test checks that.
	Redirect *RedirectSeam
}

// Store is the attachment store of one Outline source. It implements ports.AttachmentStore.
type Store struct {
	src         contract.Source
	creds       ports.Credentials
	base        *url.URL
	trusted     string
	trustedAddr string
	origin      string
	client      *http.Client
	file        *http.Client
	lookup      LookupFunc
	dial        DialFunc
	redirect    *RedirectSeam
}

var _ ports.AttachmentStore = (*Store)(nil)

// New returns the store of one source. The trusted host is the host of the base, which is the source endpoint unless a seam
// names another. Only that host receives the key.
func New(src contract.Source, creds ports.Credentials, opts Options) (*Store, error) {
	base, err := trustedBase(src, opts.Base)
	if err != nil {
		return nil, err
	}
	if opts.Client == nil && (opts.Lookup == nil || opts.Dial == nil) {
		return nil, errNoNetwork
	}
	store := &Store{
		src: src, creds: creds, base: base, trusted: hostKey(base.Hostname()),
		trustedAddr: net.JoinHostPort(hostKey(base.Hostname()), portOf(base)), origin: originOf(base), lookup: opts.Lookup,
		dial: opts.Dial, redirect: opts.Redirect,
	}
	store.client = clientFor(opts, store.guardedDial)
	store.file = fileClientFor(opts.Redirect, store.checkedDial, store.client.Timeout)
	return store, nil
}

// trustedBase returns the base URL of the API calls: the source endpoint, or the seam base. The base is HTTPS with a
// host and no user information.
func trustedBase(src contract.Source, seamBase string) (*url.URL, error) {
	raw := "https://" + src.Endpoint().Host()
	if seamBase != "" {
		raw = seamBase
	}
	base, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, contract.ErrInvalidEndpoint
	case base.Scheme != schemeHTTPS:
		return nil, contract.ErrHTTPSRequired
	case base.Host == "" || base.User != nil:
		return nil, contract.ErrInvalidEndpoint
	}
	return base, nil
}

// clientFor returns the client of a store. A seam client is copied, so its own redirect rule is replaced by the refusal here.
// The production client dials through the guard. A zero timeout takes the default.
func clientFor(opts Options, dial DialFunc) *http.Client {
	var client http.Client
	if opts.Client != nil {
		client = *opts.Client
	} else {
		client = http.Client{Transport: &http.Transport{Proxy: nil, DialContext: dial}} //nolint:exhaustruct // only the transport and the redirect rule are set.
	}
	client.CheckRedirect = refuseRedirects
	switch {
	case opts.Timeout > 0:
		client.Timeout = opts.Timeout
	case client.Timeout == 0:
		client.Timeout = DefaultTimeout
	}
	return &client
}

// refuseRedirects stops the client at the first redirect, so the 3xx reply is read, never followed.
func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// CreateAttachment asks the wiki for a new attachment and the address its file is sent to. The request is one JSON POST
// with the document, the name, the type, and the size. A failure after the request left is an unknown outcome, so the
// caller never retries it.
func (s *Store) CreateAttachment(ctx context.Context, req ports.AttachmentRequest) (ports.AttachmentTicket, error) {
	body, _ := json.Marshal(createBody{DocumentID: req.DocumentID, Name: req.Name, ContentType: req.ContentType, Size: req.Size}) //nolint:errcheck,errchkjson // a struct of strings and a number always marshals.
	resp, err := s.send(ctx, http.MethodPost, s.apiURL("attachments.create", nil), bytes.NewReader(body), "application/json")
	if err != nil {
		if errors.Is(err, contract.ErrTimedOut) || errors.Is(err, contract.ErrUnreachable) {
			return ports.AttachmentTicket{}, contract.ErrWriteOutcomeUnknown
		}
		return ports.AttachmentTicket{}, err
	}
	defer resp.Body.Close() //nolint:errcheck // the body is closed once the reply is read
	if !success(resp.StatusCode) {
		return ports.AttachmentTicket{}, statusError(resp.StatusCode)
	}
	raw, err := readCapped(resp.Body, maxReplyBytes)
	if errors.Is(err, contract.ErrReplyTooLarge) {
		return ports.AttachmentTicket{}, err
	}
	if err != nil {
		return ports.AttachmentTicket{}, contract.ErrWriteOutcomeUnknown
	}
	return parseTicket(raw)
}

// createBody is the JSON body of the create request. Its field names are the wiki's.
type createBody struct {
	DocumentID  string `json:"documentId"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

// ticketReply is the part of the create reply that the store reads.
type ticketReply struct {
	Data struct {
		UploadURL  string            `json:"uploadUrl"`
		Form       map[string]string `json:"form"`
		Attachment struct {
			ID string `json:"id"`
		} `json:"attachment"`
	} `json:"data"`
}

// parseTicket reads the ticket of a create reply. A reply with no ID or no address is an unexpected reply, and its text
// never repeats the body.
func parseTicket(raw []byte) (ports.AttachmentTicket, error) {
	var reply ticketReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return ports.AttachmentTicket{}, contract.ErrUnexpectedResponse
	}
	if reply.Data.Attachment.ID == "" || reply.Data.UploadURL == "" {
		return ports.AttachmentTicket{}, contract.ErrUnexpectedResponse
	}
	return ports.AttachmentTicket{ID: reply.Data.Attachment.ID, UploadURL: reply.Data.UploadURL, Form: reply.Data.Form}, nil
}

// UploadAttachment sends the file once to the ticket's address, as a multipart form: the form fields in name order, then
// the file. The address is checked first, and a file over the attachment limit is refused before its bytes are read.
// A refused address or file sends nothing. The key goes only when the address is on the
// source's host. A redirect, a failure status, or a lost reply is an upload failure, and the send is never repeated.
func (s *Store) UploadAttachment(ctx context.Context, ticket ports.AttachmentTicket, file ports.AttachmentFile) error {
	target, err := url.Parse(ticket.UploadURL)
	if err != nil {
		return contract.ErrAttachmentURLRefused
	}
	if err = checkURL(target, s.trusted); err != nil {
		return err
	}
	if file.Size > contract.MaxAttachmentBytes {
		return contract.ErrAttachmentTooLarge
	}
	if file.Size < 0 {
		return contract.ErrAttachmentUploadFailed
	}
	payload, contentType, err := multipartBody(ticket.Form, file)
	if err != nil {
		return contract.ErrAttachmentUploadFailed
	}
	resp, err := s.send(ctx, http.MethodPost, target, bytes.NewReader(payload), contentType)
	if err != nil {
		if errors.Is(err, contract.ErrTimedOut) || errors.Is(err, contract.ErrUnreachable) {
			return contract.ErrAttachmentUploadFailed
		}
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // the body is closed once the reply is read
	if !success(resp.StatusCode) {
		return contract.ErrAttachmentUploadFailed
	}
	return nil
}

// multipartBody builds the multipart form of one send: the form fields in name order, then the file part. It reads the
// file up to its declared size; a file that does not hold exactly that many bytes is not sent.
func multipartBody(form map[string]string, file ports.AttachmentFile) ([]byte, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(form)) {
		_ = writer.WriteField(name, form[name]) //nolint:errcheck // a write to a bytes.Buffer does not fail.
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+quoteField(file.Name)+`"`)
	header.Set("Content-Type", file.ContentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", contract.ErrAttachmentUploadFailed
	}
	data, err := io.ReadAll(io.LimitReader(file.Body, file.Size+1))
	if err != nil {
		return nil, "", contract.ErrLocalFileUnavailable
	}
	if int64(len(data)) != file.Size {
		return nil, "", contract.ErrAttachmentUploadFailed
	}
	_, _ = part.Write(data) //nolint:errcheck // a write to a bytes.Buffer does not fail.
	_ = writer.Close()      //nolint:errcheck // a close of a bytes.Buffer writer does not fail.
	return buf.Bytes(), writer.FormDataContentType(), nil
}

// quoteField escapes the characters that a quoted multipart header value cannot hold.
func quoteField(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(s)
}

// DownloadAttachment fetches the bytes of one attachment. The API answers with a redirect to the file. A redirect to the
// source's own origin is followed to the file with the key. A redirect to another host is followed once, anonymously.
func (s *Store) DownloadAttachment(ctx context.Context, id contract.AttachmentID) ([]byte, error) {
	target := s.apiURL("attachments.redirect", url.Values{"id": {id.String()}})
	resp, err := s.send(ctx, http.MethodGet, target, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // the body is closed once the reply is read
	if resp.StatusCode < http.StatusMultipleChoices || resp.StatusCode >= http.StatusBadRequest {
		return nil, statusError(resp.StatusCode)
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return nil, contract.ErrUnexpectedResponse
	}
	next, err := s.redirectTarget(target, location)
	if err != nil {
		return nil, err
	}
	if s.isOwn(next) {
		return s.fetchFile(ctx, next)
	}
	return s.fetchRedirect(ctx, resp.StatusCode, next)
}

// redirectTarget resolves the redirect address against the request that answered it. An address with the source's own
// origin must pass the URL rules. Any other address must pass the rules of a redirect to another host.
func (s *Store) redirectTarget(from *url.URL, location string) (*url.URL, error) {
	ref, err := url.Parse(location)
	if err != nil {
		return nil, contract.ErrAttachmentURLRefused
	}
	next := from.ResolveReference(ref)
	if s.isOwn(next) {
		if err := checkURL(next, s.trusted); err != nil {
			return nil, err
		}
		return next, nil
	}
	if err := s.checkRedirectTarget(next); err != nil {
		return nil, err
	}
	return next, nil
}

// fetchFile reads the file at the source's own origin. A redirect is refused, a declared length over the limit is refused
// before the body is read, and the body is read no further than the limit plus one byte.
func (s *Store) fetchFile(ctx context.Context, target *url.URL) ([]byte, error) {
	resp, err := s.send(ctx, http.MethodGet, target, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck // the body is closed once the reply is read
	if resp.StatusCode >= http.StatusMultipleChoices && resp.StatusCode < http.StatusBadRequest {
		return nil, contract.ErrAttachmentRedirectRefused
	}
	if !success(resp.StatusCode) {
		return nil, statusError(resp.StatusCode)
	}
	if resp.ContentLength > contract.MaxAttachmentBytes {
		return nil, contract.ErrAttachmentTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, contract.MaxAttachmentBytes+1))
	if err != nil {
		return nil, contract.ErrUnreachable
	}
	if int64(len(data)) > contract.MaxAttachmentBytes {
		return nil, contract.ErrAttachmentTooLarge
	}
	return data, nil
}

// send makes one request. The key goes only to the trusted host, and the key is read only when a request is about to be
// sent to it. A transport failure is classified, so its text, which may carry a URL, is never shown.
func (s *Store) send(ctx context.Context, method string, target *url.URL, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, contract.ErrAttachmentURLRefused
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if s.isOwn(target) {
		key, keyErr := s.creds.APIKey(s.src.Credential())
		if keyErr != nil {
			return nil, keyErr
		}
		req.Header.Set("Authorization", "Bearer "+key.Reveal())
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, transportError(err)
	}
	return resp, nil
}

// transportError classifies a failed request. A refused address keeps its refusal, a timeout is a timed-out error, and
// any other failure is an unreachable source.
func transportError(err error) error {
	var netErr net.Error
	switch {
	case errors.Is(err, contract.ErrAttachmentURLRefused):
		return contract.ErrAttachmentURLRefused
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return contract.ErrTimedOut
	}
	return contract.ErrUnreachable
}

// apiURL returns the URL of one API method on the trusted base, with the query.
func (s *Store) apiURL(method string, query url.Values) *url.URL {
	target := *s.base
	target.Path = "/api/" + method
	target.RawQuery = query.Encode()
	return &target
}

// guardedDial dials one host name of an API request. The source's own host and port are dialled by name, because the source
// may be a host on a private network that the operator chose. Any other host or port goes through checkedDial.
func (s *Store) guardedDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, contract.ErrUnreachable
	}
	if net.JoinHostPort(hostKey(host), port) == s.trustedAddr {
		return s.dial(ctx, network, address)
	}
	return s.checkedDial(ctx, network, address)
}

// checkURL applies the URL rules to an address that Outline sent: HTTPS, a host, and no user information. A loopback,
// private, link-local, unspecified, or multicast IP address is refused unless it is the trusted host. A host name is
// checked again when it is dialled.
func checkURL(target *url.URL, trusted string) error {
	if target.Scheme != schemeHTTPS || target.User != nil || target.Host == "" {
		return contract.ErrAttachmentURLRefused
	}
	host := hostKey(target.Hostname())
	if host == trusted {
		return nil
	}
	if addr, err := netip.ParseAddr(host); err == nil && !allowedAddr(addr) {
		return contract.ErrAttachmentURLRefused
	}
	return nil
}

// readCapped reads at most limit bytes, and a longer reply is ErrReplyTooLarge.
func readCapped(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller classifies a failed read; the text is the reader's own
	}
	if int64(len(data)) > limit {
		return nil, contract.ErrReplyTooLarge
	}
	return data, nil
}

// success reports whether a status is a 2xx.
func success(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

// statusError maps a failed status of the wiki to its closed error. A 2xx is an unexpected reply here, because the caller
// has already taken the success it wanted.
func statusError(status int) error {
	switch {
	case status == http.StatusBadRequest:
		return contract.ErrBadRequest
	case status == http.StatusUnauthorized:
		return contract.ErrKeyRejected
	case status == http.StatusForbidden:
		return contract.ErrAccessDenied
	case status == http.StatusNotFound:
		return contract.ErrNotFound
	case status == http.StatusTooManyRequests:
		return contract.ErrSourceRateLimited
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		return contract.ErrRedirected
	case status >= http.StatusInternalServerError:
		return contract.ErrUpstreamFailure
	}
	return contract.ErrUnexpectedResponse
}
