package unit_test

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

// rawText is a case text with an escaped character, a control character, a tab, and a line feed.
const rawText = "Tom &amp; Jerry\x01 tab\tline\nnext"

// registerTextSteps binds the text rules of documents-and-text.feature.
func (w *world) registerTextSteps(bind *bddsuite.Binder) {
	bind.Given(`^a Kiwi text that holds an escaped character and a control character$`, w.holdsRawText)
	bind.When(`^the caller reads the text$`, w.readsTheText)
	bind.Then(`^the text is unescaped once$`, w.textIsUnescapedOnce)
	bind.Then(`^the control character is removed$`, w.controlCharacterIsRemoved)
	bind.Then(`^the tab and the line feed are kept$`, w.tabAndLineFeedAreKept)
}

// registerDocumentSteps binds the layouts of the case and plan documents.
func (w *world) registerDocumentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a case with its metadata and its text$`, w.aCaseOfTheSample)
	bind.Given(`^a case that Kiwi returns with its legacy fields$`, w.aCaseWithLegacyFields)
	bind.Given(`^a case that Kiwi returns without legacy fields$`, w.aCaseOfTheSample)
	bind.Given(`^a plan with metadata, text, and two cases$`, w.aPlanWithTwoCases)
	bind.Given(`^a plan with no cases and no parent and no text$`, w.anEmptyPlan)
	bind.When(`^the caller reads the document of (?:the|that) (plan|case)$`, w.readsTheDocument)
	bind.Then(`^the document holds the metadata and the text of the case$`, w.holdsCaseMetadataAndText)
	bind.Then(`^the legacy fields appear as four sections in order$`, w.legacyFieldsAreSectionsInOrder)
	bind.Then(`^the document has no legacy sections$`, w.hasNoLegacySections)
	bind.Then(`^the document holds the metadata and text of the plan$`, w.holdsPlanMetadataAndText)
	bind.Then(`^it has one line for each case in the order given$`, w.hasOneLinePerCaseInOrder)
	bind.Then(`^the document says that the plan has no cases$`, w.saysThePlanHasNoCases)
}

// documentHas runs check on the Markdown of every document that a trial read.
func (w *world) documentHas(check func(markdown string) error) error {
	return w.succeeded(func(subject *trial) error { return check(subject.document.Markdown) })
}

func (w *world) holdsRawText() error {
	dataset := sampleDataset()
	dataset.Cases[0].Text = rawText
	_, err := w.stubbed("raw text", dataset)
	return err
}

func (w *world) readsTheText(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.document, subject.err = docOf(ctx, subject.gw, "case-12")
		return nil
	})
}

func (w *world) textIsUnescapedOnce() error {
	return w.documentHas(func(markdown string) error { return containsAll(markdown, "Tom &amp; Jerry") })
}

func (w *world) controlCharacterIsRemoved() error {
	return w.documentHas(func(markdown string) error {
		if strings.ContainsRune(markdown, 0x01) {
			return fmt.Errorf("the control character survived:\n%q", markdown)
		}
		return nil
	})
}

func (w *world) tabAndLineFeedAreKept() error {
	return w.documentHas(func(markdown string) error { return containsAll(markdown, "Tom &amp; Jerry tab\tline\nnext") })
}

func (w *world) aCaseOfTheSample() error {
	w.id = "case-12"
	return w.sample()
}

func (w *world) aCaseWithLegacyFields() error {
	w.id = "case-12"
	dataset := sampleDataset()
	dataset.Cases[0].Legacy = kiwistub.Legacy{Setup: "Open the app", Action: "Click login", Effect: "The home page shows", Breakdown: "Smoke only"}
	_, err := w.stubbed("legacy fields", dataset)
	return err
}

func (w *world) aPlanWithTwoCases() error {
	w.id = "plan-2"
	return w.sample()
}

func (w *world) anEmptyPlan() error {
	w.id = "plan-3"
	_, err := w.stubbed("empty plan", kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}},
		Plans:    []kiwistub.Plan{{ID: 3, Name: "Empty plan", Product: 1, Parent: 0, Text: ""}},
	})
	return err
}

func (w *world) readsTheDocument(ctx context.Context, kind string) error {
	if !strings.HasPrefix(w.id, kind+"-") {
		return errors.New("the Given named no " + kind)
	}
	return w.each(func(subject *trial) error {
		subject.document, subject.err = docOf(ctx, subject.gw, w.id)
		return nil
	})
}

func (w *world) holdsCaseMetadataAndText() error {
	return w.documentHas(func(markdown string) error {
		return containsAll(markdown, "# Login works", "- Status: CONFIRMED", "- Priority: P1", "- Category: Functional", "Open the login page.")
	})
}

func (w *world) legacyFieldsAreSectionsInOrder() error {
	return w.documentHas(func(markdown string) error {
		return inOrder(markdown, "## Setup", "## Action", "## Expected result", "## Breakdown")
	})
}

func (w *world) hasNoLegacySections() error {
	return w.documentHas(func(markdown string) error {
		return containsNone(markdown, "## Setup", "## Action", "## Expected result", "## Breakdown")
	})
}

func (w *world) holdsPlanMetadataAndText() error {
	return w.documentHas(func(markdown string) error {
		return containsAll(markdown, "# Login", "- Product: product-1", "- Parent: plan-1", "Check the login flow.")
	})
}

func (w *world) hasOneLinePerCaseInOrder() error {
	return w.documentHas(func(markdown string) error {
		return inOrder(markdown, "## Test cases", "- case-12: Login works", "- case-13: Logout works")
	})
}

func (w *world) saysThePlanHasNoCases() error {
	return w.documentHas(func(markdown string) error {
		return errors.Join(containsAll(markdown, "(no test cases)"), containsNone(markdown, "- Parent:"))
	})
}
