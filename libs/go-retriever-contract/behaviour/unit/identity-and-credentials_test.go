package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// formattedText is the text that one standard formatting path writes for a secret value.
type formattedText struct {
	path string
	text string
}

// secretValue is a value that every standard formatting path must redact.
type secretValue interface {
	slog.LogValuer
	MarshalText() ([]byte, error)
}

// format returns the text of each standard formatting path for value.
func format(value secretValue) ([]formattedText, error) {
	jsonBytes, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("JSON: %w", err)
	}
	textBytes, err := value.MarshalText()
	if err != nil {
		return nil, fmt.Errorf("text: %w", err)
	}
	return []formattedText{
		{"%v", fmt.Sprintf("%v", value)},
		{"%+v", fmt.Sprintf("%+v", value)},
		{"%s", fmt.Sprintf("%s", value)},
		{"%#v", fmt.Sprintf("%#v", value)},
		{"%q", fmt.Sprintf("%q", value)},
		{"JSON", string(jsonBytes)},
		{"text", string(textBytes)},
		{"log value", value.LogValue().String()},
	}, nil
}

// checkRedacted fails when a formatted text holds the secret, or when a text does not show the redacted text.
func checkRedacted(secret, redacted string, texts []formattedText) error {
	if secret == "" || len(texts) == 0 {
		return errors.New("the scenario formatted no secret")
	}
	var failures []error
	for _, ft := range texts {
		if strings.Contains(ft.text, secret) {
			failures = append(failures, fmt.Errorf("%s holds the secret value", ft.path))
		}
		if !strings.Contains(ft.text, redacted) {
			failures = append(failures, fmt.Errorf("%s = %q, want the redacted text", ft.path, ft.text))
		}
	}
	return errors.Join(failures...)
}

// registerIdentitySteps binds the sentences of the identity and credential names, the key, and the account address.
func (w *world) registerIdentitySteps(steps *binder) {
	w.registerNameSteps(steps)
	steps.Given(`^an empty value for the variable "([^"]*)"$`, func(variable string) {
		w.give("variable", variable)
		w.give("value", "")
	})
	steps.Given(`^an API key built from the value "([^"]*)"$`, func(value string) error {
		key, err := contract.NewApiKey(outlineKey, value)
		if err != nil {
			return fmt.Errorf("API key: %w", err)
		}
		w.give("API key", key)
		return nil
	})
	steps.Given(`^an identity built from the variable "([^"]*)" and the value "([^"]*)"$`,
		func(variable, value string) {
			w.give("variable", variable)
			w.give("value", value)
		})
	steps.When(`^the caller builds an API key from the value$`, func() error {
		return w.fromVariable(func(variable, value string) {
			key, err := contract.NewApiKey(variable, value)
			w.returns("API key", key, err, key == (contract.ApiKey{}))
		})
	})
	steps.When(`^the caller builds the identity$`, func() error {
		return w.fromVariable(w.buildIdentity)
	})
	steps.When(`^the caller formats the key with the standard formats$`, func() error {
		key, err := given[contract.ApiKey](w, "API key")
		if err != nil {
			return err
		}
		texts, err := format(key)
		w.returns("formatted texts", texts, err, len(texts) == 0)
		return nil
	})
	steps.When(`^the caller formats the identity with the standard formats$`, w.formatIdentity)
	steps.Then(`^no formatted text holds "([^"]*)" and each one shows "([^"]*)"$`, w.noTextHolds)
	steps.Then(`^the identity is built, and no formatted text holds "([^"]*)"$`,
		func(secret string) error { return w.noTextHolds(secret, "[REDACTED]") })
}

// registerNameSteps binds the sentences of the identity and credential variable names.
func (w *world) registerNameSteps(steps *binder) {
	steps.Given(`^the identity variable name "([^"]*)"$`, w.giveText("identity name"))
	steps.Given(`^the credential variable name "([^"]*)"$`, w.giveText("credential name"))
	steps.When(`^the caller builds an identity name from the name$`, func() error {
		name, err := given[string](w, "identity name")
		if err != nil {
			return err
		}
		ref, err := contract.NewIdentityRef(name)
		w.returns("identity name", ref, err, ref == (contract.IdentityRef{}))
		return nil
	})
	steps.When(`^the caller builds a credential name from the name$`, func() error {
		name, err := given[string](w, "credential name")
		if err != nil {
			return err
		}
		ref, err := contract.NewCredentialRef(name)
		w.returns("credential name", ref, err, ref == (contract.CredentialRef{}))
		return nil
	})
	steps.Then(`^the identity name is built and its name is "([^"]*)"$`, func(want string) error {
		ref, err := returned[contract.IdentityRef](w, "identity name")
		if err != nil {
			return err
		}
		return isText("identity name", ref.Name(), want)
	})
	steps.Then(`^the credential name is built and its name is "([^"]*)"$`, func(want string) error {
		ref, err := returned[contract.CredentialRef](w, "credential name")
		if err != nil {
			return err
		}
		return isText("credential name", ref.Name(), want)
	})
}

// fromVariable runs build over the variable name and the value that a Given gave.
func (w *world) fromVariable(build func(variable, value string)) error {
	variable, err := given[string](w, "variable")
	if err != nil {
		return err
	}
	value, err := given[string](w, "value")
	if err != nil {
		return err
	}
	build(variable, value)
	return nil
}

func (w *world) buildIdentity(variable, value string) {
	identity, err := contract.NewIdentity(variable, value)
	w.returns("identity", identity, err, identity == (contract.Identity{}))
}

func (w *world) formatIdentity() error {
	if err := w.fromVariable(w.buildIdentity); err != nil {
		return err
	}
	identity, err := returned[contract.Identity](w, "identity")
	if err != nil {
		return err
	}
	texts, err := format(identity)
	w.returns("formatted texts", texts, err, len(texts) == 0)
	return nil
}

func (w *world) noTextHolds(secret, redacted string) error {
	texts, err := returned[[]formattedText](w, "formatted texts")
	if err != nil {
		return err
	}
	return checkRedacted(secret, redacted, texts)
}
