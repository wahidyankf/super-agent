package unit_test

import (
	"errors"
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// publicText is what a presenter got when it asked for the public text of an error.
type publicText struct {
	text string
	ok   bool
}

// sentinelOfText returns the library sentinel whose fixed text is text, for the texts the scenarios name.
func sentinelOfText(text string) (error, error) {
	sentinels := map[string]error{
		"not found":   contract.ErrNotFound,
		"invalid tag": contract.ErrInvalidTag,
		"the change may or may not have happened; check before you retry":  contract.ErrWriteOutcomeUnknown,
		"the catalog needs at least one source":                            contract.ErrEmptyCatalog,
		"invalid credential name":                                          contract.ErrInvalidCredentialRef,
		"invalid kind name: use a lowercase slug of at most 32 characters": contract.ErrInvalidKindName,
		"invalid plugin path: use an absolute path":                        contract.ErrInvalidPluginPath,
		"Outline rejected the API key":                                     contract.ErrKeyRejected,
	}
	sentinel, ok := sentinels[text]
	if !ok {
		return nil, fmt.Errorf("the scenario names the error %q, which this binding does not map", text)
	}
	return sentinel, nil
}

// giveFailure keeps a failure of the kind that wraps the library error of the text.
func (w *world) giveFailure(name, text string) error {
	kind, err := contract.BuiltinKinds().Kind(name)
	if err != nil {
		return fmt.Errorf("kind %q: %w", name, err)
	}
	sentinel, err := sentinelOfText(text)
	if err != nil {
		return err
	}
	w.give("failure", contract.KindError{Kind: kind, Err: sentinel})
	return nil
}

// askPublicText asks a failure for its public text, as a presenter does.
func (w *world) askPublicText() error {
	failure, err := given[contract.KindError](w, "failure")
	if err != nil {
		return err
	}
	text, ok := failure.PublicText()
	w.returns("public text", publicText{text: text, ok: ok}, nil, !ok)
	return nil
}

// registerPublicErrorSteps binds the sentences of the public errors.
func (w *world) registerPublicErrorSteps(steps *binder) {
	// The presenter shows a public error through a kind error, and the Outline kind shows the text unchanged.
	steps.Given(`^the error with the text "([^"]*)"$`,
		func(text string) error { return w.giveFailure(contract.KindOutline.String(), text) })
	steps.Given(`^a failure of the kind "([^"]*)" wrapping the public error "([^"]*)"$`, w.giveFailure)
	steps.Given(`^a failure of the kind "([^"]*)" wrapping the error "([^"]*)"$`, w.giveFailure)
	steps.When(`^the presenter asks for the public text of the error$`, w.askPublicText)
	steps.When(`^the presenter asks for the public text of the failure$`, w.askPublicText)
	steps.Then(`^the public text is "([^"]*)"$`, func(want string) error {
		public, err := returned[publicText](w, "public text")
		if err != nil {
			return err
		}
		if !public.ok {
			return fmt.Errorf("the error has no public text, want %q", want)
		}
		return isText("public text", public.text, want)
	})
	steps.Then(`^there is no public text$`, func() error {
		public, err := returned[publicText](w, "public text")
		if err != nil {
			return err
		}
		if public.ok {
			return fmt.Errorf("public text = %q, want none", public.text)
		}
		return nil
	})
	w.registerUnavailableSteps(steps)
}

// registerUnavailableSteps binds the sentences of a missing Outline operation.
func (w *world) registerUnavailableSteps(steps *binder) {
	steps.Given(`^the Outline server does not offer the method "([^"]*)"$`, func(method string) {
		w.give("error", error(contract.OperationUnavailableError{Method: method}))
	})
	steps.When(`^the caller reads the error text$`, func() error {
		failure, err := given[error](w, "error")
		if err != nil {
			return err
		}
		w.returns("text", failure.Error(), nil, false)
		return nil
	})
	steps.Then(`^the error matches the operation unavailable error$`, func() error {
		failure, err := given[error](w, "error")
		if err != nil {
			return err
		}
		if !errors.Is(failure, contract.ErrOperationUnavailable) {
			return fmt.Errorf("error %w does not match the operation unavailable error", failure)
		}
		return nil
	})
}
