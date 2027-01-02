package outlineattach

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// storageHost is the host that a test download redirects to. It is a name, so the rule that refuses an IP literal does not
// apply to it.
const storageHost = "storage.example.test"

// storageSignature stands for the signed query of a storage address. No test output may show it.
const storageSignature = "synthetic-signature"

// signedURL returns a storage address with a signed query, built from its parts.
func signedURL(scheme, host string) string {
	return scheme + "://" + host + "/files/synthetic.txt?signature=" + storageSignature
}

// newSeamStore returns a store whose API client is api, with the redirect seam.
func newSeamStore(t *testing.T, api http.RoundTripper, seam *RedirectSeam) *Store {
	t.Helper()
	store, err := New(testSource(t), fakeCreds{}, Options{Client: &http.Client{Transport: api}, Redirect: seam})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store
}

// storageBytes answers the storage request with the synthetic bytes.
func storageBytes(int, *http.Request) (*http.Response, error) {
	return reply(http.StatusOK, nil, "Synthetic attachment body"), nil
}

// TestDownloadFollowsOneRedirectToAnotherHostWithNoCredential checks that a redirect to another host is followed once, and
// that the request to that host is anonymous: it carries no header at all, so no key, cookie, or Outline header reaches it.
func TestDownloadFollowsOneRedirectToAnotherHostWithNoCredential(t *testing.T) {
	t.Parallel()

	api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
	storage := &fakeTransport{handle: storageBytes}
	store := newSeamStore(t, api, &RedirectSeam{Transport: storage})

	data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if err != nil || string(data) != "Synthetic attachment body" {
		t.Fatalf("DownloadAttachment = %q, %v; want the synthetic bytes", data, err)
	}
	if len(storage.seen) != 1 {
		t.Fatalf("storage requests = %d; want 1", len(storage.seen))
	}
	sent := storage.seen[0]
	if sent.method != http.MethodGet || sent.url != signedURL("https", storageHost) {
		t.Fatalf("storage request = %s; want the signed GET", sent.method)
	}
	if sent.auth != "" || len(sent.header) != 0 {
		t.Fatalf("storage request carries %d headers and a credential; want none", len(sent.header))
	}
}

// TestDownloadRefusesAnotherHostOverPlainHTTPUnlessTheSeamAllowsIt checks that a plain HTTP redirect to another host is
// refused with no request, and that only the test seam allows it.
func TestDownloadRefusesAnotherHostOverPlainHTTPUnlessTheSeamAllowsIt(t *testing.T) {
	t.Parallel()

	location := signedURL("http", storageHost)
	t.Run("no seam", func(t *testing.T) {
		t.Parallel()
		api := &fakeTransport{handle: downloadHandler(location, nil)} //nolint:bodyclose // the store closes the reply it is given
		storage := &fakeTransport{handle: storageBytes}
		store := newSeamStore(t, api, &RedirectSeam{Transport: storage})
		_, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
		if !errors.Is(err, contract.ErrAttachmentURLRefused) || len(storage.seen) != 0 || len(api.seen) != 1 {
			t.Fatalf("error = %v, storage = %d, api = %d; want ErrAttachmentURLRefused and no storage request", err, len(storage.seen), len(api.seen))
		}
	})
	t.Run("seam allows plain HTTP", func(t *testing.T) {
		t.Parallel()
		api := &fakeTransport{handle: downloadHandler(location, nil)} //nolint:bodyclose // the store closes the reply it is given
		storage := &fakeTransport{handle: storageBytes}
		store := newSeamStore(t, api, &RedirectSeam{Transport: storage, AllowHTTP: true})
		data, err := store.DownloadAttachment(context.Background(), mustAttachmentID(t))
		if err != nil || string(data) != "Synthetic attachment body" || len(storage.seen) != 1 {
			t.Fatalf("DownloadAttachment = %q, %v, storage = %d; want the bytes from one storage request", data, err, len(storage.seen))
		}
	})
}

// TestDownloadRefusesAnotherHostAddressThatBreaksTheRules checks that the URL rules of a redirect to another host hold, with
// the seam on or off: user information, an IP literal, and localhost are refused before any request.
func TestDownloadRefusesAnotherHostAddressThatBreaksTheRules(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"user information":                  withUserInfo(storageHost, "/files/synthetic.txt"),
		"public IP literal":                 "https://" + v4(203, 0, 113, 7).String() + "/files/synthetic.txt",
		"private IP literal":                "https://" + v4(10, 0, 0, 5).String() + "/files/synthetic.txt",
		"loopback IP literal":               "https://" + v4(127, 0, 0, 1).String() + "/files/synthetic.txt",
		"IPv6 loopback literal":             "https://[" + netip.IPv6Loopback().String() + "]/files/synthetic.txt",
		"localhost":                         "https://localhost/files/synthetic.txt",
		"localhost with a dot":              "https://localhost./files/synthetic.txt",
		"a subdomain of .localhost":         "https://files.localhost/files/synthetic.txt",
		"IPv6 literal with a zone":          "https://[fe80::1%25en0]/files/synthetic.txt",
		"IPv4-mapped IPv6 literal":          "https://[::ffff:" + v4(203, 0, 113, 7).String() + "]/files/synthetic.txt",
		"upper case localhost":              "https://LOCALHOST/files/synthetic.txt",
		"IP literal with a trailing dot":    "https://" + v4(203, 0, 113, 7).String() + "./files/synthetic.txt",
		"localhost with two trailing dots":  "https://localhost../files/synthetic.txt",
		"IP literal with two trailing dots": "https://" + v4(203, 0, 113, 7).String() + "../files/synthetic.txt",
	}
	for name, location := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, relaxed := range []bool{false, true} {
				storage := &fakeTransport{handle: storageBytes}
				var seam *RedirectSeam
				if relaxed {
					seam = &RedirectSeam{Transport: storage, AllowHTTP: true}
				}
				api := &fakeTransport{handle: downloadHandler(location, nil)} //nolint:bodyclose // the store closes the reply it is given
				_, err := newSeamStore(t, api, seam).DownloadAttachment(context.Background(), mustAttachmentID(t))
				if !errors.Is(err, contract.ErrAttachmentURLRefused) || len(storage.seen) != 0 || len(api.seen) != 1 {
					t.Fatalf("relaxed %v: error = %v, storage = %d, api = %d; want ErrAttachmentURLRefused and no storage request",
						relaxed, err, len(storage.seen), len(api.seen))
				}
			}
		})
	}
}

// TestDownloadRefusesAnotherHostThatResolvesToANonPublicAddress checks the dial-time guard: a name that resolves to a
// loopback, private, link-local, or unspecified address is refused, and nothing is dialled.
func TestDownloadRefusesAnotherHostThatResolvesToANonPublicAddress(t *testing.T) {
	t.Parallel()

	cases := map[string][]netip.Addr{
		"loopback":      {v4(127, 0, 0, 1)},
		"private":       {v4(10, 0, 0, 5)},
		"link local":    {v4(169, 254, 10, 10)},
		"unspecified":   {v4(0, 0, 0, 0)},
		"IPv6 loopback": {netip.IPv6Loopback()},
	}
	for name, addrs := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
			lookup := &fakeLookup{addrs: addrs}
			dial := &fakeDial{}
			store, err := New(testSource(t), fakeCreds{}, Options{Client: &http.Client{Transport: api}, Lookup: lookup.lookup, Dial: dial.dial})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			_, err = store.DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, contract.ErrAttachmentURLRefused) || dial.addr != "" {
				t.Fatalf("error = %v, dialled %q; want ErrAttachmentURLRefused and no dial", err, dial.addr)
			}
		})
	}
}

// TestDownloadDialsTheCheckedAddressOfAnotherHost checks that the guard dials the address it checked, by that address, and
// that the storage request carries no key on the way.
func TestDownloadDialsTheCheckedAddressOfAnotherHost(t *testing.T) {
	t.Parallel()

	api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
	lookup := &fakeLookup{addrs: []netip.Addr{v4(203, 0, 113, 7)}}
	dial := &fakeDial{err: errors.New("no route in this test")}
	store, err := New(testSource(t), fakeCreds{}, Options{Client: &http.Client{Transport: api}, Lookup: lookup.lookup, Dial: dial.dial})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, err = store.DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, contract.ErrUnreachable) || dial.addr != v4(203, 0, 113, 7).String()+":443" {
		t.Fatalf("error = %v, dialled %q; want ErrUnreachable after one dial to the checked address", err, dial.addr)
	}
}

// TestDownloadRefusesAnotherHostWhenNoNetworkIsConfigured checks that a store with a test client and no lookup does not
// reach another host: the guard has no resolver, so the request fails as unreachable.
func TestDownloadRefusesAnotherHostWhenNoNetworkIsConfigured(t *testing.T) {
	t.Parallel()

	api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
	_, err := newSeamStore(t, api, nil).DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, contract.ErrUnreachable) || len(api.seen) != 1 {
		t.Fatalf("error = %v, api = %d; want ErrUnreachable after the redirect request", err, len(api.seen))
	}
}

// TestDownloadMapsAFailedStorageReplyToItsOwnCode checks that a second redirect, a status that is not 2xx, and a file over
// the limit are each ErrAttachmentRedirectFailed, and that the text of the error never shows the signed address.
func TestDownloadMapsAFailedStorageReplyToItsOwnCode(t *testing.T) {
	t.Parallel()

	cases := map[string]func(int, *http.Request) (*http.Response, error){
		"second redirect": func(int, *http.Request) (*http.Response, error) {
			return reply(http.StatusFound, map[string]string{"Location": signedURL("https", "storage2.example.test")}, ""), nil
		},
		"not found": func(int, *http.Request) (*http.Response, error) {
			return reply(http.StatusNotFound, nil, ""), nil
		},
		"server error": func(int, *http.Request) (*http.Response, error) {
			return reply(http.StatusInternalServerError, nil, ""), nil
		},
		"declared over the limit": func(int, *http.Request) (*http.Response, error) {
			resp := reply(http.StatusOK, nil, "")
			resp.ContentLength = contract.MaxAttachmentBytes + 1
			return resp, nil
		},
		"body over the limit": func(int, *http.Request) (*http.Response, error) {
			resp := reply(http.StatusOK, nil, "")
			resp.Body = io.NopCloser(io.LimitReader(zeroReader{}, contract.MaxAttachmentBytes+1))
			return resp, nil
		},
	}
	for name, answer := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
			storage := &fakeTransport{handle: answer}
			_, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, contract.ErrAttachmentRedirectFailed) || len(storage.seen) != 1 {
				t.Fatalf("error = %v, storage = %d; want ErrAttachmentRedirectFailed after one storage request", err, len(storage.seen))
			}
			if strings.Contains(err.Error(), storageSignature) || strings.Contains(err.Error(), storageHost) {
				t.Fatalf("error text %q shows the storage address", err.Error())
			}
		})
	}
}

// TestDownloadMapsAFailedStorageTransportToTheExistingCodes checks that a storage request that times out or fails to connect
// keeps the codes of the download path, and that the text never shows the address.
func TestDownloadMapsAFailedStorageTransportToTheExistingCodes(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		fail error
		want error
	}{
		"timeout":     {fail: context.DeadlineExceeded, want: contract.ErrTimedOut},
		"unreachable": {fail: errors.New("connection reset"), want: contract.ErrUnreachable},
	}
	for name, tcase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			api := &fakeTransport{handle: downloadHandler(signedURL("https", storageHost), nil)} //nolint:bodyclose // the store closes the reply it is given
			storage := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) { return nil, tcase.fail }}
			_, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
			if !errors.Is(err, tcase.want) || strings.Contains(err.Error(), storageSignature) {
				t.Fatalf("error = %v; want %v and no address in the text", err, tcase.want)
			}
		})
	}
}

// TestDownloadRefusesAPermanentRedirectToAnotherHost checks that a 301 to another host is not followed: only 302, 303, and
// 307 are followed to another host, so the request stops with ErrAttachmentRedirectRefused and sends nothing more.
func TestDownloadRefusesAPermanentRedirectToAnotherHost(t *testing.T) {
	t.Parallel()

	api := &fakeTransport{handle: func(int, *http.Request) (*http.Response, error) {
		return reply(http.StatusMovedPermanently, map[string]string{"Location": signedURL("https", storageHost)}, ""), nil
	}}
	storage := &fakeTransport{handle: storageBytes}
	_, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t))
	if !errors.Is(err, contract.ErrAttachmentRedirectRefused) || len(storage.seen) != 0 {
		t.Fatalf("error = %v, storage = %d; want ErrAttachmentRedirectRefused and no storage request", err, len(storage.seen))
	}
}

// TestDownloadTreatsAnotherPortOfTheSourceAsAnotherHost checks that the same host name on another port is another host, so
// the storage request is anonymous, while the same origin with the explicit default port keeps the key.
func TestDownloadTreatsAnotherPortOfTheSourceAsAnotherHost(t *testing.T) {
	t.Parallel()

	t.Run("another port", func(t *testing.T) {
		t.Parallel()
		api := &fakeTransport{handle: downloadHandler("https://"+testHost+":8443/files/synthetic.txt", nil)} //nolint:bodyclose // the store closes the reply it is given
		storage := &fakeTransport{handle: storageBytes}
		if _, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t)); err != nil {
			t.Fatalf("DownloadAttachment: %v", err)
		}
		if len(storage.seen) != 1 || storage.seen[0].auth != "" {
			t.Fatalf("storage = %d requests; want one request with no credential", len(storage.seen))
		}
	})
	t.Run("same origin with the default port", func(t *testing.T) {
		t.Parallel()
		api := &fakeTransport{handle: downloadHandler("https://"+testHost+":443/files/synthetic.txt", //nolint:bodyclose // the store closes the reply it is given
			reply(http.StatusOK, nil, "Synthetic attachment body"))} //nolint:bodyclose // the store closes the reply it is given
		storage := &fakeTransport{handle: storageBytes}
		if _, err := newSeamStore(t, api, &RedirectSeam{Transport: storage}).DownloadAttachment(context.Background(), mustAttachmentID(t)); err != nil {
			t.Fatalf("DownloadAttachment: %v", err)
		}
		if len(storage.seen) != 0 || len(api.seen) != 2 || api.seen[1].auth != "Bearer "+testKey {
			t.Fatalf("storage = %d, api = %d; want the same-origin file with the key and no storage request", len(storage.seen), len(api.seen))
		}
	})
}

// TestCheckedDialUsesTheSeamAddressCheck checks that the seam replaces the address check at dial time, and that without it a
// loopback address is refused before any dial.
func TestCheckedDialUsesTheSeamAddressCheck(t *testing.T) {
	t.Parallel()

	loopbackOK := func(addr netip.Addr) bool { return addr.IsLoopback() }
	lookup := &fakeLookup{addrs: []netip.Addr{v4(127, 0, 0, 1)}}
	dial := &fakeDial{err: errors.New("dial stub")}
	store, err := New(testSource(t), fakeCreds{}, Options{
		Client: &http.Client{}, Lookup: lookup.lookup, Dial: dial.dial,
		Redirect: &RedirectSeam{AllowAddr: loopbackOK},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, dialErr := store.checkedDial(context.Background(), "tcp", storageHost+":8443"); dialErr == nil || dial.addr != v4(127, 0, 0, 1).String()+":8443" {
		t.Fatalf("dialled %q with error %v; want one dial to the loopback address the seam accepts", dial.addr, dialErr)
	}

	plain, err := New(testSource(t), fakeCreds{}, Options{Client: &http.Client{}, Lookup: lookup.lookup, Dial: dial.dial})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	dial.addr = ""
	if _, err := plain.checkedDial(context.Background(), "tcp", storageHost+":8443"); !errors.Is(err, contract.ErrAttachmentURLRefused) || dial.addr != "" {
		t.Fatalf("dialled %q with error %v; want ErrAttachmentURLRefused and no dial", dial.addr, err)
	}
}
