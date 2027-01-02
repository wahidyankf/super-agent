package unit_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// otherBody is a plugin file whose bytes differ from the pinned ones.
const otherBody = "#!/bin/sh\necho v2\n"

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

func (w *world) bytesThatDifferFromThePin() error {
	att, err := w.prepareCall("other bytes", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.files.files[pluginPath] = []byte(otherBody)
	return nil
}

func (w *world) aFileReplacedAfterTheCheck() error {
	att, err := w.prepareCall("replaced file", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.files.onCopy = func(f *memFiles) {
		f.files[pluginPath] = []byte("#!/bin/sh\necho swapped\n")
	}
	return nil
}

func (w *world) theCheckedCopyRuns() error {
	return w.succeeded(func(att *attempt) error {
		if att.cmd.path != copyPath {
			return fmt.Errorf("the process ran %q, want the checked copy %q", att.cmd.path, copyPath)
		}
		if string(att.files.files[copyPath]) != string(pluginBody()) {
			return fmt.Errorf("the checked copy holds %q, want the pinned bytes", att.files.files[copyPath])
		}
		return nil
	})
}

func (w *world) aPluginThatNeverExits() error {
	att, err := w.prepareCall("never exits", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.cmd.holdWait = true
	att.seams.After = graceFires
	return nil
}

func (w *world) aPluginThatExitsAtOnceAfterItsReply() error {
	_, err := w.prepareCall("exits at once", okFrame(`{"ok":true}`))
	return err
}

// theCallFinishes makes the call, which ends only when it returned the reply that the plugin wrote.
func (w *world) theCallFinishes(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		att.run(ctx)
		if att.err != nil {
			return fmt.Errorf("call error = %w, want the reply", att.err)
		}
		if string(att.reply.Result) != `{"ok":true}` {
			return fmt.Errorf("result = %s, want the reply that the plugin wrote", att.reply.Result)
		}
		return nil
	})
}

func (w *world) theProcessIsNotKilled() error {
	return w.each(func(att *attempt) error {
		if kills := att.cmd.killed(); kills != 0 {
			return fmt.Errorf("process group kills = %d, want none for a plugin that exits", kills)
		}
		return nil
	})
}

// aPluginWithChildren stands for a plugin whose children hold it open: it stays silent until its group is killed.
func (w *world) aPluginWithChildren() error {
	att, err := w.prepareCall("with children", "")
	if err != nil {
		return err
	}
	att.cmd.holdStdout = true
	att.seams.After = fired
	return nil
}

// theHostKillsThePlugin runs the call until its time limit, which is how the host comes to kill a plugin.
func (w *world) theHostKillsThePlugin(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		att.run(ctx)
		return isTimeout(att.err)
	})
}

// setupFaults returns the fault that each row of the Examples table stands for.
func setupFaults() map[string]func(f *memFiles, c *fakeCommand) {
	boom := errors.New("boom")
	return map[string]func(f *memFiles, c *fakeCommand){
		"copying the plugin":          func(f *memFiles, _ *fakeCommand) { f.copyErr = boom },
		"creating the private folder": func(f *memFiles, _ *fakeCommand) { f.mkdirErr = boom },
		"wiring the input pipe":       func(_ *memFiles, c *fakeCommand) { c.stdinErr = boom },
		"wiring the output pipe":      func(_ *memFiles, c *fakeCommand) { c.stdoutErr = boom },
		"wiring the error pipe":       func(_ *memFiles, c *fakeCommand) { c.stderrErr = boom },
		"starting the process":        func(_ *memFiles, c *fakeCommand) { c.startErr = boom },
	}
}

func (w *world) aSetupThatFails(setup string) error {
	fault, ok := setupFaults()[setup]
	if !ok {
		return fmt.Errorf("no fault is prepared for the row %q", setup)
	}
	att, err := w.prepareCall(setup, okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	fault(att.files, att.cmd)
	return nil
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

func (w *world) aPluginThatExitsAtOnce() error {
	att, err := w.prepareCall("exits at once", "")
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
	att, err := w.prepareCall(failure, "")
	if err != nil {
		return err
	}
	switch failure {
	case "pin":
		att.files.files[pluginPath] = []byte(otherBody)
	case "start":
		att.files.copyErr = errors.New("boom")
	}
	return nil
}

func (w *world) reportsTheStableCode(failure string) error {
	codes := map[string]string{
		"pin":      plugin.PinMismatchCode,
		"protocol": plugin.ProtocolCode,
		"start":    plugin.StartFailedCode,
	}
	return w.each(func(att *attempt) error { return hasCode(att.err, codes[failure]) })
}
