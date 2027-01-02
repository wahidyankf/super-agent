//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

const jiraPrefix = "jira stub listening on"

// jiraState is the record file of the Jira stub command, and what the calls got.
type jiraState struct {
	record   string
	answered int
	clean    int
}

// jiraMyself makes one GET of path of the Jira stub command, with the Basic header of the account.
func jiraMyself(client *http.Client, base, path string) (int, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+path, nil)
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(jiraEmail+":"+jiraToken)))
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("call the stub: %w", err)
	}
	_, err = readReply(resp)
	return resp.StatusCode, err
}

// jiraCommand builds the Jira stub command.
func (w *world) jiraCommand() error { return w.build("jirastubcmd") }

// jiraServingArgs are the flags of a run that has its CA file and the synthetic credentials.
func jiraServingArgs(authority string) []string {
	return []string{"-ca-file", authority, "-email", jiraEmail, "-token", jiraToken}
}

// registerJiraCommandSteps binds the steps of the Jira stub command.
func (w *world) registerJiraCommandSteps(bind *bddsuite.Binder) {
	w.registerJiraCommandGivens(bind)
	bind.When(`^the command starts and the client calls the path "([^"]*)" with the account and the token$`, w.jiraStartsAndCalls)
	bind.When(`^the client calls the path "([^"]*)" with the account and the token$`, w.jiraCallsAndStops)
	bind.When(`^the command runs both times$`, w.jiraRunsBothTimes)
	bind.Then(`^the command exits with status (\d+) and prints the diagnostic on the error output$`, w.printsTheDiagnostic)
	bind.Then(`^the stub answers the call with the status (\d+)$`, w.jiraAnswersTheCall)
	bind.Then(`^the record file holds one JSON line for the request and the line does not hold the token$`, w.jiraRecordHoldsOneLine)
	bind.Then(`^the clean run exits with status (\d+) and the failed run prints its error and exits with status (\d+)$`, w.jiraCleanAndFailed)
}

func (w *world) registerJiraCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Jira stub command with the account and the token but no -ca-file flag$`, func() error {
		err := w.jiraCommand()
		w.command.args = []string{"-email", jiraEmail, "-token", jiraToken}
		return err
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and no account, token, or config file$`, func() error {
		err := w.jiraCommand()
		w.command.args = []string{"-ca-file", w.command.authority}
		return err
	})
	bind.Given(`^the Jira stub command with the flag "([^"]*)"$`, func(flag string) error {
		w.command.args, w.command.flag = []string{flag}, flag
		return w.jiraCommand()
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and a config file that holds the account and the token$`, w.jiraConfigAccount)
	bind.Given(`^the Jira stub command with a config file that "([^"]*)"$`, w.jiraBadConfig)
	bind.Given(`^the Jira stub command with the -record flag and the account and the token$`, func() error {
		err := w.jiraCommand()
		w.jira.record = filepath.Join(w.command.dir, "record.jsonl")
		w.command.args = append(jiraServingArgs(w.command.authority), "-record", w.jira.record)
		return err
	})
	bind.Given(`^the Jira stub command with the -ca-file flag and the account and the token$`, w.jiraServing)
	bind.Given(`^the Jira stub command with a clean run and then with a certificate file that cannot be written$`, w.jiraServing)
}

// jiraServing prepares a run of the Jira stub command that serves.
func (w *world) jiraServing() error {
	err := w.jiraCommand()
	w.command.args = jiraServingArgs(w.command.authority)
	return err
}

func (w *world) jiraConfigAccount() error {
	if err := w.jiraCommand(); err != nil {
		return err
	}
	config := filepath.Join(w.command.dir, "config.json")
	if err := os.WriteFile(config, []byte(`{"Email": "`+jiraEmail+`", "Token": "`+jiraToken+`"}`), 0o600); err != nil {
		return fmt.Errorf("write the config file: %w", err)
	}
	w.command.args = []string{"-ca-file", w.command.authority, "-config", config}
	return nil
}

func (w *world) jiraBadConfig(problem string) error {
	if err := w.jiraCommand(); err != nil {
		return err
	}
	config := filepath.Join(w.command.dir, "config.json")
	switch problem {
	case "cannot be read":
	case "is not valid JSON":
		if err := os.WriteFile(config, []byte("{not json"), 0o600); err != nil {
			return fmt.Errorf("write the config file: %w", err)
		}
	default:
		return fmt.Errorf("no config file problem is called %q", problem)
	}
	w.command.args = []string{"-ca-file", w.command.authority, "-config", config}
	return nil
}

// jiraStartsAndCalls starts the command and calls path of the announced address. The command stays running until the
// scenario ends.
func (w *world) jiraStartsAndCalls(path string) error {
	run, err := w.start()
	if err != nil {
		return err
	}
	base, err := announcedURL(run.announce, jiraPrefix)
	if err != nil {
		return err
	}
	client, err := tlsClient(w.command.authority)
	if err != nil {
		return err
	}
	w.jira.answered, err = jiraMyself(client, base, path)
	return err
}

// jiraCallsAndStops calls the command and then stops it, so its record file is complete.
func (w *world) jiraCallsAndStops(path string) error {
	if err := w.jiraStartsAndCalls(path); err != nil {
		return err
	}
	code, err := w.command.run.stop()
	w.command.result.code = code
	return err
}

// jiraRunsBothTimes runs the command cleanly, and then with a certificate path in a folder that is missing.
func (w *world) jiraRunsBothTimes() error {
	clean, err := w.start()
	if err != nil {
		return err
	}
	if w.jira.clean, err = clean.stop(); err != nil {
		return err
	}
	w.command.args = jiraServingArgs(filepath.Join(w.command.dir, "missing", "ca.pem"))
	return w.commandRuns()
}

func (w *world) printsTheDiagnostic(status int) error { return w.failedWith(status, w.command.flag) }

func (w *world) jiraAnswersTheCall(status int) error {
	if w.jira.answered != status {
		return fmt.Errorf("the stub answered %d, want %d", w.jira.answered, status)
	}
	return nil
}

func (w *world) jiraRecordHoldsOneLine() error {
	if err := w.jiraAnswersTheCall(http.StatusOK); err != nil {
		return err
	}
	if err := w.exited(0); err != nil {
		return err
	}
	data, err := os.ReadFile(w.jira.record)
	if err != nil {
		return fmt.Errorf("read the record file: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		return fmt.Errorf("the record holds %d lines, want one for the request", len(lines))
	}
	if !json.Valid([]byte(lines[0])) {
		return fmt.Errorf("the record line is not JSON: %q", lines[0])
	}
	if bytes.Contains(data, []byte(jiraToken)) {
		return errors.New("the record file holds the token")
	}
	return nil
}

func (w *world) jiraCleanAndFailed(clean, failed int) error {
	if w.jira.clean != clean {
		return fmt.Errorf("the clean run exited %d, want %d", w.jira.clean, clean)
	}
	return w.failedWith(failed, "no such file")
}
