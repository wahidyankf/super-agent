//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// registerTLSSteps binds tls-connections.feature.
func (w *world) registerTLSSteps(bind *bddsuite.Binder) {
	bind.Given(`^a local TLS server that trusts the endpoint host and a gateway configured with its certificate$`, w.sample)
	bind.Given(`^a local TLS server whose certificate the client does not trust$`, w.anUntrustedServer)
	bind.When(`^the caller runs a read$`, w.makesACall)
	bind.Then(`^the TLS name and the Host header are the endpoint host$`, w.tlsNameAndHostAreTheEndpointHost)
	bind.Then(`^the server accepts the Bearer key$`, w.serverAcceptsTheKey)
	bind.Then(`^the TLS handshake fails$`, w.failsAsUnreachable)
	bind.Then(`^the server receives no request and no key$`, w.serverReceivesNothing)
}

// anUntrustedServer gives the gateway a client that does not trust the certificate of the running server.
func (w *world) anUntrustedServer(ctx context.Context) error {
	srv, err := w.serve(ctx, sampleDataset(), nil)
	if err != nil {
		return err
	}
	gateway, err := untrustingGateway(srv.Base)
	if err != nil {
		return err
	}
	w.add(&trial{name: "untrusted certificate", gw: gateway, server: srv})
	return nil
}

func (w *world) tlsNameAndHostAreTheEndpointHost() error {
	return w.succeeded(func(subject *trial) error {
		seen := subject.server.Log.all()
		if len(seen) != 1 {
			return fmt.Errorf("%d requests reached the server, want 1", len(seen))
		}
		if seen[0].ServerName != testHost || seen[0].Host != testHost || !seen[0].Secure {
			return fmt.Errorf("the TLS name is %q and the Host header is %q, want %q for both over TLS", seen[0].ServerName, seen[0].Host, testHost)
		}
		return nil
	})
}

func (w *world) serverAcceptsTheKey() error {
	return w.succeeded(func(subject *trial) error {
		requests := subject.server.Stub.Requests()
		if len(requests) != 1 || !requests[0].AuthOK {
			return errors.New("the server did not accept the Bearer key")
		}
		return nil
	})
}

func (w *world) serverReceivesNothing() error {
	return w.each(func(subject *trial) error {
		if n := subject.sent(); n != 0 {
			return fmt.Errorf("%d requests reached the server, want none", n)
		}
		if n := len(subject.server.Stub.Requests()); n != 0 {
			return fmt.Errorf("the server recorded %d requests with a key, want none", n)
		}
		return nil
	})
}
