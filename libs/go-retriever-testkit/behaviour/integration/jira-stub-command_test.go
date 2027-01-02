//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
	jiracmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/stubcmd/jira"
)

// jiraCommandHost returns the real host of the Jira command with the signal wait a step passes. Its files, clock, TLS
// server, and record file are real.
func jiraCommandHost(notify commandNotify) jiracmd.Host {
	h := jiracmd.Real()
	h.Notify = notify
	return h
}

// jiraBasicHeader returns the HTTP Basic header of an account and a token.
func jiraBasicHeader(email, token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))
}

// jiraCallAs sends one GET of path to base with the Basic header of the account, through client, and returns the status.
func jiraCallAs(client *http.Client, base, path, email, token string) (int, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+path, nil)
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Authorization", jiraBasicHeader(email, token))
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("GET %s: %w", path, err)
	}
	return resp.StatusCode, drain(resp)
}

// jiraCommandState is the account the calls of the Jira command use, its files, and what the calls got.
type jiraCommandState struct {
	dir, record    string
	account, token string
	answered       int
	cleanStatus    int
}

// jiraArgs are the flags of a run that has its CA file and the synthetic credentials.
func jiraArgs(authority string) []string {
	return []string{"-ca-file", authority, "-email", jiraEmail, "-token", jiraToken}
}

// jiraDirectory gives the scenario its own directory for the files of the Jira command.
func (w *world) jiraDirectory() {
	dir := w.t.TempDir()
	w.jira.command = jiraCommandState{
		dir: dir, record: filepath.Join(dir, "requests.jsonl"), account: jiraEmail, token: jiraToken, answered: 0, cleanStatus: 0,
	}
	w.command.authority = filepath.Join(dir, "ca.pem")
}

// jiraCommand prepares the Jira command with the arguments.
func (w *world) jiraCommand(args ...string) {
	w.command.body = func(stdout, stderr io.Writer, notify commandNotify) int {
		return jiracmd.Run(args, stdout, stderr, jiraCommandHost(notify))
	}
}

// registerJiraCommandSteps binds the steps of the Jira stub command.
func (w *world) registerJiraCommandSteps(bind *bddsuite.Binder) {
	w.registerJiraCommandGivens(bind)
	bind.When(`^the command starts and the client calls the path "([^"]*)" with the account and the token$`, w.jiraStartsAndCalls)
	bind.When(`^the client calls the path "([^"]*)" with the account and the token$`, w.jiraStartsAndCalls)
	bind.When(`^the command runs both times$`, w.jiraRunsBothTimes)
	bind.Then(`^the stub answers the call with the status (\d+)$`, w.jiraAnswersTheCall)
	bind.Then(`^the record file holds one JSON line for the request and the line does not hold the token$`, w.jiraRecordHoldsOneLine)
	bind.Then(`^the clean run exits with status (\d+) and the failed run prints its error and exits with status (\d+)$`, w.jiraCleanAndFailed)
}

func (w *world) registerJiraCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub command with the -ca-file flag and a config file that holds the account and the token$`, w.jiraConfigAccount)
	bind.Given(`^the Jira stub command with a config file that "([^"]*)"$`, w.jiraBadConfig)
	bind.Given(`^the Jira stub command with the -record flag and the account and the token$`, func() {
		w.jiraDirectory()
		w.jiraCommand(append(jiraArgs(w.command.authority), "-record", w.jira.command.record)...)
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and the account and the token$`, func() {
		w.jiraDirectory()
		w.jiraCommand(jiraArgs(w.command.authority)...)
	})
	bind.Given(`^the Jira stub command with a clean run and then with a certificate file that cannot be written$`, func() {
		w.jiraDirectory()
		w.jiraCommand(jiraArgs(w.command.authority)...)
	})
}

func (w *world) jiraConfigAccount() error {
	w.jiraDirectory()
	config := filepath.Join(w.jira.command.dir, "stub.json")
	w.jira.command.account, w.jira.command.token = "config@example.test", "config-token"
	data, err := json.Marshal(jirastub.Config{Email: w.jira.command.account, Token: w.jira.command.token})
	if err != nil {
		return fmt.Errorf("marshal the config: %w", err)
	}
	if err := os.WriteFile(config, data, 0o600); err != nil {
		return fmt.Errorf("write the config file: %w", err)
	}
	w.jiraCommand("-ca-file", w.command.authority, "-config", config)
	return nil
}

func (w *world) jiraBadConfig(problem string) error {
	w.jiraDirectory()
	config := filepath.Join(w.jira.command.dir, "stub.json")
	switch problem {
	case "cannot be read":
	case "is not valid JSON":
		if err := os.WriteFile(config, []byte("{not json"), 0o600); err != nil {
			return fmt.Errorf("write the config file: %w", err)
		}
	default:
		return fmt.Errorf("no config file problem is called %q", problem)
	}
	w.jiraCommand("-ca-file", w.command.authority, "-config", config)
	return nil
}

// jiraStartsAndCalls starts the command, calls path of the announced address with the account through a client that
// trusts the written certificate, and stops the command.
func (w *world) jiraStartsAndCalls(path string) error {
	run, err := w.startRun()
	if err != nil {
		return err
	}
	line, err := run.readLine()
	if err != nil {
		return err
	}
	base, found := strings.CutPrefix(line, "jira stub listening on ")
	if !found {
		return fmt.Errorf("the announcement lacks its prefix: %q", line)
	}
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return err
	}
	command := &w.jira.command
	if command.answered, err = jiraCallAs(client, base, path, command.account, command.token); err != nil {
		return err
	}
	w.command.status, err = run.finish()
	return err
}

// jiraRunsBothTimes runs the command cleanly, and then with a certificate path in a folder that is missing.
func (w *world) jiraRunsBothTimes() error {
	clean, err := w.startRun()
	if err != nil {
		return err
	}
	if _, err = clean.readLine(); err != nil {
		return err
	}
	if w.jira.command.cleanStatus, err = clean.finish(); err != nil {
		return err
	}
	w.jiraCommand(jiraArgs(filepath.Join(w.jira.command.dir, "missing", "ca.pem"))...)
	w.commandRuns()
	return nil
}

func (w *world) jiraAnswersTheCall(status int) error {
	if w.jira.command.answered != status {
		return fmt.Errorf("the stub answered %d to the account, want %d", w.jira.command.answered, status)
	}
	return w.exited(0)
}

func (w *world) jiraRecordHoldsOneLine() error {
	if w.jira.command.answered != http.StatusOK {
		return fmt.Errorf("the stub answered %d to the synthetic account, want 200", w.jira.command.answered)
	}
	if err := w.exited(0); err != nil {
		return err
	}
	data, err := os.ReadFile(w.jira.command.record)
	if err != nil {
		return fmt.Errorf("read the record file: %w", err)
	}
	if strings.Count(string(data), "\n") != 1 || !strings.Contains(string(data), `"Path":"`+jiraMyself+`"`) {
		return fmt.Errorf("the record = %q, want one line for the request", data)
	}
	if strings.Contains(string(data), jiraToken) {
		return errors.New("the record file holds the token")
	}
	return nil
}

func (w *world) jiraCleanAndFailed(clean, failed int) error {
	if w.jira.command.cleanStatus != clean {
		return fmt.Errorf("clean run status %d, want %d", w.jira.command.cleanStatus, clean)
	}
	if w.command.status != failed || !strings.Contains(w.command.stderr, "write the CA file") {
		return fmt.Errorf("failed run status %d and stderr %q, want %d with the write error", w.command.status, w.command.stderr, failed)
	}
	return nil
}
