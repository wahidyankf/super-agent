//go:build integration

package integration_test

import (
	"bytes"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// outlineState is the Outline command and the Outline stub of one scenario, and the CA file written.
type outlineState struct {
	command outlineCommandState

	stub *outlinestub.Stub
	path string
}

// registerOutlineSteps binds the steps of the Outline API stub that cross a boundary of the machine.
func (w *world) registerOutlineSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub started over TLS$`, func() { w.outline.stub = outlinestub.Start(w.t) })
	bind.When(`^the caller writes the certificate of the stub to a file$`, w.writesTheCAFile)
	bind.Then(`^the file holds the PEM certificate and the file is readable by its owner only$`, w.holdsAnOwnerOnlyCertificate)
}

func (w *world) writesTheCAFile() error {
	path, err := w.outline.stub.WriteCAFile(w.t.TempDir())
	if err != nil {
		return fmt.Errorf("write the CA file: %w", err)
	}
	w.outline.path = path
	return nil
}

func (w *world) holdsAnOwnerOnlyCertificate() error {
	data, err := os.ReadFile(w.outline.path)
	if err != nil {
		return fmt.Errorf("read the CA file: %w", err)
	}
	want, err := w.outline.stub.CAPEM()
	if err != nil {
		return fmt.Errorf("read the PEM of the stub: %w", err)
	}
	if !bytes.Equal(data, want) {
		return errors.New("the CA file does not hold the certificate of the stub")
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("the CA file does not hold a PEM certificate")
	}
	info, err := os.Stat(w.outline.path)
	if err != nil {
		return fmt.Errorf("stat the CA file: %w", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		return fmt.Errorf("the CA file mode is %o, want owner only 600", mode)
	}
	return nil
}
