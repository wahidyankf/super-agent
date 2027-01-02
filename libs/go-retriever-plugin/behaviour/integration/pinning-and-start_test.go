//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
	"github.com/wahidyankf/super-agent/libs/go-retriever-plugin/internal/process"
)

// The replies and the grace period that the end of a process is judged by. The host waits the grace period, five
// seconds, before it kills a plugin that has answered and not exited.
const (
	okReply              = "printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"ok\":true}}'\n"
	nearlyTheGracePeriod = 4 * time.Second
)

// registerPinningSteps binds the steps about the pin check, the private copy, and the end of the process.
func (w *world) registerPinningSteps(bind *bddsuite.Binder) {
	bind.Given(`^a source whose plugin bytes differ from the pinned digest$`, w.bytesThatDifferFromThePin)
	bind.Given(`^a source whose plugin file is checked and then replaced on disk before the run$`, w.aFileReplacedAfterTheCheck)
	bind.Then(`^the process that runs is the checked copy$`, w.theCheckedCopyRuns)
	bind.Given(`^a plugin that writes its reply and then does not exit$`, w.aPluginThatNeverExits)
	bind.Given(`^a plugin that writes its reply and exits at once$`, w.aPluginThatExitsAtOnceAfterItsReply)
	bind.When(`^the call finishes$`, w.theCallFinishes)
	bind.Then(`^the plugin process is not killed$`, w.theProcessIsNotKilled)
	bind.Given(`^a plugin that has started child processes of its own$`, w.aPluginWithChildren)
	bind.When(`^the host kills the plugin$`, w.theHostKillsThePlugin)
	bind.Then(`^the kill reaches the whole process group and cannot be caught or ignored$`, w.processIsKilled)
}

// registerStartSteps binds the steps about a plugin that does not start or does not answer, and the stable codes.
func (w *world) registerStartSteps(bind *bddsuite.Binder) {
	bind.Given(`^a call whose (.+) fails before the process starts$`, w.aSetupThatFails)
	bind.Then(`^the call fails with the start error$`, w.failsWithTheStartError)
	bind.Then(`^the exit status is 2$`, w.carriesTheStartCode)
	bind.Given(`^a plugin that exits with status 127 at once$`, w.aPluginThatExitsAtOnce)
	bind.Then(`^the exit status is 2 and never 127$`, w.carriesTheProtocolCode)
	bind.Given(`^a call that fails with a (pin|protocol|start) failure$`, w.aCallThatFails)
	bind.When(`^each command that reports the failure runs$`, w.call)
	bind.Then(`^each command reports the stable code of the (pin|protocol|start) failure$`, w.reportsTheStableCode)
}

// pinnedElsewhere prepares a marker script under a pin that its bytes do not match.
func (w *world) pinnedElsewhere(pin string) error {
	script, marker, err := w.markerScript()
	if err != nil {
		return err
	}
	ref, err := contract.NewPluginRef(script, pin)
	if err != nil {
		return err
	}
	w.prepareConfig("other bytes", "env", configFor(ref)).marker = marker
	return nil
}

func (w *world) bytesThatDifferFromThePin() error { return w.pinnedElsewhere(strings.Repeat("0", 64)) }

// aFileReplacedAfterTheCheck pins a copy of the fixture plugin, and replaces that copy after the host copied it. The
// shared fixture is never changed.
func (w *world) aFileReplacedAfterTheCheck() error {
	original := filepath.Join(w.tempDir(), "plugin")
	helper, err := os.ReadFile(helperPath)
	if err != nil {
		return fmt.Errorf("read the fixture plugin: %w", err)
	}
	if writeErr := os.WriteFile(original, helper, 0o700); writeErr != nil {
		return fmt.Errorf("write the original plugin: %w", writeErr)
	}
	ref, err := checkedRef(original)
	if err != nil {
		return err
	}
	att := w.prepareConfig("replaced file", "list_collections", configFor(ref))
	att.path = original
	att.seams = plugin.Seams{Files: &realFiles{afterCopy: func(src string) {
		if swapErr := os.WriteFile(src, []byte(swappedBody), 0o700); swapErr != nil {
			w.t.Errorf("swap the original plugin: %v", swapErr)
		}
	}}}
	return nil
}

// swappedBody is what replaces the original plugin file after the check.
const swappedBody = "#!/bin/sh\necho swapped\n"

func (w *world) theCheckedCopyRuns() error {
	return w.succeeded(func(att *attempt) error {
		got, err := os.ReadFile(att.path)
		if err != nil {
			return fmt.Errorf("read the original plugin: %w", err)
		}
		if string(got) != swappedBody {
			return errors.New("the original was not replaced after the check, so the scenario proves nothing")
		}
		if !strings.Contains(string(att.reply.Result), `"c1"`) {
			return fmt.Errorf("result = %s, want the collections the checked copy serves", att.reply.Result)
		}
		return nil
	})
}

// aPluginThatNeverExits answers and then sleeps. The host must wait out the grace period, then end it.
func (w *world) aPluginThatNeverExits() error {
	pidFile := filepath.Join(w.tempDir(), "pid")
	att, err := w.prepareScript("never exits", "#!/bin/sh\necho $$ > '"+pidFile+"'\n"+okReply+"sleep 300\n")
	if err != nil {
		return err
	}
	att.killed = func() error {
		if att.elapsed < nearlyTheGracePeriod {
			return fmt.Errorf("the call returned after %s, before the grace period ran out", att.elapsed)
		}
		if pid := readPID(pidFile); pid <= 0 || !processGone(pid) {
			return fmt.Errorf("plugin process %d still runs after the call", pid)
		}
		return nil
	}
	return nil
}

func (w *world) aPluginThatExitsAtOnceAfterItsReply() error {
	_, err := w.prepareScript("exits at once", "#!/bin/sh\nread line\n"+okReply+"echo finished >&2\nexit 0\n")
	return err
}

// theCallFinishes makes the call, which ends only when it returned the reply that the plugin wrote.
func (w *world) theCallFinishes(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		if err := att.run(ctx); err != nil {
			return err
		}
		if att.err != nil {
			return fmt.Errorf("call error = %w, want the reply the plugin wrote", att.err)
		}
		if string(att.reply.Result) != `{"ok":true}` {
			return fmt.Errorf("result = %s, want the reply", att.reply.Result)
		}
		return nil
	})
}

// theProcessIsNotKilled reads the last line of the plugin, which it writes only when no one killed it before it
// exited on its own, and checks that the host did not wait out the grace period.
func (w *world) theProcessIsNotKilled() error {
	return w.succeeded(func(att *attempt) error {
		if att.reply.Stderr != "finished\n" {
			return fmt.Errorf("stderr = %q, want the plugin's last line, written before its own exit", att.reply.Stderr)
		}
		if att.elapsed >= nearlyTheGracePeriod {
			return fmt.Errorf("the call waited %s for a plugin that had exited", att.elapsed)
		}
		return nil
	})
}

// aPluginWithChildren ignores the catchable signals, so only a kill that cannot be caught or ignored ends it and its
// child.
func (w *world) aPluginWithChildren() error {
	childPID := filepath.Join(w.tempDir(), "child")
	att, err := w.prepareScript("with children", "#!/bin/sh\ntrap '' TERM INT HUP\nsleep 300 &\n"+
		"echo $! > '"+childPID+"'\nsleep 300\n")
	if err != nil {
		return err
	}
	att.cfg.Timeout = 2 * time.Second
	att.killed = func() error { return isGone(childPID) }
	return nil
}

// theHostKillsThePlugin runs the call until its time limit, which is how the host comes to kill a plugin.
func (w *world) theHostKillsThePlugin(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		if err := att.run(ctx); err != nil {
			return err
		}
		return isTimeout(att.err)
	})
}

// unwired is the real process command with one of its pipes impossible to wire.
type unwired struct {
	plugin.Command

	pipe string
}

// errNoPipe is the failure of the pipe that cannot be wired.
var errNoPipe = errors.New("no pipe")

func (u unwired) StdinPipe() (io.WriteCloser, error) {
	if u.pipe == "input" {
		return nil, errNoPipe
	}
	return u.Command.StdinPipe()
}

func (u unwired) StdoutPipe() (io.ReadCloser, error) {
	if u.pipe == "output" {
		return nil, errNoPipe
	}
	return u.Command.StdoutPipe()
}

func (u unwired) StderrPipe() (io.ReadCloser, error) {
	if u.pipe == "error" {
		return nil, errNoPipe
	}
	return u.Command.StderrPipe()
}

// unwire prepares a call of the fixture plugin over the real disk and the real process command, whose pipe cannot be
// wired. No real file or folder makes a pipe fail on demand, so the command seam injects that one failure.
func (w *world) unwire(setup, pipe string) error {
	att, err := w.prepareHelper(setup, "env")
	if err != nil {
		return err
	}
	att.seams = plugin.Seams{NewCommand: func(path, dir string, env []string) plugin.Command {
		return unwired{Command: process.New(path, dir, env), pipe: pipe}
	}}
	return nil
}

func (w *world) aSetupThatFails(setup string) error {
	switch setup {
	case "copying the plugin":
		ref, err := contract.NewPluginRef(filepath.Join(w.tempDir(), "missing"), strings.Repeat("a", 64))
		if err != nil {
			return err
		}
		w.prepareConfig(setup, "env", configFor(ref))
		return nil
	case "creating the private folder":
		// The private folder is made in the temporary folder, so a missing one makes it fail.
		missing := filepath.Join(w.tempDir(), "missing")
		if _, err := w.prepareHelper(setup, "env"); err != nil {
			return err
		}
		return w.setenv("TMPDIR", missing)
	case "wiring the input pipe":
		return w.unwire(setup, "input")
	case "wiring the output pipe":
		return w.unwire(setup, "output")
	case "wiring the error pipe":
		return w.unwire(setup, "error")
	case "starting the process":
		// The copy is made executable, so the start fails only when the kernel cannot run the file: its interpreter
		// is missing. The copy and the pin check both pass first.
		_, err := w.prepareScript(setup, "#!/nonexistent-interpreter-9d1c/sh\nexit 0\n")
		return err
	default:
		return fmt.Errorf("no fault is prepared for the row %q", setup)
	}
}

func (w *world) failsWithTheStartError() error {
	return w.each(func(att *attempt) error {
		if _, ok := errors.AsType[plugin.StartError](att.err); !ok {
			return fmt.Errorf("call error = %s, want the start error", describe(att.err))
		}
		return nil
	})
}

// carriesTheStartCode checks the stable code that the CLI maps to exit status 2, never 126 or 127.
func (w *world) carriesTheStartCode() error {
	return w.each(func(att *attempt) error { return hasCode(att.err, plugin.StartFailedCode) })
}

// aPluginThatExitsAtOnce reads its request before it exits, so the host's write always lands. Without the read, an
// exit that wins the race turns the write into "the plugin closed its input", which is also a protocol error.
func (w *world) aPluginThatExitsAtOnce() error {
	att, err := w.prepareScript("exits at once", "#!/bin/sh\nread line\nexit 127\n")
	if err != nil {
		return err
	}
	att.rule = "the plugin answered nothing"
	return nil
}

// carriesTheProtocolCode checks the stable code that the CLI maps to exit status 2, so no child status shows as 127.
func (w *world) carriesTheProtocolCode() error {
	return w.each(func(att *attempt) error { return hasCode(att.err, plugin.ProtocolCode) })
}

func (w *world) aCallThatFails(failure string) error {
	switch failure {
	case "pin":
		ref, err := contract.NewPluginRef(helperPath, strings.Repeat("0", 64))
		if err != nil {
			return err
		}
		w.prepareConfig(failure, "env", configFor(ref))
		return nil
	case "protocol":
		_, err := w.prepareScript(failure, "#!/bin/sh\nexit 127\n")
		return err
	default:
		return w.aSetupThatFails("copying the plugin")
	}
}

func (w *world) reportsTheStableCode(failure string) error {
	codes := map[string]string{
		"pin":      plugin.PinMismatchCode,
		"protocol": plugin.ProtocolCode,
		"start":    plugin.StartFailedCode,
	}
	return w.each(func(att *attempt) error { return hasCode(att.err, codes[failure]) })
}
