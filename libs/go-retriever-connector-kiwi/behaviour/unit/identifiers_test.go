package unit_test

import (
	"context"
	"errors"
	"fmt"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

// registerIdentifierSteps binds identifiers.feature. The writes feature shares its refusal of a misshapen product ID.
func (w *world) registerIdentifierSteps(bind *bddsuite.Binder) {
	bind.Given(`^the product ID (\S+)$`, w.theProductID)
	bind.When(`^the caller parses the product ID$`, w.parsesTheProductID)
	bind.Then(`^the product ID is accepted$`, w.productIDIsAccepted)
	bind.Then(`^the product ID is refused as invalid$`, w.productIDIsRefused)
	bind.Given(`^the document ID (\S+)$`, w.theDocumentID)
	bind.When(`^the caller parses the document ID$`, w.parsesTheDocumentID)
	bind.Then(`^the document ID is accepted$`, w.documentIDIsAccepted)
	bind.Given(`^the (\S+) given where a (plan|case) ID is needed$`, w.anIDInAPosition)
	bind.When(`^the caller parses the ID for that position$`, w.perform)
	bind.Then(`^the ID is refused as an invalid document ID$`, w.isAnInvalidDocumentID)
}

// registerFormatterSteps binds the formatters, and the refusal of a misshapen product ID before any request.
func (w *world) registerFormatterSteps(bind *bddsuite.Binder) {
	bind.Given(`^a product ID, a plan ID, and a case ID$`, w.sample)
	bind.When(`^the caller formats each ID and parses the text again$`, w.formatsAndParsesEachID)
	bind.Then(`^each formatted text is the canonical text of its ID$`, w.formattedTextsAreCanonical)
	bind.Then(`^each parse returns the same ID$`, w.eachParseReturnsTheSameID)
	bind.Given(`^a create that names a product ID in the wrong shape$`, w.aCreateWithAMisshapenProduct)
	bind.Then(`^the create is refused and no lookup is sent$`, w.refusedWithNothingSent)
}

// theProductID keeps the text. The server also holds the largest product number, so a canonical ID finds a product.
func (w *world) theProductID(raw string) error {
	w.id = raw
	dataset := sampleDataset()
	dataset.Products = append(dataset.Products, kiwistub.Product{ID: 123456789, Name: "Large"})
	_, err := w.stubbed(raw, dataset)
	return err
}

func (w *world) parsesTheProductID(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.nodes, subject.err = treeOf(ctx, subject.gw, w.id)
		return nil
	})
}

func (w *world) productIDIsAccepted() error {
	return w.each(func(subject *trial) error {
		if errors.Is(subject.err, contract.ErrInvalidCollectionID) {
			return fmt.Errorf("the canonical product ID %q was refused: %w", w.id, subject.err)
		}
		if subject.calls("Product.filter") != 1 {
			return errors.New("the product ID was not sent to the server")
		}
		return nil
	})
}

func (w *world) productIDIsRefused() error {
	return w.each(func(subject *trial) error {
		if !errors.Is(subject.err, contract.ErrInvalidCollectionID) {
			return fmt.Errorf("the product ID %q was not refused as invalid: %s", w.id, describe(subject.err))
		}
		if n := subject.sent(); n != 0 {
			return fmt.Errorf("%d requests were sent for an invalid product ID", n)
		}
		return nil
	})
}

// theDocumentID keeps the text. The server also holds case 3, which one row of the outline names.
func (w *world) theDocumentID(raw string) error {
	w.id = raw
	dataset := sampleDataset()
	dataset.Cases = append(dataset.Cases, kiwistub.Case{ID: 3, Summary: "Third", Sortkey: 3, Status: 1, Priority: 2, Category: 1, Text: "", Plans: nil, Legacy: kiwistub.Legacy{}})
	_, err := w.stubbed(raw, dataset)
	return err
}

func (w *world) parsesTheDocumentID(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.document, subject.err = docOf(ctx, subject.gw, w.id)
		return nil
	})
}

func (w *world) documentIDIsAccepted() error {
	return w.succeeded(func(subject *trial) error {
		if subject.document.ID != w.id {
			return fmt.Errorf("the document ID is %q, want %q", subject.document.ID, w.id)
		}
		return nil
	})
}

// anIDInAPosition prepares an add of a case to a plan with raw where the ID of position goes.
func (w *world) anIDInAPosition(raw, position string) error {
	planID, caseID := "plan-2", "case-12"
	if position == "plan" {
		planID = raw
	} else {
		caseID = raw
	}
	subject, err := w.stubbed(raw+" as a "+position, sampleDataset())
	if err != nil {
		return err
	}
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.Write(ctx, contract.OpKiwiPlansAddCase, contract.NewArgs(map[string]any{"planId": planID, "caseId": caseID}))
		return err
	}
	return nil
}

func (w *world) isAnInvalidDocumentID() error {
	return w.each(func(subject *trial) error {
		if !errors.Is(subject.err, contract.ErrInvalidDocumentID) {
			return fmt.Errorf("the ID was not refused as an invalid document ID: %s", describe(subject.err))
		}
		if n := subject.calls("TestPlan.add_case"); n != 0 {
			return fmt.Errorf("%d add requests were sent for a misplaced ID", n)
		}
		return nil
	})
}

// formatsAndParsesEachID reads the IDs that the adapter formats, and gives the product ID back to it.
func (w *world) formatsAndParsesEachID(ctx context.Context) error {
	subject, err := w.one()
	if err != nil {
		return err
	}
	subject.collections, subject.err = subject.gw.ListCollections(ctx)
	if subject.err != nil || len(subject.collections) == 0 {
		return fmt.Errorf("the product list is %v with error %s", subject.collections, describe(subject.err))
	}
	subject.nodes, subject.err = treeOf(ctx, subject.gw, subject.collections[0].ID)
	return nil
}

func (w *world) formattedTextsAreCanonical() error {
	return w.succeeded(func(subject *trial) error {
		if subject.collections[0].ID != "product-1" {
			return fmt.Errorf("the product ID is %v, want product-1", subject.collections)
		}
		have := setOf(nodeIDs(subject.nodes))
		for _, want := range []string{"plan-1", "plan-2", "case-12", "case-13"} {
			if !have[want] {
				return fmt.Errorf("the tree does not name %s: %v", want, nodeIDs(subject.nodes))
			}
		}
		return nil
	})
}

// eachParseReturnsTheSameID reads the document of a plan and of a case, and compares the ID each one holds.
func (w *world) eachParseReturnsTheSameID(ctx context.Context) error {
	return w.succeeded(func(subject *trial) error {
		for _, raw := range []string{"plan-2", "case-12"} {
			doc, err := docOf(ctx, subject.gw, raw)
			if err != nil {
				return fmt.Errorf("read %s: %w", raw, err)
			}
			if doc.ID != raw {
				return fmt.Errorf("parsing %s returned %q", raw, doc.ID)
			}
		}
		return nil
	})
}

func (w *world) aCreateWithAMisshapenProduct() error {
	subject, err := w.stubbed("product-01", sampleDataset())
	if err != nil {
		return err
	}
	subject.want = contract.ErrInvalidCollectionID
	subject.run = func(ctx context.Context) error {
		_, err := subject.gw.Write(ctx, contract.OpKiwiTestCasesCreate, contract.NewArgs(map[string]any{
			"summary": "New case", "product": "product-01", "category": "Functional", "priority": "P1",
		}))
		return err
	}
	return nil
}
