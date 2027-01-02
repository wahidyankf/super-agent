package cli

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// TestDryRunPrintsThePlanAndSendsNoRequest checks the text plan of a destructive command: it names the command, the
// operation, the source, and the argument, it says that a real run needs --confirm, and no request reaches the gateway.
func TestDryRunPrintsThePlanAndSendsNoRequest(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	gateway := mustBe[*countingGateway](mustBe[fixedResolver](setup.service.Gateways).gw)
	code, out, errOut := runRetriever(t, []string{
		"outline", "documents", "delete", pathsDocumentID, "--source", "outline", "--dry-run",
	}, setup)
	if code != exitOK || errOut != "" {
		t.Fatalf("a dry run exits %d with standard error %q, want 0 and none", code, errOut)
	}
	for _, want := range []string{
		"dry run: no request was sent",
		"operation: documents.delete",
		"source: outline",
		"documentId: " + pathsDocumentID,
		"confirmation: required; --confirm must equal the documentId argument",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the plan lacks %q:\n%s", want, out)
		}
	}
	if gateway.calls != 0 {
		t.Fatalf("the gateway was called %d times in a dry run, want none", gateway.calls)
	}
}

// TestDryRunInJSONIsTheVersionedPlan checks the JSON plan of a destructive command, which says that a real run needs
// --confirm and names the argument it must equal.
func TestDryRunInJSONIsTheVersionedPlan(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	code, out, _ := runRetriever(t, []string{
		"--output", "json", "outline", "documents", "delete", pathsDocumentID, "--source", "outline", "--dry-run",
	}, setup)
	if code != exitOK {
		t.Fatalf("exit %d, want 0", code)
	}
	var doc planDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("the plan is not JSON: %v\n%s", err, out)
	}
	if !doc.DryRun || doc.SchemaVersion != schemaVersion || !doc.ConfirmationRequired || doc.ConfirmTarget != "documentId" {
		t.Fatalf("plan = %+v, want a dry run that needs confirmation of documentId", doc)
	}
	if len(doc.Arguments) != 1 || !doc.Arguments[0].Shown || doc.Arguments[0].Value != pathsDocumentID {
		t.Fatalf("arguments = %+v, want the documentId shown", doc.Arguments)
	}
}

// TestDryRunOfACommandWithNoArgumentNamesTheSource checks the plan of a destructive command that takes no argument: it
// shows no argument, and its confirmation must equal the --source value.
func TestDryRunOfACommandWithNoArgumentNamesTheSource(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	code, out, _ := runRetriever(t, []string{"outline", "documents", "empty-trash", "--source", "outline", "--dry-run"}, setup)
	if code != exitOK {
		t.Fatalf("exit %d, want 0", code)
	}
	for _, want := range []string{"arguments: none", "confirmation: required; --confirm must equal the --source value"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the plan lacks %q:\n%s", want, out)
		}
	}
}

// TestDryRunShowsNoSecretOrURLPath checks the redaction in a real plan: a URL shows only its host, and a delete code
// shows no value.
func TestDryRunShowsNoSecretOrURLPath(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	code, out, _ := runRetriever(t, []string{
		"outline", "integrations", "create", "https://hooks.example.test/synthetic/path",
		"--type", "post", "--service", "matomo", "--source", "outline", "--dry-run",
	}, setup)
	if code != exitOK || !strings.Contains(out, "url: host hooks.example.test") || strings.Contains(out, "/synthetic/path") {
		t.Fatalf("exit %d, plan %q: want the host only", code, out)
	}
	code, out, _ = runRetriever(t, []string{
		"outline", "teams", "delete", "SyntheticDeleteCode", "--source", "outline", "--dry-run",
	}, setup)
	if code != exitOK || !strings.Contains(out, "code: (value not shown)") || strings.Contains(out, "SyntheticDeleteCode") {
		t.Fatalf("exit %d, plan %q: want the code hidden", code, out)
	}
}

// TestDryRunRefusesAReadAndABadArgumentWithUsageOrItsCode checks the two refusals of a dry run: a read is a usage error,
// and a bad argument gets the code of the change.
func TestDryRunRefusesAReadAndABadArgumentWithUsageOrItsCode(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	code, _, errOut := runRetriever(t, []string{"outline", "collections", "list", "--source", "outline", "--dry-run"}, setup)
	if code != exitFailed || !strings.Contains(errOut, "--dry-run applies only to write commands") {
		t.Fatalf("a dry run of a read exits %d with %q, want the usage error", code, errOut)
	}
	code, _, errOut = runRetriever(t, []string{"outline", "documents", "delete", "a.b", "--source", "outline", "--dry-run"}, setup)
	if code != exitFailed || errOut == "" {
		t.Fatalf("a dry run with a bad ID exits %d with %q, want a refusal", code, errOut)
	}
}

// TestDryRunReportsASetupFailure checks that a dry run reports a failed setup and sends nothing.
func TestDryRunReportsASetupFailure(t *testing.T) {
	t.Parallel()

	setup := wikiSetup(t)
	setup.setupErr = errors.New("synthetic setup failure")
	code, _, _ := runRetriever(t, []string{"outline", "documents", "delete", pathsDocumentID, "--source", "outline", "--dry-run"}, setup)
	if code == exitOK {
		t.Fatal("a dry run with a failed setup exits 0, want a failure")
	}
}

// TestPlanArgsRendersEachKindAsItsRuleSays checks the rendering of the remaining kinds: a list shows its items joined,
// a number shows its value, a time stays hidden, and a URL that is not HTTPS stays hidden.
func TestPlanArgsRendersEachKindAsItsRuleSays(t *testing.T) {
	t.Parallel()

	row := operations.Row{
		ID:     contract.OpDocumentsUpdate,
		CLI:    "outline documents update",
		Effect: contract.EffectUpdate,
		Params: []operations.Param{
			{Name: "permission", Kind: operations.KindEnumList},
			{Name: "count", Kind: operations.KindInt},
			{Name: "when", Kind: operations.KindTime},
			{Name: "hook", Kind: operations.KindURL},
		},
	}
	args := contract.NewArgs(map[string]any{
		"permission": []string{"read", "write"},
		"count":      3,
		"when":       "2026-01-01T00:00:00Z",
		"hook":       "http://plain.example.test",
	})
	got := planArgs(row, args)
	want := []planArg{
		{Name: "permission", Shown: true, Value: "read,write"},
		{Name: "count", Shown: true, Value: "3"},
		{Name: "when", Shown: false},
		{Name: "hook", Shown: false},
	}
	if len(got) != len(want) {
		t.Fatalf("planArgs = %+v, want %+v", got, want)
	}
	for idx := range want {
		if got[idx] != want[idx] {
			t.Fatalf("planArgs[%d] = %+v, want %+v", idx, got[idx], want[idx])
		}
	}
}

// TestHostOfReturnsOnlyAnHTTPSHost checks the host rule: an HTTPS URL gives its host, and anything else gives none.
func TestHostOfReturnsOnlyAnHTTPSHost(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		raw  string
		host string
		ok   bool
	}{
		{"https://h.example.test/p?q#f", "h.example.test", true},
		{"https://h.example.test", "h.example.test", true},
		{"http://h.example.test/p", "", false},
		{"https://", "", false},
	} {
		host, ok := hostOf(testCase.raw)
		if host != testCase.host || ok != testCase.ok {
			t.Fatalf("hostOf(%q) = %q, %v, want %q, %v", testCase.raw, host, ok, testCase.host, testCase.ok)
		}
	}
}

// TestConfirmHelpersNameTheirTargetAndNoValue checks the confirm helpers that a plan and a refusal use: the target of a
// row with no argument is the source, a refusal text is its own, and a phrase names the target.
func TestConfirmHelpersNameTheirTargetAndNoValue(t *testing.T) {
	t.Parallel()

	deleteRow := mustRow(t, contract.OpDocumentsDelete)
	emptyRow := mustRow(t, contract.OpDocumentsEmptyTrash)
	if got := confirmValueOf(confirmInvocation(nil, nil, nil), deleteRow); got != "" {
		t.Fatalf("confirmValueOf with no argument = %q, want empty", got)
	}
	if got := confirmValueOf(confirmInvocation(nil, nil, nil), emptyRow); got != "" {
		t.Fatalf("confirmValueOf of a source row with no source = %q, want empty", got)
	}
	if got := confirmFlag(emptyRow).help; got != "required; must equal the --source value" {
		t.Fatalf("confirmFlag help = %q", got)
	}
	if text, ok := confirmText(errors.New("another refusal")); ok || text != "" {
		t.Fatalf("confirmText of another error = %q, %v, want none", text, ok)
	}
	if got := confirmPhrase("documentId"); got != "the documentId argument" {
		t.Fatalf("confirmPhrase = %q", got)
	}
}
