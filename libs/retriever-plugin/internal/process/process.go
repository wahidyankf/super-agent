// Package process is the process adapter of the plugin host: it builds the plugin command as a process-group
// leader, kills the whole group, and hands over all of the error output before Wait ends it. Building a command
// starts no process; only the integration tests start a real one.
package process

import (
	"io"
	"os/exec"
	"syscall"
	"time"
)

// drainDelay bounds how long Wait still reads the error output after the plugin exited. What the plugin wrote is in
// the pipe by then, so only a child it left behind with the pipe open makes Wait use the whole delay.
const drainDelay = time.Second

// Group is an exec.Cmd that kills its process group. The host starts every plugin as a group leader, so the kill
// ends the plugin and the work it spawned (P4).
type Group struct {
	*exec.Cmd

	kill func(pid int, sig syscall.Signal) error
	// errorOutput is the write end behind StderrPipe, or nil when no one asked for the error output.
	errorOutput *io.PipeWriter
}

// New builds the process for the plugin copy at path, in dir, with env as its whole environment. It runs the only
// os/exec call of the repository.
func New(path, dir string, env []string) *Group {
	// The host owns the lifetime: Call kills the whole process group on its time limit and on the end of the caller's
	// context, which a context kill of the leader alone would not do.
	cmd := exec.Command(path) //nolint:noctx // Call kills the whole process group on its deadline; a context kill would end the leader only.
	cmd.Dir, cmd.Env, cmd.SysProcAttr = dir, env, &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = drainDelay
	return &Group{Cmd: cmd, kill: syscall.Kill, errorOutput: nil}
}

// StderrPipe returns the error output of the command. It replaces exec.Cmd.StderrPipe, whose Wait closes the pipe as
// soon as the process exits and so loses what was not read yet. Here Wait ends the reader only after it took
// everything. The caller reads until the reader ends, or Wait blocks.
func (g *Group) StderrPipe() (io.ReadCloser, error) {
	reader, writer := io.Pipe()
	g.Stderr, g.errorOutput = writer, writer
	return reader, nil
}

// Start starts the process. A failed start ends the error output, because no Wait follows it.
func (g *Group) Start() error {
	err := g.Cmd.Start()
	if err != nil {
		g.endErrorOutput()
	}
	return err //nolint:wrapcheck // the host maps every start failure onto its own StartError.
}

// Wait reaps the process. It returns once the error output was handed to the reader of StderrPipe, or drainDelay
// after the exit when another process still holds that output open.
func (g *Group) Wait() error {
	err := g.Cmd.Wait()
	g.endErrorOutput()
	return err //nolint:wrapcheck // the status is the one exec.Cmd reports; the host only reaps with it.
}

// endErrorOutput ends the reader of StderrPipe with io.EOF. A pipe writer's Close never fails.
func (g *Group) endErrorOutput() {
	if g.errorOutput != nil {
		_ = g.errorOutput.Close() //nolint:errcheck // io.PipeWriter.Close always returns nil.
	}
}

// KillGroup ends the process group of the command with SIGKILL, which cannot be caught or ignored.
func (g *Group) KillGroup() error { return g.kill(-g.Process.Pid, syscall.SIGKILL) }
