package cli

import (
	"errors"
	"maps"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// confirmInvocation returns an invocation of a row with its positional arguments, its flags, and its source.
func confirmInvocation(positional []string, values map[string]string, source *string) *invocation {
	inv := &invocation{positional: positional, values: map[string]string{}, switches: map[string]bool{}, rt: nil, dryRun: false}
	maps.Copy(inv.values, values)
	if source != nil {
		inv.values[sourceName] = *source
	}
	return inv
}

// TestCheckConfirmRefusesAMissingOrWrongValue checks the confirmation rule: a destructive change needs --confirm equal to
// its positional argument, and with no positional argument, equal to the --source value.
func TestCheckConfirmRefusesAMissingOrWrongValue(t *testing.T) {
	t.Parallel()

	deleteRow, _ := operations.Lookup(contract.OpDocumentsDelete)
	emptyRow, _ := operations.Lookup(contract.OpDocumentsEmptyTrash)
	src := "example-outline"
	cases := []struct {
		name string
		row  operations.Row
		inv  *invocation
		want error
	}{
		{"no confirm", deleteRow, confirmInvocation([]string{"doc-1"}, nil, nil), errConfirmRequired},
		{"confirm that is not the positional", deleteRow, confirmInvocation([]string{"doc-1"}, map[string]string{confirmName: "doc-2"}, nil), errConfirmMismatch},
		{"confirm that matches the positional", deleteRow, confirmInvocation([]string{"doc-1"}, map[string]string{confirmName: "doc-1"}, nil), nil},
		{"empty-trash with no confirm", emptyRow, confirmInvocation(nil, nil, &src), errConfirmRequired},
		{"empty-trash with a confirm that is not the source", emptyRow, confirmInvocation(nil, map[string]string{confirmName: "other"}, &src), errConfirmMismatch},
		{"empty-trash with the source as confirm", emptyRow, confirmInvocation(nil, map[string]string{confirmName: src}, &src), nil},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := checkConfirm(testCase.inv, testCase.row); !errors.Is(got, testCase.want) {
				t.Fatalf("checkConfirm = %v, want %v", got, testCase.want)
			}
		})
	}
}

// TestConfirmErrorsNameNoValueAndHaveTheirCodes checks the refusal texts and codes: each names the rule, never a value,
// and maps to its own reason.
func TestConfirmErrorsNameNoValueAndHaveTheirCodes(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		err  error
		code string
	}{
		{errConfirmRequired, "retriever.outline.confirm_required"},
		{errConfirmMismatch, "retriever.outline.confirm_mismatch"},
	} {
		if got := errorCode(testCase.err, "outline"); got != testCase.code {
			t.Fatalf("errorCode = %q, want %q", got, testCase.code)
		}
		text, ok := confirmText(testCase.err)
		if !ok || text != testCase.err.Error() {
			t.Fatalf("confirmText = %q, %v, want the error's own text", text, ok)
		}
		if exitStatusOf(testCase.err) != exitFailed || retryable(testCase.err) {
			t.Fatalf("%v: want exit %d and not retryable", testCase.err, exitFailed)
		}
	}
}

// TestOnlyDestructiveRowsTakeConfirm checks that --confirm is an option of a destructive command and of no other.
func TestOnlyDestructiveRowsTakeConfirm(t *testing.T) {
	t.Parallel()

	destructive := readLeaf(contract.KindOutline, mustRow(t, contract.OpDocumentsDelete), "outline documents delete")
	if destructive.flagNamed(confirmName) == nil {
		t.Fatal("documents delete has no --confirm option")
	}
	update := readLeaf(contract.KindOutline, mustRow(t, contract.OpDocumentsUpdate), "outline documents update")
	if update.flagNamed(confirmName) != nil {
		t.Fatal("documents update has a --confirm option, want none: it is not destructive")
	}
}

// TestConfirmTargetNamesTheTargetAndNeverItsValue checks the target name of each shape of destructive row.
func TestConfirmTargetNamesTheTargetAndNeverItsValue(t *testing.T) {
	t.Parallel()

	if got := confirmTargetName(mustRow(t, contract.OpTeamsDelete)); got != "code" {
		t.Fatalf("teams delete target = %q, want code", got)
	}
	if got := confirmTargetName(mustRow(t, contract.OpDocumentsEmptyTrash)); got != sourceName {
		t.Fatalf("empty-trash target = %q, want --source", got)
	}
}

// mustRow returns the catalog row of id, failing the test when the catalog has none.
func mustRow(t *testing.T, id contract.OperationID) operations.Row {
	t.Helper()
	row, ok := operations.Lookup(id)
	if !ok {
		t.Fatalf("no catalog row %q", id)
	}
	return row
}
