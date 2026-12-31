package outlinestub_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// versionedCall sends documents.info for doc-1 with an X-API-Version header to the stub's ServeHTTP and returns the
// recorder.
func versionedCall(s *outlinestub.Stub, version string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, outlineURL("documents.info"), strings.NewReader(`{"id":"doc-1"}`))
	req.Header.Set("X-Api-Version", version)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// replyObject decodes a JSON reply and returns its top-level object.
func replyObject(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		t.Fatalf("reply is not a JSON object: %v: %s", err, body)
	}
	return obj
}

func TestSetUnofferedRefusesTheNamedMethodsAndReplacesTheList(t *testing.T) {
	t.Parallel()

	stub := newStub(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))

	stub.SetUnoffered("collections.list")
	rec := serveRecorded(t, stub, http.MethodPost, outlineURL("collections.list"), `{"offset":0,"limit":25}`)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Endpoint not found") {
		t.Fatalf("an unoffered method = %d %q, want 404 Endpoint not found", rec.Code, rec.Body.String())
	}

	stub.SetUnoffered("auth.info")
	if rec := serveRecorded(t, stub, http.MethodPost, outlineURL("collections.list"), `{"offset":0,"limit":25}`); rec.Code != http.StatusOK {
		t.Fatalf("collections.list after the list changed = %d, want 200 again", rec.Code)
	}
	if rec := serveRecorded(t, stub, http.MethodPost, outlineURL("auth.info"), `{}`); rec.Code != http.StatusNotFound {
		t.Fatalf("auth.info = %d, want 404 once it is unoffered", rec.Code)
	}
}

func TestSetReplyAnswersOneMethodWithTheGivenReplyUntilItIsReplaced(t *testing.T) {
	t.Parallel()

	stub := newStub()

	stub.SetReply("collections.info", http.StatusAccepted, `{"data":{"id":"fixed"}}`)
	rec := serveRecorded(t, stub, http.MethodPost, outlineURL("collections.info"), `{"id":"anything"}`)
	if rec.Code != http.StatusAccepted || rec.Body.String() != `{"data":{"id":"fixed"}}` {
		t.Fatalf("the reply = %d %q, want the fixed 202 reply", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	stub.SetReply("collections.info", http.StatusInternalServerError, `{"ok":false}`)
	if rec := serveRecorded(t, stub, http.MethodPost, outlineURL("collections.info"), `{"id":"anything"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("the replaced reply = %d, want 500", rec.Code)
	}

	if rec := serveRecorded(t, stub, http.MethodPost, outlineURL("auth.info"), `{}`); rec.Code != http.StatusOK {
		t.Fatalf("auth.info = %d, want the normal replay, which SetReply left alone", rec.Code)
	}
}

func TestSetIgnoreAPIVersionAnswersTheUnwrappedDocumentWhateverTheHeaderAsks(t *testing.T) {
	t.Parallel()

	docs := []outlinestub.Document{{ID: "doc-1", CollectionID: "c1", Title: "Setup", URL: "/doc/setup", Markdown: "Run it.", ParentID: ""}}
	stub := newStub(outlinestub.WithDocuments(docs...))

	wrapped := replyObject(t, versionedCall(stub, "2").Body.Bytes())
	if _, ok := as[map[string]any](t, wrapped["data"])["document"]; !ok {
		t.Fatalf("version 2 without ignoring it = %v, want data.document", wrapped)
	}

	stub.SetIgnoreAPIVersion(true)
	for _, version := range []string{"2", "3", ""} {
		obj := replyObject(t, versionedCall(stub, version).Body.Bytes())
		data := as[map[string]any](t, obj["data"])
		if data["title"] != "Setup" || data["text"] != "Run it." {
			t.Fatalf("version %q with the version ignored = %v, want the unwrapped document", version, obj)
		}
	}
}

func TestSetEditorOnlyDocumentsAnswersEditorDataWithNoText(t *testing.T) {
	t.Parallel()

	docs := []outlinestub.Document{{ID: "doc-1", CollectionID: "c1", Title: "Setup", URL: "/doc/setup", Markdown: "Run it.", ParentID: ""}}
	stub := newStub(outlinestub.WithDocuments(docs...))

	stub.SetEditorOnlyDocuments(true)
	obj := replyObject(t, versionedCall(stub, "").Body.Bytes())
	document, ok := as[map[string]any](t, obj["data"])["document"].(map[string]any)
	if !ok {
		t.Fatalf("editor-only reply = %v, want data.document", obj)
	}
	if _, has := document["text"]; has {
		t.Fatal("an editor-only document carries Markdown text")
	}
	if editor := as[map[string]any](t, document["data"]); editor["type"] != "doc" {
		t.Fatalf("editor-only document data = %v, want an editor doc", document["data"])
	}

	stub.SetEditorOnlyDocuments(false)
	obj = replyObject(t, versionedCall(stub, "").Body.Bytes())
	if as[map[string]any](t, obj["data"])["text"] != "Run it." {
		t.Fatalf("with editor-only off = %v, want the Markdown text back", obj)
	}
}

func TestSetAccountChangesTheUserAndTheTeamAndKeepsAnEmptyField(t *testing.T) {
	t.Parallel()

	stub := newStub()
	authInfo := func() (string, string) {
		obj := replyObject(t, serveRecorded(t, stub, http.MethodPost, outlineURL("auth.info"), `{}`).Body.Bytes())
		data := as[map[string]any](t, obj["data"])
		return as[string](t, as[map[string]any](t, data["user"])["name"]), as[string](t, as[map[string]any](t, data["team"])["name"])
	}

	if user, team := authInfo(); user != "Fixture Author" || team != "Fixture Team" {
		t.Fatalf("the default account = %q %q, want the fixture account", user, team)
	}

	stub.SetAccount("Example Author", "Example Team")
	if user, team := authInfo(); user != "Example Author" || team != "Example Team" {
		t.Fatalf("the account after SetAccount = %q %q", user, team)
	}

	stub.SetAccount("", "Second Team")
	if user, team := authInfo(); user != "Fixture Author" || team != "Second Team" {
		t.Fatalf("an empty user kept %q and team %q, want the default user and the new team", user, team)
	}
}

func TestSetFaultFirstZeroLeavesEveryRequestAnswered(t *testing.T) {
	t.Parallel()

	s := newStub()
	s.SetFaultFirst(0, outlinestub.Fault{Status: http.StatusInternalServerError})

	if rec := serveRecorded(t, s, http.MethodPost, outlineURL("auth.info"), `{}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 when the fault covers no request", rec.Code)
	}
}

func TestSetFaultFirstCountsOnlyTheRequestsItCovers(t *testing.T) {
	t.Parallel()

	s := newStub()
	s.SetFaultFirst(1, outlinestub.Fault{Status: http.StatusServiceUnavailable, Body: "maintenance"})

	first := serveRecorded(t, s, http.MethodPost, outlineURL("auth.info"), `{}`)
	second := serveRecorded(t, s, http.MethodPost, outlineURL("auth.info"), `{}`)

	if first.Code != http.StatusServiceUnavailable || first.Body.String() != "maintenance" {
		t.Fatalf("the first request = %d %q, want the fault", first.Code, first.Body.String())
	}
	if second.Code != http.StatusOK {
		t.Fatalf("the second request = %d, want the normal replay after one faulted request", second.Code)
	}
}

//nolint:funlen // a table of cases, one per kind of fault reply
func TestFaultReplyTable(t *testing.T) {
	t.Parallel()

	cases := []faultReplyCase{
		{
			name:       "a fault for another method leaves this one alone",
			fault:      outlinestub.Fault{Method: "documents.info", Status: http.StatusInternalServerError},
			method:     "auth.info",
			wantStatus: http.StatusOK,
		},
		{
			name:       "a fault with only a header leaves the normal replay in place",
			fault:      outlinestub.Fault{RetryAfter: "3"},
			method:     "auth.info",
			wantStatus: http.StatusOK,
		},
		{
			name:       "a plain body is sent as text with the given status",
			fault:      outlinestub.Fault{Body: "plain text fault"},
			method:     "auth.info",
			wantStatus: http.StatusOK,
			wantBody:   "plain text fault",
			wantType:   "text/plain",
		},
		{
			name:       "a plain body keeps its own status",
			fault:      outlinestub.Fault{Status: http.StatusServiceUnavailable, Body: "maintenance"},
			method:     "auth.info",
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   "maintenance",
			wantType:   "text/plain",
		},
		{
			name:       "an authorization echo repeats the header in text",
			fault:      outlinestub.Fault{Status: http.StatusUnauthorized, EchoAuthorization: true},
			method:     "auth.info",
			wantStatus: http.StatusUnauthorized,
			wantBody:   "upstream said: " + testAuthorization,
			wantType:   "text/plain",
		},
		{
			name:       "a redirect carries its location and no body",
			fault:      outlinestub.Fault{Status: http.StatusFound, Location: "/moved"},
			method:     "auth.info",
			wantStatus: http.StatusFound,
			wantHeader: map[string]string{"Location": "/moved"},
		},
		{
			name:       "an error status gets the sanitized error body and the retry header",
			fault:      outlinestub.Fault{Status: http.StatusTooManyRequests, RetryAfter: "9"},
			method:     "auth.info",
			wantStatus: http.StatusTooManyRequests,
			wantHeader: map[string]string{"Retry-After": "9"},
			wantType:   "application/json",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			s := newStub()
			s.SetFault(testCase.fault)

			rec := serveRecorded(t, s, http.MethodPost, outlineURL(testCase.method), `{}`)

			checkFaultReplyOf(t, rec, testCase)
		})
	}
}

func TestAnInProcessStubHasNoListenerNoURLAndNoCertificate(t *testing.T) {
	t.Parallel()

	stub := newStub()

	if u := stub.URL(); u != "" {
		t.Fatalf("URL = %q, want none for an in-process stub", u)
	}
	if c := stub.Client(); c != nil {
		t.Fatal("an in-process stub has a client")
	}
	if _, err := stub.CAPEM(); err == nil {
		t.Fatal("CAPEM succeeded for a stub that was never started")
	}
	if _, err := stub.WriteCAFile("no-such-dir"); err == nil {
		t.Fatal("WriteCAFile succeeded for a stub that was never started")
	}
}

func TestCloseIsSafeToRepeatOnAnInProcessStub(t *testing.T) {
	t.Parallel()

	s := newStub()
	s.Close()
	s.Close()

	if rec := serveRecorded(t, s, http.MethodPost, outlineURL("auth.info"), `{}`); rec.Code != http.StatusOK {
		t.Fatalf("a closed in-process stub answered %d, want its replies to keep working", rec.Code)
	}
}

// faultReplyCase is one fault, the method it meets, and the reply it must give.
type faultReplyCase struct {
	name       string
	fault      outlinestub.Fault
	method     string
	wantStatus int
	wantBody   string
	wantHeader map[string]string
	wantType   string
}

// checkFaultReplyOf checks the status, the body, the headers, and the content type of the recorded fault reply.
func checkFaultReplyOf(t *testing.T, rec *httptest.ResponseRecorder, want faultReplyCase) {
	t.Helper()
	if rec.Code != want.wantStatus {
		t.Fatalf("status = %d, want %d", rec.Code, want.wantStatus)
	}
	if want.wantBody != "" && rec.Body.String() != want.wantBody {
		t.Fatalf("body = %q, want %q", rec.Body.String(), want.wantBody)
	}
	if want.wantBody == "" && want.wantStatus == http.StatusFound && rec.Body.Len() != 0 {
		t.Fatalf("a redirect wrote %q, want no body", rec.Body.String())
	}
	checkFaultReplyHeaders(t, rec, want)
}

// checkFaultReplyHeaders checks the named headers and the content type of the recorded fault reply.
func checkFaultReplyHeaders(t *testing.T, rec *httptest.ResponseRecorder, want faultReplyCase) {
	t.Helper()
	for name, value := range want.wantHeader {
		if got := rec.Header().Get(name); got != value {
			t.Fatalf("%s = %q, want %q", name, got, value)
		}
	}
	if want.wantType != "" && rec.Header().Get("Content-Type") != want.wantType {
		t.Fatalf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), want.wantType)
	}
}
