package sources

import (
	"context"
	"errors"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// TestPlanWriteNamesTheStepsOfAChangeAndSendsNothing checks a dry run: the plan carries the operation, its effect, the
// source it would use, and the bound arguments, and it never asks for or calls the writer.
func TestPlanWriteNamesTheStepsOfAChangeAndSendsNothing(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{reply: writtenDocument()}
	svc, res := writeService(t, writer)
	plan, err := PlanWrite(context.Background(), svc, contract.OpDocumentsUpdate, new("outline"),
		map[string]any{"documentId": "doc-1", "title": "Renamed"})
	if err != nil {
		t.Fatalf("PlanWrite: %v", err)
	}
	if plan.Operation != contract.OpDocumentsUpdate {
		t.Fatalf("Operation = %q, want %q", plan.Operation, contract.OpDocumentsUpdate)
	}
	if plan.Effect != contract.EffectUpdate {
		t.Fatalf("Effect = %v, want the update effect", plan.Effect)
	}
	if plan.Source != "outline" {
		t.Fatalf("Source = %q, want outline", plan.Source)
	}
	if plan.Args.String("documentId") != "doc-1" || plan.Args.String("title") != "Renamed" {
		t.Fatalf("Args = %v, want the bound documentId and title", plan.Args.Values())
	}
	if len(writer.ops) != 0 {
		t.Fatalf("the writer was called %d times, want none", len(writer.ops))
	}
	if len(res.asked) != 0 {
		t.Fatalf("the resolver was asked for %d gateways, want none", len(res.asked))
	}
}

// TestPlanWriteWorksInReadOnlyModeBecauseAPlanIsNotAWrite checks that read-only mode, which refuses every change,
// still lets a dry run plan one.
func TestPlanWriteWorksInReadOnlyModeBecauseAPlanIsNotAWrite(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{reply: writtenDocument()}
	svc, _ := writeService(t, writer)
	svc.ReadOnly = true
	if _, err := PlanWrite(context.Background(), svc, contract.OpDocumentsUpdate, new("outline"),
		map[string]any{"documentId": "doc-1", "title": "New"}); err != nil {
		t.Fatalf("PlanWrite in read-only mode: %v, want a plan", err)
	}
	if len(writer.ops) != 0 {
		t.Fatalf("the writer was called %d times, want none", len(writer.ops))
	}
}

// TestPlanWriteRefusesWhatWriteRefusesWithTheSameError checks that a dry run and a real change refuse the same bad
// calls with the same error, so a plan never promises a change that the change would refuse.
func TestPlanWriteRefusesWhatWriteRefusesWithTheSameError(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		op     contract.OperationID
		source *string
		raw    map[string]any
		want   error
	}{
		{"a read operation", contract.OpDocumentsList, new("outline"), nil, contract.ErrWrongOperationClass},
		{"an unknown operation", contract.OperationID("nope.nope"), new("outline"), nil, contract.ErrUnsupportedOperation},
		{"no source named", contract.OpDocumentsUpdate, nil, map[string]any{"documentId": "doc-1", "title": "New"}, contract.ErrSourceRequired},
		{"no document named", contract.OpDocumentsUpdate, new("outline"), map[string]any{}, contract.ErrMissingArgument},
		{"an argument the row does not declare", contract.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "bogus": 1}, contract.ErrUnknownArgument},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			writer := &fakeWriter{reply: writtenDocument()}
			svc, _ := writeService(t, writer)
			_, err := PlanWrite(context.Background(), svc, testCase.op, testCase.source, testCase.raw)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("PlanWrite error = %v, want %v", err, testCase.want)
			}
			if len(writer.ops) != 0 {
				t.Fatalf("the writer was called %d times, want none", len(writer.ops))
			}
		})
	}
}
