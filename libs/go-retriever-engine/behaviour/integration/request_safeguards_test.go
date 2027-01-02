//go:build integration

package integration_test

import (
	"net/http"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerRequestSafeguardSteps binds the steps of request-safeguards.feature that run at this level.
func (w *world) registerRequestSafeguardSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose source answers with a redirect to another host$`, w.aReadRedirectedToAnotherHost)
	bind.Then(`^the read fails with the redirect error$`, w.theReadFailsRedirected)
}

// redirecting answers with a redirect to the location.
func redirecting(location string) http.HandlerFunc {
	return func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Location", location)
		rw.WriteHeader(http.StatusFound)
	}
}

func (w *world) aReadRedirectedToAnotherHost() error {
	return w.serveAllowed("20", redirecting("https://elsewhere.example.test/v1/docs/doc-1"))
}

func (w *world) theReadFailsRedirected() error {
	return w.failedWith(contract.ErrRedirected)
}
