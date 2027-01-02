package unit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	jiracmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/internal/stubcmd/jira"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

// jcmdRecord is an in-memory record file. Its Close is recorded, so a test sees that the run closed it.
type jcmdRecord struct {
	bytes.Buffer

	closed bool
}

func (r *jcmdRecord) Close() error {
	r.closed = true
	return nil
}

// jcmdHost is the host of one unit run of the Jira command. Its input files are a map, its writes are recorded, its
// TLS server is a fake that keeps the handler and opens no socket, and its clock is fixedClock.
type jcmdHost struct {
	inputs    map[string][]byte
	written   map[string][]byte
	writeErr  error
	createErr error
	record    *jcmdRecord
	serves    int
	handler   http.Handler
	stopped   bool
	notify    func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc)
}

// newJcmdHost returns a host with no input files.
func newJcmdHost() *jcmdHost {
	return &jcmdHost{inputs: map[string][]byte{}, written: map[string][]byte{}}
}

// jcmdStopNow is the signal wait of a run to its end: the context it returns is already done.
func jcmdStopNow(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx, cancel
}

// host returns the command's host of fakes.
func (f *jcmdHost) host() jiracmd.Host {
	notify := f.notify
	if notify == nil {
		notify = jcmdStopNow
	}
	return jiracmd.Host{
		ReadFile: func(name string) ([]byte, error) {
			data, ok := f.inputs[name]
			if !ok {
				return nil, fs.ErrNotExist
			}
			return data, nil
		},
		WriteFile: func(name string, data []byte, _ fs.FileMode) error {
			if f.writeErr != nil {
				return f.writeErr
			}
			f.written[name] = append([]byte(nil), data...)
			return nil
		},
		CreateFile: func(string) (io.WriteCloser, error) {
			if f.createErr != nil {
				return nil, f.createErr
			}
			f.record = &jcmdRecord{}
			return f.record, nil
		},
		Now: fixedClock,
		Serve: func(h http.Handler) (jiracmd.Started, error) {
			f.serves++
			f.handler = h
			return jiracmd.Started{
				URL:  "https://127.0.0.1:9443",
				DER:  []byte("fixture-certificate-der"),
				Stop: func() { f.stopped = true },
			}, nil
		},
		Notify: notify,
	}
}

// jcmdRun runs the Jira command with args and host h, with both streams in memory, and returns its status and streams.
func jcmdRun(args []string, h jiracmd.Host) (int, string, string) {
	var out, errOut bytes.Buffer
	status := jiracmd.Run(args, &out, &errOut, h)
	return status, out.String(), errOut.String()
}

// jcmdStart runs the Jira command in a goroutine. It returns once the command waits for its stop signal, which it does
// after the stub is serving, so the test can call the handler. The returned function sends the stop signal and returns the
// status of the run. A run that ends before it waits gives an error instead.
func jcmdStart(args []string, host *jcmdHost) (func() int, error) {
	waiting := make(chan context.CancelFunc, 1)
	host.notify = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		waiting <- cancel
		return ctx, cancel
	}
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	done := make(chan int, 1)
	go func() {
		done <- jiracmd.Run(args, out, errOut, host.host())
	}()
	select {
	case cancel := <-waiting:
		return func() int {
			cancel()
			return <-done
		}, nil
	case status := <-done:
		return nil, fmt.Errorf("the command returned %d before it waited for its stop signal: %s", status, errOut.String())
	}
}

// jcmdCall sends one request to the handler in process, with the Authorization header auth when it is set.
func jcmdCall(handler http.Handler, method, path, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, "https://jira.example.test"+path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// jcmdCAArgs are the flags of a run that has its credentials and its CA file.
func jcmdCAArgs() []string {
	return []string{"-ca-file", "ca.pem", "-email", jiraEmail, "-token", jiraToken}
}

// jiraCommandState is the fake host of the Jira command, the account its calls use, and what the calls got.
type jiraCommandState struct {
	host           *jcmdHost
	failedHost     *jcmdHost
	account, token string
	answered       int
	cleanStatus    int
	cleanErrors    string
}

// jiraCommand prepares the Jira command with a fresh fake host and the arguments.
func (w *world) jiraCommand(args ...string) {
	host := newJcmdHost()
	w.jira.command = jiraCommandState{
		host: host, failedHost: nil, account: jiraEmail, token: jiraToken, answered: 0, cleanStatus: 0, cleanErrors: "",
	}
	w.command.args = args
	w.command.run = func(args []string, stdout, stderr io.Writer) int {
		return jiracmd.Run(args, stdout, stderr, host.host())
	}
	w.command.ports = func() int { return host.serves }
	w.command.written = host.written
}

// registerJiraCommandSteps binds the steps of the Jira stub command.
func (w *world) registerJiraCommandSteps(bind *bddsuite.Binder) {
	w.registerJiraCommandGivens(bind)
	bind.When(`^the command starts and the client calls the path "([^"]*)" with the account and the token$`, w.jiraStartsAndCalls)
	bind.When(`^the client calls the path "([^"]*)" with the account and the token$`, w.jiraStartsAndCalls)
	bind.When(`^the command runs both times$`, w.jiraRunsBothTimes)
	bind.Then(`^the command exits with status (\d+) and prints the diagnostic on the error output$`, w.printsTheDiagnostic)
	bind.Then(`^the stub answers the call with the status (\d+)$`, w.jiraAnswersTheCall)
	bind.Then(`^the record file holds one JSON line for the request and the line does not hold the token$`, w.jiraRecordHoldsOneLine)
	bind.Then(`^the clean run exits with status (\d+) and the failed run prints its error and exits with status (\d+)$`, w.jiraCleanAndFailed)
}

func (w *world) registerJiraCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub command with the account and the token but no -ca-file flag$`, func() {
		w.jiraCommand("-email", jiraEmail, "-token", jiraToken)
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and no account, token, or config file$`, func() {
		w.jiraCommand("-ca-file", "ca.pem")
	})
	bind.Given(`^the Jira stub command with the flag "([^"]*)"$`, func(flag string) {
		w.jiraCommand(flag)
		w.command.flag = flag
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and a config file that holds the account and the token$`, w.jiraConfigAccount)
	bind.Given(`^the Jira stub command with a config file that "([^"]*)"$`, w.jiraBadConfig)
	bind.Given(`^the Jira stub command with the -record flag and the account and the token$`, func() {
		w.jiraCommand(append(jcmdCAArgs(), "-record", "requests.jsonl")...)
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and the account and the token$`, func() {
		w.jiraCommand(jcmdCAArgs()...)
	})
	bind.Given(`^the Jira stub command with a clean run and then with a certificate file that cannot be written$`, func() {
		w.jiraCommand(jcmdCAArgs()...)
		w.jira.command.failedHost = newJcmdHost()
		w.jira.command.failedHost.writeErr = errors.New("CA directory is read-only")
	})
}

func (w *world) jiraConfigAccount() error {
	w.jiraCommand("-ca-file", "ca.pem", "-config", "stub.json")
	w.jira.command.account, w.jira.command.token = "config@example.test", "config-token"
	data, err := json.Marshal(jirastub.Config{Email: w.jira.command.account, Token: w.jira.command.token})
	if err != nil {
		return fmt.Errorf("marshal the config: %w", err)
	}
	w.jira.command.host.inputs["stub.json"] = data
	return nil
}

func (w *world) jiraBadConfig(problem string) error {
	w.jiraCommand("-ca-file", "ca.pem", "-config", "stub.json")
	switch problem {
	case "cannot be read":
	case "is not valid JSON":
		w.jira.command.host.inputs["stub.json"] = []byte("{not json")
	default:
		return fmt.Errorf("no config file problem is called %q", problem)
	}
	return nil
}

// jiraStartsAndCalls starts the command, calls path with the account, and stops the command.
func (w *world) jiraStartsAndCalls(path string) error {
	command := &w.jira.command
	stop, err := jcmdStart(w.command.args, command.host)
	if err != nil {
		return err
	}
	command.answered = jcmdCall(command.host.handler, http.MethodGet, path, basicHeader(command.account, command.token)).Code
	w.command.status = stop()
	return nil
}

func (w *world) jiraRunsBothTimes() {
	w.commandRuns()
	w.jira.command.cleanStatus, w.jira.command.cleanErrors = w.command.status, w.command.stderr
	failed := w.jira.command.failedHost
	w.command.status, w.command.stdout, w.command.stderr = jcmdRun(jcmdCAArgs(), failed.host())
}

func (w *world) printsTheDiagnostic(status int) error {
	want := "flag provided but not defined: " + w.command.flag
	if w.command.status != status || !strings.Contains(w.command.stderr, want) {
		return fmt.Errorf("status %d and stderr %q, want %d with the diagnostic", w.command.status, w.command.stderr, status)
	}
	if w.command.stdout != "" {
		return fmt.Errorf("the diagnostic reached the standard output: %q", w.command.stdout)
	}
	return nil
}

func (w *world) jiraAnswersTheCall(status int) error {
	if w.jira.command.answered != status {
		return fmt.Errorf("the stub answered %d to the account, want %d", w.jira.command.answered, status)
	}
	if w.command.status != 0 {
		return fmt.Errorf("status %d after the stop signal, want 0", w.command.status)
	}
	return nil
}

func (w *world) jiraRecordHoldsOneLine() error {
	host := w.jira.command.host
	if w.command.status != 0 {
		return fmt.Errorf("status %d after the stop signal, want 0", w.command.status)
	}
	if host.record == nil || !host.record.closed {
		return errors.New("the record file is missing or was left open")
	}
	line := host.record.String()
	if strings.Count(line, "\n") != 1 {
		return fmt.Errorf("the record holds %d lines, want one: %q", strings.Count(line, "\n"), line)
	}
	var got jirastub.Request
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		return fmt.Errorf("the record line is not a request: %w", err)
	}
	if got.Method != http.MethodGet || got.Path != "/rest/api/3/myself" || !got.AuthOK {
		return fmt.Errorf("recorded %+v, want an authenticated GET of myself", got)
	}
	if strings.Contains(line, jiraToken) {
		return errors.New("the record holds the token")
	}
	return nil
}

func (w *world) jiraCleanAndFailed(clean, failed int) error {
	if w.jira.command.cleanStatus != clean {
		return fmt.Errorf("clean run status %d, stderr %q; want %d", w.jira.command.cleanStatus, w.jira.command.cleanErrors, clean)
	}
	if w.command.status != failed || !strings.Contains(w.command.stderr, "write the CA file: CA directory is read-only") {
		return fmt.Errorf("failed run status %d and stderr %q, want %d with the write error", w.command.status, w.command.stderr, failed)
	}
	if !w.jira.command.failedHost.stopped {
		return errors.New("the failed run left the stub running")
	}
	return nil
}
