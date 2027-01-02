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
	outlinecmd "github.com/wahidyankf/super-agent/libs/go-retriever-testkit/internal/stubcmd/outline"
)

// ocmdHost is the host of one unit run of the Outline command. Its input files are a map, its writes are recorded, its TLS
// server is a fake that keeps the handler and opens no socket, and its clock is fixedClock.
type ocmdHost struct {
	inputs   map[string][]byte
	written  map[string][]byte
	writeErr error
	serves   int
	handler  http.Handler
	stopped  bool
	notify   func(parent context.Context, signals ...os.Signal) (context.Context, context.CancelFunc)
	// served is closed by the fake Serve once the stub exists. The command calls Notify before it serves, so the stop
	// signal that Notify returns (cancel) is safe to read only after served is closed.
	served chan struct{}
	cancel context.CancelFunc
}

// newOcmdHost returns a host with no input files.
func newOcmdHost() *ocmdHost {
	return &ocmdHost{inputs: map[string][]byte{}, written: map[string][]byte{}, served: make(chan struct{})}
}

// ocmdStopNow is the signal wait of a run to its end: the context it returns is already done.
func ocmdStopNow(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	cancel()
	return ctx, cancel
}

// host returns the command's host of fakes.
func (f *ocmdHost) host() outlinecmd.Host {
	notify := f.notify
	if notify == nil {
		notify = ocmdStopNow
	}
	return outlinecmd.Host{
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
		Now: fixedClock,
		Serve: func(h http.Handler) (outlinecmd.Started, error) {
			f.serves++
			f.handler = h
			close(f.served)
			return outlinecmd.Started{
				URL:  "https://127.0.0.1:9443",
				DER:  []byte("fixture-certificate-der"),
				Stop: func() { f.stopped = true },
			}, nil
		},
		Notify: notify,
	}
}

// ocmdRunning is a run of the Outline command. While the stub serves, stop sends the stop signal and returns the status
// of the run. A run that ended before it served has no stop, and status and errors say why.
type ocmdRunning struct {
	stop   func() int
	status int
	errors string
}

// ocmdStart runs the Outline command in a goroutine. It returns once the stub is serving, so the caller can call the
// handler, or once the run has ended.
func ocmdStart(args []string, host *ocmdHost) ocmdRunning {
	host.notify = func(parent context.Context, _ ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		host.cancel = cancel
		return ctx, cancel
	}
	var errOut bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- outlinecmd.Run(args, io.Discard, &errOut, host.host())
	}()
	select {
	case <-host.served:
		return ocmdRunning{status: 0, errors: "", stop: func() int {
			host.cancel()
			return <-done
		}}
	case status := <-done:
		return ocmdRunning{stop: nil, status: status, errors: errOut.String()}
	}
}

// ocmdPost sends one JSON POST to the handler in process, and returns the status and body of the reply.
func ocmdPost(h http.Handler, method, body string) (int, []byte) {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "https://127.0.0.1/api/"+method, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// outlineCommandState is the fake host of the Outline command, the collection flag, and what the calls got.
type outlineCommandState struct {
	host *ocmdHost
	// flag is the value of the collection flag. served reports whether the stub served with it.
	flag   string
	served bool
	code   int
	body   []byte
	stop   func() int
}

// outlineCommand prepares the Outline command with a fresh fake host and the arguments.
func (w *world) outlineCommand(args ...string) *ocmdHost {
	host := newOcmdHost()
	w.outline.command.host = host
	w.command.args = args
	w.command.run = func(args []string, stdout, stderr io.Writer) int {
		return outlinecmd.Run(args, stdout, stderr, host.host())
	}
	w.command.ports = func() int { return host.serves }
	w.command.written = host.written
	return host
}

// registerOutlineCommandSteps binds the steps of the Outline stub command.
func (w *world) registerOutlineCommandSteps(bind *bddsuite.Binder) {
	w.registerOutlineCommandGivens(bind)
	bind.When(`^the command reads the collection flag$`, w.readsTheCollectionFlag)
	bind.When(`^the context ends$`, w.theContextEnds)
	bind.Then(`^the result is "the collection (\S+) named (\S+)"$`, w.theCollectionIsNamed)
	bind.Then(`^the result is "an error that holds "(.+)""$`, w.theFlagIsRefused)
	bind.Then(`^the command stops listening and returns$`, w.stoppedListening)
}

func (w *world) registerOutlineCommandGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub command with no -ca-file flag$`, func() { w.outlineCommand() })
	bind.Given(`^the Outline stub command with the -list-status (\d+) and -document-status (\d+) flags$`, func(list, document string) {
		w.outlineCommand("-ca-file", "ca.pem", "-list-status", list, "-document-status", document)
	})
	bind.Given(`^the collection flag value "([^"]*)"$`, func(value string) {
		w.outlineCommand("-ca-file", "ca.pem", "-collection", value)
		w.outline.command.flag = value
	})
	bind.Given(`^the Outline stub command with the -ca-file flag and a free port$`, func() { w.outlineCommand("-ca-file", "ca.pem") })
	bind.Given(`^the Outline stub command started with its context$`, w.startedWithItsContext)
	bind.Given(`^the Outline stub command with a documents file that is not JSON$`, func() {
		w.outlineCommand("-ca-file", "ca.pem", "-documents-file", "documents.json").inputs["documents.json"] = []byte("not json")
	})
}

// readsTheCollectionFlag runs the command with the flag. When the stub serves, it reads the collection that the flag
// names, and stops the command.
func (w *world) readsTheCollectionFlag() {
	command := &w.outline.command
	running := ocmdStart(w.command.args, command.host)
	command.served = running.stop != nil
	if !command.served {
		w.command.status, w.command.stderr = running.status, running.errors
		return
	}
	id, _, _ := strings.Cut(command.flag, "=")
	command.code, command.body = ocmdPost(command.host.handler, "collections.info", fmt.Sprintf(`{"id":%q}`, id))
	w.command.status = running.stop()
}

func (w *world) theCollectionIsNamed(collectionID, name string) error {
	command := w.outline.command
	if !command.served {
		return fmt.Errorf("status %d and stderr %q: the stub did not serve", w.command.status, w.command.stderr)
	}
	if err := w.exited(0); err != nil {
		return err
	}
	var reply struct {
		Data struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(command.body, &reply); err != nil || command.code != http.StatusOK {
		return fmt.Errorf("collections.info = %d %s, want a 200 reply", command.code, command.body)
	}
	if reply.Data.ID != collectionID || reply.Data.Name != name {
		return fmt.Errorf("the collection %s is named %q, want %s named %q", reply.Data.ID, reply.Data.Name, collectionID, name)
	}
	return nil
}

func (w *world) theFlagIsRefused(message string) error {
	if w.outline.command.served {
		return errors.New("the stub served with a flag it must refuse")
	}
	if w.command.status != 1 || !strings.Contains(w.command.stderr, message) {
		return fmt.Errorf("status %d and stderr %q, want 1 with an error that holds %q", w.command.status, w.command.stderr, message)
	}
	return nil
}

// startedWithItsContext starts the command, and checks that its stub answers before the context ends.
func (w *world) startedWithItsContext() error {
	host := w.outlineCommand("-ca-file", "ca.pem")
	running := ocmdStart(w.command.args, host)
	if running.stop == nil {
		return fmt.Errorf("the command returned %d before it served: %s", running.status, running.errors)
	}
	w.outline.command.stop = running.stop
	if code, _ := ocmdPost(host.handler, "collections.list", `{"offset":0,"limit":1}`); code != http.StatusOK {
		return fmt.Errorf("collections.list before the stop = %d, want 200", code)
	}
	return nil
}

func (w *world) theContextEnds() { w.command.status = w.outline.command.stop() }

func (w *world) stoppedListening() error {
	if w.command.status != 0 {
		return fmt.Errorf("status %d after the context ended, want 0", w.command.status)
	}
	if !w.outline.command.host.stopped {
		return errors.New("the command returned but the stub was not stopped")
	}
	return nil
}
