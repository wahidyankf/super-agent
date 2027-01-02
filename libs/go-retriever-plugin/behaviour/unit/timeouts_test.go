package unit_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// The two kinds of failure of the exchange that the host tells apart.
const (
	protocolFailure = "protocol"
	otherFailure    = "other"
)

// registerTimeoutSteps binds the steps about the time limit, a cancelled caller, and the failures of the exchange.
func (w *world) registerTimeoutSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin that never answers and a time limit that has run out$`, w.aSilentPlugin)
	bind.Then(`^the call fails with the timeout error$`, w.failsWithTheTimeout)
	bind.Then(`^the exit status is 124$`, w.mapsToExitStatus124)
	bind.Given(`^a call that fails with the timeout error$`, w.aSilentPlugin)
	bind.When(`^the caller reads the error$`, w.call)
	bind.Then(`^the error is marked retryable$`, w.isMarkedRetryable)
	bind.Then(`^it maps to exit status 124$`, w.mapsToExitStatus124)
	bind.Given(`^a plugin with no time limit set$`, w.aPluginWithNoTimeLimit)
	bind.Then(`^the time limit is 30 seconds$`, w.theTimeLimitIs30Seconds)
	bind.Given(`^a plugin that never answers and a caller whose context is cancelled$`, w.aCancelledCaller)
	bind.Then(`^the call fails with the context's own error$`, w.failsWithTheContextError)
	bind.Given(`^a call that fails once with a protocol failure and once with another failure$`, w.twoKindsOfFailure)
	bind.When(`^the caller reads each error$`, w.call)
	bind.Then(`^the protocol failure keeps its rule$`, w.theProtocolFailureKeepsItsRule)
	bind.Then(`^the other failure maps onto the fixed protocol rule$`, w.theOtherFailureMapsOntoTheFixedRule)
}

// aSilentPlugin prepares a process that writes nothing, under a timer that has already fired.
func (w *world) aSilentPlugin() error {
	att, err := w.prepareCall("silent plugin", "")
	if err != nil {
		return err
	}
	att.cmd.holdStdout = true
	att.seams.After = fired
	return nil
}

func (w *world) failsWithTheTimeout() error {
	return w.each(func(att *attempt) error {
		var timeout plugin.TimeoutError
		if !errors.As(att.err, &timeout) {
			return fmt.Errorf("call error = %s, want the timeout error", describe(att.err))
		}
		if timeout.Limit != time.Second {
			return fmt.Errorf("limit = %s, want the configured second", timeout.Limit)
		}
		return nil
	})
}

// isMarkedRetryable checks the sentinel that the CLI marks retryable: the library's part is that the timeout error
// unwraps to it.
func (w *world) isMarkedRetryable() error {
	return w.each(func(att *attempt) error { return isTimeout(att.err) })
}

// mapsToExitStatus124 checks the sentinel that the CLI exits 124 on.
func (w *world) mapsToExitStatus124() error {
	return w.each(func(att *attempt) error {
		if !errors.Is(att.err, contract.ErrTimedOut) {
			return fmt.Errorf("call error = %s, want it to unwrap to contract.ErrTimedOut", describe(att.err))
		}
		return nil
	})
}

func (w *world) aPluginWithNoTimeLimit() error {
	att, err := w.prepareCall("no time limit", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.cfg.Timeout = 0
	att.seams.After = func(d time.Duration) <-chan time.Time {
		att.waits = append(att.waits, d)
		return never(d)
	}
	return nil
}

func (w *world) theTimeLimitIs30Seconds() error {
	return w.succeeded(func(att *attempt) error {
		if len(att.waits) == 0 || att.waits[0] != 30*time.Second {
			return fmt.Errorf("the first time limit = %v, want 30s", att.waits)
		}
		return nil
	})
}

func (w *world) aCancelledCaller() error {
	att, err := w.prepareCall("cancelled caller", "")
	if err != nil {
		return err
	}
	att.cmd.holdStdout = true
	att.cancelled = true
	return nil
}

func (w *world) failsWithTheContextError() error {
	return w.each(func(att *attempt) error {
		if !errors.Is(att.err, context.Canceled) {
			return fmt.Errorf("call error = %s, want the context's own error", describe(att.err))
		}
		return nil
	})
}

// twoKindsOfFailure fails the write and then the read of the exchange, once with a protocol failure that has its own
// rule and once with another failure.
func (w *world) twoKindsOfFailure() error {
	cases := []struct {
		name, kind, rule string
		proc             fakeProc
	}{
		{
			"a protocol failure on write", protocolFailure, "the plugin closed its input",
			fakeProc{writeErr: plugin.ProtocolError{Rule: "the plugin closed its input"}},
		},
		{
			"a protocol failure on read", protocolFailure, "the plugin frame is not JSON",
			fakeProc{readErr: plugin.ProtocolError{Rule: "the plugin frame is not JSON"}},
		},
		{"another failure on write", otherFailure, "could not write the plugin request", fakeProc{writeErr: errors.New("boom")}},
		{"another failure on read", otherFailure, "could not read the plugin reply", fakeProc{readErr: errors.New("boom")}},
	}
	for _, testCase := range cases {
		att, err := w.prepareCall(testCase.name, "")
		if err != nil {
			return err
		}
		proc := testCase.proc
		att.kind, att.rule = testCase.kind, testCase.rule
		att.seams = plugin.Seams{
			Files: att.files,
			Start: func(string, string, []string) (plugin.Proc, error) { return &proc, nil },
			After: never,
		}
	}
	return nil
}

// keepsRuleOfKind checks the rule of every attempt of one kind, and fails when the scenario prepared none.
func (w *world) keepsRuleOfKind(kind string) error {
	checked := 0
	err := w.each(func(att *attempt) error {
		if att.kind != kind {
			return nil
		}
		checked++
		return hasRule(att.err, att.rule)
	})
	if err == nil && checked == 0 {
		return fmt.Errorf("the scenario prepared no %s failure", kind)
	}
	return err
}

func (w *world) theProtocolFailureKeepsItsRule() error { return w.keepsRuleOfKind(protocolFailure) }

func (w *world) theOtherFailureMapsOntoTheFixedRule() error { return w.keepsRuleOfKind(otherFailure) }
