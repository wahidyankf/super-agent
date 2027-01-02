package kiwi

import (
	"context"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestEveryRequestPassesTheArgumentGuardAndEveryMethodIsExercised drives every request path of the adapter through one
// gateway. Each recorded request must pass the argument guard, and all ten allowed methods must be used.
func TestEveryRequestPassesTheArgumentGuardAndEveryMethodIsExercised(t *testing.T) {
	t.Parallel()

	rig := newRig(t, sampleDataset())
	exerciseEveryRead(t, rig.gw)
	exerciseEveryWrite(t, rig.gw)

	for _, req := range rig.stub.Requests() {
		if err := guardArguments(req.Params); err != nil {
			t.Fatalf("request %s failed the argument guard: %v", req.Method, err)
		}
	}
	allMethods := []string{
		methodProductFilter, methodTestPlanFilter, methodTestCaseFilter, methodTestCaseSortkeys,
		methodCategoryFilter, methodPriorityFilter, methodTestCaseStatusFilter,
		methodTestCaseCreate, methodTestCaseUpdate, methodTestPlanAddCase,
	}
	for _, m := range allMethods {
		if rig.stub.Calls(m) == 0 {
			t.Fatalf("method %s was never exercised", m)
		}
		if !allowedMethods()[m] {
			t.Fatalf("method %s is not in the allowlist", m)
		}
	}
}

// exerciseEveryRead drives every read path of gw: the gateway methods and each Kiwi read operation.
func exerciseEveryRead(t *testing.T, gateway *Gateway) {
	t.Helper()
	ctx := context.Background()
	if _, err := gateway.ListCollections(ctx); err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	if _, err := gateway.CollectionTree(ctx, mustCollectionID(t, "product-1")); err != nil {
		t.Fatalf("CollectionTree: %v", err)
	}
	if _, err := gateway.Document(ctx, mustDocumentID(t, "plan-2")); err != nil {
		t.Fatalf("Document plan: %v", err)
	}
	if _, err := gateway.Document(ctx, mustDocumentID(t, "case-12")); err != nil {
		t.Fatalf("Document case: %v", err)
	}
	reads := []struct {
		op   contract.OperationID
		args map[string]any
	}{
		{contract.OpKiwiProductsList, map[string]any{}},
		{contract.OpKiwiProductsTree, map[string]any{"collectionId": "product-1"}},
		{contract.OpKiwiDocumentsGet, map[string]any{"documentId": "case-12"}},
	}
	for _, rd := range reads {
		if _, err := gateway.Read(ctx, rd.op, contract.NewArgs(rd.args)); err != nil {
			t.Fatalf("Read %s: %v", rd.op, err)
		}
	}
}

// exerciseEveryWrite drives each Kiwi write operation through gw.
func exerciseEveryWrite(t *testing.T, gateway *Gateway) {
	t.Helper()
	ctx := context.Background()
	if _, err := gateway.Write(ctx, contract.OpKiwiTestCasesCreate, contract.NewArgs(map[string]any{
		"summary": "New case", "product": "product-1", "category": "Functional", "priority": "P1",
		"status": "CONFIRMED", "text": "Body",
	})); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := gateway.Write(ctx, contract.OpKiwiTestCasesUpdate, contract.NewArgs(map[string]any{
		"documentId": "case-12", "summary": "Renamed", "status": "CONFIRMED", "priority": "P1",
	})); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := gateway.Write(ctx, contract.OpKiwiPlansAddCase, contract.NewArgs(map[string]any{
		"planId": "plan-1", "caseId": "case-13",
	})); err != nil {
		t.Fatalf("add-case: %v", err)
	}
}
