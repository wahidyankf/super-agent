//go:build integration

package integration_test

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
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

const jiraPrefix = "jira stub listening on"

// jiraCommandState is the account the calls of the Jira command use, its record file, and what the calls got.
type jiraCommandState struct {
	record         string
	account, token string
	answered       int
	clean          int
}

// jiraBasicHeader returns the HTTP Basic header of an account and a token.
func jiraBasicHeader(email, token string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))
}

// jiraCallAs sends one GET of path to base with the Basic header of the account, through client, and returns the status.
func jiraCallAs(client *http.Client, base, path, email, token string) (int, error) {
	header := map[string]string{"Authorization": jiraBasicHeader(email, token)}
	reply, err := send(context.Background(), client, http.MethodGet, base+path, header, nil)
	return reply.status, err
}

// jiraCommand builds the Jira stub command, whose calls use the synthetic account.
func (w *world) jiraCommand() error {
	w.jira.command.account, w.jira.command.token = jiraEmail, jiraToken
	return w.build("jirastubcmd")
}

// jiraServingArgs are the flags of a run that has its CA file and the synthetic credentials.
func jiraServingArgs(authority string) []string {
	return []string{"-ca-file", authority, "-email", jiraEmail, "-token", jiraToken}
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
		w.jira.command.record = filepath.Join(w.command.dir, "record.jsonl")
		w.command.args = append(jiraServingArgs(w.command.authority), "-record", w.jira.command.record)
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
	// An account that no flag and no default holds, so an answered call proves that the file supplied it.
	w.jira.command.account, w.jira.command.token = "config@example.test", "config-token"
	data, err := json.Marshal(jirastub.Config{Email: w.jira.command.account, Token: w.jira.command.token})
	if err != nil {
		return fmt.Errorf("marshal the config: %w", err)
	}
	if err := os.WriteFile(config, data, 0o600); err != nil {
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

// jiraStartsAndCalls starts the command, calls path of the announced address with the account through a client that
// trusts the written certificate, and stops the command, so its record file is complete.
func (w *world) jiraStartsAndCalls(path string) error {
	run, err := w.start()
	if err != nil {
		return err
	}
	base, err := announcedURL(run.announce, jiraPrefix)
	if err != nil {
		return err
	}
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return err
	}
	command := &w.jira.command
	if command.answered, err = jiraCallAs(client, base, path, command.account, command.token); err != nil {
		return err
	}
	return w.stopRun()
}

// jiraRunsBothTimes runs the command cleanly, and then with a certificate path in a folder that is missing.
func (w *world) jiraRunsBothTimes() error {
	if _, err := w.start(); err != nil {
		return err
	}
	if err := w.stopRun(); err != nil {
		return err
	}
	w.jira.command.clean = w.command.result.code
	w.command.args = jiraServingArgs(filepath.Join(w.command.dir, "missing", "ca.pem"))
	return w.commandRuns()
}

func (w *world) printsTheDiagnostic(status int) error { return w.failedWith(status, w.command.flag) }

func (w *world) jiraAnswersTheCall(status int) error {
	if w.jira.command.answered != status {
		return fmt.Errorf("the stub answered %d to the account, want %d", w.jira.command.answered, status)
	}
	return w.exited(0)
}

func (w *world) jiraRecordHoldsOneLine() error {
	if err := w.jiraAnswersTheCall(http.StatusOK); err != nil {
		return err
	}
	data, err := os.ReadFile(w.jira.command.record)
	if err != nil {
		return fmt.Errorf("read the record file: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if strings.Count(string(data), "\n") != 1 || len(lines) != 1 {
		return fmt.Errorf("the record = %q, want one line for the request", data)
	}
	if !json.Valid([]byte(lines[0])) || !strings.Contains(lines[0], `"Path":"`+jiraMyself+`"`) {
		return fmt.Errorf("the record line is not the JSON of the request: %q", lines[0])
	}
	if bytes.Contains(data, []byte(jiraToken)) {
		return errors.New("the record file holds the token")
	}
	return nil
}

func (w *world) jiraCleanAndFailed(clean, failed int) error {
	if w.jira.command.clean != clean {
		return fmt.Errorf("the clean run exited %d, want %d", w.jira.command.clean, clean)
	}
	if err := w.failedWith(failed, "write the CA file"); err != nil {
		return err
	}
	return w.failedWith(failed, "no such file")
}
