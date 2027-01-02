package behaviour

import (
	"io"
	"net/http"
	"strings"
	"sync"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/outlineattach"
)

// storageBody is the file that the storage host holds in the default answer.
const storageBody = "Synthetic attachment body"

// storageSignature stands for the signed query of a storage address. No output of a scenario may show it.
const storageSignature = "synthetic-signature"

// storageCall is one request that the storage host received, with the parts that could carry a credential.
type storageCall struct {
	auth    string
	cookie  string
	headers int
}

// storageStub is the storage host that a download redirects to. It answers in process, so no socket opens, and it records each
// request. The default answer is the synthetic file with status 200. A scenario may change the status, make the file oversize,
// or redirect the file again.
type storageStub struct {
	mu       sync.Mutex
	status   int
	location string
	size     int64
	seen     []storageCall
}

// RoundTrip answers one storage request and records it.
func (s *storageStub) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, storageCall{
		auth:    req.Header.Get("Authorization"),
		cookie:  req.Header.Get("Cookie"),
		headers: len(req.Header),
	})
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(storageBody))} //nolint:exhaustruct // the fields a reply needs are set.
	switch {
	case s.location != "":
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", s.location)
		resp.Body = io.NopCloser(strings.NewReader(""))
	case s.status != 0:
		resp.StatusCode = s.status
		resp.Body = io.NopCloser(strings.NewReader(""))
	case s.size > 0:
		resp.Body = io.NopCloser(io.LimitReader(storageZeros{}, s.size))
	}
	return resp, nil
}

// storageZeros yields zero bytes, so an oversize answer needs no memory of its own.
type storageZeros struct{}

func (storageZeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// storageServer returns the storage host of the scenario. The first step that names it creates it.
func (w *world) storageServer() *storageStub {
	if w.storage == nil {
		w.storage = &storageStub{} //nolint:exhaustruct // the zero answer is the synthetic file.
	}
	return w.storage
}

// storageCalls returns the requests the storage host received so far.
func (w *world) storageCalls() []storageCall {
	if w.storage == nil {
		return nil
	}
	w.storage.mu.Lock()
	defer w.storage.mu.Unlock()
	return append([]storageCall(nil), w.storage.seen...)
}

// attachStorage gives the Outline seam the redirect seam of the storage host, when a scenario names one. Only this test code sets
// it, so no environment value reaches the redirect seam.
func (w *world) attachStorage(seams seamSet) {
	if w.storage == nil {
		return
	}
	seam := seams[contract.KindOutline]
	seam.redirect = &outlineattach.RedirectSeam{Transport: w.storage} //nolint:exhaustruct // the network is the storage stub; no plain HTTP is allowed.
	seams[contract.KindOutline] = seam
}
