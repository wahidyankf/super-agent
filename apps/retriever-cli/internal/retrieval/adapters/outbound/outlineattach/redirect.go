package outlineattach

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// The URL schemes of the attachment flows.
const (
	schemeHTTPS = "https"
	schemeHTTP  = "http"
)

// RedirectSeam is the test-only seam of the download redirect. Only Go test code sets it, and no environment variable or
// config value reaches it, so the composition root leaves it nil. Transport carries the redirected request in place of the
// guarded dialer, so a test owns the network and counts the storage requests. AllowHTTP accepts a plain HTTP address for the
// storage host. AllowAddr replaces the dial-time address check, so a stub on a loopback address can serve the storage host.
type RedirectSeam struct {
	Transport http.RoundTripper
	AllowHTTP bool
	AllowAddr func(netip.Addr) bool
}

// hostKey returns a host name in the form that the guard compares: lower case, with every trailing dot removed.
func hostKey(host string) string {
	return strings.TrimRight(strings.ToLower(host), ".")
}

// portOf returns the port of a URL, with the default port of its scheme filled in.
func portOf(target *url.URL) string {
	if port := target.Port(); port != "" {
		return port
	}
	if target.Scheme == schemeHTTP {
		return "80"
	}
	return "443"
}

// originOf returns the scheme, host, and port of a URL in the form the guard compares. Only an address with the source's own
// origin receives the API key.
func originOf(target *url.URL) string {
	return target.Scheme + "://" + net.JoinHostPort(hostKey(target.Hostname()), portOf(target))
}

// isOwn reports whether u has the source's own origin.
func (s *Store) isOwn(u *url.URL) bool {
	return originOf(u) == s.origin
}

// checkRedirectTarget applies the rules of a redirect to another host before any request is made to it. The address must be
// HTTPS, unless the seam allows plain HTTP. It must name a host that is not an IP literal and not localhost, and it must carry
// no user information. The address is checked again when it is dialled.
func (s *Store) checkRedirectTarget(target *url.URL) error {
	allowHTTP := s.redirect != nil && s.redirect.AllowHTTP
	schemeOK := target.Scheme == schemeHTTPS || (allowHTTP && target.Scheme == schemeHTTP)
	host := hostKey(target.Hostname())
	if !schemeOK || target.User != nil || host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return contract.ErrAttachmentURLRefused
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return contract.ErrAttachmentURLRefused
	}
	return nil
}

// fetchRedirect reads the file at another host, once. Only 302, 303, and 307 are followed to another host. The request is
// built fresh and carries no header, so no key, cookie, or Outline header reaches the storage host. A second redirect, a status
// that is not 2xx, and a file over the limit are ErrAttachmentRedirectFailed, and that text names no address.
func (s *Store) fetchRedirect(ctx context.Context, status int, target *url.URL) ([]byte, error) {
	if status != http.StatusFound && status != http.StatusSeeOther && status != http.StatusTemporaryRedirect {
		return nil, contract.ErrAttachmentRedirectRefused
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, contract.ErrAttachmentURLRefused
	}
	resp, err := s.file.Do(req)
	if err != nil {
		return nil, transportError(err)
	}
	defer resp.Body.Close() //nolint:errcheck // the body is closed once the reply is read
	if !success(resp.StatusCode) || resp.ContentLength > contract.MaxAttachmentBytes {
		return nil, contract.ErrAttachmentRedirectFailed
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, contract.MaxAttachmentBytes+1))
	if err != nil {
		return nil, contract.ErrUnreachable
	}
	if int64(len(data)) > contract.MaxAttachmentBytes {
		return nil, contract.ErrAttachmentRedirectFailed
	}
	return data, nil
}

// fileClientFor returns the client of the redirected request. It keeps no cookie and follows no redirect. It dials through the
// guard, or through the seam transport when a test replaces the network.
func fileClientFor(seam *RedirectSeam, dial DialFunc, timeout time.Duration) *http.Client {
	var rt http.RoundTripper = &http.Transport{Proxy: nil, DialContext: dial} //nolint:exhaustruct // only the proxy and the dialer are set.
	if seam != nil && seam.Transport != nil {
		rt = seam.Transport
	}
	return &http.Client{Transport: rt, CheckRedirect: refuseRedirects, Timeout: timeout} //nolint:exhaustruct // no cookie jar: the request carries no cookie.
}

// checkedDial dials a host of another origin. It resolves the name, and it refuses the connection unless every address of the
// answer passes the address check: one refused address refuses the whole name, so a mixed answer is never dialled. It then
// dials the first address by that address, so a name cannot be rebound to a refused one.
func (s *Store) checkedDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || s.lookup == nil || s.dial == nil {
		return nil, contract.ErrUnreachable
	}
	addrs, err := s.lookup(ctx, host)
	if err != nil {
		return nil, contract.ErrUnreachable
	}
	if len(addrs) == 0 {
		return nil, contract.ErrAttachmentURLRefused
	}
	for _, addr := range addrs {
		if !s.addrAllowed(addr) {
			return nil, contract.ErrAttachmentURLRefused
		}
	}
	return s.dial(ctx, network, net.JoinHostPort(addrs[0].String(), port))
}

// The prefix lengths of the address check: the "this network" block, shared address space (RFC 6598), benchmarking (RFC 2544),
// the IETF protocol assignments block (RFC 6890), the reserved block, the deprecated IPv6 site-local prefix (RFC 3879), and the
// IPv6 transition prefixes that carry an IPv4 address: the NAT64 well-known prefix (RFC 6052) and the 6to4 prefix (RFC 3056).
const (
	thisNetworkBits = 8
	sharedBits      = 10
	benchmarkBits   = 15
	protocolBits    = 24
	reservedBits    = 4
	siteLocalBits   = 10
	nat64Bits       = 96
	sixToFourBits   = 16
)

// inRefusedRange reports whether addr is in a range that the check refuses beyond the standard classes: "this network", shared
// address space, benchmarking, the IETF protocol assignments block, the reserved range that holds the broadcast address, and the
// deprecated IPv6 site-local prefix. The prefixes are built from bytes, so the source holds no literal address.
func inRefusedRange(addr netip.Addr) bool {
	for _, prefix := range []netip.Prefix{
		netip.PrefixFrom(netip.AddrFrom4([4]byte{0, 0, 0, 0}), thisNetworkBits),
		netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), sharedBits),
		netip.PrefixFrom(netip.AddrFrom4([4]byte{198, 18, 0, 0}), benchmarkBits),
		netip.PrefixFrom(netip.AddrFrom4([4]byte{192, 0, 0, 0}), protocolBits),
		netip.PrefixFrom(netip.AddrFrom4([4]byte{240, 0, 0, 0}), reservedBits),
		netip.PrefixFrom(netip.AddrFrom16([16]byte{0: 0xfe, 1: 0xc0}), siteLocalBits), //nolint:mnd // the bytes of fec0::/10
	} {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// embeddedIPv4 returns the IPv4 address that a transition address carries: the last 32 bits of a NAT64 address, or the 32 bits
// after the prefix of a 6to4 address. ok is false for any other address.
func embeddedIPv4(addr netip.Addr) (netip.Addr, bool) {
	raw := addr.As16()
	nat64 := netip.PrefixFrom(netip.AddrFrom16([16]byte{0: 0x00, 1: 0x64, 2: 0xff, 3: 0x9b}), nat64Bits) //nolint:mnd // the bytes of 64:ff9b::/96
	sixToFour := netip.PrefixFrom(netip.AddrFrom16([16]byte{0: 0x20, 1: 0x02}), sixToFourBits)           //nolint:mnd // the bytes of 2002::/16
	switch {
	case nat64.Contains(addr):
		return netip.AddrFrom4([4]byte{raw[12], raw[13], raw[14], raw[15]}), true
	case sixToFour.Contains(addr):
		return netip.AddrFrom4([4]byte{raw[2], raw[3], raw[4], raw[5]}), true
	}
	return netip.Addr{}, false
}

// allowedAddr is the dial-time address check. It refuses a loopback, private, unspecified, link-local, or multicast address,
// a range of inRefusedRange, and a transition address whose embedded IPv4 address is refused. It passes every other address.
// Documentation ranges are not listed, so they pass; they are not routed, so a dial to one fails. The check is a refusal list,
// not an allowlist of routable addresses.
func allowedAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if embedded, ok := embeddedIPv4(addr); ok && !allowedAddr(embedded) {
		return false
	}
	if inRefusedRange(addr) {
		return false
	}
	return !addr.IsLoopback() && !addr.IsPrivate() && !addr.IsUnspecified() && !addr.IsMulticast() &&
		!addr.IsLinkLocalUnicast() && !addr.IsLinkLocalMulticast() && !addr.IsInterfaceLocalMulticast()
}

// addrAllowed is the address check at dial time. The test seam may replace it for a loopback stub; production uses allowedAddr.
func (s *Store) addrAllowed(addr netip.Addr) bool {
	if s.redirect != nil && s.redirect.AllowAddr != nil {
		return s.redirect.AllowAddr(addr)
	}
	return allowedAddr(addr)
}
