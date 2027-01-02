package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/sources"
)

// The tests in this file reach the branches that the command-line tests do not: each one calls a function directly, or runs
// one command line that no other test runs, and checks the status and the message it produces.

const (
	pathsDocumentID = "d0c1d0c1-0000-4000-8000-000000000001"
	pathsMissingID  = "d0c9d0c9-0000-4000-8000-000000000009"
)

func TestExitStatusWithoutAnErrorNamesItsCode(t *testing.T) {
	t.Parallel()
	bare := exitStatusError{code: 1, err: nil}
	if bare.Error() != "exit status 1" || bare.Unwrap() != nil {
		t.Fatalf("a status without an error must name its code, got %q", bare.Error())
	}
	cause := errors.New("the search matched nothing")
	wrapped := exitStatusError{code: 2, err: cause}
	if wrapped.Error() != cause.Error() || !errors.Is(wrapped, cause) {
		t.Fatalf("a status with an error must return that error, got %q", wrapped.Error())
	}
}

func TestUsageErrorIsItsMessage(t *testing.T) {
	t.Parallel()
	if got := (usageError{msg: "port must be between 0 and 65535"}).Error(); got != "port must be between 0 and 65535" {
		t.Fatalf("usage error text = %q", got)
	}
}

func TestSignalCauseNamesTheSignal(t *testing.T) {
	t.Parallel()
	if got := SignalCause(os.Interrupt).Error(); got != "received interrupt" {
		t.Fatalf("signal cause text = %q, want the signal name", got)
	}
}

func TestOrDiscardOfNilDiscardsEverything(t *testing.T) {
	t.Parallel()
	if orDiscard(nil) != io.Discard {
		t.Fatal("a nil writer must become io.Discard")
	}
}

func TestRunWithoutAClockOrContextStillRuns(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, Deps{Stdout: &out, Stderr: &errOut}); code != 0 {
		t.Fatalf("version with no clock or context = %d, stderr %q", code, errOut.String())
	}
}

func TestAnOutputOptionWithoutItsValueIsAUsageError(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	code := Run([]string{"--output"}, Deps{Stdout: &out, Stderr: &errOut})
	if code != exitFailed || out.Len() != 0 || !strings.Contains(errOut.String(), "missing value for --output") {
		t.Fatalf("want a missing-value usage error, got %q (exit %d)", errOut.String(), code)
	}
}

func TestAValuedFlagAtTheEndNamesItsMissingValue(t *testing.T) {
	t.Parallel()
	code, _, errOut := runRetriever(t, []string{"serve", "--port"}, outlineSetup{})
	if code != exitFailed || !strings.Contains(errOut, "missing value for --port") {
		t.Fatalf("want a missing-value error for --port, got %q (exit %d)", errOut, code)
	}
}

func TestAnExtraPositionalArgumentIsUnrecognized(t *testing.T) {
	t.Parallel()
	code, _, errOut := runRetriever(t, []string{"document", "get", pathsDocumentID, "extra"}, outlineSetup{})
	if code != exitFailed || !strings.Contains(errOut, "unrecognized argument: extra") {
		t.Fatalf("want an unrecognized-argument error for the extra word, got %q (exit %d)", errOut, code)
	}
}

func TestDoubleDashPassesTheRestAsPositionalArguments(t *testing.T) {
	t.Parallel()
	l := &leaf{positional: []string{"first", "second"}}
	inv, err := l.parse([]string{"--", "--not-a-flag", "value"})
	if err != nil {
		t.Fatalf("parse after -- failed: %v", err)
	}
	if len(inv.positional) != 2 || inv.positional[0] != "--not-a-flag" || inv.positional[1] != "value" {
		t.Fatalf("positional arguments after -- = %q", inv.positional)
	}
}

func TestGlobalsAfterDoubleDashStayInTheCommandLine(t *testing.T) {
	t.Parallel()
	g, rest, err := splitGlobals([]string{"--output", "json", "--", "--version"})
	if err != nil {
		t.Fatalf("splitGlobals failed: %v", err)
	}
	if g.version || g.output != "json" || len(rest) != 2 || rest[0] != "--" || rest[1] != "--version" {
		t.Fatalf("after -- the rest must pass through unread: globals %+v, rest %q", g, rest)
	}
}

func TestAGlobalWithoutItsValueAtTheEndIsAnError(t *testing.T) {
	t.Parallel()
	if _, _, err := splitGlobals([]string{"--catalog"}); err == nil || err.Error() != "missing value for --catalog" {
		t.Fatalf("want a missing-value error for --catalog, got %v", err)
	}
}

func TestAGroupThatIsAlsoALeafListsItsSubcommands(t *testing.T) {
	t.Parallel()
	code, out, _ := runRetriever(t, []string{"outline", "collections", "--help"}, outlineSetup{})
	if code != exitOK || !strings.Contains(out, "SUBCOMMANDS:") {
		t.Fatalf("help of a leaf with children must list them, got %q (exit %d)", out, code)
	}
}

func TestUsageCodeNamesTheReasonOfEachUsageMessage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		message, want string
	}{
		{"unrecognized argument: x", "retriever.outline.usage_unrecognized_argument"},
		{"missing arguments: <id>", "retriever.outline.usage_missing_argument"},
		{"--output must be text or json", "retriever.outline.usage_invalid_output"},
		{"--color must be auto, always, or never", "retriever.outline.usage_invalid_color"},
		{"no valid subcommand has been specified", "retriever.outline.usage_no_subcommand"},
		{"port must be between 0 and 65535", "retriever.outline.usage_invalid_argument"},
	}
	for _, c := range cases {
		if got := usageCode("outline", c.message); got != c.want {
			t.Errorf("usageCode(%q) = %q, want %q", c.message, got, c.want)
		}
	}
}

func TestPanicInTextModeNamesTheCodeWithoutItsText(t *testing.T) {
	t.Parallel()
	setup := outlineSetup{serve: func(context.Context, int, func(string)) error { panic("internal detail") }}
	code, out, errOut := runRetriever(t, []string{"serve"}, setup)
	if code != exitFailed || out != "" || !strings.Contains(errOut, "(retriever.panic)") || strings.Contains(errOut, "internal detail") {
		t.Fatalf("want the text internal failure with no panic text, got %q (exit %d)", errOut, code)
	}
}

func TestServeWithoutAServerIsNotConfigured(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	code := Run([]string{"serve"}, Deps{Stdout: &out, Stderr: &errOut})
	if code != exitFailed || out.Len() != 0 || !strings.Contains(errOut.String(), "not configured") {
		t.Fatalf("serve without a server must be not configured, got %q (exit %d)", errOut.String(), code)
	}
}

// TestMCPEndedBySignalNamesTheSignal cancels the session's parent with a signal cause, then returns from the session.
// Whichever arm of the select wins, the status must name the signal.
func TestMCPEndedBySignalNamesTheSignal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		sig  os.Signal
		want int
	}{
		{os.Interrupt, mcpExitInterrupt},
		{syscall.SIGTERM, mcpExitTerm},
	}
	for _, tcase := range cases {
		parent, cancel := context.WithCancelCause(context.Background())
		var errOut bytes.Buffer
		code := Run([]string{"mcp"}, Deps{
			Context: parent,
			Notify:  noSignals,
			Stop:    noStop,
			Stdin:   strings.NewReader(""),
			Stdout:  io.Discard,
			Stderr:  &errOut,
			MCP: func(_ context.Context, _ []string, _ io.Reader, _ io.Writer) error {
				cancel(SignalCause(tcase.sig))
				return nil
			},
		})
		cancel(nil)
		if code != tcase.want {
			t.Fatalf("session ended by %v = %d, want %d (stderr %q)", tcase.sig, code, tcase.want, errOut.String())
		}
	}
}

func TestMCPCancelledWithoutASignalExitsTwo(t *testing.T) {
	t.Parallel()
	parent, cancel := context.WithCancelCause(context.Background())
	var errOut bytes.Buffer
	code := Run([]string{"mcp"}, Deps{
		Context: parent,
		Notify:  noSignals,
		Stop:    noStop,
		Stdin:   strings.NewReader(""),
		Stdout:  io.Discard,
		Stderr:  &errOut,
		MCP: func(ctx context.Context, _ []string, _ io.Reader, _ io.Writer) error {
			cancel(errors.New("the parent was dropped"))
			<-ctx.Done()
			return nil
		},
	})
	cancel(nil)
	if code != mcpExitNotDone || strings.Contains(errOut.String(), "the parent was dropped") {
		t.Fatalf("a cancelled session without a signal must exit 2 and keep the cause text private, got %q (exit %d)", errOut.String(), code)
	}
}

func TestOutlineWiringWithoutGatewaysIsNotConfigured(t *testing.T) {
	t.Parallel()
	_, err := (&runtime{}).outlineWiring()
	if !errors.Is(err, errNotConfigured) {
		t.Fatalf("wiring with no gateways = %v, want not configured", err)
	}
}

func TestExportWithoutASinkIsNotConfigured(t *testing.T) {
	t.Parallel()
	setup, _ := wikiWith(treeDataset)
	setup.sink = nil
	code, out, errOut := runRetriever(t, []string{"outline", "export", pathsDocumentID, "--out", "exported"}, setup)
	if code != exitFailed || out != "" || !strings.Contains(errOut, "not configured") {
		t.Fatalf("export without a sink must be not configured, got %q (exit %d)", errOut, code)
	}
}

func TestDocumentGetRejectsAnUnknownKind(t *testing.T) {
	t.Parallel()
	code, out, errOut := runRetriever(t, []string{"document", "get", pathsDocumentID, "--kind", "nope"}, outlineSetup{})
	if code != exitFailed || out != "" || errOut == "" {
		t.Fatalf("an unknown kind must be a usage failure, got %q (exit %d)", errOut, code)
	}
}

func TestDocumentGetWithoutWiringNamesTheSetupFailure(t *testing.T) {
	t.Parallel()
	setup := outlineSetup{setupErr: errors.New("the wiring is missing")}
	code, out, errOut := runRetriever(t, []string{"document", "get", pathsDocumentID, "--kind", "outline"}, setup)
	if code != exitFailed || out != "" || !strings.Contains(errOut, "the wiring is missing") {
		t.Fatalf("document get without wiring must name the setup failure, got %q (exit %d)", errOut, code)
	}
}

func TestDocumentGetOfAMissingDocumentFails(t *testing.T) {
	t.Parallel()
	setup, _ := wikiWith(treeDataset)
	code, out, errOut := runRetriever(t, []string{"document", "get", pathsMissingID}, setup)
	if code != exitFailed || out != "" || errOut == "" {
		t.Fatalf("a missing document must fail with no standard output, got %q (exit %d)", errOut, code)
	}
}

func TestWriteWithoutWiringNamesTheSetupFailure(t *testing.T) {
	t.Parallel()
	setup := outlineSetup{setupErr: errors.New("the wiring is missing")}
	code, out, errOut := runRetriever(t, []string{
		"outline", "documents", "update", pathsDocumentID,
		"--title", "Renamed", "--source", "example-outline",
	}, setup)
	if code != exitFailed || out != "" || !strings.Contains(errOut, "the wiring is missing") {
		t.Fatalf("a write without wiring must name the setup failure, got %q (exit %d)", errOut, code)
	}
}

func TestAdminWithoutWiringNamesTheSetupFailure(t *testing.T) {
	t.Parallel()
	setup := outlineSetup{setupErr: errors.New("the wiring is missing")}
	code, out, errOut := runRetriever(t, []string{
		"outline", "documents", "delete", pathsDocumentID,
		"--permanent", "true", "--source", "example-outline",
	}, setup)
	if code != exitFailed || out != "" || !strings.Contains(errOut, "the wiring is missing") {
		t.Fatalf("an admin call without wiring must name the setup failure, got %q (exit %d)", errOut, code)
	}
}

// adminAcking is a wiki whose admin port acknowledges every change with ok true, so an admin command reaches its reply.
type adminAcking struct {
	*countingGateway
}

// Write acknowledges the change without a request.
func (adminAcking) Write(context.Context, contract.OperationID, contract.Args) (contract.Record, error) {
	return contract.NewRecord(contract.Field{Name: "ok", Value: true}), nil
}

// TestAdminCommandPrintsTheChangeItSent checks that a destructive command runs through the admin use case once its
// --confirm names the target, and prints the change it made.
func TestAdminCommandPrintsTheChangeItSent(t *testing.T) {
	t.Parallel()
	setup := wikiSetup(t)
	res := mustBe[fixedResolver](setup.service.Gateways)
	setup.service.Gateways = fixedResolver{gw: adminAcking{countingGateway: mustBe[*countingGateway](res.gw)}}
	code, out, errOut := runRetriever(t, []string{
		"outline", "documents", "delete", pathsDocumentID,
		"--permanent", "true", "--confirm", pathsDocumentID, "--source", "outline",
	}, setup)
	if code != exitOK || errOut != "" || !strings.Contains(out, "changed: outline documents delete") {
		t.Fatalf("an admin command must print the change, got %q / %q (exit %d)", out, errOut, code)
	}
}

// TestALeafSwitchFlagTakesNoValue checks the parser's switch form: a flag declared with no placeholder is set by its name,
// and given a value with = it is a usage error.
func TestALeafSwitchFlagTakesNoValue(t *testing.T) {
	t.Parallel()
	l := &leaf{flags: []flag{{name: "--quiet", help: "print nothing", meta: ""}}}
	inv, err := l.parse([]string{"--quiet"})
	if err != nil || !inv.switches["--quiet"] {
		t.Fatalf("a switch flag must be set by its name, got %+v (err %v)", inv, err)
	}
	if _, err := l.parse([]string{"--quiet=yes"}); err == nil || !strings.Contains(err.Error(), "does not take a value") {
		t.Fatalf("a switch flag with a value must be refused, got %v", err)
	}
}

// writeAcking is a wiki whose writer acknowledges every change with a document ID, so a write command reaches its reply.
type writeAcking struct {
	*countingGateway
}

// Write answers the change with the document fields a document write answers with, without a request.
func (writeAcking) Write(context.Context, contract.OperationID, contract.Args) (contract.Record, error) {
	return contract.NewRecord(
		contract.Field{Name: "id", Value: "doc-1"},
		contract.Field{Name: "title", Value: "Renamed"},
		contract.Field{Name: "url", Value: "/doc/renamed"},
		contract.Field{Name: "collectionId", Value: "col-1"},
		contract.Field{Name: "revision", Value: 2},
		contract.Field{Name: "createdAt", Value: "2026-01-01T00:00:00Z"}, contract.Field{Name: "updatedAt", Value: "2026-01-02T00:00:00Z"}, contract.Field{Name: "publishedAt", Value: nil},
	), nil
}

// adminFailing is a wiki whose admin port refuses every change with one fixed error, so an admin command reaches its failure.
type adminFailing struct {
	*countingGateway

	err error
}

// Write refuses the change with the fixed error, without a request.
func (g adminFailing) Write(context.Context, contract.OperationID, contract.Args) (contract.Record, error) {
	return contract.Record{}, g.err
}

// TestWriteCommandPrintsTheRecordAsJSON checks that a write in JSON mode prints the record the wiki answered, as one JSON
// document.
func TestWriteCommandPrintsTheRecordAsJSON(t *testing.T) {
	t.Parallel()
	setup := wikiSetup(t)
	res := mustBe[fixedResolver](setup.service.Gateways)
	setup.service.Gateways = fixedResolver{gw: writeAcking{countingGateway: mustBe[*countingGateway](res.gw)}}
	code, out, errOut := runRetriever(t, []string{
		"--output", "json", "outline", "documents", "update", pathsDocumentID,
		"--title", "Renamed", "--source", "outline",
	}, setup)
	if code != exitOK || errOut != "" || !json.Valid([]byte(out)) {
		t.Fatalf("a write in JSON mode must print one JSON document, got %q / %q (exit %d)", out, errOut, code)
	}
}

// TestAdminCommandPrintsTheChangeAsJSON checks that a destructive command in JSON mode prints the reply as one JSON
// document.
func TestAdminCommandPrintsTheChangeAsJSON(t *testing.T) {
	t.Parallel()
	setup := wikiSetup(t)
	res := mustBe[fixedResolver](setup.service.Gateways)
	setup.service.Gateways = fixedResolver{gw: adminAcking{countingGateway: mustBe[*countingGateway](res.gw)}}
	code, out, errOut := runRetriever(t, []string{
		"--output", "json", "outline", "documents", "delete", pathsDocumentID,
		"--permanent", "true", "--confirm", pathsDocumentID, "--source", "outline",
	}, setup)
	if code != exitOK || errOut != "" || !json.Valid([]byte(out)) {
		t.Fatalf("a destructive command in JSON mode must print one JSON document, got %q / %q (exit %d)", out, errOut, code)
	}
}

// TestAdminFailureIsPrintedAndExitsFailed checks that a change the wiki refuses prints no standard output and exits failed.
func TestAdminFailureIsPrintedAndExitsFailed(t *testing.T) {
	t.Parallel()
	setup := wikiSetup(t)
	res := mustBe[fixedResolver](setup.service.Gateways)
	setup.service.Gateways = fixedResolver{gw: adminFailing{countingGateway: mustBe[*countingGateway](res.gw), err: contract.ErrDocumentNotFound}}
	code, out, errOut := runRetriever(t, []string{
		"outline", "documents", "delete", pathsDocumentID,
		"--permanent", "true", "--source", "outline",
	}, setup)
	if code != exitFailed || out != "" || errOut == "" {
		t.Fatalf("a refused change must print no standard output and fail, got %q / %q (exit %d)", out, errOut, code)
	}
}

// TestASearchWithNoMatchExitsOne checks that a search that finds nothing prints the empty result and exits 1.
func TestASearchWithNoMatchExitsOne(t *testing.T) {
	t.Parallel()
	setup, _ := wikiWith(treeDataset)
	code, out, errOut := runRetriever(t, []string{"outline", "documents", "search", "no-such-text-anywhere"}, setup)
	if code != exitNegative || errOut != "" || out == "" {
		t.Fatalf("an empty search must print its result and exit 1, got %q / %q (exit %d)", out, errOut, code)
	}
}

// wikiSetup returns the wiki setup with its one outline source, so a command reaches its reply.
func wikiSetup(t *testing.T) outlineSetup {
	t.Helper()
	setup, gateway := wikiWith(treeDataset)
	srcID, err := contract.NewSourceID("outline")
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := contract.NewEndpoint("https://docs.example.test")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatal(err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		t.Fatal(err)
	}
	cat, err := contract.NewCatalog([]contract.Source{
		contract.NewSource(srcID, contract.KindOutline, tags, endpoint, ref),
	})
	if err != nil {
		t.Fatal(err)
	}
	setup.service = sources.Service{Catalog: cat, Gateways: fixedResolver{gw: gateway}}
	return setup
}

func TestSourceRowsAsJSONAreNeverNull(t *testing.T) {
	t.Parallel()
	rows := sourceRowsJSON([]contract.SourceSummary{{ID: "example-outline", Kind: "outline", Tags: nil}})
	if len(rows) != 1 || rows[0].Tags == nil || len(rows[0].Tags) != 0 {
		t.Fatalf("an untagged source must read as an empty list, got %+v", rows)
	}
}

func TestSecretLookupReadsEveryKeyTheToolAccepts(t *testing.T) {
	t.Parallel()
	values := map[string]string{
		"EXAMPLE_OUTLINE_API_KEY": "synthetic-outline",
		"EXAMPLE_KIWI_API_KEY":    "synthetic-kiwi",
		"EXAMPLE_JIRA_API_TOKEN":  "synthetic-token",
		"EXAMPLE_JIRA_EMAIL":      "synthetic@example.test",
	}
	lookup := SecretLookup(envOf(values))
	for key, value := range values {
		if got := lookup(key); got != value {
			t.Errorf("SecretLookup(%s) = %q, want the set value", key, got)
		}
	}
	if got := lookup("EXAMPLE_NOT_A_KEY"); got != "" {
		t.Errorf("an unknown key must read as empty, got %q", got)
	}
}

func TestOutlineLeafPathsNameEveryOutlineLeaf(t *testing.T) {
	t.Parallel()
	paths := OutlineLeafPaths()
	found := false
	for _, p := range paths {
		if !strings.HasPrefix(p, "outline ") {
			t.Fatalf("leaf path %q is outside the outline group", p)
		}
		if p == "outline documents get" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the outline leaf paths must include outline documents get, got %q", paths)
	}
}

func TestUnavailableOperationHasItsOwnTextAndCode(t *testing.T) {
	t.Parallel()
	unavailable := contract.OperationUnavailableError{Method: "documents.example"}
	if got := publicMessage(unavailable); !strings.Contains(got, "documents.example") {
		t.Fatalf("public text of an unavailable operation = %q, want the method", got)
	}
	if got := errorCode(unavailable, "outline"); got != "retriever.outline.operation_unavailable" {
		t.Fatalf("code of an unavailable operation = %q", got)
	}
}

func TestRefusedAndCatalogFailuresHaveTheirOwnCodes(t *testing.T) {
	t.Parallel()
	if got := errorCode(refusedError{err: errors.New("the port is busy")}, "serve"); got != "retriever.serve.refused" {
		t.Fatalf("code of a refused setup = %q", got)
	}
	if got := errorCode(contract.CatalogError{Message: "the catalog is malformed", Cause: nil}, "sources"); got != "retriever.sources.catalog_invalid" {
		t.Fatalf("code of a catalog failure = %q", got)
	}
}

// refusingWriter fails every write, as a full disk or a closed file does.
type refusingWriter struct{}

func (refusingWriter) Write([]byte) (int, error) { return 0, errors.New("the disk is full") }

// TestAFailedWriteOfTheReplyIsAFailure checks that a reply the stream refuses ends the command with status 2, and that
// the failure body names the failure without its text.
func TestAFailedWriteOfTheReplyIsAFailure(t *testing.T) {
	t.Parallel()
	setup, _ := wikiWith(collectionsOf("Synthetic"))
	var errOut bytes.Buffer
	code := Run([]string{"--output", "json", "outline", "collections"}, Deps{
		Ports:   ports.Ports{FS: stubFS{}},
		Stdout:  refusingWriter{},
		Stderr:  &errOut,
		Getenv:  func(string) string { return "" },
		Now:     func() time.Time { return fixedNow },
		Service: setup.service,
	})
	if code != exitFailed || !strings.Contains(errOut.String(), `"code":"retriever.outline.failed"`) || strings.Contains(errOut.String(), "disk is full") {
		t.Fatalf("a refused reply must be a failure with no stream text, got %q (exit %d)", errOut.String(), code)
	}
}
