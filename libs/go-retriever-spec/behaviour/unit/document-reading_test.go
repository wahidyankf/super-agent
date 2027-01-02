package unit_test

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// readingConstructs are the YAML constructs that the spec does not allow, as the Examples name them.
func readingConstructs() map[string]variant {
	return map[string]variant{
		"an alias where an operation summary belongs": change(exampleWiki,
			"    summary: List documents.\n", "    summary: &first List documents.\n",
			"    summary: Read one document.\n", "    summary: *first\n"),
		"an anchor on the top-level summary": change(exampleWiki,
			"summary: Reads and writes documents of an example wiki.",
			"summary: &top Reads and writes documents of an example wiki."),
		"a second value for the top-level kind key": change(exampleWiki,
			"kind: example-wiki\n", "kind: example-wiki\nkind: example-wiki\n"),
	}
}

// exampleSummary is the summary line of the bundled example.
const exampleSummary = "summary: Reads and writes documents of an example wiki."

// taggedValues are the documents in which one field carries a tag or a timestamp, by "field = value".
func taggedValues() map[string]variant {
	return map[string]variant{
		"summary = a custom YAML tag": change(exampleWiki,
			exampleSummary, "summary: !custom Reads and writes documents of an example wiki."),
		"summary = a bare date": change(exampleWiki, exampleSummary, "summary: 2026-11-22"),
		"endpoint = a custom YAML tag": change(exampleWiki,
			"endpoint:\n  base_path: /v1", "endpoint: !custom\n  base_path: /v1"),
		"endpoint host suffix = a custom YAML tag": change(exampleWiki,
			"  host_suffix:\n    - .example.test", "  host_suffix: !custom\n    - .example.test"),
	}
}

// plainValues are the documents in which a number or a flag is not a plain finite value, by "field = value".
func plainValues() map[string]variant {
	const kind = "kind: example-wiki\n"
	return map[string]variant{
		"a top-level field = not-a-number":       change(exampleWiki, kind, kind+"nan: .nan\n"),
		"a top-level field = an infinite number": change(exampleWiki, kind, kind+"inf: .inf\n"),
		"a parameter required flag = a value that is not true or false": change(exampleWiki,
			"        required: false\n        help: The cursor of the next page.",
			"        required: maybe\n        help: The cursor of the next page."),
		"a parameter default = a value that is not finite": change(exampleWiki,
			"        default: 20\n    pagination:", "        default: .nan\n    pagination:"),
	}
}

// readingDocuments are the fixed Given sentences whose document is the bundled example with one change.
func readingDocuments() map[string]variant {
	return map[string]variant{
		"a valid connector spec with a numeric key added beside its fields": change(exampleWiki,
			"version: 1\n", "version: 1\n1: one\n"),
		"a valid connector spec followed by a document separator and a second document": change(
			exampleWiki + "---\nversion: 1\n"),
		"a document whose root is a YAML list instead of a mapping": change("- version: 1\n- kind: example-wiki\n"),
		"a document with no content":                                change(""),
	}
}

// overSize returns the bundled example followed by a comment that makes it longer than the size cap.
func overSize() string {
	return exampleWiki + "#" + strings.Repeat("x", spec.MaxBytes)
}

// registerReadingSteps binds the steps of reading one document.
func (w *world) registerReadingSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, readingDocuments())
	bind.Given(`^a valid connector spec padded with a trailing comment to exactly 256 KiB$`, w.exactSize)
	bind.Given(`^a valid connector spec followed by a trailing comment that makes it longer than 256 KiB$`,
		w.given(change(overSize())))
	bind.Given(`^a valid connector spec that uses (.+)$`, w.choose(readingConstructs()))
	bind.Given(`^a valid connector spec whose (summary|endpoint|endpoint host suffix) carries (.+)$`,
		w.chooseSetting(taggedValues()))
	bind.Given(`^a valid connector spec in which (.+) is written as (.+)$`, w.chooseSetting(plainValues()))
	bind.Given(`^a document with an unclosed flow sequence in its first field$`, w.unclosedSequence)
	bind.Then(`^the caller gets (?:a|the) model of the spec$`, w.getsTheModel)
	bind.Then(`^the caller gets no error$`, w.getsNoError)
	bind.Then(`^no finding repeats the broken text of the document$`, w.findingsHideTheText)
}

func (w *world) exactSize() error {
	doc := exampleWiki + "#" + strings.Repeat("x", spec.MaxBytes-len(exampleWiki)-1)
	if len(doc) != spec.MaxBytes {
		return fmt.Errorf("fixture is %d bytes; want %d", len(doc), spec.MaxBytes)
	}
	w.use(doc)
	return nil
}

func (w *world) unclosedSequence() error {
	_, rest, found := strings.Cut(exampleWiki, "kind:")
	if !found {
		return errors.New("the example spec has no kind line")
	}
	w.hidden = "broken-token"
	w.use("version: [" + w.hidden + "\nkind:" + rest)
	return nil
}

func (w *world) getsTheModel() error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if result.Spec == nil {
		return fmt.Errorf("no model; findings:\n%s", text(result))
	}
	if result.Spec.Kind != "example-wiki" {
		return fmt.Errorf("model kind = %q; want example-wiki", result.Spec.Kind)
	}
	return nil
}

func (w *world) getsNoError() error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if err = result.Err(); err != nil {
		return fmt.Errorf("the result has an error: %w", err)
	}
	return nil
}

// findingsHideTheText checks that no finding shows the text that the Given hid in the document.
func (w *world) findingsHideTheText() error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if w.hidden == "" {
		return errors.New("no Given named a text to hide")
	}
	if strings.Contains(text(result), w.hidden) {
		return fmt.Errorf("a finding shows %q:\n%s", w.hidden, text(result))
	}
	return nil
}
