package cli

import (
	"context"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// Exit statuses of retriever mcp, from the exit-status contract. A client that closes its input ends the server with 0.
// An interrupt ends it with 130 and SIGTERM with 143, as the shell reports a signal, but as explicit statuses, so the
// process is not killed by the signal and a blocked read on standard input cannot hold it up.
const (
	mcpExitOK        = 0
	mcpExitNotDone   = 2
	mcpExitInterrupt = 130
	mcpExitTerm      = 143
)

// mcpResources returns the resources that the --tools flag names, or nil when the flag is absent, so the server offers
// every resource. A value that names no resource, an empty value, an empty entry, and an unknown word are usage errors,
// and the message lists the valid resources.
func mcpResources(inv *invocation) ([]string, error) {
	raw, ok := inv.values["--tools"]
	if !ok {
		return nil, nil
	}
	resources, err := operations.ParseResources(raw)
	if err != nil {
		return nil, usageError{msg: fmt.Sprintf("invalid value for --tools: %v", err)}
	}
	return resources, nil
}

// runMCP serves the MCP protocol on the process's standard input and output. A usage error or a setup error ends the
// command with status 2 before anything is written to standard output. Interrupt and SIGTERM end the session with their
// statuses.
func runMCP(inv *invocation) error {
	rtm := inv.rt
	resources, err := mcpResources(inv)
	if err != nil {
		return exitStatusError{code: mcpExitNotDone, err: err}
	}
	if rtm.setupErr != nil {
		return exitStatusError{code: mcpExitNotDone, err: setupError{err: rtm.setupErr}}
	}
	if rtm.mcp == nil {
		return exitStatusError{code: mcpExitNotDone, err: errNotConfigured}
	}

	ctx, stop := withSignals(rtm.ctx, rtm.notify, rtm.stop)
	defer stop()

	done := make(chan error, 1)
	go func() { done <- rtm.mcp(ctx, resources, rtm.stdin, rtm.stdout) }()

	// A signal wins over the session's own end: the session may end as a result of the same cancellation, and the status
	// must still name the signal. The session is not waited for, because a blocked read on standard input cannot hold it.
	// A context cancelled without a signal ends the session with status 2 whichever arm select picks: a session that
	// returns nil just as its context is cancelled must not be read as a clean end.
	var ended error
	select {
	case ended = <-done:
	case <-ctx.Done():
	}
	if code, ok := endedBySignal(ctx); ok {
		return exitStatusError{code: code, err: nil}
	}
	if ended == nil && ctx.Err() != nil {
		ended = fmt.Errorf("the session was cancelled: %w", context.Cause(ctx))
	}
	if ended != nil {
		return exitStatusError{code: mcpExitNotDone, err: ended}
	}
	return exitStatusError{code: mcpExitOK, err: nil}
}
