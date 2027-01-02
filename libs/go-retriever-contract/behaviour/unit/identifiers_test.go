package unit_test

import (
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// idSentinels returns the error of each identifier grammar, by the words the sentences use.
func idSentinels() map[string]error {
	return map[string]error{
		"collection": contract.ErrInvalidCollectionID,
		"document":   contract.ErrInvalidDocumentID,
		"ID":         contract.ErrInvalidID,
		"UUID":       contract.ErrInvalidUUID,
		"share ID":   contract.ErrInvalidShareID,
	}
}

// withText runs use over the text that a Given of the scenario gave.
func (w *world) withText(use func(string)) func() error {
	return func() error {
		text, err := given[string](w, "text")
		if err != nil {
			return err
		}
		use(text)
		return nil
	}
}

// registerIdentifierSteps binds the sentences of the collection, document, source, UUID, and share IDs.
func (w *world) registerIdentifierSteps(steps *binder) {
	steps.Given(`^an ID made of (\d+) letter a characters$`, w.giveLetters("ID"))
	steps.Given(`^a source ID made of (\d+) letter a characters$`, w.giveLetters("text"))
	steps.When(`^the caller builds a (collection|document) ID from the text$`, w.buildID)
	steps.When(`^the caller validates the ID$`, func() error {
		id, err := given[string](w, "ID")
		if err != nil {
			return err
		}
		w.checked(contract.ValidateID(id))
		return nil
	})
	steps.When(`^the caller builds a source ID from the text$`, w.withText(func(text string) {
		id, err := contract.NewSourceID(text)
		w.returns("source ID", id, err, id == (contract.SourceID{}))
	}))
	steps.When(`^the caller validates the text as a UUID$`, w.withText(func(text string) {
		w.checked(contract.ValidateUUID(text))
	}))
	steps.When(`^the caller validates the text as a share ID$`, w.withText(func(text string) {
		w.checked(contract.ValidateShareID(text))
	}))
	steps.Then(`^the ID is built and its text is "([^"]*)"$`, w.idTextIs)
	steps.Then(`^the call returns an invalid (collection|document) ID error and no ID$`, w.idIsRefused)
	steps.Then(`^the source ID is built and its text is "([^"]*)"$`, w.sourceIDTextIs)
	steps.Then(`^the source ID is built and its text is the (\d+) letter a characters$`, w.sourceIDIsLetters)
	steps.Then(`^the call returns the invalid source ID error and no source ID$`, func() error {
		if err := w.refused("source ID"); err != nil {
			return err
		}
		return matches(w.err, contract.ErrInvalidSourceID)
	})
}

func (w *world) buildID(kind string) error {
	text, err := given[string](w, "text")
	if err != nil {
		return err
	}
	if kind == "collection" {
		collection, refusal := contract.NewCollectionID(text)
		w.returns("ID", collection.String(), refusal, collection == (contract.CollectionID{}))
		return nil
	}
	document, refusal := contract.NewDocumentID(text)
	w.returns("ID", document.String(), refusal, document == (contract.DocumentID{}))
	return nil
}

func (w *world) idTextIs(want string) error {
	id, err := returned[string](w, "ID")
	if err != nil {
		return err
	}
	return isText("ID text", id, want)
}

func (w *world) idIsRefused(kind string) error {
	if err := w.refused("ID"); err != nil {
		return err
	}
	return matchesNamed(w.err, idSentinels(), kind)
}

// matchesNamed fails unless err matches the sentinel that sentinels holds for name.
func matchesNamed(err error, sentinels map[string]error, name string) error {
	sentinel, ok := sentinels[name]
	if !ok {
		return fmt.Errorf("no library error is named %q", name)
	}
	return matches(err, sentinel)
}

func (w *world) sourceIDTextIs(want string) error {
	id, err := returned[contract.SourceID](w, "source ID")
	if err != nil {
		return err
	}
	return isText("source ID text", id.String(), want)
}

func (w *world) sourceIDIsLetters(count int) error {
	text, err := given[string](w, "text")
	if err != nil {
		return err
	}
	if len(text) != count {
		return fmt.Errorf("the scenario gave %d characters, not %d", len(text), count)
	}
	return w.sourceIDTextIs(text)
}
