package kiwistub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testKey = "fixture-key-kiwistub"

// fixedNow is the clock of every unit test. A unit test reads no real clock, so every request and every certificate of
// a test is dated here.
//
//nolint:gochecknoglobals // a fixed instant the tests share; a time.Time cannot be a constant
var fixedNow = time.Date(2030, time.January, 2, 3, 4, 5, 0, time.UTC)

func fixedClock() time.Time {
	return fixedNow
}

// newStub returns a stub for testKey that runs on the fixed clock, with the options given.
func newStub(opts ...Option) *Stub {
	return New(testKey, append([]Option{WithClock(fixedClock)}, opts...)...)
}

// fixture is a small dataset: two products, a nested plan, and cases in one and two plans.
func fixture() Dataset {
	return Dataset{
		Products: []Product{{ID: 1, Name: "Example Portal"}, {ID: 2, Name: "Empty"}},
		Plans: []Plan{
			{ID: 1, Name: "Smoke", Product: 1, Text: "Run before each release.", Parent: 0},
			{ID: 2, Name: "Login", Product: 1, Parent: 1, Text: ""},
		},
		Cases: []Case{
			{ID: 12, Summary: "Login works", Text: "Open the login page.", Plans: []int{2}, Sortkey: 1, Status: 1, Priority: 2, Category: 1, Legacy: Legacy{}},
			{ID: 13, Summary: "Logout works", Text: "Log out.", Plans: []int{2}, Sortkey: 2, Status: 1, Priority: 2, Category: 1, Legacy: Legacy{}},
		},
		Categories: []Category{{ID: 1, Name: "Functional", Product: 1}, {ID: 4, Name: "Regression", Product: 1}, {ID: 5, Name: "Regression", Product: 1}},
		Priorities: []Priority{{ID: 2, Value: "P1"}},
		Statuses:   []Status{{ID: 1, Name: "CONFIRMED"}},
	}
}

// callOn posts one JSON-RPC request to the host through the in-process transport, and returns the status, header, and
// body.
func callOn(t *testing.T, stub *Stub, host, method string, params map[string]any) (int, http.Header, []byte) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params, "id": 7})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://"+host+Endpoint, strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testKey)
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	defer closeReply(t, resp)
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the reply: %v", err)
	}
	return resp.StatusCode, resp.Header, raw
}

// call posts one JSON-RPC request to the first catalog host and returns the status, header, and body.
func call(t *testing.T, s *Stub, method string, params map[string]any) (int, http.Header, []byte) {
	t.Helper()
	return callOn(t, s, "kiwi.example.test", method, params)
}

// result decodes the result of a 200 reply, and fails the test when the reply holds an error.
func result(t *testing.T, raw []byte) any {
	t.Helper()
	var env struct {
		ID     int64 `json:"id"`
		Result any   `json:"result"`
		Error  any   `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("reply is not JSON: %v: %s", err, raw)
	}
	if env.Error != nil {
		t.Fatalf("reply holds an error: %v", env.Error)
	}
	if env.ID != 7 {
		t.Fatalf("reply id = %d, want 7", env.ID)
	}
	return env.Result
}

// errorOf decodes the JSON-RPC error of a 200 reply.
func errorOf(t *testing.T, raw []byte) (int, string) {
	t.Helper()
	var env struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("reply is not JSON: %v", err)
	}
	return env.Error.Code, env.Error.Message
}

// TestStubAnswersTheFilterMethodsOverTheDataset checks the envelope and the reads of the fixture.
func TestStubAnswersTheFilterMethodsOverTheDataset(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	status, _, raw := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	products := as[[]any](t, result(t, raw))
	if len(products) != 2 {
		t.Fatalf("Product.filter returned %d rows, want 2", len(products))
	}

	_, _, raw = call(t, stub, "TestPlan.filter", map[string]any{"query": map[string]any{"id": 1}})
	plans := as[[]any](t, result(t, raw))
	if len(plans) != 1 || as[map[string]any](t, plans[0])["parent"] != nil {
		t.Fatalf("TestPlan.filter(id 1) = %v, want one root plan with a null parent", plans)
	}

	_, _, raw = call(t, stub, "TestCase.filter", map[string]any{"query": map[string]any{"plan": 2}})
	if got := len(as[[]any](t, result(t, raw))); got != 2 {
		t.Fatalf("TestCase.filter(plan 2) returned %d rows, want 2", got)
	}
	checkSortkeys(t, stub)
	_, _, raw = call(t, stub, "Category.filter", map[string]any{"query": map[string]any{"product": 1, "name": "Regression"}})
	if got := len(as[[]any](t, result(t, raw))); got != 2 {
		t.Fatalf("Category.filter(name Regression) returned %d rows, want 2 (the ambiguous case)", got)
	}
}

// TestStubRefusesAWrongKeyAndRecordsItsDigest checks the Bearer check: a wrong key is 401, and the record keeps only the
// digest of the header, never the header.
func TestStubRefusesAWrongKeyAndRecordsItsDigest(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	body := `{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":7}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://kiwi.example.test"+Endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer wrong")
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	closeReply(t, resp)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
	checkRefusalRecord(t, stub.Requests())
}

// checkRefusalRecord checks that the one recorded request is the refused Product.filter, kept as a digest of its key.
func checkRefusalRecord(t *testing.T, reqs []Request) {
	t.Helper()
	if len(reqs) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(reqs))
	}
	got := reqs[0]
	if got.AuthOK || got.Method != "Product.filter" || got.Host != "kiwi.example.test" || got.Status != http.StatusUnauthorized {
		t.Fatalf("recorded = %+v, want one unauthorized Product.filter answered 401", got)
	}
	if got.AuthDigest != digest("Bearer wrong") || strings.Contains(got.AuthDigest, "wrong") {
		t.Fatalf("recorded digest = %q, want the SHA-256 of the header", got.AuthDigest)
	}
}

// TestStubWithAnyBearerAcceptsAnyNonEmptyCredential checks the scenario mode: any non-empty Bearer value is accepted, and
// anything else is refused with 401, and each request keeps its digest.
func TestStubWithAnyBearerAcceptsAnyNonEmptyCredential(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		header string
		status int
		authOK bool
	}{
		{"any Bearer value", "Bearer any-value", http.StatusOK, true},
		{"an empty Bearer value", "Bearer ", http.StatusUnauthorized, false},
		{"a Basic credential", "Basic abc", http.StatusUnauthorized, false},
		{"no credential", "", http.StatusUnauthorized, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stub := newStub(WithDataset(fixture()), WithAnyBearer())
			body := `{"jsonrpc":"2.0","method":"Product.filter","params":{"query":{}},"id":7}`
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://kiwi.example.test"+Endpoint, strings.NewReader(body))
			if err != nil {
				t.Fatalf("build the request: %v", err)
			}
			if testCase.header != "" {
				req.Header.Set("Authorization", testCase.header)
			}
			resp, err := stub.RoundTripper().RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			closeReply(t, resp)
			if resp.StatusCode != testCase.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, testCase.status)
			}
			got := stub.Requests()[0]
			if got.AuthOK != testCase.authOK || got.AuthDigest != digest(testCase.header) {
				t.Fatalf("recorded AuthOK=%v digest=%q, want AuthOK=%v and the digest of the header", got.AuthOK, got.AuthDigest, testCase.authOK)
			}
		})
	}
}

// TestStubRefusesAForbiddenArgumentName checks that a key such as password is refused as an invalid parameter at any
// depth, and that nothing changes.
func TestStubRefusesAForbiddenArgumentName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		params map[string]any
	}{
		{"a key at the top of the query", map[string]any{"query": map[string]any{"Password": "x"}}},
		{"a key inside a list", map[string]any{"query": map[string]any{"ids": []any{map[string]any{"api_key": "x"}}}}},
		{"a nested key inside an object", map[string]any{"values": map[string]any{"meta": map[string]any{"Token": "x"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(WithDataset(fixture()))
			_, _, raw := call(t, s, "Product.filter", tc.params)
			code, _ := errorOf(t, raw)
			if code != -32602 {
				t.Fatalf("code = %d, want -32602", code)
			}
		})
	}
}

// TestStubWritesCreateUpdateAndAddCase checks the three writes and their effect on the dataset.
func TestStubWritesCreateUpdateAndAddCase(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	_, _, raw := call(t, stub, "TestCase.create", map[string]any{"values": map[string]any{"summary": "Relogin", "category": 1, "priority": 2, "case_status": 1, "text": "Steps"}})
	created := as[map[string]any](t, result(t, raw))
	if created["id"] != float64(14) {
		t.Fatalf("created id = %v, want 14 (one more than the largest)", created["id"])
	}
	_, _, raw = call(t, stub, "TestCase.update", map[string]any{"case_id": 14, "values": map[string]any{"summary": "Relogin again"}})
	if got := as[map[string]any](t, result(t, raw))["summary"]; got != "Relogin again" {
		t.Fatalf("updated summary = %v", got)
	}
	_, _, raw = call(t, stub, "TestPlan.add_case", map[string]any{"plan_id": 1, "case_id": 14})
	result(t, raw)
	if stub.Calls("TestPlan.add_case") != 1 {
		t.Fatalf("add_case calls = %d, want 1", stub.Calls("TestPlan.add_case"))
	}
	_, _, raw = call(t, stub, "TestPlan.add_case", map[string]any{"plan_id": 99, "case_id": 14})
	if _, msg := errorOf(t, raw); msg != "Plan does not exist" {
		t.Fatalf("add_case to a missing plan = %q", msg)
	}
	_, _, raw = call(t, stub, "TestCase.create", map[string]any{"values": map[string]any{"text": "no summary"}})
	if _, msg := errorOf(t, raw); !strings.Contains(msg, "required") {
		t.Fatalf("create without a summary = %q, want a required-field message", msg)
	}
	_, _, raw = call(t, stub, "TestCase.update", map[string]any{"case_id": 999, "values": map[string]any{"summary": "x"}})
	if _, msg := errorOf(t, raw); !strings.Contains(msg, "does not exist") {
		t.Fatalf("update of a missing case = %q", msg)
	}
}

// TestStubAnswersUnknownMethodsAndBadEnvelopes checks the method-not-found and invalid-request replies.
func TestStubAnswersUnknownMethodsAndBadEnvelopes(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	_, _, raw := call(t, stub, "Auth.login", map[string]any{})
	if code, _ := errorOf(t, raw); code != -32601 {
		t.Fatalf("Auth.login code = %d, want -32601", code)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://kiwi.example.test"+Endpoint, strings.NewReader("not json"))
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testKey)
	resp, err := stub.RoundTripper().RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeReply(t, resp) })
	raw, err = io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the reply: %v", err)
	}
	if code, _ := errorOf(t, raw); code != -32600 {
		t.Fatalf("invalid JSON code = %d, want -32600", code)
	}
}

// TestStubEscapesTextUnlessRaw checks that Kiwi's replies escape their text, and that WithRawText turns it off.
func TestStubEscapesTextUnlessRaw(t *testing.T) {
	t.Parallel()

	dataset := fixture()
	dataset.Cases[0].Summary = "Login & logout <b>"
	escaped := newStub(WithDataset(dataset))
	summaryOf := func(s *Stub) string {
		_, _, raw := call(t, s, "TestCase.filter", map[string]any{"query": map[string]any{"id": 12}})
		return as[string](t, as[map[string]any](t, as[[]any](t, result(t, raw))[0])["summary"])
	}
	if got := summaryOf(escaped); got != "Login &amp; logout &lt;b&gt;" {
		t.Fatalf("escaped summary = %q, want the HTML-escaped text", got)
	}
	if got := summaryOf(newStub(WithDataset(dataset), WithRawText())); got != "Login & logout <b>" {
		t.Fatalf("raw summary = %q, want the text as stored", got)
	}
}

// TestStubFaultsAnswerWhatEachFaultNames checks each fault of the stub, one at a time.
func TestStubFaultsAnswerWhatEachFaultNames(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		fault  Fault
		status int
		check  func(t *testing.T, body []byte, header http.Header)
	}{
		{"status 401", Fault{Status: 401}, 401, nil},
		{"status 500 echoes the key", Fault{Status: 500, EchoKey: true}, 500, bodyEchoesTheKey},
		{"status 500 without an echo keeps the key out", Fault{Status: 500}, 500, bodyKeepsTheKeyOut},
		{"429 with Retry-After", Fault{Status: 429, RetryAfter: "1"}, 429, retryAfterIsOne},
		{"redirect without a location", Fault{Redirect: true}, 302, locationIsTheExampleHost},
		{"redirect to a location", Fault{Redirect: true, Location: "https://example.invalid/login"}, 302, locationIsTheNamedOne},
		{"oversize", Fault{Oversize: true}, 200, bodyIsOverTenMiB},
		{"not JSON", Fault{NotJSON: true, EchoKey: true}, 200, bodyIsNotJSONAndEchoesTheKey},
		{"wrong id", Fault{WrongID: true}, 200, idIsNotTheRequestID},
		{"neither result nor error", Fault{NoResultError: true}, 200, bodyHasNoResultOrError},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(WithDataset(fixture()))
			s.SetFault(testCase.fault)
			status, header, body := call(t, s, "Product.filter", map[string]any{"query": map[string]any{}})
			if status != testCase.status {
				t.Fatalf("status = %d, want %d", status, testCase.status)
			}
			if testCase.check != nil {
				testCase.check(t, body, header)
			}
		})
	}
}

// TestStubFaultNamingNoFailureAnswersNormally checks that the zero Fault, and a Fault that names no failure, answer the
// request as the dataset would, whichever setter gave them.
func TestStubFaultNamingNoFailureAnswersNormally(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(s *Stub)
	}{
		{"the zero one-shot fault", func(s *Stub) { s.SetFaultFirst(Fault{}) }},
		{"the zero method fault", func(s *Stub) { s.SetMethodFault("Product.filter", Fault{}) }},
		{"a one-shot fault with only EchoKey", func(s *Stub) { s.SetFaultFirst(Fault{EchoKey: true}) }},
		{"a persistent fault with only EchoKey", func(s *Stub) { s.SetFault(Fault{EchoKey: true}) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newStub(WithDataset(fixture()))
			tc.setup(s)
			status, _, raw := call(t, s, "Product.filter", map[string]any{"query": map[string]any{}})
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200", status)
			}
			if got := len(as[[]any](t, result(t, raw))); got != 2 {
				t.Fatalf("Product.filter returned %d rows, want 2", got)
			}
		})
	}
}

// TestStubNeverAnswersUntilTheClientGivesUp checks the hold fault: the request ends only with its context. The context is
// already cancelled, so the test never waits on a clock.
func TestStubNeverAnswersUntilTheClientGivesUp(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetFault(Fault{Never: true})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://kiwi.example.test"+Endpoint, strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("build the request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testKey)
	if resp, err := stub.RoundTripper().RoundTrip(req); err == nil {
		closeReply(t, resp)
		t.Fatalf("a request that is never answered returned a reply")
	}
	if stub.Calls("") != 1 {
		t.Fatalf("the held request was not recorded")
	}
}

// TestStubFaultFirstAnswersOnlyTheNextRequest checks the one-shot fault that a retry test uses.
func TestStubFaultFirstAnswersOnlyTheNextRequest(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetFaultFirst(Fault{Status: 429, RetryAfter: "1"})
	status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if status != 429 {
		t.Fatalf("first status = %d, want 429", status)
	}
	status, _, _ = call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if status != 200 {
		t.Fatalf("second status = %d, want 200", status)
	}
}

// TestStubMethodFaultFirstAnswersOnlyTheNextCallOfThatMethod checks the one-shot fault of one method: a write that reads
// first must get its fault on the write, not on the lookup before it.
func TestStubMethodFaultFirstAnswersOnlyTheNextCallOfThatMethod(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetMethodFaultFirst("TestCase.update", Fault{Status: 429, RetryAfter: "1"})
	status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if status != 200 {
		t.Fatalf("a read before the faulted method got status %d, want 200", status)
	}
	status, _, _ = call(t, stub, "TestCase.update", map[string]any{"values": map[string]any{}})
	if status != 429 {
		t.Fatalf("first call of the faulted method got status %d, want 429", status)
	}
	status, _, _ = call(t, stub, "TestCase.update", map[string]any{"values": map[string]any{}})
	if status != 200 {
		t.Fatalf("second call of the faulted method got status %d, want 200", status)
	}
}

// TestStubMethodFaultAnswersEveryCallOfItsMethod checks that a method fault answers each call of its method, and no other.
func TestStubMethodFaultAnswersEveryCallOfItsMethod(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetMethodFault("Product.filter", Fault{Status: 503})
	for i := range 2 {
		if status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}}); status != 503 {
			t.Fatalf("call %d of the faulted method got status %d, want 503", i+1, status)
		}
	}
	if status, _, _ := call(t, stub, "TestPlan.filter", map[string]any{"query": map[string]any{}}); status != 200 {
		t.Fatalf("another method got status %d, want 200", status)
	}
}

// TestStubMethodFaultPrecedence checks the order of the faults: a one-shot fault wins over a method fault, and a method
// fault wins over a persistent fault.
func TestStubMethodFaultPrecedence(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetFault(Fault{Status: 429, RetryAfter: "1"})
	stub.SetMethodFault("Product.filter", Fault{Status: 500})
	if status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}}); status != 500 {
		t.Fatalf("the method fault got status %d, want 500 over the persistent 429", status)
	}
	if status, _, _ := call(t, stub, "TestPlan.filter", map[string]any{"query": map[string]any{}}); status != 429 {
		t.Fatalf("another method got status %d, want the persistent 429", status)
	}
	stub.SetFaultFirst(Fault{Status: 401})
	if status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}}); status != 401 {
		t.Fatalf("the one-shot fault got status %d, want 401 over the method fault", status)
	}
	if status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}}); status != 500 {
		t.Fatalf("after the one-shot fault, the method fault got status %d, want 500", status)
	}
}

// TestStubPersistentFaultStopsWithClearOrZeroFault checks that a persistent fault lasts until ClearFault, or until a zero
// Fault replaces it.
func TestStubPersistentFaultStopsWithClearOrZeroFault(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	ask := func() int {
		status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
		return status
	}
	stub.SetFault(Fault{Status: 503})
	if got := ask(); got != 503 {
		t.Fatalf("status with the persistent fault = %d, want 503", got)
	}
	stub.ClearFault()
	if got := ask(); got != 200 {
		t.Fatalf("status after ClearFault = %d, want 200", got)
	}
	stub.SetFault(Fault{Status: 503})
	stub.SetFault(Fault{})
	if got := ask(); got != 200 {
		t.Fatalf("status after a zero SetFault = %d, want 200", got)
	}
}

// TestStubSetDatasetReplacesTheDataFromTheNextRequest checks that a new dataset is served at once, and the old one is not.
func TestStubSetDatasetReplacesTheDataFromTheNextRequest(t *testing.T) {
	t.Parallel()

	s := newStub(WithDataset(fixture()))
	s.SetDataset(Dataset{Products: []Product{{ID: 9, Name: "Replaced"}}})
	_, _, raw := call(t, s, "Product.filter", map[string]any{"query": map[string]any{}})
	products := as[[]any](t, result(t, raw))
	if len(products) != 1 || as[map[string]any](t, products[0])["name"] != "Replaced" {
		t.Fatalf("Product.filter after SetDataset = %v, want the one replaced product", products)
	}
}

// TestStubHostDatasetServesItsOwnHostAndKeepsItsWrites checks that a host with its own dataset is served from it, that
// its writes stay with it, and that another host still sees the shared dataset.
func TestStubHostDatasetServesItsOwnHostAndKeepsItsWrites(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetHostDataset("kiwi-archive.example.test", Dataset{Products: []Product{{ID: 7, Name: "Archive"}}})

	_, _, raw := callOn(t, stub, "kiwi-archive.example.test", "Product.filter", map[string]any{"query": map[string]any{}})
	archive := as[[]any](t, result(t, raw))
	if len(archive) != 1 || as[map[string]any](t, archive[0])["name"] != "Archive" {
		t.Fatalf("archive host products = %v, want its own one product", archive)
	}
	_, _, raw = callOn(t, stub, "kiwi-archive.example.test", "TestCase.create", map[string]any{"values": map[string]any{"summary": "Archived"}})
	result(t, raw)

	_, _, raw = call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if got := len(as[[]any](t, result(t, raw))); got != 2 {
		t.Fatalf("shared host products = %d, want the 2 of the shared dataset", got)
	}
	_, _, raw = call(t, stub, "TestCase.filter", map[string]any{"query": map[string]any{"summary": "Archived"}})
	if got := len(as[[]any](t, result(t, raw))); got != 0 {
		t.Fatalf("the archive write leaked into the shared dataset: %d rows", got)
	}
	_, _, raw = callOn(t, stub, "kiwi-archive.example.test", "TestCase.filter", map[string]any{"query": map[string]any{"summary": "Archived"}})
	if got := len(as[[]any](t, result(t, raw))); got != 1 {
		t.Fatalf("the archive write was not kept with its host: %d rows", got)
	}
}

// TestStubMethodErrorAnswersOneMethod checks that a method error answers that method and no other, and that a code of 0
// clears it.
func TestStubMethodErrorAnswersOneMethod(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.SetMethodError("TestCase.create", -32603, "This field is required: summary.")
	_, _, raw := call(t, stub, "TestCase.create", map[string]any{"values": map[string]any{"summary": "x"}})
	if code, msg := errorOf(t, raw); code != -32603 || msg != "This field is required: summary." {
		t.Fatalf("error = %d %q", code, msg)
	}
	_, _, raw = call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	result(t, raw)

	stub.SetMethodError("TestCase.create", 0, "")
	_, _, raw = call(t, stub, "TestCase.create", map[string]any{"values": map[string]any{"summary": "x"}})
	if got := as[map[string]any](t, result(t, raw))["summary"]; got != "x" {
		t.Fatalf("after a code-0 clear the create returned summary %v, want x", got)
	}
}

// TestStubAnswers500WhenTheReplyCannotBeEncoded checks that an envelope the encoder refuses is answered with HTTP 500,
// so the client sees a failure and no body.
func TestStubAnswers500WhenTheReplyCannotBeEncoded(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	stub.sys.encode = func(any) ([]byte, error) { return nil, io.ErrUnexpectedEOF }
	status, _, _ := call(t, stub, "Product.filter", map[string]any{"query": map[string]any{}})
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	if got := stub.Requests()[0].Status; got != http.StatusInternalServerError {
		t.Fatalf("recorded status = %d, want 500", got)
	}
}

// TestStubRecordsEachRequestAndCountsInFlight checks the recorder: method, params, verb, path, host, the clock stamp, and
// the peak count.
func TestStubRecordsEachRequestAndCountsInFlight(t *testing.T) {
	t.Parallel()

	stub := newStub(WithDataset(fixture()))
	call(t, stub, "Product.filter", map[string]any{"query": map[string]any{"id": 1}})
	reqs := stub.Requests()
	if len(reqs) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(reqs))
	}
	got := reqs[0]
	if got.Verb != http.MethodPost || got.Path != Endpoint || got.Method != "Product.filter" || !got.AuthOK {
		t.Fatalf("recorded = %+v", got)
	}
	if q := as[map[string]any](t, got.Params["query"]); q["id"] != float64(1) {
		t.Fatalf("recorded query = %v", q)
	}
	if !got.At.Equal(fixedNow) {
		t.Fatalf("recorded At = %v, want the clock of the stub %v", got.At, fixedNow)
	}
	if stub.PeakInFlight() != 1 {
		t.Fatalf("peak = %d, want 1", stub.PeakInFlight())
	}
}

// TestStubRejectsAnotherVerbAndPath checks that only POST /json-rpc/ is answered.
func TestStubRejectsAnotherVerbAndPath(t *testing.T) {
	t.Parallel()

	s := newStub()
	if r := s.answer(http.MethodGet, Endpoint, "h", "", nil); r.status != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", r.status)
	}
	if r := s.answer(http.MethodPost, "/xml-rpc/", "h", "", nil); r.status != http.StatusNotFound {
		t.Fatalf("other path status = %d, want 404", r.status)
	}
}

// TestStubWithoutStartHasNoURLOrCertificate checks the zero state of a stub that never started.
func TestStubWithoutStartHasNoURLOrCertificate(t *testing.T) {
	t.Parallel()

	stub := newStub()
	if stub.URL() != "" || stub.CAPEM() != nil {
		t.Fatalf("an unstarted stub has a URL or a certificate")
	}
	if _, err := stub.Client(); err == nil {
		t.Fatalf("Client of an unstarted stub returned no error")
	}
	stub.Close()
}

// checkSortkeys checks TestCase.sortkeys for a plan with two cases and for a plan without any.
func checkSortkeys(t *testing.T, stub *Stub) {
	t.Helper()
	_, _, raw := call(t, stub, "TestCase.sortkeys", map[string]any{"query": map[string]any{"plan": 2}})
	// The real TestCase.sortkeys reply is one object that maps each case ID, as a string key, to its sort key number.
	keys, isObject := result(t, raw).(map[string]any)
	if !isObject || len(keys) != 2 || keys["12"] != float64(1) || keys["13"] != float64(2) {
		t.Fatalf("TestCase.sortkeys(plan 2) = %v, want an object {\"12\": 1, \"13\": 2}", result(t, raw))
	}
	_, _, raw = call(t, stub, "TestCase.sortkeys", map[string]any{"query": map[string]any{"plan": 1}})
	if keys, isObject := result(t, raw).(map[string]any); !isObject || len(keys) != 0 {
		t.Fatalf("TestCase.sortkeys(plan without cases) = %v, want an empty object", result(t, raw))
	}
}

// bodyEchoesTheKey checks that the fault reply echoes the key.
func bodyEchoesTheKey(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	if !strings.Contains(string(body), testKey) {
		t.Errorf("echo fault body does not echo the key")
	}
}

// bodyKeepsTheKeyOut checks that a fault reply without EchoKey keeps the key out.
func bodyKeepsTheKeyOut(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	if strings.Contains(string(body), testKey) {
		t.Errorf("a fault without EchoKey echoed the key: %s", body)
	}
}

// retryAfterIsOne checks that the 429 reply carries a Retry-After of 1.
func retryAfterIsOne(t *testing.T, _ []byte, header http.Header) {
	t.Helper()
	if header.Get("Retry-After") != "1" {
		t.Errorf("Retry-After = %q, want 1", header.Get("Retry-After"))
	}
}

// locationIsTheExampleHost checks that a redirect without a location names the fixed example host.
func locationIsTheExampleHost(t *testing.T, _ []byte, header http.Header) {
	t.Helper()
	if header.Get("Location") != "https://elsewhere.example"+Endpoint {
		t.Errorf("Location = %q, want the fixed example host", header.Get("Location"))
	}
}

// locationIsTheNamedOne checks that a redirect names the location of its fault.
func locationIsTheNamedOne(t *testing.T, _ []byte, header http.Header) {
	t.Helper()
	if header.Get("Location") != "https://example.invalid/login" {
		t.Errorf("Location = %q, want the named location", header.Get("Location"))
	}
}

// bodyIsOverTenMiB checks that the oversize reply is larger than 10 MiB.
func bodyIsOverTenMiB(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	if len(body) <= 10<<20 {
		t.Errorf("oversize body is %d bytes, want more than 10 MiB", len(body))
	}
}

// bodyIsNotJSONAndEchoesTheKey checks that the not-JSON reply is not JSON and echoes the key.
func bodyIsNotJSONAndEchoesTheKey(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	if json.Valid(body) || !strings.Contains(string(body), testKey) {
		t.Errorf("not-JSON body = %q, want invalid JSON that echoes the key", body)
	}
}

// idIsNotTheRequestID checks that the wrong-id reply does not repeat the request id.
func idIsNotTheRequestID(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	var env struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(body, &env) //nolint:errcheck // a reply that is not JSON has no id to repeat
	if env.ID == 7 {
		t.Errorf("wrong-id reply repeats the request id")
	}
}

// bodyHasNoResultOrError checks that the reply holds neither a result nor an error.
func bodyHasNoResultOrError(t *testing.T, body []byte, _ http.Header) {
	t.Helper()
	if strings.Contains(string(body), `"result"`) || strings.Contains(string(body), `"error"`) {
		t.Errorf("reply has a result or an error: %s", body)
	}
}
