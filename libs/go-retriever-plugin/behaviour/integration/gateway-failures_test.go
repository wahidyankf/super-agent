//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// silentScript never answers.
const silentScript = "#!/bin/sh\nsleep 300\n"

// registerGatewayFailureSteps binds the steps about failures through the gateway and its identity.
func (w *world) registerGatewayFailureSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin call that fails with a (pin mismatch|protocol|timeout) failure$`, w.aFailingPluginCall)
	bind.When(`^the caller calls each gateway method$`, w.callsEachGatewayMethod)
	bind.Then(`^each method returns the (pin mismatch|protocol|timeout) failure unchanged$`, w.eachMethodReturns)
	bind.Given(`^a plugin that never answers through the gateway$`, w.aSilentPluginThroughTheGateway)
	bind.When(`^the caller makes a gateway call$`, w.call)
	bind.Then(`^the call fails with the timeout and exit status 124$`, w.failsWithTheTimeout)
	bind.Given(`^a source with an identity that the gateway resolves to an address$`, w.anIdentityTheGatewayResolves)
	bind.Then(`^the plugin receives the address and the identity variables$`, w.receivesTheAddressAndIdentity)
}

func (w *world) aFailingPluginCall(failure string) error {
	switch failure {
	case "pin mismatch":
		wrongPin, err := contract.NewPluginRef(helperPath, strings.Repeat("0", 64))
		if err != nil {
			return err
		}
		_, err = w.prepareGateway(failure, wrongPin, false, &fixedCredentials{})
		return err
	case "protocol":
		_, err := w.prepareGatewayScript(failure, "#!/bin/sh\nexit 127\n", false, &fixedCredentials{})
		return err
	default:
		return w.aSilentPluginThroughTheGateway()
	}
}

func (w *world) aSilentPluginThroughTheGateway() error {
	att, err := w.prepareGatewayScript("silent plugin", silentScript, false, &fixedCredentials{})
	if err != nil {
		return err
	}
	att.gateway.Timeout = 300 * time.Millisecond
	return nil
}

func (w *world) callsEachGatewayMethod(ctx context.Context) error {
	collection, collectionErr := contract.NewCollectionID("col-1")
	document, documentErr := contract.NewDocumentID("doc-1")
	if err := errors.Join(collectionErr, documentErr); err != nil {
		return err
	}
	args := contract.NewArgs(map[string]any{"documentId": "doc-1"})
	return w.each(func(att *attempt) error {
		_, list := att.gateway.ListCollections(ctx)
		_, tree := att.gateway.CollectionTree(ctx, collection)
		_, doc := att.gateway.Document(ctx, document)
		_, read := att.gateway.Read(ctx, contract.OpDocumentsGet, args)
		_, write := att.gateway.Write(ctx, contract.OpDocumentsGet, args)
		att.methodErrs = map[string]error{
			"ListCollections": list, "CollectionTree": tree, "Document": doc, "Read": read, "Write": write,
		}
		return nil
	})
}

// isFailure reports whether err is the failure of the plugin call that the Examples row names.
func isFailure(err error, failure string) bool {
	var (
		pin      plugin.PinMismatchError
		protocol plugin.ProtocolError
		timeout  plugin.TimeoutError
	)
	switch failure {
	case "pin mismatch":
		return errors.As(err, &pin)
	case "protocol":
		return errors.As(err, &protocol)
	default:
		return errors.As(err, &timeout)
	}
}

func (w *world) eachMethodReturns(failure string) error {
	return w.each(func(att *attempt) error {
		if len(att.methodErrs) != 5 {
			return fmt.Errorf("methods called = %d, want all five", len(att.methodErrs))
		}
		for method, err := range att.methodErrs {
			if !isFailure(err, failure) {
				return fmt.Errorf("%s error = %s, want the %s failure unchanged", method, describe(err), failure)
			}
		}
		return nil
	})
}

// anIdentityTheGatewayResolves keeps the environment that the plugin received in a file.
func (w *world) anIdentityTheGatewayResolves() error {
	envFile := filepath.Join(w.tempDir(), "env.txt")
	att, err := w.prepareGatewayScript("identity", "#!/bin/sh\nread line\nenv > '"+envFile+"'\n"+
		"printf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"collections\":[]}}'\n",
		true, &fixedCredentials{})
	if err != nil {
		return err
	}
	att.path = envFile
	return nil
}

func (w *world) receivesTheAddressAndIdentity() error {
	return w.succeeded(func(att *attempt) error {
		data, err := os.ReadFile(att.path)
		if err != nil {
			return fmt.Errorf("read the environment the plugin received: %w", err)
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		for _, want := range []string{"EXAMPLE_WIKI_API_KEY=" + sentinel, "EXAMPLE_WIKI_EMAIL=name@example.test"} {
			if !slices.Contains(lines, want) {
				return fmt.Errorf("plugin environment %q lacks %q", lines, want)
			}
		}
		return nil
	})
}
