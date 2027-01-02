//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// loopbackBase is a loopback base address that the seam accepts.
const loopbackBase = "https://127.0.0.1:9443"

// build is one client that the caller built from a base address and the bytes of a CA file.
type build struct {
	base   string
	client *http.Client
	err    error
}

// registerSeamSteps binds test-seam.feature.
func (w *world) registerSeamSteps(bind *bddsuite.Binder) {
	bind.Given(`^a CA file that holds one certificate$`, w.aCAFileWithACertificate)
	bind.Given(`^a CA file that holds no certificate$`, w.aCAFileWithNoCertificate)
	bind.Given(`^a base address that names a remote host$`, w.aRemoteBaseAddress)
	bind.When(`^the caller builds the client from the file$`, w.buildsFromTheFile)
	bind.When(`^the caller builds the client from the base address and the file$`, w.buildsFromTheBaseAndTheFile)
	bind.Then(`^the client trusts only the certificate of the file$`, w.clientReachesTheServer)
	bind.Then(`^the client refuses redirects$`, w.clientRefusesRedirects)
	bind.Then(`^the build fails$`, w.buildFails)
	bind.Then(`^the message does not show the path of the file$`, w.messageShowsNoPath)
	bind.Then(`^no client is returned$`, w.noClientIsReturned)
}

// writeCAFile writes content to a file of the scenario's own directory, and reads it back as the caller would.
func (w *world) writeCAFile(name string, content []byte) error {
	directory, err := os.MkdirTemp("", "kiwi-ca-")
	if err != nil {
		return fmt.Errorf("create the directory: %w", err)
	}
	w.closers = append(w.closers, func() error { return os.RemoveAll(directory) })
	w.path = filepath.Join(directory, name)
	if err = os.WriteFile(w.path, content, 0o600); err != nil {
		return fmt.Errorf("write the CA file: %w", err)
	}
	w.certificate, err = os.ReadFile(w.path)
	if err != nil {
		return fmt.Errorf("read the CA file: %w", err)
	}
	return nil
}

// aCAFileWithACertificate writes the certificate of a running server, which the built client is to reach.
func (w *world) aCAFileWithACertificate(ctx context.Context) error {
	subject, err := w.served(ctx, "server of the certificate", sampleDataset())
	if err != nil {
		return err
	}
	return w.writeCAFile("ca.pem", subject.server.CA)
}

func (w *world) aCAFileWithNoCertificate() error {
	return w.writeCAFile("not-a-certificate.pem", []byte("not a certificate"))
}

func (w *world) aRemoteBaseAddress() {
	w.bases = []string{"https://example.test:9443"}
}

// buildsFromTheFile builds for the server of the certificate when the scenario runs one.
func (w *world) buildsFromTheFile() {
	base := loopbackBase
	if len(w.trials) == 1 {
		base = w.trials[0].server.Base
	}
	w.bases = []string{base}
	w.buildsFromTheBaseAndTheFile()
}

func (w *world) buildsFromTheBaseAndTheFile() {
	for _, base := range w.bases {
		client, err := kiwi.ClientFromPEM(base, w.certificate)
		w.builds = append(w.builds, build{base: base, client: client, err: err})
	}
}

// eachBuild runs check on every build, and fails when the caller built none.
func (w *world) eachBuild(check func(build) error) error {
	if len(w.builds) == 0 {
		return errors.New("the caller built no client")
	}
	for _, built := range w.builds {
		if err := check(built); err != nil {
			return fmt.Errorf("%s: %w", built.base, err)
		}
	}
	return nil
}

// clientReachesTheServer shows that the client completes a real handshake with the certificate of the file.
func (w *world) clientReachesTheServer(ctx context.Context) error {
	return w.eachBuild(func(built build) error {
		if built.err != nil {
			return fmt.Errorf("ClientFromPEM: %w", built.err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, built.base+kiwistub.Endpoint, nil)
		if err != nil {
			return fmt.Errorf("build the request: %w", err)
		}
		resp, err := built.client.Do(req)
		if err != nil {
			return fmt.Errorf("the client did not reach the server over TLS: %w", err)
		}
		if err := resp.Body.Close(); err != nil {
			return fmt.Errorf("close the reply: %w", err)
		}
		return nil
	})
}

func (w *world) clientRefusesRedirects() error {
	return w.eachBuild(func(built build) error {
		if built.err != nil {
			return fmt.Errorf("ClientFromPEM: %w", built.err)
		}
		if err := built.client.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
			return fmt.Errorf("the client follows redirects: %s", describe(err))
		}
		return nil
	})
}

// buildFails also requires that a failed build hands no client back.
func (w *world) buildFails() error {
	return w.eachBuild(func(built build) error {
		if built.err == nil || built.client != nil {
			return errors.New("the build was accepted")
		}
		return nil
	})
}

func (w *world) messageShowsNoPath() error {
	return w.eachBuild(func(built build) error {
		if built.err == nil || strings.Contains(built.err.Error(), w.path) {
			return fmt.Errorf("the refusal %s must not show the CA file path", describe(built.err))
		}
		return nil
	})
}

func (w *world) noClientIsReturned() error {
	return w.eachBuild(func(built build) error {
		if built.client != nil {
			return errors.New("a client was returned")
		}
		return nil
	})
}
