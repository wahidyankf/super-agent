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
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// commandWait bounds a wait on the listener of a command run in process. processWait bounds the whole life of a stub
// command process, so a hang fails the scenario instead of stalling the suite.
const (
	commandWait = 5 * time.Second
	processWait = 30 * time.Second
)

// result is the outcome of a command that ran to its end.
type result struct {
	code   int
	stdout string
	stderr string
}

// exitCode returns the exit status that the wait on a command reports, and an error when the wait itself failed.
func exitCode(err error) (int, error) {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode(), nil
	}
	if err != nil {
		return 0, fmt.Errorf("wait for the command: %w", err)
	}
	return 0, nil
}

// runCommand runs bin with args and env, and waits for it to end. A nil env inherits the environment of the test.
func runCommand(env []string, bin string, args ...string) (result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), processWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	code, err := exitCode(cmd.Run())
	if failure := errors.Join(err, ctx.Err()); failure != nil {
		return result{}, fmt.Errorf("run %s: %w", bin, failure)
	}
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}, nil
}

// running is a command that is listening: its announcement line is the first line of its standard output.
type running struct {
	cmd      *exec.Cmd
	cancel   context.CancelFunc
	announce string
	stderr   *bytes.Buffer
	ended    bool
}

// launched is what starting a command gave: the listening command, or the result of one that ended without a line.
type launched struct {
	run   *running
	ended result
}

// launch starts bin with args and env, and reads its first line.
func launch(env []string, bin string, args ...string) (launched, error) {
	ctx, cancel := context.WithTimeout(context.Background(), processWait)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return launched{}, fmt.Errorf("pipe the output of %s: %w", bin, err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if startErr := cmd.Start(); startErr != nil {
		cancel()
		return launched{}, fmt.Errorf("start %s: %w", bin, startErr)
	}
	line, readErr := bufio.NewReader(stdout).ReadString('\n')
	if readErr == nil {
		run := &running{cmd: cmd, cancel: cancel, announce: strings.TrimSpace(line), stderr: stderr, ended: false}
		return launched{run: run, ended: result{}}, nil
	}
	defer cancel()
	code, waitErr := exitCode(cmd.Wait())
	if !errors.Is(readErr, io.EOF) || waitErr != nil {
		return launched{}, fmt.Errorf("read the announcement of %s: %w; stderr: %s", bin, errors.Join(readErr, waitErr), stderr.String())
	}
	return launched{run: nil, ended: result{code: code, stdout: line, stderr: stderr.String()}}, nil
}

// stop sends the interrupt that a user sends, waits for the command to return, and gives its exit status and its
// standard error.
func (r *running) stop() (result, error) {
	defer r.cancel()
	if err := r.cmd.Process.Signal(os.Interrupt); err != nil {
		return result{}, fmt.Errorf("interrupt the command: %w", err)
	}
	waitErr := r.cmd.Wait()
	r.ended = true
	code, err := exitCode(waitErr)
	return result{code: code, stdout: r.announce, stderr: r.stderr.String()}, err
}

// release ends a command that a scenario left running.
func (r *running) release() error {
	if r.ended {
		return nil
	}
	if _, err := r.stop(); err != nil {
		return errors.Join(err, r.cmd.Process.Kill(), r.cmd.Wait())
	}
	return nil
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

// commandState is the built stub command that a Given prepared, and what its When got back.
type commandState struct {
	bin, dir string
	// authority is the path of the certificate file that the command writes.
	authority string
	args      []string
	env       []string
	// flag is the unknown flag that the Given passes.
	flag string
	// probe calls the serving stub at base, and returns the status of its answer. Nil calls nothing.
	probe func(base string) (int, error)

	result result
	run    *running
	// certificate is the certificate file as it stood when the announcement arrived.
	certificate []byte
	probed      int
}

// build builds one command package under internal of the testkit module, whose root is two folders up from this
// package, into a directory of the scenario. The scenario's other files go in the same directory.
func (w *world) build(pkg string) error {
	dir := w.t.TempDir()
	bin := filepath.Join(dir, pkg)
	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", bin, "./internal/"+pkg)
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build %s: %w: %s", pkg, err, out)
	}
	w.command.bin, w.command.dir = bin, dir
	w.command.authority = filepath.Join(dir, "ca.pem")
	return nil
}

// start starts the prepared command, and releases it after the scenario.
func (w *world) start() (*running, error) {
	started, err := launch(w.command.env, w.command.bin, w.command.args...)
	if err != nil {
		return nil, err
	}
	if started.run == nil {
		return nil, fmt.Errorf("the command exited %d before it announced its address: %s", started.ended.code, started.ended.stderr)
	}
	w.command.run = started.run
	w.undo = append(w.undo, started.run.release)
	return started.run, nil
}

// stopRun stops the running command, and keeps its exit status and its standard error.
func (w *world) stopRun() error {
	ended, err := w.command.run.stop()
	w.command.result = ended
	return err
}

// registerCommandSteps binds the steps that the three stub commands share.
func (w *world) registerCommandSteps(bind *bddsuite.Binder) {
	bind.When(`^the command runs$`, w.commandRuns)
	bind.When(`^the command starts$`, w.commandStarts)
	bind.Then(`^the command exits with status (\d+) and prints "(.*)" and listens on no port$`, w.refusesWith)
	bind.Then(`^the command exits with status (\d+) and prints an error that starts with "(.*)"$`, w.refusesStartingWith)
	bind.Then(`^the certificate file is written and the command prints "([^"]*)" followed by its URL$`, w.announcesAfterTheCertificate)
	bind.Then(`^the command writes the certificate file and prints "([^"]*)" followed by its loopback URL$`, w.announcesAfterTheCertificate)
}

// commandRuns runs the prepared command to its end.
func (w *world) commandRuns() error {
	ended, err := runCommand(w.command.env, w.command.bin, w.command.args...)
	w.command.result = ended
	return err
}

// commandStarts starts the prepared command and reads its announcement. The certificate is written before the
// announcement, so the step reads the file as soon as it has the line. It then stops the command.
func (w *world) commandStarts() error {
	run, err := w.start()
	if err != nil {
		return err
	}
	if w.command.certificate, err = os.ReadFile(w.command.authority); err != nil {
		return fmt.Errorf("the certificate file is not written by the announcement: %w", err)
	}
	if w.command.probe != nil {
		base := run.announce[strings.LastIndex(run.announce, " ")+1:]
		if w.command.probed, err = w.command.probe(base); err != nil {
			return fmt.Errorf("the trusting client could not reach the announced address: %w", err)
		}
	}
	return w.stopRun()
}

// exited checks the exit status of the command.
func (w *world) exited(status int) error {
	if w.command.result.code != status {
		return fmt.Errorf("status %d and stderr %q, want %d", w.command.result.code, w.command.result.stderr, status)
	}
	return nil
}

// listenedNowhere checks that the command announced no address.
func (w *world) listenedNowhere() error {
	if w.command.result.stdout != "" {
		return fmt.Errorf("the command printed %q, want no announcement", w.command.result.stdout)
	}
	return nil
}

// failedWith checks the exit status of the command and what its diagnostic holds.
func (w *world) failedWith(status int, message string) error {
	if w.command.result.code != status || !strings.Contains(w.command.result.stderr, message) {
		return fmt.Errorf("status %d and stderr %q; want %d with %q", w.command.result.code, w.command.result.stderr, status, message)
	}
	return nil
}

func (w *world) refusesWith(status int, message string) error {
	if err := w.failedWith(status, message); err != nil {
		return err
	}
	return w.listenedNowhere()
}

func (w *world) refusesStartingWith(status int, message string) error {
	if w.command.result.code != status || !strings.HasPrefix(w.command.result.stderr, message) {
		return fmt.Errorf("status %d and stderr %q; want %d with an error that starts with %q",
			w.command.result.code, w.command.result.stderr, status, message)
	}
	return w.listenedNowhere()
}

// announcedURL returns the URL of the announcement of a running command, such as "kiwi stub listening on https://...".
func announcedURL(announce, prefix string) (string, error) {
	base, found := strings.CutPrefix(announce, prefix+" ")
	if !found {
		return "", fmt.Errorf("the announcement %q does not start with %q", announce, prefix)
	}
	return base, nil
}

// announcesAfterTheCertificate checks a run that wrote the PEM certificate, announced a loopback TLS address, answered
// the probe when the scenario has one, and exited cleanly.
func (w *world) announcesAfterTheCertificate(prefix string) error {
	if !strings.HasPrefix(w.command.run.announce, prefix+" https://127.0.0.1:") {
		return fmt.Errorf("the announcement is %q, want a loopback TLS address", w.command.run.announce)
	}
	if !bytes.Contains(w.command.certificate, []byte("BEGIN CERTIFICATE")) {
		return errors.New("the certificate file holds no PEM certificate")
	}
	if w.command.probe != nil && w.command.probed != http.StatusOK {
		return fmt.Errorf("the stub answered %d to the synthetic key, want 200", w.command.probed)
	}
	return w.exited(0)
}
