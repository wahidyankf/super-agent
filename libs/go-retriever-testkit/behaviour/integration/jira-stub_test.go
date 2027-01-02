//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

const (
	jiraEmail    = "name@example.test"
	jiraToken    = "EXAMPLE_TOKEN"
	jiraMyself   = "/rest/api/3/myself"
	jiraSearch   = "/rest/api/3/search/jql"
	jiraLoopback = "127.0.0.1"
)

// jiraState is the Jira command and the Jira stub of one scenario, and what their calls got.
type jiraState struct {
	command jiraCommandState

	stub   *jirastub.Stub
	server *httptest.Server
	path   string
	err    error

	reply   callReply
	cookies []string
	cookie  string
	// size is the page size a search asked for.
	size int
}

// newStub gives the scenario a Jira stub with the synthetic credentials.
func (w *world) newStub() { w.jira.stub = jirastub.New(jiraEmail, jiraToken) }

// jiraAuth is the Basic header of the synthetic account.
func jiraAuth() string { return jiraBasicHeader(jiraEmail, jiraToken) }

// jiraCall sends one call with the Authorization header auth over TLS to the stub, which it serves on the first call,
// and keeps the reply.
func (w *world) jiraCall(method, path, auth, body string) error {
	if w.jira.server == nil {
		if err := w.serveJira(); err != nil {
			return err
		}
	}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	header := map[string]string{"Authorization": auth}
	reply, err := send(context.Background(), w.jira.server.Client(), method, w.jira.server.URL+path, header, reader)
	if err != nil {
		return err
	}
	w.jira.reply, w.status = reply, reply.status
	return nil
}

// jiraGet makes one GET of path against the started TLS server of srv, under ctx, with the Basic header of the account.
// It returns the status of the reply, whose body it drains.
func jiraGet(ctx context.Context, srv *httptest.Server, path string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Authorization", jiraAuth())
	resp, err := srv.Client().Do(req)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, drain(resp)
}

// serveJira starts the TLS server of the stub, and closes it after the scenario.
func (w *world) serveJira() error {
	server, err := jirastub.NewTLSServer(w.jira.stub)
	if err != nil {
		return fmt.Errorf("start the TLS server: %w", err)
	}
	w.jira.server = server
	w.undo = append(w.undo, func() error {
		server.Close()
		return nil
	})
	return nil
}

// serveJiraWithFault serves a stub with the fault.
func (w *world) serveJiraWithFault(fault jirastub.Fault) error {
	w.newStub()
	w.jira.stub.SetFault(fault)
	w.jira.path = fault.Path
	return w.serveJira()
}

// registerJiraSteps binds the steps of the Jira Cloud stub that cross a boundary of the machine.
func (w *world) registerJiraSteps(bind *bddsuite.Binder) {
	w.registerJiraGivens(bind)
	w.registerJiraCallSteps(bind)
	w.registerJiraReadSteps(bind)
	w.registerJiraFaultSteps(bind)
	bind.Given(`^the Jira stub with the catalog hosts$`, w.newStub)
	bind.Given(`^the Jira stub with a hang fault for the path "([^"]*)"$`, func(path string) error {
		return w.serveJiraWithFault(jirastub.Fault{Path: path, Hang: true})
	})
	bind.Given(`^the Jira stub with a drop fault for the path "([^"]*)"$`, func(path string) error {
		return w.serveJiraWithFault(jirastub.Fault{Path: path, Drop: true})
	})
	bind.When(`^the caller makes the certificate of the stub$`, w.serveJira)
	bind.When(`^the client calls the path with a short timeout$`, w.callsWithAShortTimeout)
	bind.When(`^the client calls the path$`, w.callsTheFaultedPath)
	bind.Then(`^the certificate covers the catalog hosts and the loopback address and is valid for one year$`, w.certificateCoversForAYear)
	bind.Then(`^the client gives up and no reply arrives$`, w.gaveUp)
	bind.Then(`^the client reports a closed connection and no reply arrives$`, w.reportsAClosedConnection)
}

func (w *world) certificateCoversForAYear() error {
	leaf := w.jira.server.Certificate()
	for _, host := range append([]string{jiraLoopback}, jirastub.CatalogHosts()...) {
		if err := leaf.VerifyHostname(host); err != nil {
			return fmt.Errorf("the certificate does not cover %s: %w", host, err)
		}
	}
	const year = 365 * 24 * time.Hour
	validity := leaf.NotAfter.Sub(leaf.NotBefore)
	if validity < year || validity > year+24*time.Hour {
		return fmt.Errorf("the certificate is valid for %v, want one year", validity)
	}
	if left := time.Until(leaf.NotAfter); left < year-time.Hour || left > year+time.Hour {
		return fmt.Errorf("the certificate ends in %v, want about one year from now", left)
	}
	return nil
}

func (w *world) callsWithAShortTimeout() {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	w.status, w.jira.err = jiraGet(ctx, w.jira.server, w.jira.path)
}

func (w *world) callsTheFaultedPath() {
	w.status, w.jira.err = jiraGet(context.Background(), w.jira.server, w.jira.path)
}

func (w *world) gaveUp() error {
	if w.jira.err == nil {
		return fmt.Errorf("the client got a reply with status %d from a hang fault", w.status)
	}
	if !errors.Is(w.jira.err, context.DeadlineExceeded) {
		return fmt.Errorf("the client gave up with %w, want its timeout", w.jira.err)
	}
	return nil
}

func (w *world) reportsAClosedConnection() error {
	if w.jira.err == nil {
		return fmt.Errorf("the client got a reply with status %d from a drop fault", w.status)
	}
	message := strings.ToLower(w.jira.err.Error())
	if !strings.Contains(message, "eof") && !strings.Contains(message, "reset") && !strings.Contains(message, "closed") {
		return fmt.Errorf("the client error %w does not report a closed connection", w.jira.err)
	}
	return nil
}

func (w *world) registerJiraGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub with the account "([^"]*)" and the token "([^"]*)"$`, func(email, token string) {
		w.jira.stub = jirastub.New(email, token)
	})
	bind.Given(`^the Jira stub with the account and the token$`, w.newStub)
	bind.Given(`^the Jira stub with the issues of the project "([^"]*)"(?: in more than one page)?$`, func(project string) {
		w.newStub()
		w.jira.stub.SetIssues(jirastub.NumberedIssues(project, 5))
	})
	bind.Given(`^the Jira stub with comments on the issue "([^"]*)"$`, w.stubWithComments)
	bind.Given(`^the Jira stub with the issue "([^"]*)" that holds the summary "([^"]*)" and the description "([^"]*)"$`, func(key, summary, description string) {
		w.newStub()
		w.jira.stub.SetIssues([]jirastub.Issue{jirastub.NewIssue(key, summary, json.RawMessage(fmt.Sprintf("%q", description)))})
	})
	bind.Given(`^the Jira stub with the issue "([^"]*)" whose description is "([^"]*)"$`, func(key, description string) {
		w.newStub()
		w.jira.stub.SetIssues([]jirastub.Issue{jirastub.NewIssue(key, "Notes", json.RawMessage(description))})
	})
	bind.Given(`^the Jira stub with the comment whose body is not JSON$`, func() {
		w.newStub()
		w.jira.stub.SetIssues([]jirastub.Issue{jirastub.NewIssue("EXAMPLE-1", "Login", nil)})
		w.jira.stub.SetComments(map[string][]jirastub.Comment{"EXAMPLE-1": {{ID: "c1", Body: json.RawMessage("not json"), Author: "", Created: "", Updated: ""}}})
	})
}

func (w *world) stubWithComments(key string) {
	w.newStub()
	w.jira.stub.SetIssues([]jirastub.Issue{jirastub.NewIssue(key, "Login", nil)})
	comment := func(id string) jirastub.Comment {
		return jirastub.Comment{
			ID: id, Author: "Fixture Author", Created: "2026-11-05T11:00:00.000+0700",
			Updated: "2026-11-05T11:00:00.000+0700", Body: json.RawMessage(`{"type":"doc"}`),
		}
	}
	w.jira.stub.SetComments(map[string][]jirastub.Comment{key: {comment("c1"), comment("c2"), comment("c3")}})
	w.jira.path = "/rest/api/3/issue/" + key + "/comment"
}

func (w *world) registerJiraCallSteps(bind *bddsuite.Binder) {
	bind.When(`^the client calls the path "([^"]*)" with the header "([^"]*)"$`, w.callsWithTheHeader)
	bind.When(`^the client calls a path that the stub does not offer with the right header$`, func() error {
		return w.jiraCall(http.MethodGet, "/rest/api/3/unknown", jiraAuth(), "")
	})
	bind.When(`^the client calls the path "([^"]*)" with the Basic header$`, func(path string) error {
		w.jira.path = path
		return w.jiraCall(http.MethodGet, path, jiraAuth(), "")
	})
	bind.When(`^the client searches with the JQL "(.*)" and the page size "(\d+)"$`, func(jql string, size int) error {
		w.jira.size = size
		return w.jiraCall(http.MethodPost, jiraSearch, jiraAuth(), fmt.Sprintf(`{"jql":%q,"maxResults":%d}`, jql, size))
	})
	bind.When(`^the client searches with the JQL "(.*)" and the next page token "([^"]*)"$`, func(jql, token string) error {
		return w.jiraCall(http.MethodPost, jiraSearch, jiraAuth(), fmt.Sprintf(`{"jql":%q,"maxResults":2,"nextPageToken":%q}`, jql, token))
	})
	bind.When(`^the client sends a search body that is a JSON list instead of a JSON object$`, func() error {
		return w.jiraCall(http.MethodPost, jiraSearch, jiraAuth(), `[{"jql":"project = EXAMPLE"}]`)
	})
	bind.Then(`^the record holds the method, the path, and the status, and no header value$`, w.recordHoldsNoHeaderValue)
}

func (w *world) registerJiraReadSteps(bind *bddsuite.Binder) {
	bind.When(`^the client lists the comments with the query "([^"]*)"$`, func(query string) error {
		return w.jiraCall(http.MethodGet, w.jira.path+"?"+query, jiraAuth(), "")
	})
	bind.When(`^the client reads the issue "([^"]*)"$`, func(key string) error {
		return w.jiraCall(http.MethodGet, "/rest/api/3/issue/"+key, jiraAuth(), "")
	})
	bind.When(`^the client reads the comments of the issue$`, func() error {
		return w.jiraCall(http.MethodGet, "/rest/api/3/issue/EXAMPLE-1/comment", jiraAuth(), "")
	})
	bind.Then(`^the stub answers the issues of the project "([^"]*)" in one page of at most the page size$`, w.onePageOfTheProject)
	bind.Then(`^the stub answers the second page of issues$`, func() error { return w.pageStartsAt("EXAMPLE-3") })
	bind.Then(`^the stub answers the first page of issues$`, func() error { return w.pageStartsAt("EXAMPLE-1") })
	bind.Then(`^the stub does not answer the search with a page of issues$`, w.noPageOfIssues)
	bind.Then(`^the stub answers the comments from the offset "(\d+)"$`, w.commentsStartAtOffset)
	bind.Then(`^the reply holds the summary "([^"]*)" and the description "([^"]*)"$`, w.replyHoldsTheFields)
	bind.Then(`^the reply holds the description "([^"]*)" as text$`, w.replyHoldsTheText)
}

func (w *world) registerJiraFaultSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub with a fault status (\d+) set for the next call to the path "([^"]*)"$`, func(status int, path string) {
		w.newStub()
		w.jira.path = path
		w.jira.stub.SetFaultFirst(1, jirastub.Fault{Path: path, Status: status})
	})
	bind.Given(`^the Jira stub with the cookie "([^"=]*)=[^"]*"$`, func(name string) {
		w.newStub()
		w.jira.cookie = name
		w.jira.stub.SetCookie(name)
	})
	bind.When(`^the client calls the path twice$`, w.callsThePathTwice)
	bind.When(`^the client calls two paths and then the stub clears the cookie and the client calls one path$`, w.callsAroundClearingTheCookie)
	bind.Then(`^the first two replies carry the cookie and the last reply does not$`, w.cookieOnTheFirstTwo)
}

func (w *world) callsWithTheHeader(path, header string) error {
	auth, known := map[string]string{
		"Basic with the other token":   jiraBasicHeader(jiraEmail, "OTHER_TOKEN"),
		"Basic with the other account": jiraBasicHeader("other@example.test", jiraToken),
		"Bearer with the token":        "Bearer " + jiraToken,
		"no header":                    "",
	}[header]
	if !known {
		return fmt.Errorf("no header is called %q", header)
	}
	return w.jiraCall(http.MethodGet, path, auth, "")
}

// issueKeys returns the keys of the page of issues in the last reply.
func (w *world) issueKeys() ([]string, error) {
	var reply struct {
		Issues []struct {
			Key string `json:"key"`
		} `json:"issues"`
	}
	if err := json.Unmarshal(w.jira.reply.body, &reply); err != nil {
		return nil, fmt.Errorf("decode the page: %w", err)
	}
	keys := make([]string, 0, len(reply.Issues))
	for _, issue := range reply.Issues {
		keys = append(keys, issue.Key)
	}
	return keys, nil
}

func (w *world) onePageOfTheProject(project string) error {
	keys, err := w.issueKeys()
	if err != nil {
		return err
	}
	if len(keys) == 0 || len(keys) > w.jira.size {
		return fmt.Errorf("the page holds %d issues, want between 1 and %d", len(keys), w.jira.size)
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, project+"-") {
			return fmt.Errorf("issue %s is not of project %s", key, project)
		}
	}
	return nil
}

func (w *world) pageStartsAt(first string) error {
	keys, err := w.issueKeys()
	if err != nil {
		return err
	}
	if len(keys) == 0 || keys[0] != first {
		return fmt.Errorf("the page %v does not start at %s", keys, first)
	}
	return nil
}

func (w *world) noPageOfIssues() error {
	if w.status == http.StatusOK || strings.Contains(string(w.jira.reply.body), `"issues"`) {
		return fmt.Errorf("a JSON list body was answered with a page: status %d, body %s", w.status, w.jira.reply.body)
	}
	return nil
}

func (w *world) commentsStartAtOffset(offset int) error {
	var reply struct {
		Comments []struct {
			ID string `json:"id"`
		} `json:"comments"`
	}
	if err := json.Unmarshal(w.jira.reply.body, &reply); err != nil {
		return fmt.Errorf("decode the comments: %w", err)
	}
	want := fmt.Sprintf("c%d", offset+1)
	if len(reply.Comments) == 0 || reply.Comments[0].ID != want {
		return fmt.Errorf("the first comment is not %s: %+v", want, reply.Comments)
	}
	return nil
}

func (w *world) replyHoldsTheFields(summary, description string) error {
	var reply struct {
		Fields struct {
			Summary     string `json:"summary"`
			Description string `json:"description"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(w.jira.reply.body, &reply); err != nil {
		return fmt.Errorf("decode the issue: %w", err)
	}
	if reply.Fields.Summary != summary || reply.Fields.Description != description {
		return fmt.Errorf("the reply holds summary %q and description %q", reply.Fields.Summary, reply.Fields.Description)
	}
	return nil
}

func (w *world) replyHoldsTheText(text string) error {
	if w.status != http.StatusOK || !strings.Contains(string(w.jira.reply.body), text) {
		return fmt.Errorf("status %d, body %s: the description is not sent as text", w.status, w.jira.reply.body)
	}
	return nil
}

func (w *world) callsThePathTwice() error {
	for range 2 {
		if err := w.jiraCall(http.MethodGet, w.jira.path, jiraAuth(), ""); err != nil {
			return err
		}
		w.statuses = append(w.statuses, w.status)
	}
	return nil
}

func (w *world) callsAroundClearingTheCookie() error {
	for range 2 {
		if err := w.jiraCall(http.MethodGet, jiraMyself, jiraAuth(), ""); err != nil {
			return err
		}
		w.jira.cookies = append(w.jira.cookies, w.jira.reply.header.Get("Set-Cookie"))
	}
	w.jira.stub.SetCookie("")
	if err := w.jiraCall(http.MethodGet, jiraMyself, jiraAuth(), ""); err != nil {
		return err
	}
	w.jira.cookies = append(w.jira.cookies, w.jira.reply.header.Get("Set-Cookie"))
	return nil
}

func (w *world) cookieOnTheFirstTwo() error {
	cookies := w.jira.cookies
	if len(cookies) != 3 {
		return fmt.Errorf("%d replies were read, want 3", len(cookies))
	}
	named := w.jira.cookie + "="
	if !strings.HasPrefix(cookies[0], named) || !strings.HasPrefix(cookies[1], named) {
		return fmt.Errorf("the first two replies carry no cookie %s: %q", w.jira.cookie, cookies)
	}
	if cookies[2] != "" {
		return fmt.Errorf("the reply after clearing carries cookie %q", cookies[2])
	}
	return nil
}

func (w *world) recordHoldsNoHeaderValue() error {
	records := w.jira.stub.Requests()
	if len(records) != 1 {
		return fmt.Errorf("the record holds %d requests, want 1", len(records))
	}
	rec := records[0]
	if rec.Method != http.MethodGet || rec.Path != w.jira.path || rec.Status != http.StatusOK {
		return fmt.Errorf("the record holds method %q, path %q, status %d", rec.Method, rec.Path, rec.Status)
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode the record: %w", err)
	}
	if strings.Contains(string(data), jiraToken) || strings.Contains(string(data), jiraAuth()) {
		return fmt.Errorf("the record holds the header value: %s", data)
	}
	return nil
}
