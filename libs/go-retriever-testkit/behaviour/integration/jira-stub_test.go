//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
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
	jiraLoopback = "127.0.0.1"
)

// jiraState is the Jira command and the Jira stub of one scenario, and what their calls got.
type jiraState struct {
	command jiraCommandState

	stub   *jirastub.Stub
	server *httptest.Server
	path   string
	status int
	err    error
}

// jiraGet makes one GET of path against the started TLS server of srv, under ctx, with the Basic header of the account.
// It returns the status of the reply, whose body it drains.
func jiraGet(ctx context.Context, srv *httptest.Server, path string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(jiraEmail+":"+jiraToken)))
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
	w.jira.stub = jirastub.New(jiraEmail, jiraToken)
	w.jira.stub.SetFault(fault)
	w.jira.path = fault.Path
	return w.serveJira()
}

// registerJiraSteps binds the steps of the Jira Cloud stub that cross a boundary of the machine.
func (w *world) registerJiraSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub with the catalog hosts$`, func() { w.jira.stub = jirastub.New(jiraEmail, jiraToken) })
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
	w.jira.status, w.jira.err = jiraGet(ctx, w.jira.server, w.jira.path)
}

func (w *world) callsTheFaultedPath() {
	w.jira.status, w.jira.err = jiraGet(context.Background(), w.jira.server, w.jira.path)
}

func (w *world) gaveUp() error {
	if w.jira.err == nil {
		return fmt.Errorf("the client got a reply with status %d from a hang fault", w.jira.status)
	}
	if !errors.Is(w.jira.err, context.DeadlineExceeded) {
		return fmt.Errorf("the client gave up with %w, want its timeout", w.jira.err)
	}
	return nil
}

func (w *world) reportsAClosedConnection() error {
	if w.jira.err == nil {
		return fmt.Errorf("the client got a reply with status %d from a drop fault", w.jira.status)
	}
	message := strings.ToLower(w.jira.err.Error())
	if !strings.Contains(message, "eof") && !strings.Contains(message, "reset") && !strings.Contains(message, "closed") {
		return fmt.Errorf("the client error %w does not report a closed connection", w.jira.err)
	}
	return nil
}
