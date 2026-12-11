package process

import (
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
