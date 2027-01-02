package unit_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

// registerListSteps binds the product list and the document steps of reads-and-documents.feature.
func (w *world) registerListSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway that holds two products$`, w.sample)
	bind.When(`^the caller lists the products$`, w.listsTheProducts)
	bind.Then(`^the result holds both products$`, w.resultHoldsBothProducts)
	bind.Given(`^a scripted Kiwi gateway that holds a plan with two cases$`, w.aPlanWithTwoCases)
	bind.Then(`^the document holds the plan's ID, title, and collection$`, w.holdsPlanIdentity)
	bind.Then(`^the document lists its cases$`, w.listsItsCases)
	bind.Given(`^a scripted Kiwi gateway that holds a case with a status, a priority, and a category$`, w.aCaseOfTheSample)
	bind.Then(`^the document names the status, the priority, and the category$`, w.namesStatusPriorityAndCategory)
	bind.Then(`^the product is the product of the category$`, w.productIsThatOfTheCategory)
	bind.Given(`^a scripted Kiwi gateway and two case documents to read$`, w.twoCaseDocuments)
	bind.When(`^the caller reads both documents$`, w.readsBothDocuments)
	bind.Then(`^each lookup table is read exactly once$`, w.eachLookupTableIsReadOnce)
}

// registerTreeSteps binds the collection trees.
func (w *world) registerTreeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway whose product holds a plan with cases and a child plan$`, w.aPlanWithAChildPlan)
	bind.Given(`^a scripted Kiwi gateway whose product holds no plans$`, w.aProductWithNoPlans)
	bind.Given(`^a scripted Kiwi gateway that holds no product with the asked ID$`, w.noSuchProduct)
	bind.Given(`^a scripted Kiwi gateway whose product holds 201 plans$`, w.aProductWithTooManyPlans)
	bind.Given(`^a scripted Kiwi gateway whose plans link each other as parents in a loop$`, w.plansInALoop)
	bind.Given(`^a scripted Kiwi gateway that sends two cases with the same sort key in reverse ID order$`, w.casesWithOneSortKey)
	bind.When(`^the caller reads the collection tree of (?:the|that) product$`, w.readsTheTree)
	bind.Then(`^the nodes come back as the plan, its cases, and then the child plan$`, w.nodesArePlanCasesChild)
	bind.Then(`^the tree is empty and no error is returned$`, w.treeIsEmpty)
	bind.Then(`^the read fails with the page-cap error and no case read is sent$`, w.failsAtThePageCap)
	bind.Then(`^each plan is listed exactly once$`, w.eachPlanIsListedOnce)
	bind.Then(`^the cases are listed in ID order$`, w.casesAreInIDOrder)
}

// registerReadSteps binds the refusals and the shapes of the replies that a read needs.
func (w *world) registerReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^a scripted Kiwi gateway whose reply names an ID of zero, a negative number, or a number too large for the range$`, w.idsOutsideTheRange)
	bind.When(`^the caller reads the collection tree or the document of that ID$`, w.readsTheTree)
	bind.When(`^the caller reads the case order of a product$`, w.readsTheTree)
	bind.Then(`^the read fails with an unexpected response$`, w.failsAsUnexpected)
	bind.Given(`^a read of an operation that is unknown, a write, a read of another kind, or a read with a bad argument$`, w.readsThatAreRefused)
	bind.Given(`^a scripted Kiwi gateway whose second reply of a read is a fault$`, w.theSecondReplyFails)
	bind.Then(`^the read returns that fault$`, w.failsAsTheGivenSays)
	bind.Then(`^no later reply is requested$`, w.noLaterReplyIsRequested)
	bind.Given(`^a scripted Kiwi gateway whose sort-key reply is a list, a scalar, a non-number key, or a value that is not a whole number$`, w.sortKeyRepliesOfTheWrongShape)
	bind.Given(`^a scripted Kiwi gateway whose rows hold an extra field and a null text field$`, w.rowsWithExtraAndNull)
	bind.When(`^the caller reads the rows$`, w.listsTheProducts)
	bind.Then(`^the extra field is ignored$`, w.extraFieldIsIgnored)
	bind.Then(`^the null text field holds the zero value$`, w.nullFieldHoldsZero)
}

func (w *world) listsTheProducts(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.collections, subject.err = subject.gw.ListCollections(ctx)
		return nil
	})
}

func (w *world) resultHoldsBothProducts() error {
	return w.succeeded(func(subject *trial) error {
		if len(subject.collections) != 2 || subject.collections[0].Name != "Example Portal" || subject.collections[1].Name != "Empty" {
			return fmt.Errorf("the product list is %v, want both products", subject.collections)
		}
		return nil
	})
}

func (w *world) holdsPlanIdentity() error {
	return w.succeeded(func(subject *trial) error {
		doc := subject.document
		if doc.ID != "plan-2" || doc.Title != "Login" || doc.CollectionID != "product-1" {
			return fmt.Errorf("the plan document holds ID %q, title %q, collection %q", doc.ID, doc.Title, doc.CollectionID)
		}
		return nil
	})
}

func (w *world) listsItsCases() error {
	return w.documentHas(func(markdown string) error {
		return containsAll(markdown, "- case-12: Login works", "- case-13: Logout works")
	})
}

func (w *world) namesStatusPriorityAndCategory() error {
	return w.documentHas(func(markdown string) error {
		return containsAll(markdown, "- Status: CONFIRMED", "- Priority: P1", "- Category: Functional")
	})
}

func (w *world) productIsThatOfTheCategory() error {
	return w.succeeded(func(subject *trial) error {
		if subject.document.CollectionID != "product-1" {
			return fmt.Errorf("the product of the category is %q, want product-1", subject.document.CollectionID)
		}
		return nil
	})
}

func (w *world) twoCaseDocuments() error {
	dataset := sampleDataset()
	dataset.Cases = append(dataset.Cases, kiwistub.Case{ID: 14, Summary: "Extra", Plans: []int{2}, Sortkey: 3, Status: 1, Priority: 2, Category: 1, Text: "", Legacy: kiwistub.Legacy{}})
	_, err := w.stubbed("two case documents", dataset)
	return err
}

func (w *world) readsBothDocuments(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		_, first := docOf(ctx, subject.gw, "case-12")
		_, second := docOf(ctx, subject.gw, "case-13")
		subject.err = errors.Join(first, second)
		return nil
	})
}

func (w *world) eachLookupTableIsReadOnce() error {
	return w.succeeded(func(subject *trial) error {
		for _, method := range []string{"Category.filter", "Priority.filter", "TestCaseStatus.filter"} {
			if n := subject.calls(method); n != 1 {
				return fmt.Errorf("%s was read %d times, want once", method, n)
			}
		}
		return nil
	})
}

// aTreeServer adds a trial over dataset whose When reads the tree of the product id.
func (w *world) aTreeServer(id string, dataset kiwistub.Dataset) (*trial, error) {
	w.id = id
	return w.stubbed(id, dataset)
}

func (w *world) aPlanWithAChildPlan() error {
	_, err := w.aTreeServer("product-1", kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}},
		Plans: []kiwistub.Plan{
			{ID: 1, Name: "Smoke", Product: 1, Parent: 0, Text: ""},
			{ID: 2, Name: "Login", Product: 1, Parent: 1, Text: ""},
		},
		Cases: []kiwistub.Case{
			{ID: 12, Summary: "Login works", Plans: []int{1}, Sortkey: 1, Status: 1, Priority: 2, Category: 1, Text: "", Legacy: kiwistub.Legacy{}},
			{ID: 13, Summary: "Logout works", Plans: []int{2}, Sortkey: 1, Status: 1, Priority: 2, Category: 1, Text: "", Legacy: kiwistub.Legacy{}},
		},
		Categories: []kiwistub.Category{{ID: 1, Name: "Functional", Product: 1}},
		Priorities: []kiwistub.Priority{{ID: 2, Value: "P1"}},
		Statuses:   []kiwistub.Status{{ID: 1, Name: "CONFIRMED"}},
	})
	return err
}

func (w *world) aProductWithNoPlans() error {
	_, err := w.aTreeServer("product-2", sampleDataset())
	return err
}

func (w *world) noSuchProduct() error {
	subject, err := w.aTreeServer("product-9", sampleDataset())
	if err != nil {
		return err
	}
	subject.want = contract.ErrCollectionNotFound
	return nil
}

func (w *world) aProductWithTooManyPlans() error {
	dataset := kiwistub.Dataset{Products: []kiwistub.Product{{ID: 1, Name: "Big"}}}
	for i := 1; i <= 201; i++ {
		dataset.Plans = append(dataset.Plans, kiwistub.Plan{ID: i, Name: fmt.Sprintf("Plan %d", i), Product: 1, Parent: 0, Text: ""})
	}
	_, err := w.aTreeServer("product-1", dataset)
	return err
}

func (w *world) plansInALoop() error {
	_, err := w.aTreeServer("product-1", kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}},
		Plans: []kiwistub.Plan{
			{ID: 1, Name: "A", Product: 1, Parent: 2, Text: ""},
			{ID: 2, Name: "B", Product: 1, Parent: 1, Text: ""},
		},
	})
	return err
}

func (w *world) casesWithOneSortKey() error {
	_, err := w.aTreeServer("product-1", kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}},
		Plans:    []kiwistub.Plan{{ID: 1, Name: "Smoke", Product: 1, Parent: 0, Text: ""}},
		Cases: []kiwistub.Case{
			{ID: 13, Summary: "Second", Plans: []int{1}, Sortkey: 5, Status: 1, Priority: 2, Category: 1, Text: "", Legacy: kiwistub.Legacy{}},
			{ID: 12, Summary: "First", Plans: []int{1}, Sortkey: 5, Status: 1, Priority: 2, Category: 1, Text: "", Legacy: kiwistub.Legacy{}},
		},
		Categories: []kiwistub.Category{{ID: 1, Name: "Functional", Product: 1}},
		Priorities: []kiwistub.Priority{{ID: 2, Value: "P1"}},
		Statuses:   []kiwistub.Status{{ID: 1, Name: "CONFIRMED"}},
	})
	return err
}

// readsTheTree reads the tree of the product that the Given named.
func (w *world) readsTheTree(ctx context.Context) error {
	return w.each(func(subject *trial) error {
		subject.nodes, subject.err = treeOf(ctx, subject.gw, w.id)
		return nil
	})
}

// nodesAre reports an error unless every tree that was read holds want, in order.
func (w *world) nodesAre(want ...string) error {
	return w.succeeded(func(subject *trial) error {
		if got := nodeIDs(subject.nodes); !slices.Equal(got, want) {
			return fmt.Errorf("the nodes are %v, want %v", got, want)
		}
		return nil
	})
}

func (w *world) nodesArePlanCasesChild() error {
	return w.nodesAre("plan-1", "case-12", "plan-2", "case-13")
}

func (w *world) treeIsEmpty() error {
	return w.nodesAre()
}

func (w *world) eachPlanIsListedOnce() error {
	return w.nodesAre("plan-1", "plan-2")
}

func (w *world) casesAreInIDOrder() error {
	return w.nodesAre("plan-1", "case-12", "case-13")
}

func (w *world) failsAtThePageCap() error {
	return w.each(func(subject *trial) error {
		if !errors.Is(subject.err, contract.ErrPageCapReached) {
			return fmt.Errorf("the read failed with %s, want the page-cap error", describe(subject.err))
		}
		if n := subject.calls("TestCase.filter") + subject.calls("TestCase.sortkeys"); n != 0 {
			return fmt.Errorf("%d case reads were sent", n)
		}
		return nil
	})
}

// idsOutsideTheRange prepares one server for each number that no ID may hold.
func (w *world) idsOutsideTheRange() error {
	for _, planNumber := range []int{0, -1, 1000000000} {
		subject, err := w.aTreeServer("product-1", kiwistub.Dataset{
			Products: []kiwistub.Product{{ID: 1, Name: "Example Portal"}},
			Plans:    []kiwistub.Plan{{ID: planNumber, Name: "Bad", Product: 1, Parent: 0, Text: ""}},
		})
		if err != nil {
			return err
		}
		subject.name = strconv.Itoa(planNumber)
	}
	return nil
}

func (w *world) failsAsUnexpected() error { return w.fails(contract.ErrUnexpectedResponse) }

func (w *world) readsThatAreRefused() error {
	refused := []struct {
		name string
		op   contract.OperationID
		args map[string]any
	}{
		{"an unknown operation", "kiwi.unknown", map[string]any{}},
		{"a write", contract.OpKiwiTestCasesCreate, map[string]any{}},
		{"a read of another kind", contract.OpDocumentsGet, map[string]any{"documentId": "x"}},
		{"a read with a bad argument", contract.OpKiwiProductsTree, map[string]any{"collectionId": "product-0"}},
	}
	for _, refusal := range refused {
		subject, err := w.stubbed(refusal.name, sampleDataset())
		if err != nil {
			return err
		}
		subject.run = func(ctx context.Context) error {
			_, err := subject.gw.Read(ctx, refusal.op, contract.NewArgs(refusal.args))
			return err
		}
	}
	return nil
}

func (w *world) theSecondReplyFails() error {
	subject, err := w.stubbed("plan list fault", sampleDataset())
	if err != nil {
		return err
	}
	subject.stub.SetMethodFault("TestPlan.filter", kiwistub.Fault{Status: 500})
	subject.want = contract.ErrUpstreamFailure
	subject.run = func(ctx context.Context) error {
		_, err := treeOf(ctx, subject.gw, "product-1")
		return err
	}
	return nil
}

func (w *world) noLaterReplyIsRequested() error {
	return w.each(func(subject *trial) error {
		if n := subject.calls("TestCase.filter") + subject.calls("TestCase.sortkeys"); n != 0 {
			return fmt.Errorf("%d later replies were requested", n)
		}
		return nil
	})
}

func (w *world) sortKeyRepliesOfTheWrongShape() error {
	w.id = "product-1"
	for _, shape := range []string{`[1,2]`, `5`, `{"abc":1}`, `{"12":1.5}`} {
		stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
		transport := shaped{next: stub.RoundTripper(), results: map[string]string{"TestCase.sortkeys": shape}}
		if _, err := w.over(shape, transport, staticCreds{}, stub); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) rowsWithExtraAndNull() error {
	stub := kiwistub.New(sentinelKey, kiwistub.WithDataset(sampleDataset()))
	transport := shaped{next: stub.RoundTripper(), results: map[string]string{
		"Product.filter": `[{"id":1,"name":null,"extra":"ignored"}]`,
	}}
	_, err := w.over("shaped rows", transport, staticCreds{}, stub)
	return err
}

func (w *world) extraFieldIsIgnored() error {
	return w.succeeded(func(subject *trial) error {
		if len(subject.collections) != 1 || subject.collections[0].ID != "product-1" {
			return fmt.Errorf("the rows are %v, want one product", subject.collections)
		}
		return nil
	})
}

func (w *world) nullFieldHoldsZero() error {
	return w.succeeded(func(subject *trial) error {
		if len(subject.collections) != 1 || subject.collections[0].Name != "" {
			return fmt.Errorf("the rows are %v, want one product with an empty name", subject.collections)
		}
		return nil
	})
}
