package process

import (
	"errors"
	"io"
	"os"
	"syscall"
	"testing"
)

// TestNewCommandBuildsAGroupLeader checks the production factory without starting a process: building the command
// wires the copy, the private folder, the scrubbed environment, and the process-group flag, and the process is not
// started. The constructor performs no I/O, so the unit test runs it directly.
func TestNewCommandBuildsAGroupLeader(t *testing.T) {
	t.Parallel()

	concrete := New("/copy/plugin", "/private/1", []string{"K=v"})
	if concrete.Dir != "/private/1" {
		t.Fatalf("Dir = %q, want the private folder", concrete.Dir)
	}
	if len(concrete.Env) != 1 || concrete.Env[0] != "K=v" {
		t.Fatalf("Env = %q, want the scrubbed environment", concrete.Env)
	}
	if concrete.SysProcAttr == nil || !concrete.SysProcAttr.Setpgid {
		t.Fatal("the plugin must start as a process-group leader")
	}
	if concrete.Process != nil {
		t.Fatal("building the command must not start the process")
	}
	if concrete.Path != "/copy/plugin" {
		t.Fatalf("Path = %q, want the plugin copy", concrete.Path)
	}
	if concrete.WaitDelay != drainDelay {
		t.Fatalf("WaitDelay = %s, want the bound on a held error output", concrete.WaitDelay)
	}
}

// TestGroupEndsTheErrorOutput checks that the reader of StderrPipe ends both after a Wait and after a failed start,
// so the host's copy never outlives the command. Neither call starts a process: the Wait is refused because nothing
// started, and the start fails on the error the command already holds.
func TestGroupEndsTheErrorOutput(t *testing.T) {
	t.Parallel()

	refused := errors.New("refused")
	for name, end := range map[string]func(*Group) error{
		"wait": (*Group).Wait,
		"failed start": func(g *Group) error {
			g.Err = refused
			return g.Start()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			group := New("/copy/plugin", "/private/1", nil)
			output, err := group.StderrPipe()
			if err != nil {
				t.Fatalf("StderrPipe error = %v, want nil", err)
			}
			if err := end(group); err == nil {
				t.Fatal("the failure of the command did not surface")
			}
			if got, err := io.ReadAll(output); err != nil || len(got) != 0 {
				t.Fatalf("error output = %q, %v; want its end", got, err)
			}
		})
	}
}

// TestGroupWaitsWithoutAnErrorOutput checks that a command whose error output no one asked for still waits.
func TestGroupWaitsWithoutAnErrorOutput(t *testing.T) {
	t.Parallel()

	if err := New("/copy/plugin", "/private/1", nil).Wait(); err == nil {
		t.Fatal("Wait accepted a command that never started")
	}
}

// TestGroupKillGroupEndsTheGroup checks that the group kill signals the negative pid of the process with
// SIGKILL, which cannot be caught or ignored. The kill itself is stubbed; only the addressing is proved.
func TestGroupKillGroupEndsTheGroup(t *testing.T) {
	t.Parallel()

	var gotPid int
	var gotSignal syscall.Signal
	kill := func(pid int, sig syscall.Signal) error {
		gotPid, gotSignal = pid, sig
		return nil
	}
	concrete := New("/copy/plugin", "/private/1", nil)
	if concrete.kill == nil {
		t.Fatal("New must wire the real group kill")
	}
	concrete.kill = kill
	concrete.Process = &os.Process{Pid: 4242}
	if err := concrete.KillGroup(); err != nil {
		t.Fatalf("KillGroup error = %v, want nil", err)
	}
	if gotPid != -4242 || gotSignal != syscall.SIGKILL {
		t.Fatalf("kill targeted pid %d with signal %v, want group -4242 with SIGKILL", gotPid, gotSignal)
	}
}
