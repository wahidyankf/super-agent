//go:build integration

package integration_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// commandWait bounds every wait on a command run, so a hang fails the scenario instead of stalling the suite.
const commandWait = 5 * time.Second

// commandNotify is the signal wait that a command takes. A step passes its own, so the run ends when the step says so.
type commandNotify = func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc)

// commandBody runs one stub command with the standard output, the standard error, and the signal wait of its host.
type commandBody = func(stdout, stderr io.Writer, notify commandNotify) int

// stopAtOnceNotify is a signal wait that is already done, so a run returns once it has started the stub and printed.
func stopAtOnceNotify(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx, cancel
}

// commandRun is one run of a stub command in its own goroutine. Its standard output is read through a pipe, and its
// standard error is kept in memory. A step ends the run with its stop signal.
type commandRun struct {
	pipe     *io.PipeReader
	stdout   *bufio.Reader
	stderr   *bytes.Buffer
	stop     context.CancelFunc
	done     chan int
	finished bool
}

// startCommandRun runs body in a goroutine. It returns once body has taken its signal wait, which it does after the stub
// has started.
func startCommandRun(body commandBody) (*commandRun, error) {
	pr, pipeWriter := io.Pipe()
	run := &commandRun{pipe: pr, stdout: bufio.NewReader(pr), stderr: &bytes.Buffer{}, stop: nil, done: make(chan int, 1), finished: false}
	waiting := make(chan struct{})
	notify := func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		run.stop = cancel
		close(waiting)
		return ctx, cancel
	}
	go func() {
		code := body(pipeWriter, run.stderr, notify)
		_ = pipeWriter.Close() //nolint:errcheck // the Close of a pipe writer always returns nil
		run.done <- code
	}()
	select {
	case <-waiting:
		return run, nil
	case code := <-run.done:
		return nil, fmt.Errorf("the command returned %d before it waited for its stop signal: %s", code, run.stderr.String())
	case <-time.After(commandWait):
		return nil, fmt.Errorf("the command did not start within %v", commandWait)
	}
}

// readLine returns the first line the command printed, or an error if none arrives in time.
func (r *commandRun) readLine() (string, error) {
	type read struct {
		line string
		err  error
	}
	got := make(chan read, 1)
	go func() {
		line, err := r.stdout.ReadString('\n')
		got <- read{line, err}
	}()
	select {
	case res := <-got:
		if res.err != nil {
			return "", fmt.Errorf("read the command's first line: %w", res.err)
		}
		return strings.TrimSuffix(res.line, "\n"), nil
	case <-time.After(commandWait):
		return "", fmt.Errorf("the command printed no line within %v", commandWait)
	}
}

// finish ends the run with its stop signal, and returns its status. What the run still prints is drained first, so the
// run can reach its wait.
func (r *commandRun) finish() (int, error) {
	r.finished = true
	go func() { _, _ = io.Copy(io.Discard, r.pipe) }() //nolint:errcheck // it only drains the pipe so run can reach its wait
	r.stop()
	select {
	case code := <-r.done:
		return code, nil
	case <-time.After(commandWait):
		return -1, fmt.Errorf("the command did not return within %v after its stop signal", commandWait)
	}
}

// release ends a run that a failed step left running.
func (r *commandRun) release() error {
	if r.finished {
		return nil
	}
	_, err := r.finish()
	return err
}

// commandState is the stub command that a Given prepared, and what its When got back.
type commandState struct {
	body commandBody
	// authority is the path of the certificate file that the command writes.
	authority string
	// probe calls the serving stub at base, and returns the status of its answer. Nil calls nothing.
	probe func(base string) (int, error)

	status         int
	stdout, stderr string
	announced      string
	certificate    []byte
	probed         int
}

// startRun runs the prepared command in the background, and releases it after the scenario.
func (w *world) startRun() (*commandRun, error) {
	run, err := startCommandRun(w.command.body)
	if err != nil {
		return nil, err
	}
	w.undo = append(w.undo, run.release)
	return run, nil
}

// registerCommandSteps binds the steps that the three stub commands share.
func (w *world) registerCommandSteps(bind *bddsuite.Binder) {
	bind.When(`^the command runs$`, w.commandRuns)
	bind.When(`^the command starts$`, w.commandStarts)
	bind.Then(`^the command exits with status (\d+) and prints an error that starts with "(.*)"$`, w.refusesStartingWith)
	bind.Then(`^the certificate file is written and the command prints "([^"]*)" followed by its URL$`, w.announcesAfterTheCertificate)
	bind.Then(`^the command writes the certificate file and prints "([^"]*)" followed by its loopback URL$`, w.announcesAfterTheCertificate)
}

// commandRuns runs the prepared command to its end. A command that starts a stub returns at once.
func (w *world) commandRuns() {
	var out, errOut bytes.Buffer
	w.command.status = w.command.body(&out, &errOut, stopAtOnceNotify)
	w.command.stdout, w.command.stderr = out.String(), errOut.String()
}

// commandStarts starts the prepared command and reads its announcement. The certificate is written before the
// announcement, so the step reads the file as soon as it has the line. It then stops the command.
func (w *world) commandStarts() error {
	run, err := w.startRun()
	if err != nil {
		return err
	}
	line, err := run.readLine()
	if err != nil {
		return err
	}
	w.command.announced = line
	if w.command.certificate, err = os.ReadFile(w.command.authority); err != nil {
		return fmt.Errorf("the certificate file is not written by the announcement: %w", err)
	}
	if w.command.probe != nil {
		base := line[strings.LastIndex(line, " ")+1:]
		if w.command.probed, err = w.command.probe(base); err != nil {
			return fmt.Errorf("the trusting client could not reach the announced address: %w", err)
		}
	}
	w.command.status, err = run.finish()
	return err
}

// exited checks the exit status of the command.
func (w *world) exited(status int) error {
	if w.command.status != status {
		return fmt.Errorf("status %d and stderr %q, want %d", w.command.status, w.command.stderr, status)
	}
	return nil
}

func (w *world) refusesStartingWith(status int, message string) error {
	if w.command.status != status || !strings.HasPrefix(w.command.stderr, message) {
		return fmt.Errorf("status %d and stderr %q, want %d with an error that starts with %q",
			w.command.status, w.command.stderr, status, message)
	}
	if w.command.stdout != "" {
		return fmt.Errorf("the command announced %q before refusing its input", w.command.stdout)
	}
	return nil
}

// announcesAfterTheCertificate checks a run that wrote the PEM certificate, announced a loopback TLS address, answered
// the probe when the scenario has one, and exited cleanly.
func (w *world) announcesAfterTheCertificate(prefix string) error {
	if !strings.HasPrefix(w.command.announced, prefix+" https://127.0.0.1:") {
		return fmt.Errorf("the announcement is %q, want a loopback TLS address", w.command.announced)
	}
	if !bytes.Contains(w.command.certificate, []byte("BEGIN CERTIFICATE")) {
		return errors.New("the certificate file holds no PEM certificate")
	}
	if w.command.probe != nil && w.command.probed != http.StatusOK {
		return fmt.Errorf("the stub answered %d to the synthetic key, want 200", w.command.probed)
	}
	return w.exited(0)
}

// commandCAClient returns an HTTP client that trusts only the PEM certificate in caPath, and opens no reused connection,
// so a request after the stub stops cannot reach it.
func commandCAClient(caPath string) (*http.Client, error) {
	data, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read the CA file: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, errors.New("the CA file holds no PEM certificate")
	}
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		DisableKeepAlives: true,
	}}, nil
}
