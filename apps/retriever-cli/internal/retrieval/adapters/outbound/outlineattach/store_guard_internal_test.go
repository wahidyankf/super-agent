package outlineattach

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// nat64Of returns the NAT64 address that carries the IPv4 address v.
func nat64Of(v netip.Addr) netip.Addr {
	b := v.As4()
	return netip.AddrFrom16([16]byte{0: 0x00, 1: 0x64, 2: 0xff, 3: 0x9b, 12: b[0], 13: b[1], 14: b[2], 15: b[3]})
}

// sixToFourOf returns the 6to4 address that carries the IPv4 address v.
func sixToFourOf(v netip.Addr) netip.Addr {
	b := v.As4()
	return netip.AddrFrom16([16]byte{0: 0x20, 1: 0x02, 2: b[0], 3: b[1], 4: b[2], 5: b[3]})
}

// redirectOnce answers the first request with the status and the Location, and any later request with no reply.
func redirectOnce(status int, location string) func(int, *http.Request) (*http.Response, error) {
	return func(int, *http.Request) (*http.Response, error) {
		return reply(status, map[string]string{"Location": location}, ""), nil
	}
}

// TestGuardedDialRefusesAMixedAnswerWithoutADial checks that one refused address in the answer of a name refuses the whole
// connection, whatever the order of the answer. The public address is not dialled either.
func TestGuardedDialRefusesAMixedAnswerWithoutADial(t *testing.T) {
	t.Parallel()

	answers := map[string][]netip.Addr{
		"private first": {v4(10, 0, 0, 7), v4(198, 51, 100, 34)},
		"public first":  {v4(198, 51, 100, 34), v4(10, 0, 0, 7)},
	}
	for name, addrs := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lookup := &fakeLookup{addrs: addrs}
			dial := &fakeDial{}
			_, err := guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", "uploads.example.test:443")
			if !errors.Is(err, contract.ErrAttachmentURLRefused) || dial.addr != "" {
				t.Fatalf("error = %v, dialled = %q; want a refusal and no dial", err, dial.addr)
			}
		})
	}
}

// TestGuardedDialChecksTheSourceHostOnAnotherPort checks that the source's host is exempt only on the source's own port. On
// another port of that host, the address is checked like the address of any other host.
func TestGuardedDialChecksTheSourceHostOnAnotherPort(t *testing.T) {
	t.Parallel()

	lookup := &fakeLookup{addrs: []netip.Addr{v4(10, 0, 0, 7)}}
	dial := &fakeDial{}
	_, err := guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", testHost+":8443")
	if !errors.Is(err, contract.ErrAttachmentURLRefused) || lookup.calls != 1 || dial.addr != "" {
		t.Fatalf("error = %v, lookups = %d, dialled = %q; want a refusal, one lookup, and no dial", err, lookup.calls, dial.addr)
	}
}

// TestGuardedDialUsesTheSourceHostInAnyFormWithoutLookup checks that the source's host is recognised in upper case and with a
// trailing dot, as isOwn recognises it: the host is dialled by its name, with no lookup.
func TestGuardedDialUsesTheSourceHostInAnyFormWithoutLookup(t *testing.T) {
	t.Parallel()

	forms := map[string]string{
		"upper case":        strings.ToUpper(testHost) + ":443",
		"trailing dot":      testHost + ".:443",
		"two trailing dots": testHost + "..:443",
	}
	for name, address := range forms {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lookup := &fakeLookup{}
			dial := &fakeDial{err: errors.New("stop")}
			_, _ = guardedStore(t, lookup, dial).guardedDial(context.Background(), "tcp", address) //nolint:errcheck // the dial is the failure the test expects; the test checks the address it dialled
			if lookup.calls != 0 || dial.addr != address {
				t.Fatalf("lookups = %d, dialled = %q; want no lookup and the name", lookup.calls, dial.addr)
			}
		})
	}
}

// TestDownloadReadsAnUpperCaseSourceLocationAsItsOwnHost checks that a same-origin Location written in upper case is the
// source's own origin, so the file request carries the key.
func TestDownloadReadsAnUpperCaseSourceLocationAsItsOwnHost(t *testing.T) {
	t.Parallel()

	transport := &fakeTransport{handle: downloadHandler("https://"+strings.ToUpper(testHost)+"/files/synthetic.txt", //nolint:bodyclose // the store closes the reply it is given
		reply(http.StatusOK, nil, "Synthetic attachment body"))} //nolint:bodyclose // the store closes the reply it is given
	store := newStore(t, transport, fakeCreds{})

	data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if err != nil || string(data) != "Synthetic attachment body" || len(transport.seen) != 2 || transport.seen[1].auth == "" {
		t.Fatalf("DownloadAttachment = %q, %v, requests = %d; want the bytes from the second request, with the key", data, err, len(transport.seen))
	}
}

// TestDownloadFollowsEachRedirectStatusToAnotherHost checks that 302, 303, and 307 each lead once to another host.
func TestDownloadFollowsEachRedirectStatusToAnotherHost(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			api := &fakeTransport{handle: redirectOnce(status, signedURL("https", storageHost))} //nolint:bodyclose // the store closes the reply it is given
			storage := &fakeTransport{handle: storageBytes}
			data, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if err != nil || string(data) != "Synthetic attachment body" || len(storage.seen) != 1 {
				t.Fatalf("DownloadAttachment = %q, %v, storage = %d; want the bytes from one storage request", data, err, len(storage.seen))
			}
		})
	}
}

// TestDownloadRefusesEveryOtherRedirectStatusToAnotherHost checks that a redirect with any other status, such as 301, 308, or
// 300, is refused with its own code, and no storage request is made.
func TestDownloadRefusesEveryOtherRedirectStatusToAnotherHost(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusMultipleChoices, http.StatusMovedPermanently, http.StatusUseProxy, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			api := &fakeTransport{handle: redirectOnce(status, signedURL("https", storageHost))} //nolint:bodyclose // the store closes the reply it is given
			storage := &fakeTransport{handle: storageBytes}
			_, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, contract.ErrAttachmentRedirectRefused) || len(storage.seen) != 0 {
				t.Fatalf("error = %v, storage = %d; want ErrAttachmentRedirectRefused and no storage request", err, len(storage.seen))
			}
		})
	}
}

// TestDownloadChecksTheURLRuleBeforeTheStatus checks the order of the checks: a redirect whose target breaks the URL rules is
// refused as a URL, whatever its status, and a target that passes them is then judged by its status.
func TestDownloadChecksTheURLRuleBeforeTheStatus(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"plain HTTP target": signedURL("http", storageHost),
		"IP literal target": "https://" + v4(203, 0, 113, 7).String() + "/files/synthetic.txt",
	}
	for name, location := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			api := &fakeTransport{handle: redirectOnce(http.StatusMovedPermanently, location)} //nolint:bodyclose // the store closes the reply it is given
			storage := &fakeTransport{handle: storageBytes}
			_, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, contract.ErrAttachmentURLRefused) || len(storage.seen) != 0 {
				t.Fatalf("error = %v, storage = %d; want ErrAttachmentURLRefused and no storage request", err, len(storage.seen))
			}
		})
	}
}

// TestFileRequestCarriesNoCookieEvenWhenTheAPIClientHasAJar checks that the redirected request is sent by a client with no
// cookie jar, so a cookie that the API client's jar holds for the storage host is not sent to it.
func TestFileRequestCarriesNoCookieEvenWhenTheAPIClientHasAJar(t *testing.T) {
	t.Parallel()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	storageURL, err := url.Parse(signedURL("https", storageHost))
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	jar.SetCookies(storageURL, []*http.Cookie{{Name: "session", Value: "synthetic", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}})
	api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
	storage := &fakeTransport{handle: storageBytes}
	store, err := New(testSource(t), fakeCreds{}, Options{Client: &http.Client{Transport: api, Jar: jar}, Redirect: &RedirectSeam{Transport: storage}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if _, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t)); err != nil {
		t.Fatalf("DownloadAttachment: %v", err)
	}
	if len(storage.seen) != 1 || storage.seen[0].header.Get("Cookie") != "" {
		t.Fatalf("storage requests = %d, cookie = %q; want one request with no cookie", len(storage.seen), storage.seen[0].header.Get("Cookie"))
	}
}

// TestHostKeyTrimsEveryTrailingDot checks the form that the guard and the origin compare: lower case, with every trailing dot
// removed, so a name with two trailing dots is the same host as the name with none.
func TestHostKeyTrimsEveryTrailingDot(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"Docs.Example.Test":   "docs.example.test",
		"docs.example.test.":  "docs.example.test",
		"docs.example.test..": "docs.example.test",
		"LOCALHOST..":         "localhost",
	}
	for host, want := range cases {
		if got := hostKey(host); got != want {
			t.Fatalf("hostKey(%q) = %q; want %q", host, got, want)
		}
	}
}
