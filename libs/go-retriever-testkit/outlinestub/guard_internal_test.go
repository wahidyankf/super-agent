package outlinestub

import (
	"net/http"
	"strings"
	"testing"
)

// TestTheInProcessStubAnswersOnlyLoopbackAndInvalidHosts checks the host guard of the in-process transport: a request to
// a loopback address or a .invalid name is answered, and nothing is counted as refused.
func TestTheInProcessStubAnswersOnlyLoopbackAndInvalidHosts(t *testing.T) {
	t.Parallel()

	for _, target := range []string{
		"https://127.0.0.1:8443/api/auth.info",
		"https://[::1]/api/auth.info",
		"https://localhost/api/auth.info",
		"https://outline-stub.invalid/api/auth.info",
	} {
		stub := New(WithClock(fixedClock))
		client := &http.Client{Transport: stub.RoundTripper()}
		resp, err := postWithContext(client, target, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatalf("%s: Post = %v, want the request answered", target, err)
		}
		closeReply(t, resp)
		if n := stub.Refused(); n != 0 {
			t.Fatalf("%s: refused = %d, want 0", target, n)
		}
	}
}

// TestTheInProcessStubRefusesEveryOtherHost checks that a request to any other host is refused before it is answered:
// the call fails, the refusal is counted, and no request is recorded as received.
func TestTheInProcessStubRefusesEveryOtherHost(t *testing.T) {
	t.Parallel()

	for _, target := range []string{
		"https://docs.example.test/api/documents.update",
		"https://93.184.216.34/api/documents.update",
		"https://example.com/api/documents.update",
	} {
		stub := New(WithClock(fixedClock))
		client := &http.Client{Transport: stub.RoundTripper()}
		resp, err := postWithContext(client, target, "application/json", strings.NewReader("{}"))
		if err == nil {
			closeReply(t, resp)
			t.Fatalf("%s: the request was answered, want it refused", target)
		}
		if n := stub.Refused(); n != 1 {
			t.Fatalf("%s: refused = %d, want 1", target, n)
		}
		if n := len(stub.Requests()); n != 0 {
			t.Fatalf("%s: requests received = %d, want 0", target, n)
		}
	}
}
