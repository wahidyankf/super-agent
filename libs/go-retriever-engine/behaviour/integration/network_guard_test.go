//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// countingNetwork counts the lookups and records the dials of a network.
type countingNetwork struct {
	mu      sync.Mutex
	lookups int
	dials   []string
	base    engine.Network
}

// network returns the counting view of the base network.
func (c *countingNetwork) network() engine.Network {
	return engine.Network{
		Lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			c.mu.Lock()
			c.lookups++
			c.mu.Unlock()
			return c.base.Lookup(ctx, host)
		},
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			c.mu.Lock()
			c.dials = append(c.dials, address)
			c.mu.Unlock()
			return c.base.Dial(ctx, network, address)
		},
	}
}

// counts returns the lookups and the dialed addresses.
func (c *countingNetwork) counts() (int, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lookups, slices.Clone(c.dials)
}

// dialAttempt is the outcome of one request or dial through the guarded transport.
type dialAttempt struct {
	name    string
	err     error
	lookups int
	dials   []string
	// served is how many requests the server had received when the attempt ended.
	served int
}

// registerNetworkGuardSteps binds the steps of network-guard.feature.
func (w *world) registerNetworkGuardSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose host is an IP address$`, w.aHostThatIsAnAddress)
	bind.Given(`^a validated read whose host is localhost or a subdomain of localhost$`, w.aHostThatIsLocal)
	bind.When(`^the caller runs the read with the catalog setting off and then on$`, w.runsWithTheSettingOffAndOn)
	bind.Then(`^both runs are refused before any lookup and before any dial$`, w.refusedBeforeLookupAndDial)
	bind.Then(`^both runs are refused and no connection is made$`, w.refusedWithoutAConnection)
	bind.Given(`^a validated read with the catalog setting allowing private networks$`, w.anAllowedReadOfALocalServer)
	bind.When(`^the caller runs the read against a loopback address, then an unspecified address, then a multicast address$`, w.runsAgainstThreeAddresses)
	bind.Then(`^the loopback address is dialed$`, w.theLoopbackAddressIsDialed)
	bind.Then(`^the unspecified and multicast addresses are refused$`, w.theOtherAddressesAreRefused)
	bind.Given(`^a dial target that holds an address without a port$`, w.aTargetWithoutAPort)
	bind.When(`^the caller dials it$`, w.dialsTheTarget)
	bind.Then(`^the dial is refused and the resolver is not asked$`, w.theDialIsRefusedBeforeTheResolver)
	bind.Given(`^a validated read whose connection drops while the reply body is read$`, w.aReadWhoseConnectionDrops)
	bind.Then(`^the read fails as unreachable$`, w.theReadIsUnreachable)
	bind.Then(`^the error text holds no key$`, w.theErrorHoldsNoKey)
	bind.Given(`^a dial to a checked loopback address$`, w.aCheckedLoopbackAddress)
	bind.When(`^the caller dials without the catalog setting and then with it$`, w.dialsWithoutAndWithTheSetting)
	bind.Then(`^the first dial is refused and never made$`, w.theFirstDialIsNeverMade)
	bind.Then(`^the second dial is made to the checked address$`, w.theSecondDialReachesTheAddress)
}

// get sends one GET through a guarded transport over the loopback network, and returns what the attempt did.
func (w *world) get(ctx context.Context, name, url string, allow bool) (dialAttempt, error) {
	counter := &countingNetwork{base: w.server.network("127.0.0.1")}
	client := &http.Client{Transport: engine.GuardedTransport(counter.network(), allow, w.server.roots)}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return dialAttempt{}, fmt.Errorf("build the request: %w", err)
	}
	resp, getErr := client.Do(req)
	if getErr == nil {
		if closeErr := resp.Body.Close(); closeErr != nil {
			return dialAttempt{}, fmt.Errorf("close the reply body: %w", closeErr)
		}
	}
	lookups, dials := counter.counts()
	return dialAttempt{name: name, err: getErr, lookups: lookups, dials: dials, served: w.server.count()}, nil
}

func (w *world) aHostThatIsAnAddress() error {
	if err := w.serve(replying(http.StatusOK, docReply)); err != nil {
		return err
	}
	w.targets = []string{w.server.port}
	return nil
}

func (w *world) aHostThatIsLocal() error {
	if err := w.serve(replying(http.StatusOK, docReply)); err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(w.server.port)
	if err != nil {
		return err
	}
	w.targets = []string{net.JoinHostPort("localhost", port), net.JoinHostPort("api.localhost", port)}
	return nil
}

func (w *world) runsWithTheSettingOffAndOn(ctx context.Context) error {
	for _, allow := range []bool{false, true} {
		for _, target := range w.targets {
			name := fmt.Sprintf("%s allow=%v", target, allow)
			attempt, err := w.get(ctx, name, "https://"+target+"/v1/docs/doc-1", allow)
			if err != nil {
				return err
			}
			w.dials = append(w.dials, attempt)
		}
	}
	return nil
}

// eachRefused checks that every prepared target was refused with the setting off and on, made no dial, and reached no
// server.
func (w *world) eachRefused() error {
	if len(w.targets) == 0 || len(w.dials) != 2*len(w.targets) {
		return fmt.Errorf("%d attempts over %d targets, want both runs of each", len(w.dials), len(w.targets))
	}
	for _, attempt := range w.dials {
		if !errors.Is(attempt.err, engine.ErrNetworkRefused) {
			return fmt.Errorf("%s: err = %w, want the network refusal", attempt.name, attempt.err)
		}
		if len(attempt.dials) != 0 || attempt.served != 0 {
			return fmt.Errorf("%s: dialed %v and the server received %d requests, want none", attempt.name, attempt.dials, attempt.served)
		}
	}
	return nil
}

func (w *world) refusedBeforeLookupAndDial() error {
	if err := w.eachRefused(); err != nil {
		return err
	}
	for _, attempt := range w.dials {
		if attempt.lookups != 0 {
			return fmt.Errorf("%s: the IP host reached the resolver %d times", attempt.name, attempt.lookups)
		}
	}
	return nil
}

func (w *world) refusedWithoutAConnection() error {
	return w.eachRefused()
}

// runsAgainstThreeAddresses reads through the loopback engine of the Given, and then through one engine for each address
// that the resolver answers with.
func (w *world) runsAgainstThreeAddresses(ctx context.Context) error {
	if err := w.runsTheRead(ctx); err != nil {
		return err
	}
	model, err := loopSpec("20")
	if err != nil {
		return err
	}
	for _, answer := range []string{"0.0.0.0", "224.0.0.1"} {
		eng, err := loopEngine(model, w.server.network(answer), w.server.roots, engine.AllowPrivateNetwork())
		if err != nil {
			return fmt.Errorf("%s: %w", answer, err)
		}
		_, readErr := eng.Read(ctx, loopRead, loopDocArgs())
		w.dials = append(w.dials, dialAttempt{name: answer, err: readErr, lookups: 0, dials: nil, served: w.server.count()})
	}
	return nil
}

func (w *world) theLoopbackAddressIsDialed() error {
	if w.err != nil {
		return fmt.Errorf("the loopback read fails: %w", w.err)
	}
	return w.received(1)
}

func (w *world) theOtherAddressesAreRefused() error {
	if len(w.dials) != 2 {
		return fmt.Errorf("%d refused addresses were tried, want 2", len(w.dials))
	}
	for _, attempt := range w.dials {
		if !errors.Is(attempt.err, engine.ErrNetworkRefused) {
			return fmt.Errorf("%s: err = %w, want the network refusal even with the setting", attempt.name, attempt.err)
		}
	}
	return w.received(1)
}

func (w *world) aTargetWithoutAPort() error {
	w.address = loopHost
	return w.serve(replying(http.StatusOK, docReply))
}

func (w *world) dialsTheTarget(ctx context.Context) error {
	counter := &countingNetwork{base: w.server.network("127.0.0.1")}
	transport := engine.GuardedTransport(counter.network(), false, w.server.roots)
	conn, err := transport.DialContext(ctx, "tcp", w.address)
	if err == nil {
		if closeErr := conn.Close(); closeErr != nil {
			return closeErr
		}
	}
	lookups, dials := counter.counts()
	w.dials = append(w.dials, dialAttempt{name: w.address, err: err, lookups: lookups, dials: dials, served: w.server.count()})
	return nil
}

func (w *world) theDialIsRefusedBeforeTheResolver() error {
	if len(w.dials) != 1 {
		return fmt.Errorf("%d dials were tried, want 1", len(w.dials))
	}
	if got := w.dials[0]; !errors.Is(got.err, engine.ErrNetworkRefused) {
		return fmt.Errorf("err = %w, want the network refusal", got.err)
	}
	if got := w.dials[0].lookups; got != 0 {
		return fmt.Errorf("the resolver was asked %d times for an address without a port", got)
	}
	return nil
}

// dropBody answers with a reply that is cut short, and closes the connection.
func dropBody(writer http.ResponseWriter, _ *http.Request) {
	hj, ok := writer.(http.Hijacker)
	if !ok {
		http.Error(writer, "the response cannot be hijacked", http.StatusInternalServerError)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		http.Error(writer, "the response cannot be hijacked", http.StatusInternalServerError)
		return
	}
	defer conn.Close()                                                                                                            //nolint:errcheck // the connection is dropped on purpose
	_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n" + `{"title":"Fir`) //nolint:errcheck // the reply is cut short on purpose
	_ = buf.Flush()                                                                                                               //nolint:errcheck // the reply is cut short on purpose
}

func (w *world) aReadWhoseConnectionDrops() error {
	return w.serveAllowed("20", dropBody)
}

func (w *world) theReadIsUnreachable() error {
	return w.failedWith(contract.ErrUnreachable)
}

func (w *world) theErrorHoldsNoKey() error {
	if w.err == nil {
		return errors.New("the read returned no error text to check")
	}
	if strings.Contains(w.err.Error(), loopKey) {
		return fmt.Errorf("the error text holds the key: %q", w.err.Error())
	}
	return nil
}

func (w *world) aCheckedLoopbackAddress() error {
	w.address = "127.0.0.1:443"
	return w.serve(replying(http.StatusOK, docReply))
}

func (w *world) dialsWithoutAndWithTheSetting(ctx context.Context) error {
	for _, allow := range []bool{false, true} {
		name := fmt.Sprintf("allow=%v", allow)
		attempt, err := w.get(ctx, name, "https://"+loopHost+"/v1/docs/doc-1", allow)
		if err != nil {
			return err
		}
		w.dials = append(w.dials, attempt)
	}
	return nil
}

func (w *world) theFirstDialIsNeverMade() error {
	if len(w.dials) != 2 {
		return fmt.Errorf("%d dials were tried, want 2", len(w.dials))
	}
	first := w.dials[0]
	if !errors.Is(first.err, engine.ErrNetworkRefused) {
		return fmt.Errorf("without the setting: err = %w, want the network refusal", first.err)
	}
	if len(first.dials) != 0 {
		return fmt.Errorf("a loopback address was dialed without the setting: %v", first.dials)
	}
	if first.served != 0 {
		return fmt.Errorf("the server received %d requests without the setting, want none", first.served)
	}
	return nil
}

func (w *world) theSecondDialReachesTheAddress() error {
	if len(w.dials) != 2 {
		return fmt.Errorf("%d dials were tried, want 2", len(w.dials))
	}
	second := w.dials[1]
	if second.err != nil {
		return fmt.Errorf("with the setting: %w", second.err)
	}
	if !slices.Equal(second.dials, []string{w.address}) {
		return fmt.Errorf("with the setting dialed %v, want the checked address %s", second.dials, w.address)
	}
	return w.received(1)
}
