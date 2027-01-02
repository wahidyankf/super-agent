//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// sentBytes records what the engine wrote on each connection it opened.
type sentBytes struct {
	mu    sync.Mutex
	dials int
	conns []*recordedConn
}

// recordedConn keeps a copy of the bytes written on a connection.
type recordedConn struct {
	net.Conn

	owner *sentBytes
	data  bytes.Buffer
}

// Write records the bytes and passes them on.
func (c *recordedConn) Write(p []byte) (int, error) {
	c.owner.mu.Lock()
	c.data.Write(p)
	c.owner.mu.Unlock()
	return c.Conn.Write(p)
}

// dialing returns a dialer that reaches the address in place of the checked one, and records the connection.
func (s *sentBytes) dialing(address string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, checked string) (net.Conn, error) {
		s.mu.Lock()
		s.dials++
		s.mu.Unlock()
		if address == "" {
			address = checked
		}
		var d net.Dialer
		conn, err := d.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		recorded := &recordedConn{Conn: conn, owner: s, data: bytes.Buffer{}}
		s.mu.Lock()
		s.conns = append(s.conns, recorded)
		s.mu.Unlock()
		return recorded, nil
	}
}

// requests returns each connection's bytes that hold a request line of a write.
func (s *sentBytes) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, conn := range s.conns {
		if text := conn.data.String(); strings.Contains(text, "POST /") {
			out = append(out, text)
		}
	}
	return out
}

// registerWriteSteps binds the steps of writes-and-outcomes.feature that run at this level.
func (w *world) registerWriteSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose (a connection that never opens|a TLS handshake that fails|a source name on a private address) happens before the request leaves$`, w.aWriteThatFailsBeforeItLeaves)
	bind.Then(`^the write is refused as a known failure$`, w.theWriteIsAKnownFailure)
	bind.Then(`^no request is sent$`, w.noRequestIsSent)
	bind.Given(`^a validated write whose source answers with a redirect$`, w.aWriteThatIsRedirected)
	bind.Then(`^the write is refused and exactly one request is sent$`, w.theRedirectedWriteSentOneRequest)
}

// aWriteThatFailsBeforeItLeaves prepares the engine over a network that fails in the named way.
func (w *world) aWriteThatFailsBeforeItLeaves(ctx context.Context, failure string) error {
	sent := &sentBytes{}
	answer := netip.MustParseAddr("127.0.0.1")
	var address string
	var opts []engine.Option
	switch failure {
	case "a connection that never opens":
		closed, err := listenLoopback(ctx)
		if err != nil {
			return err
		}
		address, opts = closed.Addr().String(), []engine.Option{engine.AllowPrivateNetwork()}
		if err := closed.Close(); err != nil {
			return err
		}
	case "a TLS handshake that fails":
		plain, err := w.servePlain(ctx)
		if err != nil {
			return err
		}
		address, opts = plain, []engine.Option{engine.AllowPrivateNetwork()}
	default:
		answer, w.wantErr = netip.AddrFrom4([4]byte{10, 0, 0, 5}), engine.ErrNetworkRefused
	}
	w.written = func() []string {
		requests := sent.requests()
		// A source name on a private address is refused before any dial, so a dial is a failure on its own.
		if failure == "a source name on a private address" && sent.dials != 0 {
			requests = append(requests, fmt.Sprintf("the source was dialed %d times", sent.dials))
		}
		return requests
	}
	model, err := loopSpec("20")
	if err != nil {
		return err
	}
	w.eng, err = loopEngine(model, engine.Network{
		Lookup: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{answer}, nil },
		Dial:   sent.dialing(address),
	}, nil, opts...)
	return err
}

// listenLoopback listens on a free loopback port.
func listenLoopback(ctx context.Context) (net.Listener, error) {
	var config net.ListenConfig
	return config.Listen(ctx, "tcp", "127.0.0.1:0")
}

// servePlain starts a server that answers in plain text, so a TLS handshake with it fails, and returns its address.
func (w *world) servePlain(ctx context.Context) (string, error) {
	plain, err := listenLoopback(ctx)
	if err != nil {
		return "", err
	}
	w.undo = append(w.undo, plain.Close)
	go func() {
		for {
			c, acceptErr := plain.Accept()
			if acceptErr != nil {
				return
			}
			_, _ = c.Write([]byte("HTTP/1.1 201 Created\r\nContent-Length: 0\r\n\r\n")) //nolint:errcheck // the handshake fails before the client reads this
			_ = c.Close()                                                               //nolint:errcheck // the connection is dropped on purpose
		}
	}()
	return plain.Addr().String(), nil
}

func (w *world) theWriteIsAKnownFailure() error {
	if w.err == nil || errors.Is(w.err, contract.ErrWriteOutcomeUnknown) {
		return fmt.Errorf("the error is %w, want a known failure", w.err)
	}
	if w.wantErr != nil {
		return w.failedWith(w.wantErr)
	}
	return nil
}

func (w *world) noRequestIsSent() error {
	if w.written == nil {
		return errors.New("the scenario recorded no connection")
	}
	if requests := w.written(); len(requests) != 0 {
		return fmt.Errorf("a request left: %q", requests)
	}
	return nil
}

func (w *world) aWriteThatIsRedirected() error {
	return w.serveAllowed("20", redirecting("https://elsewhere.example.test/v1/docs"))
}

func (w *world) theRedirectedWriteSentOneRequest() error {
	if err := w.failedWith(contract.ErrRedirected); err != nil {
		return err
	}
	return w.received(1)
}
