package unit_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// registerGatewayFailureSteps binds the steps about failures through the gateway, its identity, and its ports.
func (w *world) registerGatewayFailureSteps(bind *bddsuite.Binder) {
	bind.Given(`^a plugin call that fails with a (pin mismatch|protocol|timeout) failure$`, w.aFailingPluginCall)
	bind.When(`^the caller calls each gateway method$`, w.callsEachGatewayMethod)
	bind.Then(`^each method returns the (pin mismatch|protocol|timeout) failure unchanged$`, w.eachMethodReturns)
	bind.Given(`^a plugin that never answers through the gateway$`, w.aSilentPluginThroughTheGateway)
	bind.When(`^the caller makes a gateway call$`, w.call)
	bind.Then(`^the call fails with the timeout and exit status 124$`, w.failsWithTheTimeoutAndStatus124)
	bind.Given(`^a source with an identity that the gateway resolves to an address$`, w.anIdentityTheGatewayResolves)
	bind.Then(`^the plugin receives the address and the identity variables$`, w.receivesTheAddressAndIdentity)
	bind.Given(`^the plugin gateway$`, w.thePluginGateway)
	bind.When(`^the caller checks its ports$`, w.checksItsPorts)
	bind.Then(`^the gateway serves the same three ports as the engine$`, w.servesThreePorts)
}

// silent returns a fake process that writes nothing until it is killed.
func silent() *fakeCommand {
	cmd := newFakeCommand("")
	cmd.holdStdout = true
	return cmd
}

func (w *world) aFailingPluginCall(failure string) error {
	build := answering("")
	if failure == "timeout" {
		build = silent
	}
	att, err := w.prepareGateway(failure, false, build)
	if err != nil {
		return err
	}
	switch failure {
	case "pin mismatch":
		att.files.files[pluginPath] = []byte("#!/bin/sh\necho v2\n")
	case "timeout":
		att.gateway.Seams.After = fired
	}
	return nil
}

func (w *world) callsEachGatewayMethod(ctx context.Context) error {
	collection, collectionErr := contract.NewCollectionID("col-1")
	document, documentErr := contract.NewDocumentID("doc-1")
	if err := errors.Join(collectionErr, documentErr); err != nil {
		return err
	}
	args := contract.NewArgs(nil)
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

func (w *world) aSilentPluginThroughTheGateway() error {
	att, err := w.prepareGateway("silent plugin", false, silent)
	if err != nil {
		return err
	}
	att.gateway.Seams.After = fired
	return nil
}

func (w *world) failsWithTheTimeoutAndStatus124() error {
	return w.each(func(att *attempt) error { return isTimeout(att.err) })
}

func (w *world) anIdentityTheGatewayResolves() error {
	_, err := w.prepareGateway("identity", true, answering(okFrame(`{"collections":[]}`)))
	return err
}

func (w *world) receivesTheAddressAndIdentity() error {
	return w.succeeded(func(att *attempt) error {
		want := []string{"EXAMPLE_WIKI_API_KEY=" + sentinel, "EXAMPLE_WIKI_EMAIL=name@example.test"}
		if len(*att.started) != 1 {
			return fmt.Errorf("processes = %d, want one", len(*att.started))
		}
		if env := (*att.started)[0].env; !reflect.DeepEqual(env, want) {
			return fmt.Errorf("plugin environment = %q, want the credential and the resolved address", env)
		}
		return nil
	})
}

func (w *world) thePluginGateway() error {
	w.gateway = &plugin.Gateway{}
	return nil
}

func (w *world) checksItsPorts() error {
	w.ports = servedPorts(w.gateway)
	return nil
}

func (w *world) servesThreePorts() error {
	if len(w.ports) != 3 {
		return fmt.Errorf("ports checked = %d, want 3", len(w.ports))
	}
	for port, served := range w.ports {
		if !served {
			return fmt.Errorf("the gateway does not serve %s", port)
		}
	}
	return nil
}
