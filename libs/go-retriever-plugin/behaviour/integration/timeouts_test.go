//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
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
	bind.Given(`^a plugin that never answers and a caller whose context is cancelled$`, w.aCancelledCaller)
	bind.Then(`^the call fails with the context's own error$`, w.failsWithTheContextError)
	bind.Given(`^a call that fails once with a protocol failure and once with another failure$`, w.twoKindsOfFailure)
	bind.When(`^the caller reads each error$`, w.call)
	bind.Then(`^the protocol failure keeps its rule$`, w.theProtocolFailureKeepsItsRule)
	bind.Then(`^the other failure maps onto the fixed protocol rule$`, w.theOtherFailureMapsOntoTheFixedRule)
}

// aSilentPlugin calls the fixture plugin in its silent mode under a short limit. The call ends far sooner than the
// silence would, which shows that the host killed the plugin.
func (w *world) aSilentPlugin() error {
	att, err := w.prepareHelper("silent plugin", "silent")
	if err != nil {
		return err
	}
	att.cfg.Timeout = 300 * time.Millisecond
	att.killed = func() error {
		if att.elapsed > 30*time.Second {
			return fmt.Errorf("a silenced call took %s: the plugin was not killed at the limit", att.elapsed)
		}
		return nil
	}
	return nil
}

func (w *world) failsWithTheTimeout() error {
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

// sleeper prepares a script plugin that writes its process ID and then never answers.
func (w *world) sleeper(name string) (*attempt, error) {
	pidFile := filepath.Join(w.tempDir(), "pid")
	att, err := w.prepareScript(name, "#!/bin/sh\necho $$ > '"+pidFile+"'\nsleep 300\n")
	if err != nil {
		return nil, err
	}
	att.pidFile = pidFile
	att.killed = func() error { return isGone(pidFile) }
	return att, nil
}

func (w *world) aCancelledCaller() error {
	att, err := w.sleeper("cancelled caller")
	if err != nil {
		return err
	}
	att.cancelOnStart = true
	return nil
}

func (w *world) failsWithTheContextError() error {
	return w.each(func(att *attempt) error {
		if !errors.Is(att.err, context.Canceled) {
			return fmt.Errorf("call error = %s, want the caller's context.Canceled", describe(att.err))
		}
		return nil
	})
}

func (w *world) twoKindsOfFailure() error {
	wrongID, err := w.prepareScript("a protocol failure", "#!/bin/sh\nread line\n"+
		"printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{}}'\n")
	if err != nil {
		return err
	}
	wrongID.kind, wrongID.rule = protocolFailure, "the plugin reply id does not match the request"
	silentExit, err := w.prepareScript("an exit with no reply", "#!/bin/sh\nread line\nexit 0\n")
	if err != nil {
		return err
	}
	silentExit.kind, silentExit.rule = otherFailure, "the plugin answered nothing"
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
