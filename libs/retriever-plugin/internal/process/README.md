# internal/process

The process adapter of the plugin host. `New` builds the command for the plugin copy, in its private folder and with
the scrubbed environment as its whole environment, as a process-group leader. It holds the only `os/exec` call of the
repository. `Group.KillGroup` sends `SIGKILL` to the whole group, so a kill ends the plugin and every process it
started.

`Group.Wait` ends the reader of `Group.StderrPipe` only after it took all the error output, where `exec.Cmd.Wait`
closes the pipe at the exit of the process. A child of the plugin that keeps the output open delays `Wait` by one
second at most.

Building a command starts no process. `process_internal_test.go` checks the built command, the kill with a fake
signal call, and the end of the error output. Only integration-tagged tests start a real plugin.
