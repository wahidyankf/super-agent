//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	kiwicmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/internal/stubcmd/kiwi"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

const (
	kiwiPrefix = "kiwi stub listening on"
	keyEnv     = "KIWISTUB_API_KEY"
)

// environment returns the environment of the test with the stub key set to key, or unset when key is empty.
func environment(key string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, keyEnv+"=") {
			env = append(env, kv)
		}
	}
	if key != "" {
		env = append(env, fmt.Sprintf("%s=%s", keyEnv, key))
	}
	return env
}

// kiwiCommand builds the Kiwi stub command, with the key variable set to key, or unset when key is empty.
func (w *world) kiwiCommand(key string) error {
	w.command.env = environment(key)
	return w.build("kiwistubcmd")
}

// kiwiServing prepares a run of the Kiwi stub command that serves.
func (w *world) kiwiServing() error {
	err := w.kiwiCommand(kiwiKey)
	w.command.args = []string{"-ca-file", w.command.authority}
	return err
}

// probeKiwi posts one filter call with the synthetic key to the serving stub, through a client that trusts only the
// certificate that the command wrote.
func (w *world) probeKiwi(base string) (int, error) {
	client, err := commandCAClient(w.command.authority)
	if err != nil {
		return 0, err
	}
	header := map[string]string{"Authorization": "Bearer " + kiwiKey}
	reply, err := send(context.Background(), client, http.MethodPost, base+kiwistub.Endpoint, header,
		strings.NewReader(`{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":1}`))
	return reply.status, err
}

// registerKiwiCommandSteps binds the steps of the Kiwi stub command.
func (w *world) registerKiwiCommandSteps(bind *bddsuite.Binder) {
	w.registerKiwiCommandGivens(bind)
	bind.When(`^the command runs and the stop signal arrives$`, w.kiwiRunsUntilStopped)
	bind.Then(`^the command exits with status (\d+) and prints a diagnostic that names the flag and listens on no port$`, w.namesTheFlag)
	bind.Then(`^the stub is stopped, the command exits with status (\d+), and the failure is printed on standard error$`, w.stopsAndPrintsTheFailure)
	bind.Then(`^the command exits with status (\d+)$`, w.exitsCleanly)
}

func (w *world) registerKiwiCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub command with no -ca-file flag and the key set$`, func() error { return w.kiwiCommand(kiwiKey) })
	bind.Given(`^the Kiwi stub command with the -ca-file flag and no key set$`, func() error {
		err := w.kiwiCommand("")
		w.command.args = []string{"-ca-file", w.command.authority}
		return err
	})
	bind.Given(`^the Kiwi stub command with the flag "([^"]*)"$`, func(flag string) error {
		w.command.args, w.command.flag = []string{flag}, flag
		return w.kiwiCommand(kiwiKey)
	})
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set$`, func() error {
		w.command.probe = w.probeKiwi
		return w.kiwiServing()
	})
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set that runs until its stop signal$`, w.kiwiServing)
	bind.Given(`^the Kiwi stub command whose certificate file cannot be written$`, func() error {
		err := w.kiwiCommand(kiwiKey)
		w.command.args = []string{"-ca-file", filepath.Join(w.command.dir, "missing", "ca.pem")}
		return err
	})
}

// kiwiRunsUntilStopped starts the command, and sends its stop signal.
func (w *world) kiwiRunsUntilStopped() error {
	if _, err := w.start(); err != nil {
		return err
	}
	return w.stopRun()
}

func (w *world) namesTheFlag(status int) error {
	if err := w.failedWith(status, w.command.flag); err != nil {
		return err
	}
	return w.listenedNowhere()
}

// stopsAndPrintsTheFailure checks the ended process, and then that the command stops its stub on this failure.
func (w *world) stopsAndPrintsTheFailure(status int) error {
	if err := w.refusesWith(status, "no such file"); err != nil {
		return err
	}
	return w.releasesItsPort(status)
}

func (w *world) exitsCleanly(status int) error {
	if !strings.HasPrefix(w.command.run.announce, kiwiPrefix+" https://127.0.0.1:") {
		return fmt.Errorf("the announcement = %q", w.command.run.announce)
	}
	return w.exited(status)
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

// releasesItsPort runs the same command in process with a watched listener. A process that has exited has freed its port
// whatever the command did, so only a run in process shows that the command itself stops the stub.
func (w *world) releasesItsPort(status int) error {
	watch := &watchedListener{closed: make(chan struct{})}
	host := kiwicmd.Real()
	host.Getenv = func(name string) string {
		if name == keyEnv {
			return kiwiKey
		}
		return ""
	}
	// The stop signal has already arrived, so a run that wrongly reaches its wait still returns.
	host.Notify = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		cancel()
		return ctx, cancel
	}
	host.Listen = func(network, address string) (net.Listener, error) {
		l, err := (&net.ListenConfig{}).Listen(context.Background(), network, address)
		if err != nil {
			return nil, err
		}
		watch.Listener = l
		return watch, nil
	}
	var out, errOut bytes.Buffer
	got := kiwicmd.Run(w.command.args, &out, &errOut, host)
	if got != status || !strings.Contains(errOut.String(), "no such file") || out.Len() != 0 {
		return fmt.Errorf("the run in process returned %d, printed %q, and reported %q", got, out.String(), errOut.String())
	}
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
