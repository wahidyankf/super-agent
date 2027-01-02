//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

const kiwiKey = "EXAMPLE_KEY"

// kiwiState is the Kiwi command and the Kiwi stub of one scenario, and the client made from the stub.
type kiwiState struct {
	command kiwiCommandState

	stub   *kiwistub.Stub
	client *http.Client
}

// startKiwi starts the stub, and closes it after the scenario.
func (w *world) startKiwi() error {
	stub := w.kiwi.stub
	if err := stub.Start(); err != nil {
		return fmt.Errorf("start the stub: %w", err)
	}
	w.undo = append(w.undo, func() error {
		stub.Close()
		return nil
	})
	return nil
}

// registerKiwiSteps binds the steps of the Kiwi TCMS stub that cross a boundary of the machine.
func (w *world) registerKiwiSteps(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub with the key "([^"]*)"$`, func(key string) { w.kiwi.stub = kiwistub.New(key) })
	bind.Given(`^the Kiwi stub that is started$`, func() error {
		w.kiwi.stub = kiwistub.New(kiwiKey)
		return w.startKiwi()
	})
	bind.When(`^the caller starts the stub$`, w.startKiwi)
	bind.When(`^the caller makes a client from the stub$`, w.makesAClient)
	bind.Then(`^the stub listens on a loopback address over TLS and its certificate covers the catalog hosts$`, w.listensAndCovers)
	bind.Then(`^the client connects to the stub and an other TLS server is refused$`, w.clientTrustsTheStubOnly)
}

func (w *world) listensAndCovers() error {
	stub := w.kiwi.stub
	if !strings.HasPrefix(stub.URL(), "https://127.0.0.1:") {
		return fmt.Errorf("the stub URL %q is not a loopback TLS address", stub.URL())
	}
	block, _ := pem.Decode(stub.CAPEM())
	if block == nil {
		return errors.New("the CA file holds no PEM certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse the certificate: %w", err)
	}
	for _, host := range append([]string{"127.0.0.1"}, kiwistub.CatalogHosts()...) {
		if err := leaf.VerifyHostname(host); err != nil {
			return fmt.Errorf("the certificate does not cover %s: %w", host, err)
		}
	}
	return nil
}

func (w *world) makesAClient() error {
	client, err := w.kiwi.stub.Client()
	if err != nil {
		return fmt.Errorf("make the client: %w", err)
	}
	w.kiwi.client = client
	return nil
}

// clientTrustsTheStubOnly connects the client to the stub, and then to a TLS server that is not the stub.
func (w *world) clientTrustsTheStubOnly() error {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "Product.filter", "params": map[string]any{"query": map[string]any{}},
	})
	if err != nil {
		return fmt.Errorf("encode the call: %w", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.kiwi.stub.URL()+kiwistub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+kiwiKey)
	resp, err := w.kiwi.client.Do(req)
	if err != nil {
		return fmt.Errorf("the client did not connect to the stub: %w", err)
	}
	if err := drain(resp); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the stub answered %d, want 200", resp.StatusCode)
	}
	return w.refusesAnOtherServer()
}

func (w *world) refusesAnOtherServer() error {
	other := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	resp, err := getWithContext(w.kiwi.client, other.URL)
	if err == nil {
		return errors.Join(errors.New("the client trusted a TLS server that is not the stub"), drain(resp))
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		return fmt.Errorf("the other server was refused with %w, want an unknown certificate authority", err)
	}
	return nil
}
