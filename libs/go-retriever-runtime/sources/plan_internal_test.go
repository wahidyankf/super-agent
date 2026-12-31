package sources

import (
	"context"
	"errors"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
)

// TestPlanWriteNamesTheStepsOfAChangeAndSendsNothing checks a dry run: the plan carries the operation, its effect, the
// source it would use, and the bound arguments, and it never asks for or calls the writer.
func TestPlanWriteNamesTheStepsOfAChangeAndSendsNothing(t *testing.T) {
	t.Parallel()

	writer := &fakeWriter{reply: writtenDocument()}
	svc, res := writeService(t, writer)
	plan, err := PlanWrite(context.Background(), svc, domain.OpDocumentsUpdate, new("outline"),
		map[string]any{"documentId": "doc-1", "title": "Renamed"})
	if err != nil {
		t.Fatalf("PlanWrite: %v", err)
	}
	if plan.Operation != domain.OpDocumentsUpdate {
		t.Fatalf("Operation = %q, want %q", plan.Operation, domain.OpDocumentsUpdate)
	}
	if plan.Effect != domain.EffectUpdate {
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
	if _, err := PlanWrite(context.Background(), svc, domain.OpDocumentsUpdate, new("outline"),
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
		op     domain.OperationID
		source *string
		raw    map[string]any
		want   error
	}{
		{"a read operation", domain.OpDocumentsList, new("outline"), nil, domain.ErrWrongOperationClass},
		{"an unknown operation", domain.OperationID("nope.nope"), new("outline"), nil, domain.ErrUnsupportedOperation},
		{"no source named", domain.OpDocumentsUpdate, nil, map[string]any{"documentId": "doc-1", "title": "New"}, domain.ErrSourceRequired},
		{"no document named", domain.OpDocumentsUpdate, new("outline"), map[string]any{}, domain.ErrMissingArgument},
		{"an argument the row does not declare", domain.OpDocumentsUpdate, new("outline"), map[string]any{"documentId": "doc-1", "bogus": 1}, domain.ErrUnknownArgument},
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
