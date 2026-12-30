package jirastub_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net" //nolint:depguard // only the net.Listener and net.Conn types and net.Pipe: no socket opens
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

// hijackWriter is a reply writer that can take over its connection, as the writer of an HTTP/1 server can. Its Hijack
// returns conn, or err when err is set.
type hijackWriter struct {
	*httptest.ResponseRecorder

	conn net.Conn
	err  error
}

func (h *hijackWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h.err != nil {
		return nil, nil, h.err
	}
	return h.conn, nil, nil
}

// errBody is a request body that fails when it is read.
type errBody struct{}

func (errBody) Read([]byte) (int, error) { return 0, errors.New("the client reset the connection") }
func (errBody) Close() error             { return nil }

// request builds a request to the synthetic host, with an optional Authorization header.
func request(method, path, body, auth string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "https://jira.example.test"+path, reader)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	return req
}

func TestRecordsKeepTheTransportFactsAndNeverTheHeaderValues(t *testing.T) {
	t.Parallel()

	tests := []recordCase{
		{
			name: "a signed https request is secure and names its TLS server", url: "https://jira.example.test/rest/api/3/myself",
			auth: basicHeader(testEmail, testToken), wantAuthOK: true, wantSecure: true, wantServerName: "jira.example.test",
		},
		{
			name: "a plain http request is not secure and has no TLS name", url: "http://jira.example.test/rest/api/3/myself",
			auth: basicHeader(testEmail, testToken), wantAuthOK: true,
		},
		{
			name: "a bearer token and a cookie are flagged, not kept", url: "https://jira.example.test/rest/api/3/myself",
			auth: "Bearer " + testToken, cookie: "session=cookie-secret", wantBearer: true, wantCookie: true, wantSecure: true,
			wantServerName: "jira.example.test",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkRecordOf(t, testCase)
		})
	}
}

func TestEachRequestCountsItselfInFlightWhileItWaits(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	arrived := make(chan jirastub.Request, 4)
	stub.SetRecorder(func(r jirastub.Request) { arrived <- r })
	stub.SetFault(jirastub.Fault{Path: "/rest/api/3/issue/", Hang: true})

	hung := make(chan struct{})
	go func() {
		defer close(hung)
		stub.ServeHTTP(httptest.NewRecorder(), request(http.MethodGet, "/rest/api/3/issue/"+jirastub.IssueKey, "", basicHeader(testEmail, testToken)))
	}()
	first := <-arrived // the hanging request is recorded before it waits

	call(t, stub, http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken))
	second := <-arrived
	if first.InFlight != 1 || second.InFlight != 2 {
		t.Fatalf("in flight = %d then %d, want 1 then 2 (the hanging request still counts)", first.InFlight, second.InFlight)
	}

	stub.Close()
	<-hung
}

func TestAHangFaultOverASocketReturnsWhenTheCallerGivesUpOrTheStubCloses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(s *jirastub.Stub) *http.Request
	}{
		{
			name: "the caller has already given up",
			setup: func(*jirastub.Stub) *http.Request {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken)).WithContext(ctx)
			},
		},
		{
			name: "the stub is closed",
			setup: func(s *jirastub.Stub) *http.Request {
				s.Close()
				return request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken))
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stub := newStub(t)
			stub.SetFault(jirastub.Fault{Hang: true})
			req := testCase.setup(stub)
			rec := httptest.NewRecorder()
			stub.ServeHTTP(rec, req)
			if rec.Body.Len() != 0 {
				t.Fatalf("a hanging request wrote a reply: %q", rec.Body.String())
			}
			if got := stub.Requests(); len(got) != 1 || got[0].Path != "/rest/api/3/myself" {
				t.Fatalf("recorded %+v, want the one hanging request", got)
			}
			stub.Close()
		})
	}
}

func TestADropFaultClosesAHijackingConnectionWithNoReply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		hijackErr  error
		wantClosed bool
	}{
		{name: "a hijacking writer loses its connection", wantClosed: true},
		{name: "a writer that refuses the hijack keeps no connection", hijackErr: errors.New("hijack refused")},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stub := newStub(t)
			stub.SetFault(jirastub.Fault{Drop: true})
			peer, conn := net.Pipe()
			t.Cleanup(func() {
				if err := peer.Close(); err != nil {
					t.Errorf("close the pipe: %v", err)
				}
			})
			w := &hijackWriter{ResponseRecorder: httptest.NewRecorder(), conn: conn, err: testCase.hijackErr}
			stub.ServeHTTP(w, request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken)))

			if w.Body.Len() != 0 {
				t.Fatalf("a dropped request wrote %q", w.Body.String())
			}
			if testCase.wantClosed {
				buf := make([]byte, 1)
				if n, err := peer.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
					t.Fatalf("peer read = %d, %v; want the connection closed with no bytes", n, err)
				}
			}
			if got := stub.Requests(); len(got) != 1 || got[0].Status != 0 {
				t.Fatalf("recorded %+v, want one dropped request with no status", got)
			}
		})
	}
}

func TestADropFaultOverAWriterThatCannotHijackRecordsTheRequestOnly(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	stub.SetFault(jirastub.Fault{Drop: true})
	rec := httptest.NewRecorder()
	stub.ServeHTTP(rec, request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken)))
	if rec.Body.Len() != 0 || rec.Code != http.StatusOK {
		t.Fatalf("a drop with no hijack wrote %d %q", rec.Code, rec.Body.String())
	}
	if got := stub.Requests(); len(got) != 1 || got[0].Status != 0 {
		t.Fatalf("recorded %+v, want one dropped request", got)
	}
}

func TestTheRecorderHookSeesEachRecordAsItIsKept(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	var seen []jirastub.Request
	stub.SetRecorder(func(r jirastub.Request) { seen = append(seen, r) })
	call(t, stub, http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken))
	call(t, stub, http.MethodGet, "/rest/api/3/myself", "", "")
	kept := stub.Requests()
	if len(seen) != 2 || len(kept) != 2 || seen[1].Status != http.StatusUnauthorized || kept[0].Status != http.StatusOK {
		t.Fatalf("hook saw %+v, record holds %+v", seen, kept)
	}
	stub.SetRecorder(nil)
	call(t, stub, http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken))
	if len(seen) != 2 || len(stub.Requests()) != 3 {
		t.Fatal("a cleared recorder hook still received a record")
	}
}

func TestSetFaultFirstAnswersOnlyTheNextMatchingReplies(t *testing.T) {
	t.Parallel()

	s := newStub(t)
	auth := basicHeader(testEmail, testToken)
	s.SetFaultFirst(2, jirastub.Fault{Status: http.StatusInternalServerError})
	got := make([]int, 0, 3)
	for range 3 {
		status, _ := call(t, s, http.MethodGet, "/rest/api/3/myself", "", auth)
		got = append(got, status)
	}
	if got[0] != 500 || got[1] != 500 || got[2] != 200 {
		t.Fatalf("statuses = %v, want [500 500 200]", got)
	}
}

func TestCookieIsSentOnEveryReplyUntilItIsCleared(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	stub.SetCookie("JSESSIONID")
	rec := httptest.NewRecorder()
	stub.ServeHTTP(rec, request(http.MethodGet, "/rest/api/3/myself", "", ""))
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Set-Cookie") != "JSESSIONID=synthetic-session; Path=/" {
		t.Fatalf("refused reply = %d, Set-Cookie %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}
	stub.SetCookie("")
	rec = httptest.NewRecorder()
	stub.ServeHTTP(rec, request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken)))
	if rec.Header().Get("Set-Cookie") != "" {
		t.Fatalf("a cleared cookie is still sent: %q", rec.Header().Get("Set-Cookie"))
	}
}

func TestJQLSearchBoundsThePageSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		size       string
		wantRows   int
		wantCursor string
	}{
		{name: "a zero size is one row", size: "0", wantRows: 1, wantCursor: "p1"},
		{name: "a size above the cap is capped at 100", size: "500", wantRows: 100, wantCursor: "p100"},
		{name: "a size that is not a number takes the default of 50", size: `"many"`, wantRows: 50, wantCursor: "p50"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(t)
			s.SetIssues(jirastub.NumberedIssues(jirastub.ProjectKey, 120))
			_, body := call(t, s, http.MethodPost, "/rest/api/3/search/jql", `{"jql":"project = EXAMPLE","maxResults":`+testCase.size+`}`, basicHeader(testEmail, testToken))
			page := decode(t, body)
			if rows := len(as[[]any](t, page["issues"])); rows != testCase.wantRows || page["nextPageToken"] != testCase.wantCursor {
				t.Fatalf("rows = %d, cursor = %v; want %d and %s", rows, page["nextPageToken"], testCase.wantRows, testCase.wantCursor)
			}
		})
	}
}

func TestJQLSearchReadsTheOffsetTokenAndDefaultsABadOne(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		token   string
		wantKey string
	}{
		{name: "a token names the offset", token: `"p2"`, wantKey: "EXAMPLE-3"},
		{name: "a token that is not a string starts at zero", token: `7`, wantKey: "EXAMPLE-1"},
		{name: "a token without the p prefix starts at zero", token: `"x2"`, wantKey: "EXAMPLE-1"},
		{name: "a negative offset starts at zero", token: `"p-4"`, wantKey: "EXAMPLE-1"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(t)
			s.SetIssues(jirastub.NumberedIssues(jirastub.ProjectKey, 3))
			_, body := call(t, s, http.MethodPost, "/rest/api/3/search/jql", `{"jql":"project = EXAMPLE","nextPageToken":`+testCase.token+`}`, basicHeader(testEmail, testToken))
			page := decode(t, body)
			rows := as[[]any](t, page["issues"])
			if len(rows) == 0 || as[map[string]any](t, rows[0])["key"] != testCase.wantKey {
				t.Fatalf("first row = %v, want %s", rows, testCase.wantKey)
			}
		})
	}
}

func TestJQLSearchSelectsTheProjectOfABareOrQuotedClause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		jql     string
		wantKey string
		wantAll bool
	}{
		{name: "a bare key selects that project", jql: `project = OPS`, wantKey: jirastub.OtherProject},
		{name: "a quoted key selects that project", jql: `project="OPS"`, wantKey: jirastub.OtherProject},
		{name: "no project clause leaves every project", jql: `labels = login`, wantAll: true},
		{name: "a project word with no equals sign after it selects every project", jql: `project OPS AND id = 1`, wantAll: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(t)
			body := `{"jql":` + mustJSON(t, testCase.jql) + `}`
			_, reply := call(t, s, http.MethodPost, "/rest/api/3/search/jql", body, basicHeader(testEmail, testToken))
			page := decode(t, reply)
			rows := as[[]any](t, page["issues"])
			projects := map[string]bool{}
			for _, r := range rows {
				projects[strings.SplitN(as[string](t, as[map[string]any](t, r)["key"]), "-", 2)[0]] = true
			}
			if testCase.wantAll {
				if !projects[jirastub.ProjectKey] || !projects[jirastub.OtherProject] {
					t.Fatalf("rows span %v, want both projects", projects)
				}
				return
			}
			if len(projects) != 1 || !projects[testCase.wantKey] {
				t.Fatalf("rows span %v, want only %s", projects, testCase.wantKey)
			}
		})
	}
}

func TestJQLSearchReadsOnlyAJSONObjectBodyWithinItsCap(t *testing.T) {
	t.Parallel()

	oversize := `{"jql":"project = EXAMPLE","pad":"` + strings.Repeat("a", 2<<20) + `"}`
	tests := []struct {
		name     string
		body     func(req *http.Request)
		wantBody bool
		wantCode int
	}{
		{name: "a JSON object is read", body: func(*http.Request) {}, wantBody: true, wantCode: http.StatusOK},
		{name: "a request with no body is refused", body: func(req *http.Request) { req.Body = nil }, wantCode: http.StatusBadRequest},
		{name: "an empty body is refused", body: func(req *http.Request) { req.Body = http.NoBody }, wantCode: http.StatusBadRequest},
		{name: "a JSON array is not an object", body: func(req *http.Request) {
			req.Body = io.NopCloser(strings.NewReader(`[{"jql":"project = EXAMPLE"}]`))
		}, wantCode: http.StatusBadRequest},
		{name: "invalid JSON is refused", body: func(req *http.Request) {
			req.Body = io.NopCloser(strings.NewReader(`{"jql":`))
		}, wantCode: http.StatusBadRequest},
		{name: "a body that fails while it is read is refused", body: func(req *http.Request) {
			req.Body = errBody{}
		}, wantCode: http.StatusBadRequest},
		{name: "a body past the cap is cut and refused", body: func(req *http.Request) {
			req.Body = io.NopCloser(strings.NewReader(oversize))
		}, wantCode: http.StatusBadRequest},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stub := newStub(t)
			req := request(http.MethodPost, "/rest/api/3/search/jql", `{"jql":"project = EXAMPLE"}`, basicHeader(testEmail, testToken))
			testCase.body(req)
			rec := httptest.NewRecorder()
			stub.ServeHTTP(rec, req)
			if rec.Code != testCase.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, testCase.wantCode)
			}
			got := stub.Requests()[0].Body
			if testCase.wantBody != (got != nil) {
				t.Fatalf("recorded body = %v, want a body: %v", got, testCase.wantBody)
			}
		})
	}
}

func TestCommentsPageFromTheirStartAndFallBackOnBadQueryValues(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	auth := basicHeader(testEmail, testToken)
	path := "/rest/api/3/issue/" + jirastub.IssueKey + "/comment"

	_, body := call(t, stub, http.MethodGet, path+"?startAt=5&maxResults=1", "", auth)
	past := decode(t, body)
	if got := as[[]any](t, past["comments"]); len(got) != 0 || past["total"] != float64(2) {
		t.Fatalf("a start past the end = %v, want no comments of 2", past)
	}

	_, body = call(t, stub, http.MethodGet, path+"?startAt=-3&maxResults=abc", "", auth)
	bad := decode(t, body)
	if got := as[[]any](t, bad["comments"]); len(got) != 2 || bad["startAt"] != float64(0) || bad["maxResults"] != float64(50) {
		t.Fatalf("bad query values = %v, want start 0, size 50, both comments", bad)
	}
}

func TestACommentWhoseBodyIsNotJSONFailsTheReplyWith500(t *testing.T) {
	t.Parallel()

	s := newStub(t)
	s.SetComments(map[string][]jirastub.Comment{
		jirastub.IssueKey: {{ID: "30001", Author: "Fixture Author", Body: json.RawMessage(`not json`), Created: "", Updated: ""}},
	})
	status, body := call(t, s, http.MethodGet, "/rest/api/3/issue/"+jirastub.IssueKey+"/comment", "", basicHeader(testEmail, testToken))
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	if _, ok := decode(t, body)["errorMessages"]; !ok {
		t.Fatalf("the failed encode carries no error body: %s", body)
	}
}

func TestAnIssueSendsEachFieldItHolds(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	auth := basicHeader(testEmail, testToken)
	stub.SetIssues([]jirastub.Issue{
		{
			ID: "40001", Key: "EXAMPLE-40", Summary: "Fields", Type: "Task", Status: "Done", Priority: "Low", Resolution: "Done",
			Assignee: "Fixture Reviewer", Reporter: "Fixture Author", Parent: jirastub.ParentKey, Due: "2026-12-24",
			Created: "2026-11-01T09:00:00.000+0700", Updated: "2026-11-02T09:00:00.000+0700", Labels: []string{"ops"},
			Description: json.RawMessage(`{"type":"doc","version":1,"content":[]}`),
		},
		{ID: "40002", Key: "EXAMPLE-41", Summary: "Bare", Type: "Task", Status: "To Do", Priority: "Low", Labels: []string{}, Resolution: "", Assignee: "", Reporter: "", Parent: "", Due: "", Created: "", Updated: "", Description: nil},
	})

	_, body := call(t, stub, http.MethodGet, "/rest/api/3/issue/EXAMPLE-40", "", auth)
	fields := as[map[string]any](t, decode(t, body)["fields"])
	if as[map[string]any](t, fields["resolution"])["displayName"] != "Done" || as[map[string]any](t, fields["assignee"])["displayName"] != "Fixture Reviewer" {
		t.Fatalf("resolution or assignee = %v", fields)
	}
	if fields["duedate"] != "2026-12-24" || as[map[string]any](t, fields["parent"])["key"] != jirastub.ParentKey {
		t.Fatalf("duedate or parent = %v", fields)
	}
	if fields["description"] == nil || as[map[string]any](t, fields["project"])["key"] != jirastub.ProjectKey {
		t.Fatalf("description or project = %v", fields)
	}

	checkBareIssueSendsNulls(t, stub, auth)
}

// checkBareIssueSendsNulls checks that EXAMPLE-41, which holds no description, resolution, due date, or parent, sends
// a null for each.
func checkBareIssueSendsNulls(t *testing.T, stub *jirastub.Stub, auth string) {
	t.Helper()
	_, body := call(t, stub, http.MethodGet, "/rest/api/3/issue/EXAMPLE-41", "", auth)
	bare := as[map[string]any](t, decode(t, body)["fields"])
	if bare["description"] != nil || bare["resolution"] != nil || bare["duedate"] != nil || bare["parent"] != nil {
		t.Fatalf("an issue with no description, resolution, due date, or parent must send nulls: %v", bare)
	}
}

func TestAnIssueWhoseDescriptionIsNotJSONIsSentAsItIs(t *testing.T) {
	t.Parallel()

	s := newStub(t)
	s.SetIssues([]jirastub.Issue{
		{ID: "40003", Key: "EXAMPLE-42", Summary: "Raw", Type: "Task", Status: "To Do", Description: json.RawMessage(`plain text`), Priority: "", Resolution: "", Assignee: "", Reporter: "", Parent: "", Due: "", Created: "", Updated: "", Labels: nil},
	})
	status, body := call(t, s, http.MethodGet, "/rest/api/3/issue/EXAMPLE-42", "", basicHeader(testEmail, testToken))
	if status != http.StatusOK || json.Valid(body) || !strings.Contains(string(body), "plain text") {
		t.Fatalf("status %d, body %q; want the raw description sent as it is", status, body)
	}
}

func TestSettersAndGettersCopyTheirLists(t *testing.T) {
	t.Parallel()

	stub := newStub(t)

	projects := jirastub.NumberedProjects(1)
	stub.SetProjects(projects)
	projects[0].Key = "CHANGED"
	got := stub.Projects()
	if got[0].Key != "PRJ1" {
		t.Fatalf("a changed input leaked into the stub: %q", got[0].Key)
	}
	got[0].Key = "MUTATED"
	if stub.Projects()[0].Key != "PRJ1" {
		t.Fatal("a changed output leaked back into the stub")
	}

	issues := jirastub.NumberedIssues(jirastub.ProjectKey, 1)
	stub.SetIssues(issues)
	issues[0].Summary = "CHANGED"
	if stub.Issues()[0].Summary != "Numbered issue 1" {
		t.Fatal("a changed issue input leaked into the stub")
	}

	issueComments := []jirastub.Comment{{ID: "50001", Author: "Fixture Author", Created: "", Updated: "", Body: nil}}
	comments := map[string][]jirastub.Comment{jirastub.IssueKey: issueComments}
	stub.SetComments(comments)
	issueComments[0].Author = "CHANGED"
	comments[jirastub.OtherKey] = nil
	if c := stub.Comments(); firstAuthor(c[jirastub.IssueKey]) != "Fixture Author" || len(c) != 1 {
		t.Fatalf("a changed comment input leaked into the stub: %v", c)
	}
	if output := stub.Comments()[jirastub.IssueKey]; len(output) > 0 {
		output[0].Author = "MUTATED"
	}
	if firstAuthor(stub.Comments()[jirastub.IssueKey]) != "Fixture Author" {
		t.Fatal("a changed comment output leaked back into the stub")
	}
}

// firstAuthor returns the author of the first comment, or "" when there is none.
func firstAuthor(comments []jirastub.Comment) string {
	if len(comments) == 0 {
		return ""
	}
	return comments[0].Author
}

func TestAccountAndCommentsAreAnsweredFromTheirSetters(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	auth := basicHeader(testEmail, testToken)
	stub.SetAccount(jirastub.Account{AccountID: "acc-other", DisplayName: "Other Reviewer", AccountType: "atlassian", Active: false})
	stub.SetComments(map[string][]jirastub.Comment{
		jirastub.UnassignedKey: {{ID: "50002", Author: "Fixture Reviewer", Body: json.RawMessage(`null`), Created: "", Updated: ""}},
	})

	_, body := call(t, stub, http.MethodGet, "/rest/api/3/myself", "", auth)
	me := decode(t, body)
	if me["displayName"] != "Other Reviewer" || me["active"] != false || me["emailAddress"] != testEmail {
		t.Fatalf("myself = %v, want the set account with the stub's e-mail", me)
	}
	_, body = call(t, stub, http.MethodGet, "/rest/api/3/issue/"+jirastub.UnassignedKey+"/comment", "", auth)
	if list := as[[]any](t, decode(t, body)["comments"]); len(list) != 1 {
		t.Fatalf("comments of the set issue = %v, want one", list)
	}
}

// mustJSON returns s as a JSON string literal.
func mustJSON(t *testing.T, s string) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal %q: %v", s, err)
	}
	return string(data)
}

// recordCase is one request and the facts its record must keep.
type recordCase struct {
	name           string
	url            string
	auth           string
	cookie         string
	wantAuthOK     bool
	wantBearer     bool
	wantCookie     bool
	wantSecure     bool
	wantServerName string
}

// checkRecordOf serves the request of want to a new stub, and checks the one record it keeps.
func checkRecordOf(t *testing.T, want recordCase) {
	t.Helper()
	stub := newStub(t)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, want.url, nil)
	if want.auth != "" {
		req.Header.Set("Authorization", want.auth)
	}
	if want.cookie != "" {
		req.Header.Set("Cookie", want.cookie)
	}
	stub.ServeHTTP(httptest.NewRecorder(), req)

	got := stub.Requests()
	if len(got) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(got))
	}
	checkRecordFlags(t, got[0], want)
	checkNoSecretIn(t, got)
}

// checkRecordFlags checks the credential flags, the transport facts, the host, and the arrival time of one record.
func checkRecordFlags(t *testing.T, request jirastub.Request, want recordCase) {
	t.Helper()
	if request.AuthOK != want.wantAuthOK || request.Bearer != want.wantBearer || request.Cookie != want.wantCookie {
		t.Fatalf("flags AuthOK=%v Bearer=%v Cookie=%v, want %v %v %v", request.AuthOK, request.Bearer, request.Cookie, want.wantAuthOK, want.wantBearer, want.wantCookie)
	}
	if request.Secure != want.wantSecure || request.ServerName != want.wantServerName {
		t.Fatalf("secure=%v server name=%q, want %v %q", request.Secure, request.ServerName, want.wantSecure, want.wantServerName)
	}
	if request.Host != "jira.example.test" || !request.At.Equal(fixedTime) {
		t.Fatalf("host %q at %v, want jira.example.test at the injected clock", request.Host, request.At)
	}
}

// checkNoSecretIn checks that no record, written as JSON, holds the token or the cookie value.
func checkNoSecretIn(t *testing.T, got []jirastub.Request) {
	t.Helper()
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal records: %v", err)
	}
	for _, secret := range []string{testToken, "cookie-secret"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("a record holds %q: %s", secret, data)
		}
	}
}
