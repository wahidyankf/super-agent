// Package process is the process adapter of the plugin host: it builds the plugin command as a process-group
// leader and kills the whole group. Building a command starts no process; Start runs only in the integration tests.
package process

import (
	"os/exec"
	"syscall"
)

// Group is an exec.Cmd that kills its process group. The host starts every plugin as a group leader, so the kill
// ends the plugin and the work it spawned (P4).
type Group struct {
	*exec.Cmd

	kill func(pid int, sig syscall.Signal) error
}

// New builds the process for the plugin copy at path, in dir, with env as its whole environment. It runs the only
// os/exec call of the repository.
func New(path, dir string, env []string) *Group {
	// The host owns the lifetime: Call kills the whole process group on its time limit and on the end of the caller's
	// context, which a context kill of the leader alone would not do.
	cmd := exec.Command(path) //nolint:noctx // Call kills the whole process group on its deadline; a context kill would end the leader only.
	cmd.Dir, cmd.Env, cmd.SysProcAttr = dir, env, &syscall.SysProcAttr{Setpgid: true}
	return &Group{Cmd: cmd, kill: syscall.Kill}
}

// KillGroup ends the process group of the command with SIGKILL, which cannot be caught or ignored.
func (g *Group) KillGroup() error { return g.kill(-g.Process.Pid, syscall.SIGKILL) }
