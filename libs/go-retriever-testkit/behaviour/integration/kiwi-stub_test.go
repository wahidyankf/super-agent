//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

const kiwiKey = "EXAMPLE_KEY"

// kiwiState is the Kiwi stub of one scenario, the client made from it, and what its calls got.
type kiwiState struct {
	stub   *kiwistub.Stub
	client *http.Client

	key     string
	host    string
	table   string
	replies []map[string]any
	caseID  any
}

// newKiwi gives the scenario a Kiwi stub with the synthetic key and the options.
func (w *world) newKiwi(opts ...kiwistub.Option) {
	w.kiwi.stub = kiwistub.New(kiwiKey, opts...)
	w.kiwi.host = "kiwi.example.test"
}

// startKiwi starts the stub, and closes it after the scenario.
func (w *world) startKiwi() error {
	stub := w.kiwi.stub
	if stub.URL() != "" {
		return nil
	}
	if err := stub.Start(); err != nil {
		return fmt.Errorf("start the stub: %w", err)
	}
	w.undo = append(w.undo, func() error {
		stub.Close()
		return nil
	})
	return nil
}

// registerKiwiSteps binds the steps of the Kiwi TCMS stub that cross a boundary of the machine.
func (w *world) registerKiwiSteps(bind *bddsuite.Binder) {
	w.registerKiwiDataGivens(bind)
	w.registerKiwiCallSteps(bind)
	w.registerKiwiOutcomeSteps(bind)
	bind.Given(`^the Kiwi stub with the key "([^"]*)"$`, func(key string) {
		w.kiwi.stub, w.kiwi.host = kiwistub.New(key), "kiwi.example.test"
	})
	bind.Given(`^the Kiwi stub that is started$`, func() error {
		w.newKiwi()
		return w.startKiwi()
	})
	bind.When(`^the caller starts the stub$`, w.startKiwi)
	bind.When(`^the caller makes a client from the stub$`, w.makesAClient)
	bind.Then(`^the stub listens on a loopback address over TLS and its certificate covers the catalog hosts$`, w.listensAndCovers)
	bind.Then(`^the client connects to the stub and an other TLS server is refused$`, w.clientTrustsTheStubOnly)
}

func (w *world) listensAndCovers() error {
	stub := w.kiwi.stub
	if !strings.HasPrefix(stub.URL(), "https://127.0.0.1:") {
		return fmt.Errorf("the stub URL %q is not a loopback TLS address", stub.URL())
	}
	block, _ := pem.Decode(stub.CAPEM())
	if block == nil {
		return errors.New("the CA file holds no PEM certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse the certificate: %w", err)
	}
	for _, host := range append([]string{"127.0.0.1"}, kiwistub.CatalogHosts()...) {
		if err := leaf.VerifyHostname(host); err != nil {
			return fmt.Errorf("the certificate does not cover %s: %w", host, err)
		}
	}
	return nil
}

func (w *world) makesAClient() error {
	client, err := w.kiwi.stub.Client()
	if err != nil {
		return fmt.Errorf("make the client: %w", err)
	}
	w.kiwi.client = client
	return nil
}

// clientTrustsTheStubOnly connects the client to the stub, and then to a TLS server that is not the stub.
func (w *world) clientTrustsTheStubOnly() error {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "Product.filter", "params": map[string]any{"query": map[string]any{}},
	})
	if err != nil {
		return fmt.Errorf("encode the call: %w", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, w.kiwi.stub.URL()+kiwistub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+kiwiKey)
	resp, err := w.kiwi.client.Do(req)
	if err != nil {
		return fmt.Errorf("the client did not connect to the stub: %w", err)
	}
	if err := drain(resp); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the stub answered %d, want 200", resp.StatusCode)
	}
	return w.refusesAnOtherServer()
}

func (w *world) refusesAnOtherServer() error {
	other := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer other.Close()
	resp, err := getWithContext(w.kiwi.client, other.URL)
	if err == nil {
		return errors.Join(errors.New("the client trusted a TLS server that is not the stub"), drain(resp))
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		return fmt.Errorf("the other server was refused with %w, want an unknown certificate authority", err)
	}
	return nil
}

// caller returns a client that reaches the started stub by any name, as a client reaches a server by its host name: it
// dials the stub and verifies the certificate for the name in the URL.
func (w *world) caller() (*http.Client, error) {
	if err := w.startKiwi(); err != nil {
		return nil, err
	}
	client, err := w.kiwi.stub.Client()
	if err != nil {
		return nil, fmt.Errorf("make the client: %w", err)
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("the transport of the client is a %T", client.Transport)
	}
	address := strings.TrimPrefix(w.kiwi.stub.URL(), "https://")
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	transport.DisableKeepAlives = true
	return client, nil
}

// kiwiPost posts one JSON-RPC call over TLS with the Authorization header auth, under ctx, and returns the status and
// the envelope of the reply. A reply that is not a JSON object has no envelope.
func (w *world) kiwiPost(ctx context.Context, client *http.Client, auth, method string, params any) (int, map[string]any, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return 0, nil, fmt.Errorf("encode the call: %w", err)
	}
	header := map[string]string{"Authorization": auth, "Content-Type": "application/json"}
	reply, err := send(ctx, client, http.MethodPost, "https://"+w.kiwi.host+kiwistub.Endpoint, header, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	var envelope map[string]any
	if err := json.Unmarshal(reply.body, &envelope); err != nil {
		envelope = nil
	}
	return reply.status, envelope, nil
}

// kiwiCallAs posts one call with the Authorization header auth, and keeps the reply.
func (w *world) kiwiCallAs(auth, method string, params any) error {
	client, err := w.caller()
	if err != nil {
		return err
	}
	status, envelope, err := w.kiwiPost(context.Background(), client, auth, method, params)
	if err != nil {
		return fmt.Errorf("call %s: %w", method, err)
	}
	w.status = status
	w.statuses = append(w.statuses, status)
	w.kiwi.replies = append(w.kiwi.replies, envelope)
	return nil
}

// kiwiCall posts one call with the synthetic key.
func (w *world) kiwiCall(method string, params any) error {
	return w.kiwiCallAs("Bearer "+kiwiKey, method, params)
}

// emptyQuery is the parameters of a filter call that selects every entry.
func emptyQuery() map[string]any { return map[string]any{"query": map[string]any{}} }

// lastReply returns the envelope of the last call.
func (w *world) lastReply() map[string]any {
	if len(w.kiwi.replies) == 0 {
		return nil
	}
	return w.kiwi.replies[len(w.kiwi.replies)-1]
}

// resultRows returns the result of the last reply as a list of rows.
func (w *world) resultRows() ([]any, error) {
	rows, err := as[[]any](w.lastReply()["result"])
	if err != nil {
		return nil, fmt.Errorf("the reply holds no result list: %v: %w", w.lastReply(), err)
	}
	return rows, nil
}

// onlyRow returns the one row of the last reply.
func (w *world) onlyRow() (map[string]any, error) {
	rows, err := w.resultRows()
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("the reply holds %d rows, want 1", len(rows))
	}
	return as[map[string]any](rows[0])
}

func (w *world) registerKiwiDataGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub$`, func() { w.newKiwi() })
	bind.Given(`^the Kiwi stub with its dataset$`, func() { w.newKiwi() })
	bind.Given(`^the Kiwi stub that accepts any non-empty Bearer key$`, func() { w.newKiwi(kiwistub.WithAnyBearer()) })
	bind.Given(`^the Kiwi stub with a dataset that holds the "([^"]*)" entries$`, w.kiwiWithEntries)
	bind.Given(`^the Kiwi stub with a plan and a product$`, w.kiwiWithAPlan)
	bind.Given(`^the Kiwi stub with the fault status (\d+) set for every call$`, func(status int) {
		w.newKiwi()
		w.kiwi.stub.SetFault(kiwistub.Fault{Status: status})
	})
	bind.Given(`^the Kiwi stub with a fault status (\d+) set for the next call$`, func(status int) {
		w.newKiwi()
		w.kiwi.stub.SetFaultFirst(kiwistub.Fault{Status: status})
	})
	bind.Given(`^the Kiwi stub with a persistent fault status (\d+) and a fault status (\d+) for the method "([^"]*)"$`, func(persistent, status int, method string) {
		w.newKiwi()
		w.kiwi.stub.SetFault(kiwistub.Fault{Status: persistent})
		w.kiwi.stub.SetMethodFault(method, kiwistub.Fault{Status: status, RetryAfter: "1"})
	})
	bind.Given(`^the Kiwi stub with the error code (\d+) and the message "([^"]*)" set for the method "([^"]*)"$`, func(code int, message, method string) {
		w.newKiwi()
		w.kiwi.stub.SetMethodError(method, code, message)
	})
	bind.Given(`^the Kiwi stub with a case whose text holds "([^"]*)"$`, func(text string) {
		w.newKiwi(kiwistub.WithDataset(kiwistub.Dataset{
			Cases: []kiwistub.Case{{ID: 1, Summary: "Login", Text: text, Plans: nil, Sortkey: 0, Status: 0, Priority: 0, Category: 0, Legacy: kiwistub.Legacy{}}},
		}))
	})
	bind.Given(`^the Kiwi stub with the host "([^"]*)" set to its own dataset$`, func(host string) {
		w.newKiwi()
		w.kiwi.host = host
		w.kiwi.stub.SetHostDataset(host, kiwistub.Dataset{Products: []kiwistub.Product{{ID: 9, Name: "Own product"}}})
	})
}

// kiwiWithEntries gives the stub two products and one case.
func (w *world) kiwiWithEntries(table string) {
	w.kiwi.table = table
	w.newKiwi(kiwistub.WithDataset(kiwistub.Dataset{
		Products: []kiwistub.Product{{ID: 1, Name: "Example"}, {ID: 2, Name: "Second"}},
		Cases:    []kiwistub.Case{{ID: 1, Summary: "Login", Text: "", Plans: nil, Sortkey: 0, Status: 0, Priority: 0, Category: 0, Legacy: kiwistub.Legacy{}}},
	}))
}

func (w *world) kiwiWithAPlan() {
	w.newKiwi(kiwistub.WithDataset(kiwistub.Dataset{
		Products:   []kiwistub.Product{{ID: 1, Name: "Example"}},
		Plans:      []kiwistub.Plan{{ID: 5, Name: "Plan", Product: 1, Parent: 0, Text: ""}},
		Categories: []kiwistub.Category{{ID: 1, Name: "Functional", Product: 1}},
		Priorities: []kiwistub.Priority{{ID: 1, Value: "P1"}},
		Statuses:   []kiwistub.Status{{ID: 1, Name: "CONFIRMED"}},
	}))
}

func (w *world) registerKiwiCallSteps(bind *bddsuite.Binder) {
	bind.When(`^the client calls the filter method "([^"]*)"$`, func(method string) error { return w.kiwiCall(method, emptyQuery()) })
	bind.When(`^the client calls a method with the key "([^"]*)"$`, func(key string) error {
		w.kiwi.key = key
		return w.kiwiCallAs("Bearer "+key, "Product.filter", emptyQuery())
	})
	bind.When(`^the client calls a method with the header "([^"]*)"$`, func(header string) error {
		return w.kiwiCallAs(header, "Product.filter", emptyQuery())
	})
	bind.When(`^the client calls a filter method with the key "([^"]*)"$`, func(key string) error {
		return w.kiwiCallAs("Bearer "+key, "Product.filter", emptyQuery())
	})
	bind.When(`^the client calls a method with an argument name that the stub never accepts$`, func() error {
		return w.kiwiCall("Product.filter", map[string]any{"query": map[string]any{"password": "EXAMPLE"}})
	})
	bind.When(`^the client creates a test case, updates it, and adds it to the plan$`, w.createsUpdatesAndAdds)
	bind.When(`^the client calls the update of a case with no case ID$`, func() error {
		return w.kiwiCall("TestCase.update", map[string]any{"values": map[string]any{"summary": "x"}})
	})
	bind.When(`^the client calls the sort-key method with no plan$`, func() error {
		return w.kiwiCall("TestCase.sortkeys", emptyQuery())
	})
	bind.When(`^the client calls a method twice, then the stub clears the fault and the client calls the method again$`, w.callsAroundClearingTheFault)
	bind.When(`^the client calls a method twice$`, func() error {
		return errors.Join(w.kiwiCall("Product.filter", emptyQuery()), w.kiwiCall("Product.filter", emptyQuery()))
	})
	bind.When(`^the client calls the method "([^"]*)"$`, func(method string) error { return w.kiwiCall(method, emptyQuery()) })
	bind.When(`^the client reads the case$`, func() error {
		return w.kiwiCall("TestCase.filter", map[string]any{"query": map[string]any{"id": 1}})
	})
	bind.When(`^the client sends two requests at the same time$`, w.sendsTwoAtOnce)
	bind.When(`^the client calls a filter method with that host$`, func() error { return w.kiwiCall("Product.filter", emptyQuery()) })
}

func (w *world) registerKiwiOutcomeSteps(bind *bddsuite.Binder) {
	bind.Then(`^the stub answers the entries of the table "([^"]*)"$`, w.answersTheEntries)
	bind.Then(`^the stub answers with the status (\d+) and records the digest of the header and not the key$`, w.recordsTheDigest)
	bind.Then(`^the stub answers the filter$`, w.answersTheFilter)
	bind.Then(`^the stub refuses the call$`, w.refusesTheCall)
	bind.Then(`^the stub holds the created case, the updated fields, and its membership of the plan$`, w.planHoldsTheRenamedCase)
	bind.Then(`^the first two calls are answered with the status (\d+) and the third is answered normally$`, w.firstTwoFail)
	bind.Then(`^the stub answers with the status (\d+) and a JSON-RPC error object with the code (\d+)$`, w.answersAnErrorObject)
	bind.Then(`^the text is answered as "([^"]*)"$`, w.answersTheText)
	bind.Then(`^the request record holds both requests and the peak in flight is (\d+)$`, w.recordHoldsBoth)
	bind.Then(`^the stub answers from the dataset of that host$`, w.answersTheHostDataset)
}

func (w *world) answersTheEntries(table string) error {
	want, known := map[string]int{"products": 2, "cases": 1}[table]
	if !known || table != w.kiwi.table {
		return fmt.Errorf("the dataset holds no table %q", table)
	}
	if w.status != http.StatusOK {
		return fmt.Errorf("status = %d, want 200", w.status)
	}
	rows, err := w.resultRows()
	if err != nil {
		return err
	}
	if len(rows) != want {
		return fmt.Errorf("the %s answer holds %d rows, want %d", table, len(rows), want)
	}
	return nil
}

func (w *world) recordsTheDigest(status int) error {
	if w.status != status {
		return fmt.Errorf("status = %d, want %d", w.status, status)
	}
	records := w.kiwi.stub.Requests()
	if len(records) != 1 {
		return fmt.Errorf("the record holds %d requests, want 1", len(records))
	}
	sum := sha256.Sum256([]byte("Bearer " + w.kiwi.key))
	if records[0].AuthDigest != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("the recorded digest is %q", records[0].AuthDigest)
	}
	if records[0].AuthOK || strings.Contains(records[0].AuthDigest, w.kiwi.key) {
		return errors.New("the record keeps the header value or accepts the wrong key")
	}
	return nil
}

func (w *world) answersTheFilter() error {
	if w.status != http.StatusOK {
		return fmt.Errorf("status = %d, want 200", w.status)
	}
	_, err := w.resultRows()
	return err
}

func (w *world) refusesTheCall() error {
	if _, ok := w.lastReply()["error"]; !ok {
		return fmt.Errorf("the call was answered: %v", w.lastReply())
	}
	return nil
}

// createsUpdatesAndAdds writes one case through the three write methods, and reads the cases of the plan.
func (w *world) createsUpdatesAndAdds() error {
	if err := w.kiwiCall("TestCase.create", map[string]any{"values": map[string]any{
		"summary": "New case", "category": 1, "priority": 1, "case_status": 1,
	}}); err != nil {
		return err
	}
	result, err := as[map[string]any](w.lastReply()["result"])
	if err != nil {
		return fmt.Errorf("the create holds no result: %v: %w", w.lastReply(), err)
	}
	w.kiwi.caseID = result["id"]
	return errors.Join(
		w.kiwiCall("TestCase.update", map[string]any{"case_id": w.kiwi.caseID, "values": map[string]any{"summary": "Renamed"}}),
		w.kiwiCall("TestPlan.add_case", map[string]any{"plan_id": 5, "case_id": w.kiwi.caseID}),
		w.kiwiCall("TestCase.filter", map[string]any{"query": map[string]any{"plan": 5}}),
	)
}

func (w *world) planHoldsTheRenamedCase() error {
	row, err := w.onlyRow()
	if err != nil {
		return err
	}
	if row["summary"] != "Renamed" || row["id"] != w.kiwi.caseID {
		return fmt.Errorf("the plan's case is %v, want the renamed case %v", row, w.kiwi.caseID)
	}
	return nil
}

func (w *world) callsAroundClearingTheFault() error {
	first := errors.Join(w.kiwiCall("Product.filter", emptyQuery()), w.kiwiCall("Product.filter", emptyQuery()))
	w.kiwi.stub.ClearFault()
	return errors.Join(first, w.kiwiCall("Product.filter", emptyQuery()))
}

func (w *world) firstTwoFail(status int) error {
	got := w.statuses
	if len(got) != 3 || got[0] != status || got[1] != status || got[2] != http.StatusOK {
		return fmt.Errorf("statuses %v; want %d, %d, 200", got, status, status)
	}
	return nil
}

func (w *world) answersAnErrorObject(status, code int) error {
	errObj, err := as[map[string]any](w.lastReply()["error"])
	if err != nil {
		return err
	}
	if w.status != status || errObj["code"] != float64(code) {
		return fmt.Errorf("status %d and error %v; want %d with code %d", w.status, errObj, status, code)
	}
	return nil
}

func (w *world) answersTheText(text string) error {
	row, err := w.onlyRow()
	if err != nil {
		return err
	}
	if row["text"] != text {
		return fmt.Errorf("the text is %v, want %s", row["text"], text)
	}
	return nil
}

// sendsTwoAtOnce holds two requests in the stub at once, and ends both by ending their context.
func (w *world) sendsTwoAtOnce() error {
	client, err := w.caller()
	if err != nil {
		return err
	}
	stub := w.kiwi.stub
	stub.SetFault(kiwistub.Fault{Never: true})
	held := make(chan struct{}, 2)
	stub.SetHoldHook(func() { held <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 2)
	for range 2 {
		go func() {
			_, _, callErr := w.kiwiPost(ctx, client, "Bearer "+kiwiKey, "Product.filter", emptyQuery())
			ended <- callErr
		}()
	}
	for range 2 {
		select {
		case <-held:
		case <-time.After(commandWait):
			return errors.New("the two requests never overlapped")
		}
	}
	cancel()
	for range 2 {
		if callErr := <-ended; !errors.Is(callErr, context.Canceled) {
			return fmt.Errorf("a held request ended with %w, want the end of its context", callErr)
		}
	}
	return nil
}

func (w *world) recordHoldsBoth(peak int) error {
	if n := len(w.kiwi.stub.Requests()); n != 2 {
		return fmt.Errorf("the record holds %d requests, want 2", n)
	}
	if got := w.kiwi.stub.PeakInFlight(); got != peak {
		return fmt.Errorf("the peak in flight is %d, want %d", got, peak)
	}
	return nil
}

func (w *world) answersTheHostDataset() error {
	row, err := w.onlyRow()
	if err != nil {
		return err
	}
	if row["name"] != "Own product" {
		return fmt.Errorf("the product is %v, want the host's own", row["name"])
	}
	return nil
}
