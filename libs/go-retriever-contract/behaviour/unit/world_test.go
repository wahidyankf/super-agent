package unit_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// world is the state of one scenario: what its Givens prepared, and what its When got back. Each scenario gets its
// own, so scenarios may run at once.
type world struct {
	// prepared holds what the Givens gave, by name.
	prepared map[string]any

	// asked names what the When asked for, got is what it returned, err is its refusal, and none reports that the
	// call returned nothing.
	asked string
	got   any
	err   error
	none  bool
}

// newWorld returns the world of a scenario that has given and asked nothing.
func newWorld() *world {
	return &world{prepared: map[string]any{}, asked: "", got: nil, err: nil, none: false}
}

// register binds every step of the corpus to this world.
func (w *world) register(steps *binder) {
	w.registerSharedSteps(steps)
	w.registerBindingGivens(steps)
	w.registerBindingOutcomes(steps)
	w.registerContractVersionSteps(steps)
	w.registerEndpointSteps(steps)
	w.registerIdentifierSteps(steps)
	w.registerTagSteps(steps)
	w.registerIdentitySteps(steps)
	w.registerOperationSteps(steps)
	w.registerResourceSteps(steps)
	w.registerPluginPinSteps(steps)
	w.registerPublicErrorSteps(steps)
	w.registerRecordSteps(steps)
	w.registerPageSteps(steps)
	w.registerSourceKindSteps(steps)
	w.registerCatalogGivens(steps)
	w.registerCatalogSteps(steps)
	w.registerSelectionSteps(steps)
	w.registerTextGivens(steps)
	w.registerListGivens(steps)
	w.registerCheckSteps(steps)
	w.registerQueryAndPageSteps(steps)
}

// give keeps value as the thing called name that a Given prepared.
func (w *world) give(name string, value any) { w.prepared[name] = value }

// giveText returns the step that keeps the text of a sentence as the thing called name.
func (w *world) giveText(name string) func(string) {
	return func(text string) { w.give(name, text) }
}

// giveFixed returns the step that keeps text, which the sentence states in words, as the thing called name.
func (w *world) giveFixed(name, text string) func() {
	return func() { w.give(name, text) }
}

// giveLetters returns the step that keeps a text of the stated number of letter a characters as the thing called name.
func (w *world) giveLetters(name string) func(int) {
	return func(count int) { w.give(name, strings.Repeat("a", count)) }
}

// given returns the thing called name, and fails when no Given of the scenario prepared it.
func given[T any](scene *world, name string) (T, error) {
	value, ok := scene.prepared[name].(T)
	if !ok {
		return value, fmt.Errorf("the scenario gave no %s", name)
	}
	return value, nil
}

// returns keeps what the When got back when it asked for asked.
func (w *world) returns(asked string, got any, err error, none bool) {
	w.asked, w.got, w.err, w.none = asked, got, err, none
}

// checked keeps the verdict of a value check, which returns an error and nothing else.
func (w *world) checked(err error) { w.returns("check", nil, err, true) }

// returned returns what the When got back. It fails when the When did not ask for asked, or was refused.
func returned[T any](scene *world, asked string) (T, error) {
	var zero T
	if scene.asked != asked {
		return zero, fmt.Errorf("the scenario asked for %q, not for %q", scene.asked, asked)
	}
	if scene.err != nil {
		return zero, fmt.Errorf("the call for the %s failed: %w", asked, scene.err)
	}
	value, ok := scene.got.(T)
	if !ok {
		return zero, fmt.Errorf("the call for the %s returned a %T, not a %T", asked, scene.got, zero)
	}
	return value, nil
}

// refused fails unless the When asked for asked, returned an error, and returned nothing else.
func (w *world) refused(asked string) error {
	if w.asked != asked {
		return fmt.Errorf("the scenario asked for %q, not for %q", w.asked, asked)
	}
	if w.err == nil {
		return fmt.Errorf("the call returned no error, and %s %v", asked, w.got)
	}
	if !w.none {
		return fmt.Errorf("the call returned the %s %v, want none", asked, w.got)
	}
	return nil
}

// sentinelsByText returns the library errors that a refusal with a fixed text must also match, so a look-alike error
// with the same text does not pass.
func sentinelsByText() map[string]error {
	return map[string]error{
		"invalid endpoint": contract.ErrInvalidEndpoint,
		"invalid URL: HTTPS only, with a DNS host name and no credentials": contract.ErrInvalidURL,
		"unknown source kind (known: outline, kiwi, jira)":                 contract.ErrUnknownSourceKind,
		"unknown source kind (known: acme-wiki, kiwi)":                     contract.ErrUnknownSourceKind,
	}
}

// hasText fails unless err is not nil, reads as text, and matches the library error that the text stands for.
func hasText(err error, text string) error {
	if err == nil {
		return fmt.Errorf("error = nil, want the error %q", text)
	}
	if got := err.Error(); got != text {
		return fmt.Errorf("error text = %q, want %q", got, text)
	}
	if sentinel, ok := sentinelsByText()[text]; ok && !errors.Is(err, sentinel) {
		return fmt.Errorf("error %q does not match the library error of that text", text)
	}
	return nil
}

// matches fails unless err matches the sentinel and reads as the sentinel does.
func matches(err, sentinel error) error {
	if err == nil {
		return fmt.Errorf("error = nil, want it to match %w", sentinel)
	}
	if !errors.Is(err, sentinel) {
		return fmt.Errorf("error = %w, want it to match %q", err, sentinel.Error())
	}
	if got, want := err.Error(), sentinel.Error(); got != want {
		return fmt.Errorf("error text = %q, want %q", got, want)
	}
	return nil
}

// isText fails unless got is want. what names the value in the failure.
func isText[T ~string](what string, got, want T) error {
	if got != want {
		return fmt.Errorf("%s = %q, want %q", what, got, want)
	}
	return nil
}

// is fails unless got is want. what names the value in the failure.
func is[T comparable](what string, got, want T) error {
	if got != want {
		return fmt.Errorf("%s = %v, want %v", what, got, want)
	}
	return nil
}

// registerSharedSteps binds the sentences that several feature files share.
func (w *world) registerSharedSteps(steps *binder) {
	steps.Given(`^the text "([^"]*)"$`, w.giveText("text"))
	steps.Given(`^the address "([^"]*)"$`, w.giveText("address"))
	steps.Then(`^the call returns the error "(.*)" and no (arguments|endpoint|plugin reference|catalog|kind|kind set|`+
		`identity name|credential name|API key|identity|filter|source)$`, w.callReturnsTheError)
	steps.Then(`^the answer is (true|false)$`, w.answerIs)
	steps.Then(`^the text is "(.*)"$`, w.textIs)
}

func (w *world) callReturnsTheError(text, asked string) error {
	if err := w.refused(asked); err != nil {
		return err
	}
	return hasText(w.err, text)
}

func (w *world) answerIs(want string) error {
	answer, err := returned[bool](w, "answer")
	if err != nil {
		return err
	}
	return is("answer", strconv.FormatBool(answer), want)
}

func (w *world) textIs(want string) error {
	text, err := returned[string](w, "text")
	if err != nil {
		return err
	}
	return isText("text", text, want)
}
