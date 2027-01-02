package unit_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// attempt is one thing a scenario tries: what its Given prepared, and what its When got back. A scenario whose text
// names several cases holds one attempt for each.
type attempt struct {
	name string

	// The call as prepared: through the gateway when gateway is set, else through plugin.Call.
	method    string
	operation contract.OperationID
	cfg       plugin.Config
	seams     plugin.Seams
	gateway   *plugin.Gateway
	cancelled bool

	// The doubles the call runs over.
	files   *memFiles
	cmd     *fakeCommand
	started *[]*fakeCommand
	creds   *fakeCredentials

	// What the Given expects the failure to say, and the text it put in the reply and on the error output.
	kind, rule             string
	sentReply, sentFailure string
	waits                  []time.Duration

	// What the When got back.
	reply       plugin.Reply
	err         error
	collections []contract.Collection
	nodes       []contract.TreeNode
	document    contract.SourceDocument
	records     []contract.Record
	methodErrs  map[string]error
}

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	attempts []*attempt
	gateway  any
	ports    map[string]bool
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerCallSteps(bind)
	w.registerEnvironmentSteps(bind)
	w.registerRedactionSteps(bind)
	w.registerExchangeSteps(bind)
	w.registerTimeoutSteps(bind)
	w.registerMappingSteps(bind)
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

// prepareCall adds an attempt that calls the checked plugin, whose process writes stdout. The call has a one second
// limit, and its timer does not fire.
func (w *world) prepareCall(name, stdout string) (*attempt, error) {
	cfg, err := callConfig(time.Second)
	if err != nil {
		return nil, err
	}
	files := newMemFiles(pluginBody())
	cmd := newFakeCommand(stdout)
	att := &attempt{name: name, method: "env", cfg: cfg, files: files, cmd: cmd, seams: seamsWith(files, cmd, never)}
	w.attempts = append(w.attempts, att)
	return att, nil
}

// prepareGateway adds an attempt that goes through a gateway over the checked plugin of source "docs". Each call
// starts a fresh process from build, and the processes are kept in order, so a step reads what each call sent.
func (w *world) prepareGateway(name string, withIdentity bool, build func() *fakeCommand) (*attempt, error) {
	source, err := wikiSource(true, withIdentity)
	if err != nil {
		return nil, err
	}
	att := &attempt{
		name:      name,
		operation: contract.OpDocumentsGet,
		files:     newMemFiles(pluginBody()),
		started:   &[]*fakeCommand{},
		creds:     &fakeCredentials{apiKey: sentinel, address: "name@example.test"},
	}
	att.gateway = &plugin.Gateway{
		Source:      source,
		Credentials: att.creds,
		Identities:  att.creds,
		Seams: plugin.Seams{
			Files: att.files,
			NewCommand: func(path, dir string, env []string) plugin.Command {
				cmd := build()
				cmd.record(path, dir, env)
				*att.started = append(*att.started, cmd)
				return cmd
			},
			After: never,
		},
		Timeout: time.Second,
	}
	w.attempts = append(w.attempts, att)
	return att, nil
}

// answering returns a builder of a fake process that answers every call with frame.
func answering(frame string) func() *fakeCommand {
	return func() *fakeCommand { return newFakeCommand(frame) }
}

// run makes the prepared call and keeps what it returned. A cancelled attempt calls with a context already cancelled.
func (a *attempt) run(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if a.cancelled {
		cancel()
	}
	if a.gateway != nil {
		a.collections, a.err = a.gateway.ListCollections(ctx)
		return
	}
	a.reply, a.err = plugin.Call(ctx, a.cfg, a.method, nil, a.seams)
}

func (w *world) call(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		att.run(ctx)
		return nil
	})
}

func isProtocolError(err error) error {
	if _, ok := errors.AsType[plugin.ProtocolError](err); !ok {
		return fmt.Errorf("error = %s, want a protocol error", describe(err))
	}
	return nil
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

func (w *world) failsWithAProtocolError() error {
	return w.each(func(att *attempt) error { return isProtocolError(att.err) })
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

func (w *world) noProcessStarts() error {
	return w.each(func(att *attempt) error {
		builds := 0
		if att.cmd != nil {
			builds = att.cmd.builds
		}
		if att.started != nil {
			builds += len(*att.started)
		}
		if builds != 0 {
			return fmt.Errorf("a process was built %d time(s), want none", builds)
		}
		return nil
	})
}

func (w *world) processIsKilled() error {
	return w.each(func(att *attempt) error {
		if kills := att.cmd.killed(); kills != 1 {
			return fmt.Errorf("process group kills = %d, want the plugin killed once", kills)
		}
		return nil
	})
}

// redacted reports whether text holds the marker and not the secret.
func redacted(text string) error {
	if strings.Contains(text, sentinel) {
		return fmt.Errorf("the output holds the secret: %q", text)
	}
	if !strings.Contains(text, "[REDACTED]") {
		return fmt.Errorf("the output reads no redaction marker: %q", text)
	}
	return nil
}

// servedPorts returns which of the three source ports gateway serves.
func servedPorts(gateway any) map[string]bool {
	_, source := gateway.(ports.SourceGateway)
	_, reader := gateway.(ports.SourceReader)
	_, writer := gateway.(ports.SourceWriter)
	return map[string]bool{"ports.SourceGateway": source, "ports.SourceReader": reader, "ports.SourceWriter": writer}
}
