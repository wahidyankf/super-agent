package unit_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// lookup is what a look-up of one operation ID returned.
type lookup struct {
	row   operations.Row
	found bool
}

// rowByID returns the built-in catalog row of the operation id, such as "documents.get".
func rowByID(id string) (operations.Row, error) {
	row, ok := operations.Lookup(contract.OperationID(id))
	if !ok {
		return operations.Row{}, fmt.Errorf("the catalog holds no operation %q", id)
	}
	return row, nil
}

// buildCatalog is what a Given prepares for the catalog that a When builds: a catalog of sources, or of operation
// rows. It returns the catalog, whether the catalog holds nothing, and its refusal.
type buildCatalog func() (any, bool, error)

// giveRows keeps a catalog of the built-in kinds with rows as the catalog to build.
func (w *world) giveRows(rows ...operations.Row) {
	w.give("catalog to build", buildCatalog(func() (any, bool, error) {
		catalog, err := operations.NewCatalog(contract.BuiltinKinds(), rows)
		return catalog, len(catalog.Rows()) == 0, err
	}))
}

// onBuiltinCatalog runs use when the scenario gave the built-in catalog.
func (w *world) onBuiltinCatalog(use func()) error {
	if _, err := given[bool](w, "built-in catalog"); err != nil {
		return err
	}
	use()
	return nil
}

// registerOperationSteps binds the sentences that look up operations and build a catalog of rows.
func (w *world) registerOperationSteps(steps *binder) {
	steps.Given(`^the built-in catalog$`, func() { w.give("built-in catalog", true) })
	steps.When(`^the caller looks up the operation "([^"]*)"$`, func(id string) error {
		return w.onBuiltinCatalog(func() {
			row, found := operations.Lookup(contract.OperationID(id))
			w.returns("row", lookup{row: row, found: found}, nil, !found)
		})
	})
	steps.When(`^the caller asks whether the kind "([^"]*)" runs the operation "([^"]*)"$`, w.asksWhetherKindRuns)
	steps.Then(`^the row is found, its command path is "([^"]*)", and its effect is "([^"]*)"$`, w.rowIs)
	steps.Then(`^no row is found$`, func() error {
		result, err := returned[lookup](w, "row")
		if err != nil {
			return err
		}
		if result.found {
			return fmt.Errorf("found the row %q, want none", result.row.CLI)
		}
		return nil
	})
	steps.Then(`^the effect is "([^"]*)"$`, w.effectIs)
	w.registerRefusedRows(steps)
}

// registerRefusedRows binds the catalogs of operation rows that cannot be told apart or have no kind.
func (w *world) registerRefusedRows(steps *binder) {
	steps.Given(`^a catalog of the kinds outline, kiwi, and jira with one row that has no operation ID$`,
		func() { w.giveRows(operations.Row{CLI: "outline documents get"}) })
	steps.Given(`^a catalog of the kinds outline, kiwi, and jira with two rows that both hold the ID "([^"]*)"$`,
		func(id string) error {
			row, err := rowByID(id)
			if err != nil {
				return err
			}
			w.giveRows(row, row)
			return nil
		})
	steps.Given(`^a catalog of the kinds outline, kiwi, and jira with one row whose command path is "([^"]*)"$`,
		func(path string) {
			id := contract.OperationID(strings.ReplaceAll(path, " ", "."))
			w.giveRows(operations.Row{ID: id, CLI: path})
		})
}

func (w *world) asksWhetherKindRuns(name, operation string) error {
	if _, err := given[bool](w, "built-in catalog"); err != nil {
		return err
	}
	kind, err := contract.BuiltinKinds().Kind(name)
	if err != nil {
		return fmt.Errorf("kind %q: %w", name, err)
	}
	row, err := rowByID(operation)
	if err != nil {
		return err
	}
	w.returns("answer", operations.Supports(kind, row), nil, false)
	return nil
}

// foundRow returns the row that the look-up found.
func (w *world) foundRow() (operations.Row, error) {
	result, err := returned[lookup](w, "row")
	if err != nil {
		return operations.Row{}, err
	}
	if !result.found {
		return operations.Row{}, errors.New("no row is found")
	}
	return result.row, nil
}

func (w *world) rowIs(path, effect string) error {
	row, err := w.foundRow()
	if err != nil {
		return err
	}
	if err := isText("command path", row.CLI, path); err != nil {
		return err
	}
	return isText("effect", row.Effect, contract.Effect(effect))
}

func (w *world) effectIs(effect string) error {
	row, err := w.foundRow()
	if err != nil {
		return err
	}
	return isText("effect", row.Effect, contract.Effect(effect))
}

// registerResourceSteps binds the sentences of the resource words and the tools value.
func (w *world) registerResourceSteps(steps *binder) {
	steps.Given(`^the tools value "([^"]*)"$`, w.giveText("tools value"))
	steps.When(`^the caller lists the resource words$`, func() error {
		return w.onBuiltinCatalog(func() {
			words := operations.Resources()
			w.returns("resource words", words, nil, len(words) == 0)
		})
	})
	steps.When(`^the caller parses the tools value$`, func() error {
		raw, err := given[string](w, "tools value")
		if err != nil {
			return err
		}
		words, err := operations.ParseResources(raw)
		w.returns("words", words, err, len(words) == 0)
		return nil
	})
	steps.Then(`^the first word is "([^"]*)" and the list holds no word of the kiwi or jira kinds$`,
		w.resourceWordsAreOutlineWords)
	steps.Then(`^the result is "((?:documents|comments)(?:, (?:documents|comments))*)"$`, func(want string) error {
		words, err := returned[[]string](w, "words")
		if err != nil {
			return err
		}
		return sameList("words", words, listOf(want))
	})
	// The sentence states the leading words of the error. The full text adds the list of valid words.
	steps.Then(`^the call returns the error "(.*)" and no words$`, func(message string) error {
		if err := w.refused("words"); err != nil {
			return err
		}
		if !strings.HasPrefix(w.err.Error(), message) {
			return fmt.Errorf("error = %w, want an error that begins %q", w.err, message)
		}
		return nil
	})
}

func (w *world) resourceWordsAreOutlineWords(first string) error {
	words, err := returned[[]string](w, "resource words")
	if err != nil {
		return err
	}
	if len(words) == 0 || words[0] != first {
		return fmt.Errorf("resource words start with %v, want %q first", words, first)
	}
	if !slices.IsSorted(words) {
		return fmt.Errorf("resource words %v are not sorted", words)
	}
	if slices.Contains(words, "kiwi") || slices.Contains(words, "jira") {
		return fmt.Errorf("resource words %v list a kind name", words)
	}
	return noWordOfOtherKinds(words)
}

// noWordOfOtherKinds checks that words lists no word that only Kiwi or Jira rows carry. A word that an Outline row
// also carries, such as comments, is an Outline word and stays listed.
func noWordOfOtherKinds(words []string) error {
	outlineWords := map[string]bool{}
	for _, row := range operations.Rows() {
		if kind, ok := row.Kind(); ok && kind == contract.KindOutline {
			outlineWords[row.Resource()] = true
		}
	}
	var failures []error
	for _, row := range operations.Rows() {
		kind, ok := row.Kind()
		if !ok || kind == contract.KindOutline {
			continue
		}
		if word := row.Resource(); word != "" && !outlineWords[word] && slices.Contains(words, word) {
			failures = append(failures, fmt.Errorf("resource words list %q, which only a %s row carries", word, kind))
		}
	}
	return errors.Join(failures...)
}
