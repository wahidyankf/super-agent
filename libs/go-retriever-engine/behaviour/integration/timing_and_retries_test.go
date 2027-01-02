//go:build integration

package integration_test

import (
	"net/http"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerTimingSteps binds the steps of timing-and-retries.feature that run at this level.
func (w *world) registerTimingSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose spec lowers the time limit and a request that stalls$`, w.aReadWithALoweredLimitThatStalls)
	bind.Then(`^the read fails as timed out with exit status 124$`, w.theReadExitsTimedOut)
}

// aReadWithALoweredLimitThatStalls starts a server that holds each request until the scenario ends.
func (w *world) aReadWithALoweredLimitThatStalls() error {
	release := make(chan struct{})
	if err := w.serveAllowed("1", func(http.ResponseWriter, *http.Request) { <-release }); err != nil {
		return err
	}
	// The release runs before the server closes, which waits for its handlers.
	w.undo = append(w.undo, func() error {
		close(release)
		return nil
	})
	return nil
}
