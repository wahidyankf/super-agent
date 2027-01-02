package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net" //nolint:depguard // net.Conn is the type the Network port dials; the test opens no socket
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// wireNetOps is a read and a write of one document, on the example host.
const wireNetOps = `  - id: example-wiki.docs.get
    summary: Read one document.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
        expect:
          title: First document
  - id: example-wiki.docs.create
    summary: Create one document.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Name
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First document
        response:
          status: 201
          body:
            id: doc-1
        expect:
          id: doc-1
`

// The operations of wireNetOps, and the public address that the resolver double answers with.
const (
	wireNetGet    = "example-wiki.docs.get"
	wireNetCreate = "example-wiki.docs.create"
	wirePublic    = "93.184.216.34"
	wireHost      = "docs.example.test"
)

// wireNetwork is a resolver and a dialer double. It records each lookup and each dial, and it opens no socket.
type wireNetwork struct {
	mu        sync.Mutex
	answers   map[string][]netip.Addr
	lookupErr error
	dialErr   error
	lookups   []string
	dials     []string
	// open, when set, hands out the connection of a dial; sent counts the bytes that left on such a connection.
	open func() (net.Conn, error)
	sent int
}

func (n *wireNetwork) network() engine.Network {
	return engine.Network{Lookup: n.lookup, Dial: n.dial}
}

func (n *wireNetwork) lookup(_ context.Context, host string) ([]netip.Addr, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.lookups = append(n.lookups, host)
	if n.lookupErr != nil {
		return nil, n.lookupErr
	}
	return n.answers[host], nil
}

func (n *wireNetwork) dial(_ context.Context, _, address string) (net.Conn, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.dials = append(n.dials, address)
	if n.open == nil {
		return nil, n.dialErr
	}
	conn, err := n.open()
	if err != nil {
		return nil, err
	}
	return &countedConn{Conn: conn, network: n}, nil
}

// countedConn counts the bytes that a connection of the network double carried away.
type countedConn struct {
	net.Conn

	network *wireNetwork
}

func (c *countedConn) Write(p []byte) (int, error) {
	count, err := c.Conn.Write(p)
	c.network.mu.Lock()
	c.network.sent += count
	c.network.mu.Unlock()
	if err != nil {
		return count, fmt.Errorf("write to the connection: %w", err)
	}
	return count, nil
}

func (n *wireNetwork) bytesSent() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sent
}

func (n *wireNetwork) lookupCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.lookups)
}

func (n *wireNetwork) dialed() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.dials)
}

func ipv4Text(a, b, c, d byte) string { //nolint:unparam // the four octets read as the address they build
	return netip.AddrFrom4([4]byte{a, b, c, d}).String()
}

// wireAnswers answers a lookup of the documentation host with the addresses.
func wireAnswers(addrs ...string) map[string][]netip.Addr {
	out := make([]netip.Addr, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, netip.MustParseAddr(a))
	}
	return map[string][]netip.Addr{wireHost: out}
}

func wireNetDocArgs() map[string]any {
	return map[string]any{"id": "doc-1"}
}

// guardDial is one request or dial through the guarded transport.
type guardDial struct {
	name    string
	network *wireNetwork
	err     error
}

// netCall keeps a call of the operation over an engine that dials through the network double.
func (w *world) netCall(network *wireNetwork, operation contract.OperationID, args map[string]any, opts ...engine.Option) error {
	model, err := rebindSpec(wireNetOps)
	if err != nil {
		return err
	}
	source, err := rebindSource()
	if err != nil {
		return err
	}
	eng, err := engine.New(model, source, engine.Ports{
		Credentials: &rebindCredentials{},
		Identities:  rebindIdentities{},
		Clock:       &rebindClock{},
		Network:     network.network(),
	}, opts...)
	if err != nil {
		return fmt.Errorf("build the engine: %w", err)
	}
	name := fmt.Sprintf("%s #%d", operation, len(w.calls)+1)
	w.calls = append(w.calls, &call{name: name, eng: eng, op: operation, args: args, network: network})
	return nil
}

// netRead is netCall for a read of the document, over a resolver that answers with the addresses.
func (w *world) netRead(dialErr error, addrs ...string) error {
	return w.netCall(&wireNetwork{answers: wireAnswers(addrs...), dialErr: dialErr}, wireNetGet, wireNetDocArgs())
}

// neverDialed checks that the dialer of every call was never run.
func (w *world) neverDialed() error {
	return w.each(func(c *call) error {
		if got := c.network.dialed(); len(got) != 0 {
			return fmt.Errorf("a dial was made to %v, want none", got)
		}
		return nil
	})
}

// dialedExactly checks that the dialer of the network was run once, for the address.
func dialedExactly(network *wireNetwork, address string) error {
	if got := network.dialed(); !slices.Equal(got, []string{address}) {
		return fmt.Errorf("dialed %v, want the checked address %s", got, address)
	}
	return nil
}

// registerNetworkGuardSteps binds the steps of network-guard.feature.
func (w *world) registerNetworkGuardSteps(bind *bddsuite.Binder) {
	w.registerGuardReadSteps(bind)
	w.registerGuardDialSteps(bind)
}

func (w *world) registerGuardReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose host resolves to a private address$`, w.aHostWithAPrivateAddress)
	bind.Then(`^the call fails before any dial$`, w.refusedBeforeAnyDial)
	bind.Then(`^the key is never sent to the host$`, w.neverDialed)
	bind.Given(`^a validated read whose host resolves to a public address and a private address$`, w.aHostWithBothAddresses)
	bind.Then(`^the host is refused and no dial is made$`, w.refusedBeforeAnyDial)
	bind.Given(`^a validated read whose host resolves to one public address$`, w.aHostWithAPublicAddress)
	bind.Then(`^the dial goes to that address on the port of the request and not to the host name$`, w.theDialGoesToTheAddress)
	bind.Given(`^a validated read with the catalog setting allowing private networks$`, w.anAllowedLoopbackRead)
	bind.When(`^the caller runs the read against a loopback address, then an unspecified address, then a multicast address$`, w.readsThreeAddresses)
	bind.Then(`^the loopback address is dialed$`, w.theLoopbackAddressIsDialed)
	bind.Then(`^the unspecified and multicast addresses are refused$`, w.theOtherAddressesAreRefused)
	bind.Given(`^a validated read whose host resolves to an address of the class (RFC 1918 24-bit block|RFC 1918 16-bit block|loopback|link-local|shared address space|unique-local IPv6)$`, w.aHostOfTheClass)
	bind.When(`^the caller runs the read with the catalog setting off$`, w.runsTheRead)
	bind.Then(`^the call is refused and no dial is made$`, w.refusedBeforeAnyDial)
	bind.Given(`^a validated read whose checked public address fails to dial$`, w.aDialThatFails)
	bind.Then(`^the call returns the dial error$`, w.theDialErrorIsReturned)
	bind.Then(`^the error is not reported as a refusal$`, w.theErrorIsNotARefusal)
	bind.Given(`^a validated read whose host (fails the lookup|returns an empty answer)$`, w.aHostWithoutAnAddress)
	bind.Then(`^the call fails as unreachable$`, w.failsAsUnreachable)
	bind.Given(`^a validated write whose source name resolves to a private address$`, w.aWriteToAPrivateAddress)
	bind.Then(`^the dialer is not run and the write outcome is known$`, w.theWriteIsRefusedWithAKnownOutcome)
	bind.Given(`^a validated read whose dial reports the deadline at once$`, w.aDialThatReportsTheDeadline)
	bind.Then(`^the read fails as timed out with the timeout exit status$`, w.failsAsTimedOutWithItsStatus)
	bind.Given(`^a validated read whose connection drops while the reply body is read$`, w.aBodyThatDrops)
	bind.Then(`^the read fails as unreachable$`, w.failsAsUnreachable)
}

func (w *world) registerGuardDialSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose host is an IP address$`, w.aHostThatIsAnAddress)
	bind.Given(`^a validated read whose host is localhost or a subdomain of localhost$`, w.aHostThatIsLocal)
	bind.When(`^the caller runs the read with the catalog setting off and then on$`, w.requestsWithTheSettingOffAndOn)
	bind.Then(`^both runs are refused before any lookup and before any dial$`, w.refusedBeforeLookupAndDial)
	bind.Then(`^both runs are refused and no connection is made$`, w.refusedWithoutAConnection)
	bind.Given(`^a dial target that holds an address without a port$`, w.aTargetWithoutAPort)
	bind.When(`^the caller dials it$`, w.dialsTheTarget)
	bind.Then(`^the dial is refused and the resolver is not asked$`, w.refusedBeforeTheResolver)
	bind.Given(`^a validated read and the transport that the engine builds$`, w.theTransportTarget)
	bind.When(`^the caller dials through the transport to a private address$`, w.dialsAPrivateAddress)
	bind.Then(`^the dial is refused by the guard$`, w.refusedByTheGuard)
	bind.Given(`^a dial to a checked loopback address$`, w.aCheckedLoopbackTarget)
	bind.When(`^the caller dials without the catalog setting and then with it$`, w.dialsWithoutAndWithTheSetting)
	bind.Then(`^the first dial is refused and never made$`, w.theFirstDialIsNeverMade)
	bind.Then(`^the second dial is made to the checked address$`, w.theSecondDialReachesTheAddress)
}

func (w *world) aHostWithAPrivateAddress() error {
	return w.netRead(nil, ipv4Text(10, 0, 0, 1))
}

// refusedBeforeAnyDial checks that every call was refused by the guard and dialed nothing.
func (w *world) refusedBeforeAnyDial() error {
	if err := w.failsWith(engine.ErrNetworkRefused); err != nil {
		return err
	}
	return w.neverDialed()
}

func (w *world) aHostWithBothAddresses() error {
	return w.netRead(nil, wirePublic, ipv4Text(10, 0, 0, 1))
}

func (w *world) aHostWithAPublicAddress() error {
	return w.netRead(errors.New("the fixture refuses the dial"), wirePublic)
}

func (w *world) theDialGoesToTheAddress() error {
	return w.each(func(c *call) error {
		if c.err == nil {
			return errors.New("the read succeeded without a connection")
		}
		return dialedExactly(c.network, wirePublic+":443")
	})
}

func (w *world) anAllowedLoopbackRead() error {
	network := &wireNetwork{answers: wireAnswers("127.0.0.1"), dialErr: errors.New("the fixture refuses the dial")}
	return w.netCall(network, wireNetGet, wireNetDocArgs(), engine.AllowPrivateNetwork())
}

// readsThreeAddresses adds the engines whose resolver answers with the other addresses, and runs every read.
func (w *world) readsThreeAddresses(ctx context.Context) error {
	for _, addr := range []string{"0.0.0.0", "224.0.0.1"} {
		network := &wireNetwork{answers: wireAnswers(addr)}
		if err := w.netCall(network, wireNetGet, wireNetDocArgs(), engine.AllowPrivateNetwork()); err != nil {
			return fmt.Errorf("%s: %w", addr, err)
		}
	}
	return w.runsTheRead(ctx)
}

func (w *world) theLoopbackAddressIsDialed() error {
	if len(w.calls) != 3 {
		return fmt.Errorf("%d reads ran, want 3", len(w.calls))
	}
	if w.calls[0].err == nil {
		return errors.New("the read succeeded although the fixture refuses the dial")
	}
	return dialedExactly(w.calls[0].network, "127.0.0.1:443")
}

func (w *world) theOtherAddressesAreRefused() error {
	if len(w.calls) != 3 {
		return fmt.Errorf("%d reads ran, want 3", len(w.calls))
	}
	for _, c := range w.calls[1:] {
		if err := failed(c, engine.ErrNetworkRefused); err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		if got := c.network.dialed(); len(got) != 0 {
			return fmt.Errorf("%s dialed %v", c.name, got)
		}
	}
	return nil
}

func (w *world) aHostOfTheClass(class string) error {
	return w.netRead(nil, map[string]string{
		"RFC 1918 24-bit block": ipv4Text(10, 0, 0, 1),
		"RFC 1918 16-bit block": ipv4Text(192, 168, 1, 1),
		"loopback":              "127.0.0.1",
		"link-local":            "169.254.10.10",
		"shared address space":  ipv4Text(100, 64, 1, 1),
		"unique-local IPv6":     "fd00::1",
	}[class])
}

func (w *world) aDialThatFails() error {
	return w.netRead(errors.New("the fixture dial failed"), wirePublic)
}

func (w *world) theDialErrorIsReturned() error {
	return w.each(func(c *call) error { return names(c.err, "the fixture dial failed") })
}

func (w *world) theErrorIsNotARefusal() error {
	return w.each(func(c *call) error {
		if errors.Is(c.err, engine.ErrNetworkRefused) {
			return errors.New("a dial error was reported as a refusal")
		}
		return nil
	})
}

func (w *world) aHostWithoutAnAddress(problem string) error {
	network := &wireNetwork{}
	if problem == "fails the lookup" {
		network.lookupErr = errors.New("the fixture lookup failed")
	}
	return w.netCall(network, wireNetGet, wireNetDocArgs())
}

func (w *world) aWriteToAPrivateAddress() error {
	network := &wireNetwork{answers: wireAnswers(ipv4Text(10, 0, 0, 1))}
	return w.netCall(network, wireNetCreate, map[string]any{"title": "First document"})
}

func (w *world) theWriteIsRefusedWithAKnownOutcome() error {
	if err := w.refusedBeforeAnyDial(); err != nil {
		return err
	}
	return w.each(func(c *call) error {
		if errors.Is(c.err, contract.ErrWriteOutcomeUnknown) {
			return errors.New("a refusal before the dialer was reported as an unknown outcome")
		}
		return nil
	})
}

func (w *world) aDialThatReportsTheDeadline() error {
	return w.netRead(context.DeadlineExceeded, wirePublic)
}

func (w *world) failsAsTimedOutWithItsStatus() error {
	return w.each(func(c *call) error {
		if got := engine.ExitStatus(c.err); got != engine.ExitTimedOut {
			return fmt.Errorf("exit status = %d, want %d", got, engine.ExitTimedOut)
		}
		return failed(c, contract.ErrTimedOut)
	})
}

func (w *world) aBodyThatDrops() error {
	_, err := w.prepare(wireNetOps, wireNetGet, wireNetDocArgs(), rebindReply{
		status:  http.StatusOK,
		header:  http.Header{"Content-Type": {"application/json"}},
		body:    `{"title":"Fir`,
		bodyErr: errors.New("the connection dropped while the key " + rebindKey + " was in flight"),
	})
	return err
}

// request sends one GET to the URL through the guarded transport over the network double.
func (w *world) request(ctx context.Context, name, url string, network *wireNetwork, allow bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, tripErr := engine.GuardedTransport(network.network(), allow, nil).RoundTrip(req)
	if resp != nil {
		closeErr := resp.Body.Close()
		return fmt.Errorf("the guard answered %s with a reply (closing its body: %w)", url, closeErr)
	}
	w.dials = append(w.dials, &guardDial{name: name, network: network, err: tripErr})
	return nil
}

// dial dials the address through the guarded transport over the network double.
func (w *world) dial(ctx context.Context, name, address string, network *wireNetwork, allow bool) error {
	conn, err := engine.GuardedTransport(network.network(), allow, nil).DialContext(ctx, "tcp", address)
	if err == nil && conn != nil {
		if closeErr := conn.Close(); closeErr != nil {
			return closeErr
		}
	}
	w.dials = append(w.dials, &guardDial{name: name, network: network, err: err})
	return nil
}

func (w *world) aHostThatIsAnAddress() {
	w.targets = []string{ipv4Text(10, 0, 0, 1)}
}

func (w *world) aHostThatIsLocal() {
	w.targets = []string{"localhost", "api.localhost"}
}

func (w *world) requestsWithTheSettingOffAndOn(ctx context.Context) error {
	for _, host := range w.targets {
		for _, allow := range []bool{false, true} {
			// A local name resolves to the loopback address; the address literal is answered by the documentation host.
			network := &wireNetwork{answers: map[string][]netip.Addr{host: {netip.MustParseAddr("127.0.0.1")}}}
			if !strings.HasSuffix(host, "localhost") {
				network.answers = wireAnswers(host)
			}
			name := fmt.Sprintf("%s allow=%v", host, allow)
			if err := w.request(ctx, name, "https://"+host+"/v1/docs/doc-1", network, allow); err != nil {
				return err
			}
		}
	}
	return nil
}

// everyDial runs check on every dial, and fails when the scenario made fewer than want.
func (w *world) everyDial(want int, check func(*guardDial) error) error {
	if want == 0 || len(w.dials) != want {
		return fmt.Errorf("%d dials were tried, want %d", len(w.dials), want)
	}
	for _, d := range w.dials {
		if err := check(d); err != nil {
			return fmt.Errorf("%s: %w", d.name, err)
		}
	}
	return nil
}

// refused checks that the dial was refused by the guard and never reached the dialer.
func refused(d *guardDial) error {
	if !errors.Is(d.err, engine.ErrNetworkRefused) {
		return fmt.Errorf("err = %w, want the network refusal", d.err)
	}
	if got := d.network.dialed(); len(got) != 0 {
		return fmt.Errorf("a connection was made to %v", got)
	}
	return nil
}

// refusedUnasked is refused, and also checks that the resolver was never asked.
func refusedUnasked(d *guardDial) error {
	if n := d.network.lookupCount(); n != 0 {
		return fmt.Errorf("the resolver was asked %d times", n)
	}
	return refused(d)
}

func (w *world) refusedBeforeLookupAndDial() error {
	return w.everyDial(2*len(w.targets), refusedUnasked)
}

func (w *world) refusedWithoutAConnection() error {
	return w.everyDial(2*len(w.targets), refused)
}

func (w *world) aTargetWithoutAPort() {
	w.targets = []string{wireHost}
}

func (w *world) dialsTheTarget(ctx context.Context) error {
	for _, target := range w.targets {
		if err := w.dial(ctx, target, target, &wireNetwork{answers: wireAnswers(wirePublic)}, false); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) refusedBeforeTheResolver() error {
	return w.everyDial(1, refusedUnasked)
}

func (w *world) theTransportTarget() {
	w.targets = []string{wireHost + ":443"}
}

func (w *world) dialsAPrivateAddress(ctx context.Context) error {
	for _, target := range w.targets {
		network := &wireNetwork{answers: wireAnswers(ipv4Text(10, 0, 0, 1))}
		if err := w.dial(ctx, target, target, network, false); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) refusedByTheGuard() error {
	return w.everyDial(1, refused)
}

func (w *world) aCheckedLoopbackTarget() {
	w.targets = []string{wireHost + ":443"}
}

func (w *world) dialsWithoutAndWithTheSetting(ctx context.Context) error {
	for _, target := range w.targets {
		for _, allow := range []bool{false, true} {
			network := &wireNetwork{answers: wireAnswers("127.0.0.1")}
			if allow {
				network.dialErr = errors.New("the fixture refuses the dial")
			}
			if err := w.dial(ctx, fmt.Sprintf("allow=%v", allow), target, network, allow); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *world) theFirstDialIsNeverMade() error {
	if len(w.dials) != 2 {
		return fmt.Errorf("%d dials were tried, want 2", len(w.dials))
	}
	return refused(w.dials[0])
}

func (w *world) theSecondDialReachesTheAddress() error {
	if len(w.dials) != 2 {
		return fmt.Errorf("%d dials were tried, want 2", len(w.dials))
	}
	if w.dials[1].err == nil {
		return errors.New("the dial succeeded although the fixture refuses it")
	}
	return dialedExactly(w.dials[1].network, "127.0.0.1:443")
}
