package unit_test

import (
	"errors"
	"fmt"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// definition returns the definition of a registered kind that uses no identity.
func definition(name, display string) contract.KindDefinition {
	return contract.KindDefinition{Name: name, Display: display, UsesIdentity: false}
}

// giveKindSet keeps the kind set of the definitions, and fails when the set is refused.
func (w *world) giveKindSet(definitions ...contract.KindDefinition) error {
	set, err := contract.NewKindSet(definitions...)
	if err != nil {
		return fmt.Errorf("kind set: %w", err)
	}
	w.give("kind set", set)
	return nil
}

// registerSourceKindSteps binds the sentences of the source kinds and the kind sets.
func (w *world) registerSourceKindSteps(steps *binder) {
	steps.Given(`^the kind name "([^"]*)"$`, w.giveText("kind name"))
	steps.When(`^the caller builds a source kind from the name$`, func() error {
		name, err := given[string](w, "kind name")
		if err != nil {
			return err
		}
		kind, err := contract.NewSourceKind(name)
		w.returns("kind", kind, err, kind == (contract.SourceKind{}))
		return nil
	})
	steps.Then(`^the kind name is "([^"]*)", its display name is "([^"]*)", and its identity rule is "([^"]*)"$`,
		w.builtinKindIs)
	w.registerKindSetSteps(steps)
	w.registerKindFailureSteps(steps)
}

// registerKindSetSteps binds the sentences that build a kind set and ask it for a kind.
func (w *world) registerKindSetSteps(steps *binder) {
	steps.Given(`^a kind set built from the definition "([^"]*)" with no display name$`,
		func(name string) error { return w.giveKindSet(definition(name, "")) })
	steps.Given(`^a kind set built from the definition "([^"]*)" with the display name "([^"]*)"$`,
		func(name, display string) error { return w.giveKindSet(definition(name, display)) })
	steps.Given(`^a kind set with the kinds "([^"]*)" and "([^"]*)"$`,
		func(first, second string) error { return w.giveKindSet(definition(first, ""), definition(second, "")) })
	steps.Given(`^a kind set built from the names "([^"]*)"$`, func(names string) {
		listed := listOf(names)
		definitions := make([]contract.KindDefinition, 0, len(listed))
		for _, name := range listed {
			definitions = append(definitions, definition(name, ""))
		}
		w.give("definitions", definitions)
	})
	steps.Given(`^a kind set built from no definitions$`,
		func() { w.give("definitions", []contract.KindDefinition{}) })
	steps.Given(`^a kind set built from a name of (\d+) lowercase letter a characters$`, w.giveLongKindName)
	steps.When(`^the caller builds the kind set$`, func() error {
		definitions, err := given[[]contract.KindDefinition](w, "definitions")
		if err != nil {
			return err
		}
		set, err := contract.NewKindSet(definitions...)
		w.returns("kind set", set, err, len(set.Names()) == 0)
		return nil
	})
	steps.When(`^the caller asks the set for the kind "([^"]*)"$`, func(name string) error {
		set, err := given[contract.KindSet](w, "kind set")
		if err != nil {
			return err
		}
		kind, err := set.Kind(name)
		w.returns("kind", kind, err, kind == (contract.SourceKind{}))
		return nil
	})
	steps.Then(`^the kind is found, its name is "([^"]*)", and its display name is "([^"]*)"$`,
		func(name, display string) error {
			if err := w.kindNameIs(name); err != nil {
				return err
			}
			return w.kindDisplayIs(display)
		})
	steps.Then(`^the kind is found, and its display name is "([^"]*)"$`, w.kindDisplayIs)
	steps.Then(`^the kind is found, and its name is "([^"]*)"$`, w.kindNameIs)
}

func (w *world) giveLongKindName(count int) {
	w.give("definitions", []contract.KindDefinition{definition(strings.Repeat("a", count), "")})
}

// registerKindFailureSteps binds the text of a failure of a kind.
func (w *world) registerKindFailureSteps(steps *binder) {
	steps.Given(`^a failure of the kind "([^"]*)" whose text is "([^"]*)"$`, func(name, text string) error {
		kind, err := contract.BuiltinKinds().Kind(name)
		if err != nil {
			return fmt.Errorf("kind %q: %w", name, err)
		}
		w.give("failure", contract.KindError{Kind: kind, Err: errors.New(text)})
		return nil
	})
	steps.When(`^the caller reads the text of the failure$`, func() error {
		failure, err := given[contract.KindError](w, "failure")
		if err != nil {
			return err
		}
		w.returns("text", failure.Error(), nil, false)
		return nil
	})
}

func (w *world) builtinKindIs(name, display, identity string) error {
	if err := w.kindNameIs(name); err != nil {
		return err
	}
	if err := w.kindDisplayIs(display); err != nil {
		return err
	}
	kind, err := returned[contract.SourceKind](w, "kind")
	if err != nil {
		return err
	}
	rule := "not used"
	if kind.UsesIdentity() {
		rule = "required"
	}
	return isText("identity rule", rule, identity)
}

func (w *world) kindNameIs(want string) error {
	kind, err := returned[contract.SourceKind](w, "kind")
	if err != nil {
		return err
	}
	return isText("kind name", kind.String(), want)
}

func (w *world) kindDisplayIs(want string) error {
	kind, err := returned[contract.SourceKind](w, "kind")
	if err != nil {
		return err
	}
	return isText("display name", kind.Display(), want)
}
