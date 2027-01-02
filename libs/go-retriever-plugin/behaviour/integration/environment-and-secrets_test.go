//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The two faults of a credential that stop a call, as the Examples table names them.
const (
	missingCredential = "missing credential"
	badIdentity       = "bad identity"
)

// registerEnvironmentSteps binds the steps about what the plugin process receives and when a secret is read.
func (w *world) registerEnvironmentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a source whose credential is set and a caller environment with other variables$`, w.aCallerEnvironment)
	bind.Given(`^a source with an identity and a credential$`, w.anIdentityAndACredential)
	bind.Given(`^a source with a credential and no identity$`, w.aCredentialAndNoIdentity)
	bind.Given(`^a source with a credential$`, w.aCredential)
	bind.When(`^the caller makes two calls through the plugin$`, w.makesTwoCalls)
	bind.Then(`^the plugin process receives only its own credential variable$`, w.receivesOnlyItsOwnVariable)
	bind.Then(`^the plugin process receives its identity variable and its credential variable$`, w.receivesBothVariables)
	bind.Then(`^the plugin process receives only its credential variable$`, w.receivesOnlyItsOwnVariable)
	bind.Then(`^the host reads the credential once for each call$`, w.readsTheCredentialOncePerCall)
	bind.Given(`^a source whose (missing credential|bad identity) prevents the call$`, w.aFaultPreventsTheCall)
	bind.Then(`^the call fails with its own error for the (missing credential|bad identity)$`, w.failsWithItsOwnError)
}

// aCallerEnvironment gives the caller another variable, which must not reach the plugin.
func (w *world) aCallerEnvironment() error {
	if err := w.setenv("PARENT_SECRET_API_KEY", "parent-secret-3d0f"); err != nil {
		return err
	}
	_, err := w.prepareHelper("caller environment", "env")
	return err
}

func (w *world) anIdentityAndACredential() error {
	att, err := w.prepareHelper("identity and credential", "env")
	if err != nil {
		return err
	}
	att.cfg.IdentityEnv = "EXAMPLE_WIKI_EMAIL"
	att.cfg.IdentityValue = "name@example.test"
	return nil
}

func (w *world) aCredentialAndNoIdentity() error {
	_, err := w.prepareHelper("no identity", "env")
	return err
}

func (w *world) aCredential() error {
	_, err := w.prepareGatewayAt("credential", helperPath, false, &fixedCredentials{})
	return err
}

func (w *world) makesTwoCalls(ctx context.Context) error {
	return w.each(func(att *attempt) error {
		for i := range 2 {
			if _, err := att.gateway.ListCollections(ctx); err != nil {
				return fmt.Errorf("call %d: ListCollections error = %w", i+1, err)
			}
		}
		return nil
	})
}

// receivesEnvironment checks the environment that the fixture plugin reported. The reply is redacted, so the marker
// shows that a value reached the plugin, and the exact names show that nothing else did.
func (w *world) receivesEnvironment(want ...string) error {
	return w.succeeded(func(att *attempt) error {
		var decoded struct {
			Env []string `json:"env"`
		}
		if err := json.Unmarshal(att.reply.Result, &decoded); err != nil {
			return fmt.Errorf("decode the env reply: %w", err)
		}
		if !reflect.DeepEqual(decoded.Env, want) {
			return fmt.Errorf("plugin environment = %q, want %q", decoded.Env, want)
		}
		return nil
	})
}

func (w *world) receivesOnlyItsOwnVariable() error {
	return w.receivesEnvironment("EXAMPLE_WIKI_API_KEY=[REDACTED]")
}

func (w *world) receivesBothVariables() error {
	return w.receivesEnvironment("EXAMPLE_WIKI_API_KEY=[REDACTED]", "EXAMPLE_WIKI_EMAIL=[REDACTED]")
}

func (w *world) readsTheCredentialOncePerCall() error {
	return w.each(func(att *attempt) error {
		if att.creds.apiReads != 2 {
			return fmt.Errorf("credential reads = %d, want one for each of the two calls", att.creds.apiReads)
		}
		return nil
	})
}

func (w *world) aFaultPreventsTheCall(fault string) error {
	creds := &fixedCredentials{identErr: contract.InvalidIdentityError{Variable: "EXAMPLE_WIKI_EMAIL"}}
	if fault == missingCredential {
		creds = &fixedCredentials{apiErr: contract.MissingKeyError{Variable: "EXAMPLE_WIKI_API_KEY"}}
	}
	script, marker, err := w.markerScript()
	if err != nil {
		return err
	}
	att, err := w.prepareGatewayAt(fault, script, fault == badIdentity, creds)
	if err != nil {
		return err
	}
	att.marker = marker
	return nil
}

func (w *world) failsWithItsOwnError(fault string) error {
	return w.each(func(att *attempt) error {
		_, missing := errors.AsType[contract.MissingKeyError](att.err)
		_, bad := errors.AsType[contract.InvalidIdentityError](att.err)
		if (fault == missingCredential && !missing) || (fault == badIdentity && !bad) {
			return fmt.Errorf("error = %s, want its own error for the %s", describe(att.err), fault)
		}
		return nil
	})
}
