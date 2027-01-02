package unit_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// tokenShaped is a credential-shaped run that a finding must never show.
const tokenShaped = "ghp_" + "aB3dE5fG7hJ9kL1mN3pQ5rS7tU9vW1xY3zA5"

// docsDeleteExample is the example of the fourth operation. Removing it leaves that operation with no example.
const docsDeleteExample = "    examples:\n      - request:\n          id: doc-1\n        response:\n          status: 204\n        expect: {}\n"

// bracedSummary is the change that puts braces into the summary of the bundled example.
func bracedSummary() variant {
	return change(exampleWiki, exampleSummary, "summary: Reads {documents} of an example wiki.")
}

// unknownSlot is the change that renames the path slot of the second operation, so no parameter declares it.
func unknownSlot() variant {
	return change(exampleWiki, "    path: /docs/{id}\n    params:", "    path: /docs/{doc}\n    params:")
}

// brokenRules are the documents that each break one rule, as the Examples name them.
func brokenRules() map[string]variant {
	return map[string]variant{
		"a summary with braces":        bracedSummary(),
		"an operation with no example": change(exampleWiki, docsDeleteExample, ""),
		"an unknown parameter kind": change(exampleWiki,
			"      - name: limit\n        type: Limit", "      - name: limit\n        type: Bogus"),
		"an operation id outside its kind": change(exampleWiki,
			"  - id: example-wiki.docs.list", "  - id: other.docs.list"),
		"a path slot with no declared parameter": unknownSlot(),
	}
}

// credentialPlaces are the documents that hold a credential-shaped value, by "shape = place".
func credentialPlaces() map[string]variant {
	return map[string]variant{
		"a token-shaped string = the summary": change(exampleWiki,
			exampleSummary, "summary: Reads with "+tokenShaped+" tokens."),
		"a bearer-shaped string = the title of an example reply body": change(exampleWiki,
			"            title: First document\n            body: <p>Hello</p>",
			"            title: Bearer "+tokenShaped+"\n            body: <p>Hello</p>"),
		"an Authorization header = the headers of an example reply": change(exampleWiki,
			"          status: 200\n          body:\n            title: First document",
			"          status: 200\n          headers:\n            Authorization: Bearer "+tokenShaped+
				"\n          body:\n            title: First document"),
	}
}

// refusalDocuments are the fixed Given sentences of the refusals.
func refusalDocuments() map[string]variant {
	twoRules := change(exampleWiki,
		exampleSummary, "summary: Reads {documents} of an example wiki.", docsDeleteExample, "")
	return map[string]variant{
		"a connector spec whose summary has braces and whose fourth operation has no example": twoRules,
		"a connector spec that breaks two rules":                                              twoRules,
		"a connector spec that breaks one rule":                                               unknownSlot(),
		"a document of more than 256 KiB":                                                     change(overSize()),
		"a connector spec with an extra top-level field named extra": change(exampleWiki,
			"kind: example-wiki\n", "kind: example-wiki\nextra: x\n"),
	}
}

// registerRefusalSteps binds the Given sentences and the calls of the refusals.
func (w *world) registerRefusalSteps(bind *bddsuite.Binder) {
	w.givenEach(bind, refusalDocuments())
	bind.Given(`^a connector spec that breaks the rule of (.+)$`, w.brokenRule)
	bind.Given(`^a connector spec with an unknown field whose name is a long random token$`, w.unknownTokenField)
	bind.Given(`^a connector spec that puts (.+) into (.+)$`, w.credentialValue)
	bind.Given(`^a finding that names the whole document and breaks the size rule$`, w.wholeDocumentFinding)
	bind.When(`^the caller prints the finding as one line$`, w.printFinding)
	bind.Then(`^the caller prints the finding as one line$`, w.printFinding)
	bind.When(`^the caller reads the error text of the refused spec$`, w.readErrorText)
}

// registerFindingSteps binds the outcomes of the refusals.
func (w *world) registerFindingSteps(bind *bddsuite.Binder) {
	bind.Then(`^the caller gets no model of the spec$`, w.getsNoModel)
	bind.Then(`^the finding carries the code (\S+)$`, w.findingsCarryCode)
	bind.Then(`^the findings are listed in path order, so (\S+) comes before (\S+)$`, w.findingsInOrder)
	bind.Then(`^the error of the result matches the spec error sentinel$`, w.errorMatchesSentinel)
	bind.Then(`^the finding names the whole document, shown as "([^"]*)"$`, w.wholeDocumentShownAs)
	bind.Then(`^the finding shows the placeholder "([^"]*)" in place of the field name$`, w.findingShows)
	bind.Then(`^no finding shows the token$`, w.findingsHideTheText)
	bind.Then(`^no finding shows the credential-shaped value$`, w.findingsHideTheText)
	bind.Then(`^the line reads (\S+), then (?:the path )?(\S+), then the broken rule$`, w.lineReads)
	bind.Then(`^the error text has one line for each finding$`, w.errorTextHasOneLinePerFinding)
	bind.Then(`^the error text shows no value of the spec$`, w.errorTextShowsNoValue)
}

func (w *world) brokenRule(name string) error {
	if name == "a summary with braces" {
		w.brokenPath = "/summary"
	}
	return w.choose(brokenRules())(name)
}

func (w *world) unknownTokenField() error {
	w.hidden = "Q9vR7sLmT2pW4kZ8.hN3aB6cD1eF5gJ0"
	return w.apply(change(exampleWiki, "kind: example-wiki\n", "kind: example-wiki\n\""+w.hidden+"\": x\n"))
}

func (w *world) credentialValue(shape, place string) error {
	w.hidden = tokenShaped
	return w.choose(credentialPlaces())(shape + " = " + place)
}

// wholeDocumentFinding loads a document over the size cap, whose refusal names the whole document.
func (w *world) wholeDocumentFinding() error {
	w.use(overSize())
	if err := w.validate(); err != nil {
		return err
	}
	return w.findingNamesPath("")
}

// printFinding prints the finding at the field that the Given broke, and checks that the print is one line.
func (w *world) printFinding() error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	for _, f := range result.Findings {
		if f.Path != w.brokenPath {
			continue
		}
		w.line = f.String()
		if strings.Contains(w.line, "\n") {
			return fmt.Errorf("finding prints as more than one line: %q", w.line)
		}
		return nil
	}
	return fmt.Errorf("no finding at %q; findings:\n%s", w.brokenPath, text(result))
}

func (w *world) readErrorText() error {
	if err := w.validate(); err != nil {
		return err
	}
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	refusal := result.Err()
	if refusal == nil {
		return errors.New("a refused spec has no error")
	}
	w.errorText = refusal.Error()
	return nil
}

func (w *world) getsNoModel() error {
	_, err := w.refusedResult()
	return err
}

func (w *world) findingsCarryCode(code string) error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	if code != spec.CodeSpecInvalid || len(result.Findings) == 0 {
		return fmt.Errorf("the stable code is %q, not %q; findings:\n%s", spec.CodeSpecInvalid, code, text(result))
	}
	return nil
}

func (w *world) findingsInOrder(first, second string) error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	at := func(path string) int {
		return slices.IndexFunc(result.Findings, func(f spec.Finding) bool { return f.Path == path })
	}
	earlier, later := at(first), at(second)
	if earlier < 0 || later < 0 {
		return fmt.Errorf("want findings at %s and %s; findings:\n%s", first, second, text(result))
	}
	if earlier > later {
		return fmt.Errorf("%s comes after %s; findings:\n%s", first, second, text(result))
	}
	return nil
}

func (w *world) errorMatchesSentinel() error {
	result, err := w.refusedResult()
	if err != nil {
		return err
	}
	if !errors.Is(result.Err(), spec.ErrInvalid) {
		return fmt.Errorf("Err() = %w; want a match with ErrInvalid", result.Err())
	}
	return nil
}

func (w *world) wholeDocumentShownAs(shown string) error {
	if err := w.findingNamesPath(""); err != nil {
		return err
	}
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if got := result.Findings[0].String(); !strings.Contains(got, shown) {
		return fmt.Errorf("finding = %q; want it to show %s", got, shown)
	}
	return nil
}

func (w *world) findingShows(placeholder string) error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if !strings.Contains(text(result), placeholder) {
		return fmt.Errorf("no finding shows the placeholder %s:\n%s", placeholder, text(result))
	}
	return nil
}

func (w *world) lineReads(code, path string) error {
	if code != spec.CodeSpecInvalid {
		return fmt.Errorf("the stable code is %q, not %q", spec.CodeSpecInvalid, code)
	}
	prefix := code + ": " + path + ": "
	if !strings.HasPrefix(w.line, prefix) || len(w.line) == len(prefix) {
		return fmt.Errorf("finding line = %q; want the code, then %s, then the rule", w.line, path)
	}
	return nil
}

func (w *world) errorTextHasOneLinePerFinding() error {
	result, err := w.loaded()
	if err != nil {
		return err
	}
	if w.errorText == "" || len(strings.Split(w.errorText, "\n")) != len(result.Findings) {
		return fmt.Errorf("the error does not have one line for each of %d findings:\n%s",
			len(result.Findings), w.errorText)
	}
	return nil
}

func (w *world) errorTextShowsNoValue() error {
	if w.errorText == "" {
		return errors.New("no When read the error text")
	}
	if strings.Contains(w.errorText, "example-wiki.docs.list") || strings.Contains(w.errorText, "Reads") {
		return fmt.Errorf("the error text shows a value of the spec:\n%s", w.errorText)
	}
	return nil
}
