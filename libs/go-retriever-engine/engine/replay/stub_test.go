package replay_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine/replay"
)

// wikiYAML is the fixture of the replay tests. It names example hosts only.
const wikiYAML = `version: 1
kind: example-wiki
summary: Reads documents of an example wiki.
endpoint:
  base_path: /v1
  host_suffix:
    - .example.test
auth:
  type: bearer
  credential_env: EXAMPLE_WIKI_API_KEY
operations:
  - id: example-wiki.docs.list
    summary: List documents.
    access: read
    method: GET
    path: /docs
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 20
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 20
        response:
          status: 200
          headers:
            X-Example-Reply: "1"
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
  - id: example-wiki.docs.create
    summary: Create a document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Name
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First document
        response:
          status: 201
          body:
            id: doc-2
        expect:
          id: doc-2
`

// fixture returns the validated fixture spec.
func fixture(t *testing.T) *spec.Spec {
	t.Helper()
	res := spec.Validate([]byte(wikiYAML))
	if !res.Valid() {
		t.Fatalf("the fixture is refused: %v", res.Err())
	}
	return res.Spec
}

// reply is what a test reads from one round trip through the stub: the status, the header, and the whole body.
type reply struct {
	header http.Header
	body   []byte
	status int
}

// roundTrip sends one request through the stub, as the engine does. It reads and closes the body of the reply, so no
// test holds an open body, and it fails the test when the body cannot be read or closed.
func roundTrip(t *testing.T, stub *replay.Stub, req *http.Request) (reply, error) {
	t.Helper()
	resp, err := stub.RoundTrip(req)
	if err != nil {
		return reply{}, err
	}
	body, err := io.ReadAll(resp.Body)
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Fatalf("close the body: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("read the body: %v", err)
	}
	return reply{header: resp.Header, body: body, status: resp.StatusCode}, nil
}

// get sends one GET request through the stub and returns the reply.
func get(t *testing.T, stub *replay.Stub, target string) (reply, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://docs.example.test"+target, nil)
	if err != nil {
		t.Fatal(err)
	}
	return roundTrip(t, stub, req)
}

// TestStubAnswersAnExampleWithItsCannedReply checks the canned status, header, and body of a read example.
func TestStubAnswersAnExampleWithItsCannedReply(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got, err := get(t, stub, "/v1/docs?limit=20")
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	body := got.body
	if got.status != http.StatusOK || got.header.Get("X-Example-Reply") != "1" {
		t.Fatalf("status %d header %q, want 200 and the canned header", got.status, got.header.Get("X-Example-Reply"))
	}
	if !strings.Contains(string(body), `"doc-1"`) {
		t.Fatalf("body = %s, want the canned document", body)
	}
}

// TestStubRecordsEveryRequestAndCountsTheUnmatched checks the record of requests and the count of refused matches.
func TestStubRecordsEveryRequestAndCountsTheUnmatched(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := get(t, stub, "/v1/docs?limit=99"); !errors.Is(err, replay.ErrNoExchange) {
		t.Fatalf("an unmatched request err = %v, want ErrNoExchange", err)
	}
	reqs := stub.Requests()
	if len(reqs) != 1 || reqs[0].Path != "/v1/docs" || reqs[0].Query != "limit=99" || reqs[0].Method != http.MethodGet {
		t.Fatalf("requests = %+v, want the one unmatched GET", reqs)
	}
	if stub.Unmatched() != 1 {
		t.Fatalf("Unmatched = %d, want 1", stub.Unmatched())
	}
}

// TestStubScriptRepeatsItsLastReply checks that each scripted reply is used once, and the last one repeats.
func TestStubScriptRepeatsItsLastReply(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	stub.Script("GET", "/v1/docs?limit=7",
		replay.Reply{Status: 500, Header: nil, Body: nil},
		replay.Reply{Status: 503, Header: nil, Body: nil},
	)
	want := []int{500, 503, 503}
	for index, status := range want {
		got, err := get(t, stub, "/v1/docs?limit=7")
		if err != nil {
			t.Fatalf("request %d: %v", index, err)
		}
		if got.status != status {
			t.Fatalf("request %d status = %d, want %d", index, got.status, status)
		}
	}
}

// TestStubFailReturnsTheError checks a scripted transport failure, and that the request is still recorded.
func TestStubFailReturnsTheError(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("scripted failure")
	stub.Fail("GET", "/v1/docs?limit=8", boom)
	if _, err := get(t, stub, "/v1/docs?limit=8"); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the scripted failure", err)
	}
	if len(stub.Requests()) != 1 {
		t.Fatal("a failed request was not recorded")
	}
}

// TestStubDrainsARequestBody checks that the stub reads and closes a request body, as a round tripper must.
func TestStubDrainsARequestBody(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://docs.example.test/v1/folders", strings.NewReader(`{"title":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := stub.RoundTrip(req)
	if !errors.Is(err, replay.ErrNoExchange) {
		t.Fatalf("a write with no script err = %v, want ErrNoExchange", err)
	}
	if resp != nil {
		closeErr := resp.Body.Close()
		t.Fatalf("an unmatched request returned a reply (closing its body: %v)", closeErr)
	}
	if stub.Requests()[0].Method != http.MethodPost {
		t.Fatal("the write was not recorded with its method")
	}
}

// TestStubServesAWriteExample checks that a write example answers its request, and that the stub records the body that the
// write sent.
func TestStubServesAWriteExample(t *testing.T) {
	t.Parallel()

	stub, err := replay.New(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://docs.example.test/v1/docs", strings.NewReader(`{"title":"First document"}`))
	if err != nil {
		t.Fatal(err)
	}
	got, err := roundTrip(t, stub, req)
	if err != nil {
		t.Fatalf("a write example err = %v, want a reply", err)
	}
	if got.status != http.StatusCreated {
		t.Fatalf("status = %d, want 201", got.status)
	}
	body := got.body
	if string(body) != `{"id":"doc-2"}` {
		t.Fatalf("body = %s, want the canned reply", body)
	}
	reqs := stub.Requests()
	if got := string(reqs[len(reqs)-1].Body); got != `{"title":"First document"}` {
		t.Fatalf("the recorded body = %s, want the body the write sent", got)
	}
}

// TestStubNewRefusesAnExampleThatDoesNotBind checks that an example whose request the catalog refuses fails New.
func TestStubNewRefusesAnExampleThatDoesNotBind(t *testing.T) {
	t.Parallel()

	s := fixture(t)
	s.Operations[0].Examples[0].Request["limit"] = "many"
	if _, err := replay.New(s); err == nil {
		t.Fatal("New accepted an example whose limit is not a number")
	}
}

// TestStubNewRefusesAnExampleOfAnUnknownParameter checks an example whose request names a parameter of another name.
func TestStubNewRefusesAnExampleOfAnUnknownParameter(t *testing.T) {
	t.Parallel()

	s := fixture(t)
	s.Operations[0].Examples[0].Request["page"] = 2
	if _, err := replay.New(s); err == nil {
		t.Fatal("New accepted an example with an undeclared parameter")
	}
}

// TestStubEmptyBodyWhenTheExampleHasNone checks a canned reply with no body.
func TestStubEmptyBodyWhenTheExampleHasNone(t *testing.T) {
	t.Parallel()

	s := fixture(t)
	s.Operations[0].Examples[0].Response.Body = nil
	stub, err := replay.New(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := get(t, stub, "/v1/docs?limit=20")
	if err != nil {
		t.Fatal(err)
	}
	body := got.body
	if len(body) != 0 {
		t.Fatalf("body = %q, want none", body)
	}
}
