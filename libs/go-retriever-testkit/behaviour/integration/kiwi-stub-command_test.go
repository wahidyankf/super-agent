//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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

// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: The command writes the certificate and then prints its listening address
func TestKiwiCommandWritesTheCertificateAndAnnouncesALoopbackURL(t *testing.T) {
	t.Parallel()

	authority := filepath.Join(t.TempDir(), "ca.pem")
	commandRun := startCommandRun(t, func(stdout, stderr io.Writer, notify commandNotify) int {
		return kiwicmd.Run([]string{"-ca-file", authority}, stdout, stderr, kiwiCommandHost(notify))
	})
	base, found := strings.CutPrefix(commandRun.readLine(t), "kiwi stub listening on ")
	if !found || !strings.HasPrefix(base, "https://127.0.0.1:") {
		t.Fatalf("the announcement is not a loopback TLS address: %q", base)
	}
	data, err := os.ReadFile(authority)
	if err != nil || !bytes.Contains(data, []byte("BEGIN CERTIFICATE")) {
		t.Fatalf("the certificate file = %v, want a PEM certificate", err)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+kiwistub.Endpoint, strings.NewReader(`{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":1}`))
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+kiwiKey)
	resp, err := commandCAClient(t, authority).Do(req)
	if err != nil {
		t.Fatalf("the trusting client could not reach the announced address: %v", err)
	}
	t.Cleanup(func() { closeReply(t, resp) })
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the stub answered %d to the synthetic key, want 200", resp.StatusCode)
	}
	if status := commandRun.finish(t); status != 0 {
		t.Fatalf("status %d after the stop signal, want 0", status)
	}
}

// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: A failure after start stops the stub and prints to standard error
func TestKiwiCommandFailureAfterStartReleasesThePortAndPrintsTheError(t *testing.T) {
	t.Parallel()

	watch := &watchedListener{closed: make(chan struct{})}
	host := kiwiCommandHost(stopAtOnceNotify)
	host.Listen = func(network, address string) (net.Listener, error) {
		l, err := (&net.ListenConfig{}).Listen(context.Background(), network, address)
		if err != nil {
			return nil, err
		}
		watch.Listener = l
		return watch, nil
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	missing := filepath.Join(t.TempDir(), "missing", "ca.pem")

	status := kiwicmd.Run([]string{"-ca-file", missing}, &out, &errOut, host)

	if status != 1 || !strings.Contains(errOut.String(), "no such file") {
		t.Fatalf("status %d and stderr %q, want 1 with the write error", status, errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("the command announced %q before the failure", out.String())
	}
	select {
	case <-watch.closed:
	case <-time.After(commandWait):
		t.Fatalf("the listener was not released within %v", commandWait)
	}
	if conn, err := (&net.Dialer{}).DialContext(context.Background(), "tcp", watch.Addr().String()); err == nil {
		_ = conn.Close() //nolint:errcheck // the test fails on the next line either way
		t.Fatal("the port still accepts connections after the failed run")
	}
}

// @scenario specs/libs/go-retriever-testkit/behaviours/kiwi-stub-command.feature: A clean run exits with status 0
func TestKiwiCleanRunExitsWithStatusZeroOnItsStopSignalOverRealSocket(t *testing.T) {
	t.Parallel()

	ca := filepath.Join(t.TempDir(), "ca.pem")
	commandRun := startCommandRun(t, func(stdout, stderr io.Writer, notify commandNotify) int {
		return kiwicmd.Run([]string{"-ca-file", ca}, stdout, stderr, kiwiCommandHost(notify))
	})
	if line := commandRun.readLine(t); !strings.HasPrefix(line, "kiwi stub listening on https://127.0.0.1:") {
		t.Fatalf("the announcement = %q", line)
	}
	if status := commandRun.finish(t); status != 0 {
		t.Fatalf("status %d after the stop signal, want 0", status)
	}
}
