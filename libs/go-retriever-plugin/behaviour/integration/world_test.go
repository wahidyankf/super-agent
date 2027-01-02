//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// attempt is one thing a scenario tries: what its Given prepared, and what its When got back. A scenario whose text
// names several cases holds one attempt for each.
type attempt struct {
	name string

	// The call as prepared: through the gateway when gateway is set, else through plugin.Call. With cancelOnStart, the
	// caller cancels once the plugin wrote its process ID to pidFile.
	method        string
	cfg           plugin.Config
	seams         plugin.Seams
	gateway       *plugin.Gateway
	cancelOnStart bool

	// The real things the call leaves behind, and how the Given expects to see the plugin killed.
	creds   *fixedCredentials
	files   *realFiles
	marker  string
	pidFile string
	path    string
	killed  func() error

	// What the Given expects the failure to say.
	kind, rule string

	// What the When got back.
	elapsed     time.Duration
	reply       plugin.Reply
	err         error
	collections []contract.Collection
	records     []contract.Record
	requests    [][]byte
	methodErrs  map[string]error
}

// world is the state of one scenario. Each scenario gets its own.
type world struct {
	t        *testing.T
	attempts []*attempt
	restores []func() error
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerCallSteps(bind)
	w.registerEnvironmentSteps(bind)
	w.registerExchangeSteps(bind)
	w.registerTimeoutSteps(bind)
	w.registerReadWriteSteps(bind)
	w.registerGatewayFailureSteps(bind)
	w.registerPinningSteps(bind)
	w.registerStartSteps(bind)
	w.registerRealProcessSteps(bind)
}

// registerCallSteps binds the calls and the outcomes that several feature files share.
func (w *world) registerCallSteps(bind *bddsuite.Binder) {
	bind.When(`^the caller makes a call through the plugin$`, w.call)
	bind.When(`^the caller makes the call$`, w.call)
	bind.When(`^the caller runs the call$`, w.call)
	bind.Then(`^the call fails with a protocol error$`, w.failsWithAProtocolError)
	bind.Then(`^the call fails$`, w.failsWithItsRule)
	bind.Then(`^the call fails with the pin-mismatch error$`, w.failsWithThePinMismatch)
	bind.Then(`^no plugin process starts$`, w.noProcessStarts)
	bind.Then(`^the plugin process is killed$`, w.processIsKilled)
	bind.Then(`^the host reports that the plugin answered nothing$`, w.failsWithItsRule)
}

// tempDir returns a fresh folder, removed when the suite ends.
func (w *world) tempDir() string { return w.t.TempDir() }

// setenv changes one variable of this process until the scenario ends.
func (w *world) setenv(name, value string) error {
	previous, had := os.LookupEnv(name)
	if err := os.Setenv(name, value); err != nil {
		return err
	}
	w.restores = append(w.restores, func() error {
		if had {
			return os.Setenv(name, previous)
		}
		return os.Unsetenv(name)
	})
	return nil
}

// restore undoes the changes of the scenario to the process.
func (w *world) restore() error {
	var failures []error
	for _, undo := range slices.Backward(w.restores) {
		failures = append(failures, undo())
	}
	return errors.Join(failures...)
}

// each runs check on every attempt, and fails when the scenario prepared none, so no step passes over nothing.
func (w *world) each(check func(*attempt) error) error {
	if len(w.attempts) == 0 {
		return errors.New("the scenario prepared no call")
	}
	for _, att := range w.attempts {
		if err := check(att); err != nil {
			return fmt.Errorf("%s: %w", att.name, err)
		}
	}
	return nil
}

// succeeded runs check on every attempt after it showed that the call of the attempt failed with nothing.
func (w *world) succeeded(check func(*attempt) error) error {
	return w.each(func(att *attempt) error {
		if att.err != nil {
			return fmt.Errorf("call error = %w, want nil", att.err)
		}
		return check(att)
	})
}

// succeededNamed runs check on the one attempt of that name, after it showed that its call failed with nothing.
func (w *world) succeededNamed(name string, check func(*attempt) error) error {
	found := 0
	err := w.succeeded(func(att *attempt) error {
		if att.name != name {
			return nil
		}
		found++
		return check(att)
	})
	if err == nil && found != 1 {
		return fmt.Errorf("the scenario prepared %d calls named %q, want one", found, name)
	}
	return err
}

// prepareConfig adds an attempt that calls plugin.Call with cfg over the real disk and process.
func (w *world) prepareConfig(name, method string, cfg plugin.Config) *attempt {
	att := &attempt{name: name, method: method, cfg: cfg}
	w.attempts = append(w.attempts, att)
	return att
}

// prepareHelper adds an attempt that calls the fixture plugin with method, under a ten second limit.
func (w *world) prepareHelper(name, method string) (*attempt, error) {
	ref, err := checkedRef(helperPath)
	if err != nil {
		return nil, err
	}
	return w.prepareConfig(name, method, configFor(ref)), nil
}

// prepareScript adds an attempt that calls a shell-script plugin with body, pinned by its bytes.
func (w *world) prepareScript(name, body string) (*attempt, error) {
	path, err := writeScript(w.tempDir(), "plugin", body)
	if err != nil {
		return nil, err
	}
	ref, err := checkedRef(path)
	if err != nil {
		return nil, err
	}
	return w.prepareConfig(name, "env", configFor(ref)), nil
}

// prepareGateway adds an attempt that goes through a gateway over the plugin ref of source "docs".
func (w *world) prepareGateway(name string, ref contract.PluginRef, withIdentity bool, creds *fixedCredentials) (*attempt, error) {
	source, err := wikiSource(ref, withIdentity)
	if err != nil {
		return nil, err
	}
	att := &attempt{name: name, creds: creds}
	att.gateway = &plugin.Gateway{Source: source, Credentials: creds, Identities: creds, Timeout: 10 * time.Second}
	w.attempts = append(w.attempts, att)
	return att, nil
}

// prepareGatewayAt adds a gateway attempt over the plugin file at path, pinned by its bytes.
func (w *world) prepareGatewayAt(name, path string, withIdentity bool, creds *fixedCredentials) (*attempt, error) {
	ref, err := checkedRef(path)
	if err != nil {
		return nil, err
	}
	return w.prepareGateway(name, ref, withIdentity, creds)
}

// prepareGatewayScript adds a gateway attempt over a shell-script plugin with body.
func (w *world) prepareGatewayScript(name, body string, withIdentity bool, creds *fixedCredentials) (*attempt, error) {
	path, err := writeScript(w.tempDir(), "plugin", body)
	if err != nil {
		return nil, err
	}
	return w.prepareGatewayAt(name, path, withIdentity, creds)
}

// run makes the prepared call, keeps what it returned, and keeps how long it took.
func (a *attempt) run(ctx context.Context) error {
	if a.cancelOnStart {
		return a.runAndCancel(ctx)
	}
	start := time.Now()
	if a.gateway != nil {
		a.collections, a.err = a.gateway.ListCollections(ctx)
	} else {
		a.reply, a.err = plugin.Call(ctx, a.cfg, a.method, nil, a.seams)
	}
	a.elapsed = time.Since(start)
	return nil
}

// runAndCancel starts the call, waits for the plugin to run, and cancels the caller.
func (a *attempt) runAndCancel(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := plugin.Call(ctx, a.cfg, a.method, nil, a.seams)
		done <- err
	}()
	if !waitUntil(10*time.Second, func() bool { return readPID(a.pidFile) > 0 }) {
		return errors.New("the plugin never started")
	}
	cancel()
	select {
	case a.err = <-done:
		return nil
	case <-time.After(10 * time.Second):
		return errors.New("the call did not end after its caller cancelled")
	}
}

func (w *world) call(ctx context.Context) error {
	return w.each(func(att *attempt) error { return att.run(ctx) })
}

// describe renders an error with its type, for a failure message. A nil error reads as such.
func describe(err error) string { return fmt.Sprintf("%#v", err) }

// hasRule reports whether err is the protocol error that states rule.
func hasRule(err error, rule string) error {
	protocol, ok := errors.AsType[plugin.ProtocolError](err)
	if !ok || protocol.Rule != rule {
		return fmt.Errorf("call error = %s, want the protocol rule %q", describe(err), rule)
	}
	return nil
}

// hasCode reports whether err carries code under both of its readers.
func hasCode(err error, code string) error {
	coded, ok := errors.AsType[interface {
		error
		Code() string
		ErrorCode() string
	}](err)
	if !ok {
		return fmt.Errorf("error %s carries no stable code", describe(err))
	}
	if coded.Code() != code || coded.ErrorCode() != code {
		return fmt.Errorf("codes = %q and %q, want %q in both", coded.Code(), coded.ErrorCode(), code)
	}
	return nil
}

// isTimeout reports whether err is the timeout error that unwraps to the sentinel the run maps to exit status 124.
func isTimeout(err error) error {
	if _, ok := errors.AsType[plugin.TimeoutError](err); !ok || !errors.Is(err, contract.ErrTimedOut) {
		return fmt.Errorf("error = %s, want the timeout that unwraps to contract.ErrTimedOut", describe(err))
	}
	return nil
}

// isGone waits for the process that wrote its ID to pidFile to end.
func isGone(pidFile string) error {
	pid := readPID(pidFile)
	if pid <= 0 {
		return errors.New("the plugin never wrote its process ID")
	}
	if !waitUntil(5*time.Second, func() bool { return processGone(pid) }) {
		return fmt.Errorf("plugin process %d still runs", pid)
	}
	return nil
}

// redacted reports whether text holds the marker and not the secret.
func redacted(text string) error {
	if strings.Contains(text, sentinel) {
		return fmt.Errorf("a plugin output holds the secret: %q", text)
	}
	if !strings.Contains(text, "[REDACTED]") {
		return fmt.Errorf("a plugin output reads no redaction marker: %q", text)
	}
	return nil
}

func (w *world) failsWithAProtocolError() error {
	return w.each(func(att *attempt) error {
		if _, ok := errors.AsType[plugin.ProtocolError](att.err); !ok {
			return fmt.Errorf("error = %s, want a protocol error", describe(att.err))
		}
		return nil
	})
}

func (w *world) failsWithItsRule() error {
	return w.each(func(att *attempt) error { return hasRule(att.err, att.rule) })
}

func (w *world) failsWithThePinMismatch() error {
	return w.each(func(att *attempt) error {
		if _, ok := errors.AsType[plugin.PinMismatchError](att.err); !ok {
			return fmt.Errorf("call error = %s, want the pin-mismatch error", describe(att.err))
		}
		return nil
	})
}

// noProcessStarts checks the marker that the script plugin of the attempt writes when it runs.
func (w *world) noProcessStarts() error {
	return w.each(func(att *attempt) error {
		if att.marker == "" {
			return errors.New("the plugin of this call writes no marker, so a start cannot be seen")
		}
		if _, err := os.Stat(att.marker); !errors.Is(err, fs.ErrNotExist) {
			return errors.New("the plugin ran")
		}
		return nil
	})
}

func (w *world) processIsKilled() error {
	return w.each(func(att *attempt) error {
		if att.killed == nil {
			return errors.New("the scenario prepared no way to see the kill")
		}
		return att.killed()
	})
}

// markerScript returns a script plugin that only writes a marker, and the path of the marker.
func (w *world) markerScript() (string, string, error) {
	dir := w.tempDir()
	marker := filepath.Join(dir, "started")
	path, err := writeScript(dir, "plugin", "#!/bin/sh\ntouch '"+marker+"'\n")
	return path, marker, err
}
