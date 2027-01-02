package unit_test

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

const (
	jiraEmail  = "name@example.test"
	jiraToken  = "EXAMPLE_TOKEN"
	jiraBase   = "https://jira.invalid"
	jiraMyself = "/rest/api/3/myself"
	jiraSearch = "/rest/api/3/search/jql"
)

// fixedNow is the clock of every unit test of the Jira stub, so no test reads the process clock.
//
//nolint:gochecknoglobals // a fixed instant the tests share; a time.Time cannot be a constant
var fixedNow = time.Date(2026, time.November, 22, 9, 0, 0, 0, time.UTC)

func fixedClock() time.Time {
	return fixedNow
}

// fixedRandom is the entropy source of the certificate seam. It yields a fixed byte sequence, so the seam makes the same
// certificate on each run.
type fixedRandom struct {
	state byte
}

func (r *fixedRandom) Read(p []byte) (int, error) {
	for i := range p {
		r.state = r.state*31 + 7
		p[i] = r.state
	}
	return len(p), nil
}

// basicHeader returns the HTTP Basic header of an account and a token.
func basicHeader(email, token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))
}

// callReply is what a scenario reads of a reply after the call has read and closed its body.
type callReply struct {
	StatusCode int
	Header     http.Header
}

// sendJira makes one call through the in-process transport of stub, with auth as the Authorization header when it is set.
// The reply is nil when no reply came back.
func sendJira(stub *jirastub.Stub, method, path, auth, body string) (*callReply, []byte, error) {
	client := &http.Client{Transport: stub.RoundTripper()}
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, jiraBase+path, reader)
	if err != nil {
		return nil, nil, fmt.Errorf("build the request: %w", err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("send the request: %w", err)
	}
	data, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	reply := &callReply{StatusCode: resp.StatusCode, Header: resp.Header}
	if err := errors.Join(readErr, closeErr); err != nil {
		return reply, data, fmt.Errorf("read the reply: %w", err)
	}
	return reply, data, nil
}

// jiraState is the Jira command and the Jira stub of one scenario, and what their calls got.
type jiraState struct {
	command jiraCommandState

	stub *jirastub.Stub
	path string

	reply   *callReply
	data    []byte
	err     error
	leaf    *x509.Certificate
	cookies []string
	cookie  string
	// size is the page size a search asked for.
	size int

	written, reread []byte
}

// newStub gives the scenario a Jira stub with the synthetic credentials and the fixed clock.
func (w *world) newStub() {
	w.jira.stub = jirastub.New(jiraEmail, jiraToken)
	w.jira.stub.SetClock(fixedClock)
}

// jiraAuth is the Basic header of the synthetic account.
func jiraAuth() string { return basicHeader(jiraEmail, jiraToken) }

// jiraCall sends one call with the Authorization header auth, and keeps the reply.
func (w *world) jiraCall(method, path, auth, body string) error {
	reply, data, err := sendJira(w.jira.stub, method, path, auth, body)
	if err != nil {
		return fmt.Errorf("call %s %s: %w", method, path, err)
	}
	w.jira.reply, w.jira.data, w.status = reply, data, reply.StatusCode
	return nil
}

// registerJiraSteps binds the steps of the Jira Cloud stub.
func (w *world) registerJiraSteps(bind *bddsuite.Binder) {
	w.registerJiraGivens(bind)
	w.registerJiraCertificateAndCallSteps(bind)
	w.registerJiraReadSteps(bind)
	w.registerJiraFaultSteps(bind)
}

func (w *world) registerJiraGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub with the catalog hosts$`, w.newStub)
	bind.Given(`^the Jira stub with the account "([^"]*)" and the token "([^"]*)"$`, func(email, token string) {
		w.jira.stub = jirastub.New(email, token)
		w.jira.stub.SetClock(fixedClock)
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

func (w *world) registerJiraCertificateAndCallSteps(bind *bddsuite.Binder) {
	bind.When(`^the caller makes the certificate of the stub$`, w.makesTheCertificate)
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
	bind.Then(`^the certificate covers the catalog hosts and the loopback address and is valid for one year$`, w.certificateCoversForAYear)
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
	bind.Given(`^the Jira stub with a hang fault for the path "([^"]*)"$`, func(path string) {
		w.newStub()
		w.jira.path = path
		w.jira.stub.SetFault(jirastub.Fault{Path: path, Hang: true})
	})
	bind.Given(`^the Jira stub with a drop fault for the path "([^"]*)"$`, func(path string) {
		w.newStub()
		w.jira.path = path
		w.jira.stub.SetFault(jirastub.Fault{Path: path, Drop: true})
	})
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
	bind.Given(`^a Jira stub configuration with its account, its issues, and its faults$`, w.aConfiguredStub)
	bind.When(`^the client calls the path with a short timeout$`, w.callsTheFaultedPath)
	bind.When(`^the client calls the path$`, w.callsTheFaultedPath)
	bind.When(`^the client calls the path twice$`, w.callsThePathTwice)
	bind.When(`^the client calls two paths and then the stub clears the cookie and the client calls one path$`, w.callsAroundClearingTheCookie)
	bind.When(`^the caller writes the configuration to JSON and reads it back$`, w.writesAndReadsTheConfiguration)
	bind.Then(`^the client gives up and no reply arrives$`, w.gaveUp)
	bind.Then(`^the client reports a closed connection and no reply arrives$`, w.reportsAClosedConnection)
	bind.Then(`^the first two replies carry the cookie and the last reply does not$`, w.cookieOnTheFirstTwo)
	bind.Then(`^the stub configuration is the same$`, w.sameConfiguration)
}

func (w *world) makesTheCertificate() error {
	cert, err := jirastub.NewCertificate(fixedNow, &fixedRandom{})
	if err != nil {
		return fmt.Errorf("make the certificate: %w", err)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return fmt.Errorf("parse the certificate: %w", err)
	}
	w.jira.leaf = leaf
	return nil
}

func (w *world) certificateCoversForAYear() error {
	leaf := w.jira.leaf
	for _, host := range append([]string{"127.0.0.1", "::1"}, jirastub.CatalogHosts()...) {
		if err := leaf.VerifyHostname(host); err != nil {
			return fmt.Errorf("the certificate does not cover %s: %w", host, err)
		}
	}
	if !leaf.NotBefore.Equal(fixedNow.Add(-time.Hour)) {
		return fmt.Errorf("the certificate starts at %v", leaf.NotBefore)
	}
	if !leaf.NotAfter.Equal(fixedNow.Add(365 * 24 * time.Hour)) {
		return fmt.Errorf("the certificate ends at %v, not one year after %v", leaf.NotAfter, fixedNow)
	}
	return nil
}

func (w *world) callsWithTheHeader(path, header string) error {
	auth, known := map[string]string{
		"Basic with the other token":   basicHeader(jiraEmail, "OTHER_TOKEN"),
		"Basic with the other account": basicHeader("other@example.test", jiraToken),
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
	if err := json.Unmarshal(w.jira.data, &reply); err != nil {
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
	if w.jira.reply.StatusCode == http.StatusOK || strings.Contains(string(w.jira.data), `"issues"`) {
		return fmt.Errorf("a JSON list body was answered with a page: status %d, body %s", w.jira.reply.StatusCode, w.jira.data)
	}
	return nil
}

func (w *world) commentsStartAtOffset(offset int) error {
	var reply struct {
		Comments []struct {
			ID string `json:"id"`
		} `json:"comments"`
	}
	if err := json.Unmarshal(w.jira.data, &reply); err != nil {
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
	if err := json.Unmarshal(w.jira.data, &reply); err != nil {
		return fmt.Errorf("decode the issue: %w", err)
	}
	if reply.Fields.Summary != summary || reply.Fields.Description != description {
		return fmt.Errorf("the reply holds summary %q and description %q", reply.Fields.Summary, reply.Fields.Description)
	}
	return nil
}

func (w *world) replyHoldsTheText(text string) error {
	if w.jira.reply.StatusCode != http.StatusOK || !strings.Contains(string(w.jira.data), text) {
		return fmt.Errorf("status %d, body %s: the description is not sent as text", w.jira.reply.StatusCode, w.jira.data)
	}
	return nil
}

// callsTheFaultedPath calls the path of the fault, and keeps whatever the client got.
func (w *world) callsTheFaultedPath() {
	w.jira.reply, w.jira.data, w.jira.err = sendJira(w.jira.stub, http.MethodGet, w.jira.path, jiraAuth(), "")
}

func (w *world) gaveUp() error {
	if !errors.Is(w.jira.err, context.DeadlineExceeded) {
		return fmt.Errorf("error = %s, want the client to give up", errorText(w.jira.err))
	}
	if w.jira.reply != nil {
		return fmt.Errorf("a reply arrived for a hung request: status %d", w.jira.reply.StatusCode)
	}
	return nil
}

func (w *world) reportsAClosedConnection() error {
	if w.jira.err == nil || !strings.Contains(w.jira.err.Error(), "closed") {
		return fmt.Errorf("error = %s, want a closed connection", errorText(w.jira.err))
	}
	if w.jira.reply != nil {
		return fmt.Errorf("a reply arrived for a dropped request: status %d", w.jira.reply.StatusCode)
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
		w.jira.cookies = append(w.jira.cookies, w.jira.reply.Header.Get("Set-Cookie"))
	}
	w.jira.stub.SetCookie("")
	if err := w.jiraCall(http.MethodGet, jiraMyself, jiraAuth(), ""); err != nil {
		return err
	}
	w.jira.cookies = append(w.jira.cookies, w.jira.reply.Header.Get("Set-Cookie"))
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

func (w *world) aConfiguredStub() {
	w.newStub()
	w.jira.stub.SetIssues([]jirastub.Issue{jirastub.NewIssue("EXAMPLE-1", "Login", json.RawMessage(`"Steps"`))})
	w.jira.stub.SetFault(jirastub.Fault{Path: jiraMyself, Status: http.StatusTooManyRequests, RetryAfter: "1"})
}

func (w *world) writesAndReadsTheConfiguration() error {
	first, err := json.Marshal(w.jira.stub.Config())
	if err != nil {
		return fmt.Errorf("write the configuration: %w", err)
	}
	var config jirastub.Config
	if decodeErr := json.Unmarshal(first, &config); decodeErr != nil {
		return fmt.Errorf("read the configuration: %w", decodeErr)
	}
	reloaded := jirastub.New("", "")
	reloaded.ApplyConfig(config)
	second, err := json.Marshal(reloaded.Config())
	if err != nil {
		return fmt.Errorf("write the reloaded configuration: %w", err)
	}
	w.jira.written, w.jira.reread = first, second
	return nil
}

func (w *world) sameConfiguration() error {
	if len(w.jira.written) == 0 || string(w.jira.written) != string(w.jira.reread) {
		return fmt.Errorf("the configuration changed:\n%s\n%s", w.jira.written, w.jira.reread)
	}
	return nil
}
