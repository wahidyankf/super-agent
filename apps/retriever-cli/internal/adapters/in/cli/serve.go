package cli

import (
	"fmt"
	"strconv"
)

// maxPort is the highest TCP port number.
const maxPort = 65535

// errPortRange reports a --port value outside the TCP port range.
var errPortRange = usageError{msg: fmt.Sprintf("port must be between 0 and %d", maxPort)}

// serveGraphQL runs the GraphQL server until SIGINT or SIGTERM, then shuts it down. Its one stdout line names the
// address it listens on, which is useful when --port 0 picks a free port.
func serveGraphQL(inv *invocation) error {
	rtm := inv.rt
	port := 0
	if v, ok := inv.values["--port"]; ok {
		count, err := strconv.Atoi(v)
		if err != nil {
			return usageError{msg: "invalid value for --port: " + v}
		}
		if count < 0 || count > maxPort {
			return errPortRange
		}
		port = count
	}
	if rtm.setupErr != nil {
		return setupError{err: rtm.setupErr}
	}
	if rtm.serve == nil {
		return errNotConfigured
	}

	ctx, stop := withSignals(rtm.ctx, rtm.notify, rtm.stop)
	defer stop()
	listening := false
	err := rtm.serve(ctx, port, func(addr string) {
		listening = true
		printf(rtm.out, "retriever serve listening on %s\n", addr)
	})
	if code, ok := endedBySignal(ctx); ok {
		// The listener shut down because a signal ended the session, so the status names the signal, as mcp does.
		return exitStatusError{code: code, err: nil}
	}
	if err != nil && !listening {
		// The listener never came up, so the environment refused the start before any work began (exit status 125).
		return refusedError{err: fmt.Errorf("could not listen on the loopback address: %w", err)}
	}
	return err
}
