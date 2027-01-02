package unit_test

import (
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

// The TLS name itself is proven at the integration level, where a real handshake checks it. Here the request's Host
// header and its Bearer key are checked on the in-memory connection.

// registerTLSSteps binds tls-connections.feature.
func (w *world) registerTLSSteps(bind *bddsuite.Binder) {
	bind.Given(`^a local TLS server that trusts the endpoint host and a gateway configured with its certificate$`, w.sample)
	bind.Given(`^a local TLS server whose certificate the client does not trust$`, w.anUntrustedServer)
	bind.When(`^the caller runs a read$`, w.makesACall)
	bind.Then(`^the TLS name and the Host header are the endpoint host$`, w.hostHeaderIsTheEndpointHost)
	bind.Then(`^the server accepts the Bearer key$`, w.serverAcceptsTheKey)
	bind.Then(`^the TLS handshake fails$`, w.failsAsUnreachable)
	bind.Then(`^the server receives no request and no key$`, w.noRequestIsSent)
}

// anUntrustedServer gives the gateway a connection whose handshake fails before the server sees anything.
func (w *world) anUntrustedServer() error {
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
	_, err := w.over("failed handshake", handshakeRT{}, staticCreds{}, stub)
	return err
}

// onlyRequest runs check on the one request that the server of a successful call received.
func (w *world) onlyRequest(check func(kiwistub.Request) error) error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.stub.Requests()
		if len(requests) != 1 {
			return fmt.Errorf("%d requests were sent, want 1", len(requests))
		}
		return check(requests[0])
	})
}

func (w *world) hostHeaderIsTheEndpointHost() error {
	return w.onlyRequest(func(request kiwistub.Request) error {
		if request.Host != testHost {
			return fmt.Errorf("the Host header is %q, want %q", request.Host, testHost)
		}
		return nil
	})
}

func (w *world) serverAcceptsTheKey() error {
	return w.onlyRequest(func(request kiwistub.Request) error {
		if !request.AuthOK {
			return errors.New("the server did not accept the Bearer key")
		}
		return nil
	})
}
