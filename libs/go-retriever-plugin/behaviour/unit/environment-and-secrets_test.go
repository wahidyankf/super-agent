package unit_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// The two faults of a credential that stop a call, as the Examples table names them.
const (
	missingCredential = "missing credential"
	badIdentity       = "bad identity"
)

// registerEnvironmentSteps binds the steps about what the plugin process receives and when a secret is read.
func (w *world) registerEnvironmentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a source whose credential is set and a caller environment with other variables$`, w.aCredentialIsSet)
	bind.Given(`^a source with an identity and a credential$`, w.anIdentityAndACredential)
	bind.Given(`^a source with a credential and no identity$`, w.aCredentialAndNoIdentity)
	bind.Given(`^a source with a credential$`, w.aCredential)
	bind.When(`^the caller makes two calls through the plugin$`, w.makesTwoCalls)
	bind.Then(`^the plugin process receives only its own credential variable$`, w.receivesOnlyItsOwnVariable)
	bind.Then(`^the plugin process receives its identity variable and its credential variable$`, w.receivesBothVariables)
	bind.Then(`^the plugin process receives only its credential variable$`, w.receivesOnlyACredentialVariable)
	bind.Then(`^the host reads the credential once for each call$`, w.readsTheCredentialOncePerCall)
	bind.Given(`^a source whose (missing credential|bad identity) prevents the call$`, w.aFaultPreventsTheCall)
	bind.Then(`^the call fails with its own error for the (missing credential|bad identity)$`, w.failsWithItsOwnError)
	bind.Given(`^a source that names no plugin$`, w.aSourceWithNoPlugin)
	bind.When(`^the caller makes a call through the gateway$`, w.call)
	bind.Then(`^the call is refused and no secret is read$`, w.isRefusedBeforeASecretIsRead)
}

func (w *world) aCredentialIsSet() error {
	_, err := w.prepareCall("credential only", okFrame(`{"ok":true}`))
	return err
}

func (w *world) anIdentityAndACredential() error {
	att, err := w.prepareCall("identity and credential", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.cfg.IdentityEnv = "EXAMPLE_WIKI_EMAIL"
	att.cfg.IdentityValue = "name@example.test"
	return nil
}

// aCredentialAndNoIdentity leaves an identity value with no identity variable, which must not reach the plugin.
func (w *world) aCredentialAndNoIdentity() error {
	att, err := w.prepareCall("no identity", okFrame(`{"ok":true}`))
	if err != nil {
		return err
	}
	att.cfg.IdentityEnv = ""
	att.cfg.IdentityValue = "ignored@example.test"
	return nil
}

func (w *world) aCredential() error {
	_, err := w.prepareGateway("credential", false, answering(okFrame(`{"collections":[]}`)))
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

func (w *world) receivesEnvironment(want ...string) error {
	return w.succeeded(func(att *attempt) error {
		if !reflect.DeepEqual(att.cmd.env, want) {
			return fmt.Errorf("plugin environment = %q, want %q", att.cmd.env, want)
		}
		return nil
	})
}

func (w *world) receivesOnlyItsOwnVariable() error {
	return w.receivesEnvironment("EXAMPLE_WIKI_API_KEY=" + sentinel)
}

func (w *world) receivesBothVariables() error {
	return w.receivesEnvironment("EXAMPLE_WIKI_API_KEY="+sentinel, "EXAMPLE_WIKI_EMAIL=name@example.test")
}

func (w *world) receivesOnlyACredentialVariable() error {
	return w.succeeded(func(att *attempt) error {
		if len(att.cmd.env) != 1 || !strings.HasPrefix(att.cmd.env[0], "EXAMPLE_WIKI_API_KEY=") {
			return fmt.Errorf("plugin environment = %q, want only the credential variable", att.cmd.env)
		}
		return nil
	})
}

func (w *world) readsTheCredentialOncePerCall() error {
	return w.each(func(att *attempt) error {
		if att.creds.apiReads != 2 {
			return fmt.Errorf("credential reads = %d, want one for each of the two calls", att.creds.apiReads)
		}
		return nil
	})
}

// aFaultPreventsTheCall prepares a gateway call over one process, which must never be built.
func (w *world) aFaultPreventsTheCall(fault string) error {
	creds := &fakeCredentials{apiKey: sentinel, identErr: contract.InvalidIdentityError{Variable: "EXAMPLE_WIKI_EMAIL"}}
	if fault == missingCredential {
		creds = &fakeCredentials{apiErr: contract.MissingKeyError{Variable: "EXAMPLE_WIKI_API_KEY"}}
	}
	source, err := wikiSource(true, fault == badIdentity)
	if err != nil {
		return err
	}
	att, err := w.prepareCall(fault, okFrame(`{"collections":[]}`))
	if err != nil {
		return err
	}
	att.creds = creds
	att.gateway = &plugin.Gateway{
		Source: source, Credentials: creds, Identities: creds, Seams: att.seams, Timeout: time.Second,
	}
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

func (w *world) aSourceWithNoPlugin() error {
	source, err := wikiSource(false, false)
	if err != nil {
		return err
	}
	att, err := w.prepareCall("no plugin", okFrame(`{"collections":[]}`))
	if err != nil {
		return err
	}
	att.creds = &fakeCredentials{apiKey: sentinel}
	att.gateway = &plugin.Gateway{
		Source: source, Credentials: att.creds, Identities: att.creds, Seams: att.seams, Timeout: time.Second,
	}
	return nil
}

func (w *world) isRefusedBeforeASecretIsRead() error {
	return w.each(func(att *attempt) error {
		if _, ok := errors.AsType[plugin.StartError](att.err); !ok {
			return fmt.Errorf("error = %s, want the refusal of a source with no plugin", describe(att.err))
		}
		if att.creds.apiReads != 0 || att.cmd.builds != 0 {
			return fmt.Errorf("a secret was read %d time(s) or a process built %d time(s)", att.creds.apiReads, att.cmd.builds)
		}
		return nil
	})
}
