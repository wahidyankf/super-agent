package unit_test

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// variant is one document a Given prepares: a base document with each (old, new) pair of text replaced once.
type variant struct {
	base  string
	pairs []string
}

// change returns the variant that replaces each (old, new) pair of base.
func change(base string, pairs ...string) variant {
	return variant{base: base, pairs: pairs}
}

// world is the state of one scenario. Each scenario gets its own, so scenarios may run at once.
type world struct {
	// What the Given prepares. A nil document or model means that no Given prepared one.
	doc        *string
	model      *spec.Spec
	body       any
	pair       accessPair
	shape      shapeCase
	bundled    bool   // the review reads the document with the bundled loader
	brokenPath string // the field that the Given broke, where a later step names no path
	hidden     string // text that no finding and no review may show
	original   string // the schema as first read

	// What the When got back.
	result                       *spec.Result
	checked                      bool
	findings                     []spec.Finding
	allowed                      *bool
	sizeLimit, depthLimit, depth int
	reviews                      []string
	line, errorText              string
	schema, schemaAgain          []byte
}

// register binds every step of the corpus to this world.
func (w *world) register(bind *bddsuite.Binder) {
	w.registerDocumentSteps(bind)
	w.registerOutcomeSteps(bind)
	w.registerChangeSteps(bind)
	w.registerAccessSteps(bind)
	w.registerBundledSteps(bind)
	w.registerConfigurationSteps(bind)
	w.registerLayoutSteps(bind)
	w.registerReadingSteps(bind)
	w.registerFallbackSteps(bind)
	w.registerModelSteps(bind)
	w.registerEchoSteps(bind)
	w.registerPaginationSteps(bind)
	w.registerParameterSteps(bind)
	w.registerRecordSteps(bind)
	w.registerRefusalSteps(bind)
	w.registerFindingSteps(bind)
	w.registerShapeSteps(bind)
	w.registerReviewSteps(bind)
	w.registerSchemaSteps(bind)
	w.registerSemanticSteps(bind)
}

// registerDocumentSteps binds the loading of the prepared document.
func (w *world) registerDocumentSteps(bind *bddsuite.Binder) {
	bind.Given(`^the bundled example connector spec$`, w.given(change(exampleWiki)))
	bind.When(`^the caller validates the spec document$`, w.validate)
}

// registerOutcomeSteps binds the outcomes that several feature files share.
func (w *world) registerOutcomeSteps(bind *bddsuite.Binder) {
	bind.Then(`^the spec is (accepted|refused)$`, w.specIs)
	bind.Then(`^the finding names the path (\S+)$`, w.findingNamesPath)
	bind.Then(`^the finding names the whole document, not a field$`, w.findingNamesWholeDocument)
}

// registerChangeSteps binds the Given sentences that name one change to the bundled example.
func (w *world) registerChangeSteps(bind *bddsuite.Binder) {
	changes := schemaChanges()
	maps.Copy(changes, semanticChanges())
	maps.Copy(changes, chainChanges())
	bind.Given(`^a connector spec in which (.+)$`, w.choose(changes))
}

// use sets the document under test.
func (w *world) use(doc string) {
	w.doc = &doc
}

// apply sets the document under test to the variant. It fails when the base lacks a text that the variant replaces.
func (w *world) apply(v variant) error {
	doc, err := mutate(v.base, v.pairs...)
	if err != nil {
		return err
	}
	w.use(doc)
	return nil
}

// given returns the step that prepares one fixed variant.
func (w *world) given(v variant) func() error {
	return func() error { return w.apply(v) }
}

// givenAfterAccepted returns the step that first requires the base to be accepted, so that the refusal of the variant
// comes from its change alone, and then prepares the variant.
func (w *world) givenAfterAccepted(v variant) func() error {
	return func() error {
		if err := accepted(validate(v.base)); err != nil {
			return fmt.Errorf("the base document: %w", err)
		}
		return w.apply(v)
	}
}

// givenEach binds each sentence of the table, as the feature files write it, to the variant it describes.
func (w *world) givenEach(bind *bddsuite.Binder, table map[string]variant) {
	for _, sentence := range slices.Sorted(maps.Keys(table)) {
		bind.Given("^"+regexp.QuoteMeta(sentence)+"$", w.given(table[sentence]))
	}
}

// choose returns the step that prepares the variant the sentence names. It fails on a name that the table does not
// hold, so a new Examples row cannot pass on the document of another row.
func (w *world) choose(table map[string]variant) func(string) error {
	return func(name string) error {
		v, err := lookup(table, name)
		if err != nil {
			return err
		}
		return w.apply(v)
	}
}

// lookup returns the entry of the table under name.
func lookup[T any](table map[string]T, name string) (T, error) {
	entry, ok := table[name]
	if !ok {
		return entry, fmt.Errorf("nothing is prepared for %q", name)
	}
	return entry, nil
}

// document returns the document that a Given prepared.
func (w *world) document() (string, error) {
	if w.doc == nil {
		return "", errors.New("no Given prepared a document")
	}
	return *w.doc, nil
}

// validate runs the user loader on the prepared document.
func (w *world) validate() error {
	doc, err := w.document()
	if err != nil {
		return err
	}
	result := validate(doc)
	w.result = &result
	return nil
}

// loaded returns what a loader returned to the When.
func (w *world) loaded() (spec.Result, error) {
	if w.result == nil {
		return spec.Result{}, errors.New("no When loaded a document")
	}
	return *w.result, nil
}

// refusedResult returns the result of a document that the When refused.
func (w *world) refusedResult() (spec.Result, error) {
	result, err := w.loaded()
	if err != nil {
		return result, err
	}
	return result, refused(result)
}

// specIs checks the verdict of the document.
func (w *world) specIs(verdict string) error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if verdict == "accepted" {
		return accepted(result)
	}
	return refused(result)
}

// findingNamesPath checks for a finding at exactly path: among the findings of a check of a model when the When ran
// one, and else among those of a refused document.
func (w *world) findingNamesPath(path string) error {
	findings := w.findings
	if !w.checked {
		result, err := w.refusedResult()
		if err != nil {
			return err
		}
		findings = result.Findings
	}
	if !hasFindingPath(findings, path) {
		return fmt.Errorf("no finding at %q; findings:\n%s", path, lines(findings))
	}
	return nil
}

// findingNamesWholeDocument checks that a refused document has one finding, and that its path is empty.
func (w *world) findingNamesWholeDocument() error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	if len(result.Findings) != 1 || result.Findings[0].Path != "" {
		return fmt.Errorf("want one finding for the whole document; findings:\n%s", text(result))
	}
	return nil
}

// validate runs the user loader on a document.
func validate(doc string) spec.Result {
	return spec.Validate([]byte(doc))
}

// accepted checks that the document passed every rule and has a model.
func accepted(result spec.Result) error {
	if !result.Valid() {
		return fmt.Errorf("the spec is refused; want accepted. findings:\n%s", text(result))
	}
	if result.Spec == nil {
		return errors.New("an accepted spec has no model")
	}
	return nil
}

// refused checks that the document is refused, with no model and only the stable code.
func refused(result spec.Result) error {
	if result.Valid() {
		return errors.New("the spec is accepted; want refused")
	}
	if result.Spec != nil {
		return errors.New("a refused spec has a model")
	}
	for _, f := range result.Findings {
		if f.Code != spec.CodeSpecInvalid {
			return fmt.Errorf("finding code = %q; want %q", f.Code, spec.CodeSpecInvalid)
		}
	}
	return nil
}

// hasFindingPath reports whether a list of findings holds one at exactly path. An empty path names the whole document.
func hasFindingPath(findings []spec.Finding, path string) bool {
	return slices.ContainsFunc(findings, func(f spec.Finding) bool { return f.Path == path })
}

// lines returns the finding lines of a list, one per finding, for a failure message.
func lines(findings []spec.Finding) string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.String())
	}
	return strings.Join(out, "\n")
}

// text returns the finding lines of a result.
func text(result spec.Result) string {
	return lines(result.Findings)
}
