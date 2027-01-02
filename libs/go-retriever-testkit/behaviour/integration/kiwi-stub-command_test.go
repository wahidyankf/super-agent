//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
	kiwicmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/stubcmd/kiwi"
)

// kiwiCommandHost returns the real host of the Kiwi command, with the key variable set to the synthetic key and the signal
// wait the test passes. Its files, clock, loopback socket, and entropy are real.
func kiwiCommandHost(notify commandNotify) kiwicmd.Host {
	host := kiwicmd.Real()
	host.Getenv = func(name string) string {
		if name == "KIWISTUB_API_KEY" {
			return kiwiKey
		}
		return ""
	}
	host.Notify = notify
	return host
}

// watchedListener is a real listener that reports when it is closed, so a test waits for the stub to release its port.
type watchedListener struct {
	net.Listener

	once   sync.Once
	closed chan struct{}
}

func (l *watchedListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

// kiwiCommandState is the listener of a run whose certificate cannot be written.
type kiwiCommandState struct {
	watch *watchedListener
}

// kiwiCommand prepares the Kiwi command with the certificate path and the host.
func (w *world) kiwiCommand(authority string, host func(commandNotify) kiwicmd.Host) {
	w.command.authority = authority
	w.command.body = func(stdout, stderr io.Writer, notify commandNotify) int {
		return kiwicmd.Run([]string{"-ca-file", authority}, stdout, stderr, host(notify))
	}
}

// probeKiwi posts one filter call with the synthetic key to the serving stub, through a client that trusts only the
// certificate that the command wrote.
func (w *world) probeKiwi(base string) (int, error) {
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+kiwistub.Endpoint,
		strings.NewReader(`{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":1}`))
	if err != nil {
		return 0, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+kiwiKey)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, drain(resp)
}

// registerKiwiCommandSteps binds the steps of the Kiwi stub command.
func (w *world) registerKiwiCommandSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set$`, func() {
		w.kiwiCommand(filepath.Join(w.t.TempDir(), "ca.pem"), kiwiCommandHost)
		w.command.probe = w.probeKiwi
	})
	bind.Given(`^the Kiwi stub command whose certificate file cannot be written$`, w.kiwiCannotWrite)
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set that runs until its stop signal$`, func() {
		w.kiwiCommand(filepath.Join(w.t.TempDir(), "ca.pem"), kiwiCommandHost)
	})
	bind.When(`^the command runs and the stop signal arrives$`, w.kiwiRunsUntilStopped)
	bind.Then(`^the stub is stopped, the command exits with status (\d+), and the failure is printed on standard error$`, w.stopsAndPrintsTheFailure)
	bind.Then(`^the command exits with status (\d+)$`, w.exitsCleanly)
}

// kiwiCannotWrite prepares the command with a certificate path in a folder that is missing, and a watched listener.
func (w *world) kiwiCannotWrite() {
	watch := &watchedListener{closed: make(chan struct{})}
	w.kiwi.command.watch = watch
	w.kiwiCommand(filepath.Join(w.t.TempDir(), "missing", "ca.pem"), func(notify commandNotify) kiwicmd.Host {
		host := kiwiCommandHost(notify)
		host.Listen = func(network, address string) (net.Listener, error) {
			l, err := (&net.ListenConfig{}).Listen(context.Background(), network, address)
			if err != nil {
				return nil, err
			}
			watch.Listener = l
			return watch, nil
		}
		return host
	})
}

// kiwiRunsUntilStopped starts the command, reads its announcement, and sends its stop signal.
func (w *world) kiwiRunsUntilStopped() error {
	run, err := w.startRun()
	if err != nil {
		return err
	}
	if w.command.announced, err = run.readLine(); err != nil {
		return err
	}
	w.command.status, err = run.finish()
	return err
}

func (w *world) stopsAndPrintsTheFailure(status int) error {
	if w.command.status != status || !strings.Contains(w.command.stderr, "no such file") {
		return fmt.Errorf("status %d and stderr %q, want %d with the write error", w.command.status, w.command.stderr, status)
	}
	if w.command.stdout != "" {
		return fmt.Errorf("the command announced %q before the failure", w.command.stdout)
	}
	watch := w.kiwi.command.watch
	select {
	case <-watch.closed:
	case <-time.After(commandWait):
		return fmt.Errorf("the listener was not released within %v", commandWait)
	}
	if conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", watch.Addr().String()); err == nil {
		_ = conn.Close() //nolint:errcheck // the step fails on the next line either way
		return errors.New("the port still accepts connections after the failed run")
	}
	return nil
}

func (w *world) exitsCleanly(status int) error {
	if !strings.HasPrefix(w.command.announced, "kiwi stub listening on https://127.0.0.1:") {
		return fmt.Errorf("the announcement = %q", w.command.announced)
	}
	return w.exited(status)
}
