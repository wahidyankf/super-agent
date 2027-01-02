package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-connector-kiwi/kiwi"
)

// loopbackBase is the base address of the test server that the seam accepts.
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
	bind.Given(`^a base address that names a remote host$`, w.remoteBaseAddresses)
	bind.When(`^the caller builds the client from the file$`, w.buildsFromTheFile)
	bind.When(`^the caller builds the client from the base address and the file$`, w.buildsFromTheBaseAndTheFile)
	bind.Then(`^the client trusts only the certificate of the file$`, w.clientTrustsItsOwnPool)
	bind.Then(`^the client refuses redirects$`, w.clientRefusesRedirects)
	bind.Then(`^the build fails$`, w.buildFails)
	bind.Then(`^the message does not show the path of the file$`, w.messageShowsNoPath)
	bind.Then(`^no client is returned$`, w.noClientIsReturned)
}

func (w *world) aCAFileWithACertificate() error {
	certificate, err := trustedCertificatePEM()
	w.certificate = certificate
	return err
}

func (w *world) aCAFileWithNoCertificate() {
	w.certificate = []byte("not a certificate")
}

// remoteBaseAddresses names hosts that are not a loopback address, a loopback name included.
func (w *world) remoteBaseAddresses() {
	w.bases = []string{"https://example.test:9443", "https://198.51.100.5:9443", "https://localhost:9443"}
}

func (w *world) buildsFromTheFile() {
	client, err := kiwi.ClientFromPEM(loopbackBase, w.certificate)
	w.builds = append(w.builds, build{base: loopbackBase, client: client, err: err})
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

func (w *world) clientTrustsItsOwnPool() error {
	return w.eachBuild(func(built build) error {
		if built.err != nil {
			return fmt.Errorf("ClientFromPEM: %w", built.err)
		}
		transport, ok := built.client.Transport.(*http.Transport)
		if !ok || transport.TLSClientConfig == nil || transport.TLSClientConfig.RootCAs == nil {
			return errors.New("the client does not trust a certificate pool of its own")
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

// messageShowsNoPath checks that the refusal names the variable of the file and never a path.
func (w *world) messageShowsNoPath() error {
	return w.eachBuild(func(built build) error {
		if built.err == nil || strings.Contains(built.err.Error(), "/private/ca.pem") || !strings.Contains(built.err.Error(), kiwi.CAFileEnv) {
			return fmt.Errorf("the refusal %s must name the variable and no path", describe(built.err))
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
