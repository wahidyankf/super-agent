package unit_test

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
	"io"
	"net" //nolint:depguard // only the net.Listener and net.Conn types and net.Pipe: no socket opens
	"net/http"
	"runtime"
	"strings"
	"sync"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/kiwistub"
)

const (
	kiwiKey      = "EXAMPLE_KEY"
	kiwiEndpoint = "https://kiwi.example.test/json-rpc/"
)

// fakeListener is a listening socket that never accepts a connection. Start serves on it, so the stub opens no socket.
type fakeListener struct {
	closed chan struct{}
	once   sync.Once
}

func newFakeListener() *fakeListener {
	return &fakeListener{closed: make(chan struct{})}
}

// listen is the listen function of WithListener.
func (l *fakeListener) listen(_, _ string) (net.Listener, error) {
	return l, nil
}

func (l *fakeListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *fakeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *fakeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9443}
}

// newKiwiStub returns a stub with the synthetic key and the fixed clock.
func newKiwiStub(opts ...kiwistub.Option) *kiwistub.Stub {
	all := append([]kiwistub.Option{kiwistub.WithClock(fixedClock)}, opts...)
	return kiwistub.New(kiwiKey, all...)
}

// kiwiRequest posts one JSON-RPC call through the in-process transport of stub, under ctx.
func kiwiRequest(ctx context.Context, stub *kiwistub.Stub, endpoint, auth, method string, params any) (int, map[string]any, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	client := &http.Client{Transport: stub.RoundTripper()}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	data, readErr := io.ReadAll(resp.Body)
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return 0, nil, fmt.Errorf("read the reply: %w", err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		envelope = nil // a reply that is not a JSON object has no envelope
	}
	return resp.StatusCode, envelope, nil
}

// kiwiState is the Kiwi stub of one scenario, and what its calls got.
type kiwiState struct {
	command kiwiCommandState

	stub    *kiwistub.Stub
	key     string
	host    string
	table   string
	client  *http.Client
	replies []map[string]any
	caseID  any

	// url and authority are what a caller read of the stub.
	url       string
	authority []byte
}

// newKiwi gives the scenario a Kiwi stub with the synthetic key and the options.
func (w *world) newKiwi(opts ...kiwistub.Option) {
	w.kiwi.stub = newKiwiStub(opts...)
	w.kiwi.host = "kiwi.example.test"
}

// aStartableKiwi gives the scenario a stub with the key that starts on a fake listener, so it opens no socket.
func (w *world) aStartableKiwi(key string) {
	w.kiwi.host = "kiwi.example.test"
	w.kiwi.stub = kiwistub.New(key,
		kiwistub.WithClock(fixedClock),
		kiwistub.WithListener(newFakeListener().listen),
		kiwistub.WithRandom(&fixedRandom{}),
	)
}

// startKiwi starts the stub, and closes it after the scenario.
func (w *world) startKiwi() error {
	if err := w.kiwi.stub.Start(); err != nil {
		return fmt.Errorf("start the stub: %w", err)
	}
	stub := w.kiwi.stub
	w.undo = append(w.undo, func() error {
		stub.Close()
		return nil
	})
	return nil
}

// kiwiCallAs posts one call with the Authorization header auth, and keeps the reply.
func (w *world) kiwiCallAs(auth, method string, params any) error {
	endpoint := "https://" + w.kiwi.host + "/json-rpc/"
	status, envelope, err := kiwiRequest(context.Background(), w.kiwi.stub, endpoint, auth, method, params)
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

// registerKiwiSteps binds the steps of the Kiwi TCMS stub.
func (w *world) registerKiwiSteps(bind *bddsuite.Binder) {
	w.registerKiwiGivens(bind)
	w.registerKiwiDataGivens(bind)
	w.registerKiwiWhens(bind)
	w.registerKiwiThens(bind)
}

func (w *world) registerKiwiGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Kiwi stub with the key "([^"]*)"$`, w.aStartableKiwi)
	bind.Given(`^the Kiwi stub that was never started$`, func() { w.newKiwi() })
	bind.Given(`^the Kiwi stub$`, func() { w.newKiwi() })
	bind.Given(`^the Kiwi stub with its dataset$`, func() { w.newKiwi() })
	bind.Given(`^the Kiwi stub that accepts any non-empty Bearer key$`, func() { w.newKiwi(kiwistub.WithAnyBearer()) })
	bind.Given(`^the Kiwi stub that is started$`, func() error {
		w.aStartableKiwi(kiwiKey)
		return w.startKiwi()
	})
}

func (w *world) registerKiwiDataGivens(bind *bddsuite.Binder) {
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

func (w *world) registerKiwiWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller starts the stub$`, w.startKiwi)
	bind.When(`^the caller reads its URL and its certificate$`, func() {
		w.kiwi.url, w.kiwi.authority = w.kiwi.stub.URL(), w.kiwi.stub.CAPEM()
	})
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
	w.registerKiwiMoreWhens(bind)
}

func (w *world) registerKiwiMoreWhens(bind *bddsuite.Binder) {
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
	bind.When(`^the caller makes a client from the stub$`, w.makesAClient)
	bind.When(`^the caller makes a round trip through the in-process transport$`, func() error {
		return w.kiwiCall("Product.filter", emptyQuery())
	})
}

func (w *world) registerKiwiThens(bind *bddsuite.Binder) {
	bind.Then(`^the stub listens on a loopback address over TLS and its certificate covers the catalog hosts$`, w.listensAndCovers)
	bind.Then(`^the URL is empty and the certificate is nil$`, w.hasNoURLAndNoCertificate)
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
	bind.Then(`^the client connects to the stub and an other TLS server is refused$`, w.clientTrustsTheStubOnly)
	bind.Then(`^the stub answers the request in process$`, w.answersTheFilter)
}

// listensAndCovers checks the loopback TLS address of the started stub and the names of its certificate.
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

func (w *world) hasNoURLAndNoCertificate() error {
	if w.kiwi.url != "" {
		return fmt.Errorf("the URL of an unstarted stub is %q", w.kiwi.url)
	}
	if w.kiwi.authority != nil {
		return errors.New("an unstarted stub holds a certificate")
	}
	return nil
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
	stub := w.kiwi.stub
	stub.SetFault(kiwistub.Fault{Never: true})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Go(func() {
			//nolint:errcheck // both requests end when the context is cancelled, so their outcome is not the subject
			_, _, _ = kiwiRequest(ctx, stub, kiwiEndpoint, "Bearer "+kiwiKey, "Product.filter", emptyQuery())
		})
	}
	// Both requests are held in the stub until the context ends, so their overlap is seen without any wait on the clock.
	for i := 0; stub.PeakInFlight() < 2; i++ {
		if i > 1<<20 {
			return errors.New("the two requests never overlapped")
		}
		runtime.Gosched()
	}
	cancel()
	waitGroup.Wait()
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

func (w *world) makesAClient() error {
	client, err := w.kiwi.stub.Client()
	if err != nil {
		return fmt.Errorf("make the client: %w", err)
	}
	w.kiwi.client = client
	return nil
}

// clientTrustsTheStubOnly checks the trust of the client. A unit test opens no socket, so it compares the certificate
// pool of the client with the certificate of the stub.
func (w *world) clientTrustsTheStubOnly() error {
	transport, ok := w.kiwi.client.Transport.(*http.Transport)
	if !ok || transport.TLSClientConfig == nil {
		return errors.New("the client has no TLS transport")
	}
	want := x509.NewCertPool()
	if !want.AppendCertsFromPEM(w.kiwi.stub.CAPEM()) {
		return errors.New("the CA file holds no certificate")
	}
	if !transport.TLSClientConfig.RootCAs.Equal(want) {
		return errors.New("the client trusts a certificate other than the stub's")
	}
	return nil
}
