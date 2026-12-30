package outlinestub_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// postReply is what a test reads of a reply after post has read and closed its body.
type postReply struct {
	Header http.Header
}

// post sends one Outline-style request through the in-process transport and returns the status and body, and the reply's
// header, or nil when no reply came back.
func post(t *testing.T, stub *outlinestub.Stub, method, body string) (int, []byte, *postReply) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://outline-stub.invalid/api/"+method, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Authorization", "Bearer stub-test-key")
	req.Header.Set("Content-Type", "application/json")
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		return 0, nil, nil
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("close body: %v", err)
	}
	return resp.StatusCode, raw, &postReply{Header: resp.Header}
}

func decodeObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("body is not JSON: %v: %s", err, raw)
	}
	return obj
}

func TestCollectionsPageReplaysTheFixtureShapeAndPagination(t *testing.T) {
	t.Parallel()

	s := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(3)...))

	status, raw, _ := post(t, s, "collections.list", `{"offset":0,"limit":25}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	obj := decodeObject(t, raw)
	data, ok := obj["data"].([]any)
	if !ok || len(data) != 3 {
		t.Fatalf("data = %v, want 3 collections", obj["data"])
	}
	first := as[map[string]any](t, data[0])
	if first["id"] != "col-001" || first["name"] != "Collection 001" {
		t.Fatalf("first collection = %v, want col-001", first)
	}
	if _, ok := first["sort"]; !ok {
		t.Fatalf("collection lacks the fixture field sort: %v", first)
	}
	page := as[map[string]any](t, obj["pagination"])
	if page["offset"] != float64(0) || page["limit"] != float64(25) {
		t.Fatalf("pagination = %v, want offset 0 and limit 25", page)
	}
}

func TestFullPagesAnswerAFullPageWhateverTheOffset(t *testing.T) {
	t.Parallel()

	s := newStub(outlinestub.WithFullPages())

	_, raw, _ := post(t, s, "collections.list", `{"offset":500,"limit":25}`)
	data := as[[]any](t, decodeObject(t, raw)["data"])
	if len(data) != 25 {
		t.Fatalf("full page holds %d items, want 25", len(data))
	}
}

func TestTreeNestsDocumentsByParentInSliceOrder(t *testing.T) {
	t.Parallel()

	stub := newStub(
		outlinestub.WithCollections(outlinestub.Collection{ID: "col-1", Name: "One"}),
		outlinestub.WithDocuments(
			outlinestub.Document{ID: "doc-1", CollectionID: "col-1", Title: "Root", URL: "/doc/root", ParentID: "", Markdown: ""},
			outlinestub.Document{ID: "doc-2", CollectionID: "col-1", ParentID: "doc-1", Title: "Child", URL: "/doc/child", Markdown: ""},
			outlinestub.Document{ID: "doc-9", CollectionID: "col-other", Title: "Elsewhere", URL: "/doc/else", ParentID: "", Markdown: ""},
		),
	)

	status, raw, _ := post(t, stub, "collections.documents", `{"id":"col-1"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	roots := as[[]any](t, decodeObject(t, raw)["data"])
	if len(roots) != 1 {
		t.Fatalf("roots = %d, want 1 (documents of other collections are excluded)", len(roots))
	}
	root := as[map[string]any](t, roots[0])
	children := as[[]any](t, root["children"])
	if len(children) != 1 || as[map[string]any](t, children[0])["id"] != "doc-2" {
		t.Fatalf("children of doc-1 = %v, want [doc-2]", children)
	}
}

func TestUnknownCollectionAndDocumentAreNotFound(t *testing.T) {
	t.Parallel()

	stub := newStub()
	for _, call := range []struct{ method, body string }{
		{"collections.documents", `{"id":"col-missing"}`},
		{"documents.info", `{"id":"doc-missing"}`},
		{"documents.export", `{"id":"doc-missing"}`},
	} {
		status, raw, _ := post(t, stub, call.method, call.body)
		if status != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", call.method, status)
		}
		if obj := decodeObject(t, raw); obj["error"] != "not_found" {
			t.Fatalf("%s error body = %v, want the sanitized not_found envelope", call.method, obj)
		}
	}
}

func TestDocumentInfoAndExportReplayTheDocument(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithDocuments(outlinestub.Document{
		ID: "doc-1", CollectionID: "col-1", Title: "Getting Started",
		URL: "/doc/getting-started", Markdown: "# Getting Started\n",
		ParentID: "",
	}))

	_, raw, _ := post(t, stub, "documents.info", `{"id":"doc-1"}`)
	info := as[map[string]any](t, decodeObject(t, raw)["data"])
	if info["id"] != "doc-1" || info["title"] != "Getting Started" || info["collectionId"] != "col-1" {
		t.Fatalf("documents.info data = %v", info)
	}
	if info["parentDocumentId"] != nil {
		t.Fatalf("parentDocumentId = %v, want null for a root", info["parentDocumentId"])
	}
	_, raw, _ = post(t, stub, "documents.export", `{"id":"doc-1"}`)
	if got := decodeObject(t, raw)["data"]; got != "# Getting Started\n" {
		t.Fatalf("documents.export data = %v, want the Markdown", got)
	}
}

func TestFaultFirstNAppliesOnlyToTheFirstRequests(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
	stub.SetFaultFirst(1, outlinestub.Fault{Status: 429, RetryAfter: "1"})

	first, _, resp := post(t, stub, "collections.list", `{"offset":0,"limit":25}`)
	if first != http.StatusTooManyRequests || retryAfterOf(resp) != "1" {
		t.Fatalf("first request = %d with Retry-After %q, want 429 with 1", first, retryAfterOf(resp))
	}
	second, _, _ := post(t, stub, "collections.list", `{"offset":0,"limit":25}`)
	if second != http.StatusOK {
		t.Fatalf("second request = %d, want 200 once the fault is spent", second)
	}
}

func TestFaultForOneMethodLeavesTheOthersAlone(t *testing.T) {
	t.Parallel()

	stub := newStub(
		outlinestub.WithCollections(outlinestub.NumberedCollections(1)...),
		outlinestub.WithDocuments(outlinestub.Document{ID: "doc-1", CollectionID: "col-001", Title: "T", URL: "/t", Markdown: "m", ParentID: ""}),
	)
	stub.SetFault(outlinestub.Fault{Method: "documents.export", Status: 500})

	if status, _, _ := post(t, stub, "collections.list", `{"offset":0,"limit":25}`); status != http.StatusOK {
		t.Fatalf("collections.list = %d, want 200", status)
	}
	if status, _, _ := post(t, stub, "documents.export", `{"id":"doc-1"}`); status != http.StatusInternalServerError {
		t.Fatalf("documents.export = %d, want 500", status)
	}
}

func TestEchoAuthorizationRepeatsTheHeaderInANonJSONBody(t *testing.T) {
	t.Parallel()

	s := newStub()
	s.SetFault(outlinestub.Fault{Status: 200, EchoAuthorization: true})

	_, raw, _ := post(t, s, "collections.list", `{"offset":0,"limit":25}`)
	if !strings.Contains(string(raw), "Bearer stub-test-key") {
		t.Fatalf("echo body = %q, want the Authorization header", raw)
	}
	var v any
	if json.Unmarshal(raw, &v) == nil {
		t.Fatalf("echo body parsed as JSON, want non-JSON text")
	}
}

func TestRequestsAreRecordedWithMethodHostAuthorizationAndTime(t *testing.T) {
	t.Parallel()

	clock := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	stub := newStub(
		outlinestub.WithClock(func() time.Time { return clock }),
		outlinestub.WithCollections(outlinestub.NumberedCollections(1)...),
	)

	post(t, stub, "collections.list", `{"offset":0,"limit":25}`)
	reqs := stub.Requests()
	if len(reqs) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(reqs))
	}
	got := reqs[0]
	if got.Method != "collections.list" || got.Host != "outline-stub.invalid" ||
		got.Authorization != "Bearer stub-test-key" || got.Limit != 25 || got.Status != http.StatusOK ||
		!got.At.Equal(clock) {
		t.Fatalf("recorded request = %+v", got)
	}
	if stub.Calls("collections.list") != 1 || stub.PeakInFlight() != 1 {
		t.Fatalf("calls or peak in flight wrong: calls=%d peak=%d", stub.Calls("collections.list"), stub.PeakInFlight())
	}
}

func TestOnlyPOSTIsAccepted(t *testing.T) {
	t.Parallel()

	stub := newStub()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"https://outline-stub.invalid/api/collections.list", bytes.NewReader(nil))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	t.Cleanup(func() { closeReply(t, resp) })
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", resp.StatusCode)
	}
}

func TestHangAndDropAreTransportFailuresInProcess(t *testing.T) {
	t.Parallel()

	stub := newStub()
	stub.SetFault(outlinestub.Fault{Hang: true})
	if _, _, resp := post(t, stub, "collections.list", `{"offset":0,"limit":25}`); resp != nil {
		t.Fatalf("a hang returned a response, want a transport error")
	}
	stub.SetFault(outlinestub.Fault{Drop: true})
	if _, _, resp := post(t, stub, "collections.list", `{"offset":0,"limit":25}`); resp != nil {
		t.Fatalf("a dropped connection returned a response, want a transport error")
	}
}

func TestRequestsRecordTheHTTPMethodAndTheSecureFlag(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))

	post(t, stub, "collections.list", `{"offset":0,"limit":25}`)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		"http://outline-stub.invalid/api/collections.list", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if resp, err := stub.RoundTripper().RoundTrip(req); err == nil {
		closeReply(t, resp)
	}

	reqs := stub.Requests()
	if len(reqs) != 2 {
		t.Fatalf("recorded %d requests, want 2", len(reqs))
	}
	if got := reqs[0]; got.HTTPMethod != http.MethodPost || !got.Secure {
		t.Fatalf("https POST recorded as %q secure=%v, want POST with secure=true", got.HTTPMethod, got.Secure)
	}
	if got := reqs[1]; got.HTTPMethod != http.MethodGet || got.Secure {
		t.Fatalf("http GET recorded as %q secure=%v, want GET with secure=false", got.HTTPMethod, got.Secure)
	}
}

// TestDropFailsEveryOutlineMethodInProcess checks the no-network fault: a dropped connection
// fails every Outline method, and each attempt is still recorded.
func TestDropFailsEveryOutlineMethodInProcess(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
	stub.SetFault(outlinestub.Fault{Drop: true})
	calls := []struct{ method, body string }{
		{"collections.list", `{"offset":0,"limit":25}`},
		{"collections.documents", `{"id":"col-001"}`},
		{"documents.info", `{"id":"doc-1"}`},
		{"documents.export", `{"id":"doc-1"}`},
	}
	for _, call := range calls {
		if _, _, resp := post(t, stub, call.method, call.body); resp != nil {
			t.Fatalf("%s got a response, want a dropped connection", call.method)
		}
	}
	if n := len(stub.Requests()); n != len(calls) {
		t.Fatalf("recorded %d requests, want %d", n, len(calls))
	}
}

func TestSetDatasetReplacesTheDataAtRuntime(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(3)...))
	if n := listedCount(t, stub, 0); n != 3 {
		t.Fatalf("before SetDataset the stub lists %d collections, want 3", n)
	}

	stub.SetDataset(outlinestub.NumberedCollections(1), []outlinestub.Document{
		{ID: "doc-9", CollectionID: "col-001", Title: "Nine", URL: "/doc/nine", Markdown: "# Nine\n", ParentID: ""},
	})
	if n := listedCount(t, stub, 0); n != 1 {
		t.Fatalf("after SetDataset the stub lists %d collections, want 1", n)
	}
	_, raw, _ := post(t, stub, "documents.info", `{"id":"doc-9"}`)
	if data := dataObject(t, raw); data["title"] != "Nine" {
		t.Fatalf("documents.info after SetDataset = %v, want the new document", data)
	}
}

func TestSetDatasetKeepsItsOwnCopyOfTheSlices(t *testing.T) {
	t.Parallel()

	s := newStub()
	docs := []outlinestub.Document{{ID: "doc-1", CollectionID: "col-001", Title: "Original", URL: "/doc/1", Markdown: "m", ParentID: ""}}
	s.SetDataset(nil, docs)
	docs[0].Title = "Changed"

	_, raw, _ := post(t, s, "documents.info", `{"id":"doc-1"}`)
	if data := dataObject(t, raw); data["title"] != "Original" {
		t.Fatalf("title = %v after the caller changed its slice, want Original", data["title"])
	}
}

// TestSetDatasetIsSafeWhileRequestsRun changes the data while other goroutines send requests.
// Each reply holds one or two collections, and a read after the last change sees the last dataset.
func TestSetDatasetIsSafeWhileRequestsRun(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
	var waitGroup sync.WaitGroup
	problems := make(chan error, 4*50)
	for range 4 {
		waitGroup.Go(func() {
			for range 50 {
				count, err := listPage(stub, 0)
				if err != nil {
					problems <- err
					continue
				}
				if count != 1 && count != 2 {
					problems <- fmt.Errorf("a reply listed %d collections, want 1 or 2", count)
				}
			}
		})
	}
	for i := range 50 {
		stub.SetDataset(outlinestub.NumberedCollections(1+i%2), nil)
	}
	waitGroup.Wait()
	close(problems)
	for err := range problems {
		t.Error(err)
	}
	if n := listedCount(t, stub, 0); n != 2 {
		t.Fatalf("the final listing has %d collections, want 2 from the last dataset", n)
	}
}

func TestSetFullPagesTurnsTheFullPageAnswerOnAndOff(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(3)...))

	stub.SetFullPages(true)
	if n := listedCount(t, stub, 500); n != 25 {
		t.Fatalf("with full pages on, offset 500 lists %d, want 25", n)
	}
	stub.SetFullPages(false)
	if n := listedCount(t, stub, 500); n != 0 {
		t.Fatalf("with full pages off, offset 500 lists %d, want 0 past the data", n)
	}
}

// listPage sends collections.list for one page and returns how many collections the reply holds.
// It never fails a test, so goroutines may call it.
func listPage(stub *outlinestub.Stub, offset int) (int, error) {
	body := fmt.Sprintf(`{"offset":%d,"limit":25}`, offset)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		"https://outline-stub.invalid/api/collections.list", strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		return 0, err
	}
	var obj struct {
		Data []json.RawMessage `json:"data"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&obj)
	if err := errors.Join(decodeErr, resp.Body.Close()); err != nil {
		return 0, fmt.Errorf("read the reply: %w", err)
	}
	return len(obj.Data), nil
}

// listedCount is listPage for the test goroutine, which may fail the test.
func listedCount(t *testing.T, s *outlinestub.Stub, offset int) int {
	t.Helper()
	n, err := listPage(s, offset)
	if err != nil {
		t.Fatalf("collections.list: %v", err)
	}
	return n
}

// dataObject returns the data object of a reply, and fails the test when it has none.
func dataObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	data, ok := decodeObject(t, raw)["data"].(map[string]any)
	if !ok {
		t.Fatalf("reply has no data object: %s", raw)
	}
	return data
}

// retryAfterOf returns the Retry-After header of a reply, or "" when no reply came back.
func retryAfterOf(reply *postReply) string {
	if reply == nil {
		return ""
	}
	return reply.Header.Get("Retry-After")
}
