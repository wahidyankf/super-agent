package unit_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net" //nolint:depguard // only the net.Listener and net.Conn types and net.Pipe: no socket opens
	"os"
	"strings"
	"sync"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	kiwicmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/internal/stubcmd/kiwi"
)

// kcmdListener is a listening socket that opens no connection. Its Close is recorded, so a test sees that the stub stopped.
type kcmdListener struct {
	closed chan struct{}
	once   sync.Once
}

func newKcmdListener() *kcmdListener {
	return &kcmdListener{closed: make(chan struct{})}
}

func (l *kcmdListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *kcmdListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *kcmdListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9443}
}

// kcmdStopNow is the signal wait of a run to its end: the context it returns is already done.
func kcmdStopNow(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx, cancel
}

// kcmdHost is the host of one unit run of the Kiwi command. Its environment and its input files are maps, its writes are
// recorded, its listener counts its opens, and its entropy is fixed, so the run reads no real clock, file, or entropy.
type kcmdHost struct {
	env      map[string]string
	files    map[string][]byte
	written  map[string][]byte
	writeErr error
	listens  int
	listener *kcmdListener
	notify   func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc)
}

// newKcmdHost returns a host with the synthetic key set and no files.
func newKcmdHost() *kcmdHost {
	return &kcmdHost{
		env:      map[string]string{"KIWISTUB_API_KEY": kiwiKey},
		files:    map[string][]byte{},
		written:  map[string][]byte{},
		listener: newKcmdListener(),
	}
}

// host returns the command's host of fakes.
func (f *kcmdHost) host() kiwicmd.Host {
	notify := f.notify
	if notify == nil {
		notify = kcmdStopNow
	}
	return kiwicmd.Host{
		Getenv: func(name string) string { return f.env[name] },
		Now:    fixedClock,
		ReadFile: func(name string) ([]byte, error) {
			data, ok := f.files[name]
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
		Listen: func(_, _ string) (net.Listener, error) {
			f.listens++
			return f.listener, nil
		},
		Random: &fixedRandom{},
		Notify: notify,
	}
}

// kcmdStart runs the Kiwi command in a goroutine. It returns once the command waits for its stop signal, which it does
// after it has printed its address. The returned function sends the stop signal and returns the status of the run.
func kcmdStart(args []string, host *kcmdHost) (func() int, *bytes.Buffer, *bytes.Buffer) {
	waiting := make(chan context.CancelFunc, 1)
	host.notify = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		waiting <- cancel
		return ctx, cancel
	}
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	done := make(chan int, 1)
	go func() {
		done <- kiwicmd.Run(args, out, errOut, host.host())
	}()
	cancel := <-waiting
	return func() int {
		cancel()
		return <-done
	}, out, errOut
}

// kiwiCommandState is the fake host of the Kiwi command.
type kiwiCommandState struct {
	host *kcmdHost
}

// kiwiCommand prepares the Kiwi command with a fresh fake host and the arguments.
func (w *world) kiwiCommand(args ...string) *kcmdHost {
	host := newKcmdHost()
	w.command.args = args
	w.command.run = func(args []string, stdout, stderr io.Writer) int {
		return kiwicmd.Run(args, stdout, stderr, host.host())
	}
	w.command.ports = func() int { return host.listens }
	w.command.written = host.written
	return host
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
	bind.Given(`^the Kiwi stub command with no -ca-file flag and the key set$`, func() { w.kiwiCommand() })
	bind.Given(`^the Kiwi stub command with the -ca-file flag and no key set$`, func() {
		delete(w.kiwiCommand("-ca-file", "ca.pem").env, "KIWISTUB_API_KEY")
	})
	bind.Given(`^the Kiwi stub command with the flag "([^"]*)"$`, func(flag string) {
		w.kiwiCommand(flag)
		w.command.flag = flag
	})
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set$`, func() { w.kiwiCommand("-ca-file", "ca.pem") })
	bind.Given(`^the Kiwi stub command whose certificate file cannot be written$`, func() {
		w.kiwi.command.host = w.kiwiCommand("-ca-file", "ca.pem")
		w.kiwi.command.host.writeErr = errors.New("disk full")
		w.command.failure = "write the CA file: disk full"
	})
	bind.Given(`^the Kiwi stub command with the -ca-file flag and the key set that runs until its stop signal$`, func() {
		w.kiwi.command.host = w.kiwiCommand("-ca-file", "ca.pem")
	})
}

// kiwiRunsUntilStopped starts the command, and sends its stop signal once it waits for it.
func (w *world) kiwiRunsUntilStopped() {
	stop, out, errOut := kcmdStart(w.command.args, w.kiwi.command.host)
	w.command.status = stop()
	w.command.stdout, w.command.stderr = out.String(), errOut.String()
}

func (w *world) namesTheFlag(status int) error {
	if w.command.status != status || !strings.Contains(w.command.stderr, w.command.flag) {
		return fmt.Errorf("status %d and stderr %q, want %d with the flag named", w.command.status, w.command.stderr, status)
	}
	return w.printedNothingAndOpenedNoPort()
}

func (w *world) stopsAndPrintsTheFailure(status int) error {
	if w.command.status != status || !strings.Contains(w.command.stderr, w.command.failure) {
		return fmt.Errorf("status %d and stderr %q, want %d with the write error", w.command.status, w.command.stderr, status)
	}
	// The serving goroutine closes the listener once the stub is closed, so the step waits for that close.
	<-w.kiwi.command.host.listener.closed
	if w.command.stdout != "" {
		return fmt.Errorf("the command printed %q before the failure", w.command.stdout)
	}
	return nil
}

func (w *world) exitsCleanly(status int) error {
	if err := w.exited(status); err != nil {
		return err
	}
	if !strings.HasPrefix(w.command.stdout, "kiwi stub listening on ") {
		return fmt.Errorf("printed %q, want the listening line", w.command.stdout)
	}
	// The serving goroutine closes the listener once the stub is closed, so the step waits for that close.
	<-w.kiwi.command.host.listener.closed
	return nil
}
