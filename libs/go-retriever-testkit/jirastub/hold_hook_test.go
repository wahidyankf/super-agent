package jirastub_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/jirastub"
)

// TestServeHTTPHoldHookRunsBeforeTheWait checks the hold hook over a socket path: a held request calls the hook once,
// before it waits, so a test can end the hold on its own clock. The hook here ends the request's context.
func TestServeHTTPHoldHookRunsBeforeTheWait(t *testing.T) {
	t.Parallel()

	stub := newStub(t)
	stub.SetFault(jirastub.Fault{Hang: true})
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	stub.SetHoldHook(func() {
		calls++
		cancel()
	})
	req := request(http.MethodGet, "/rest/api/3/myself", "", basicHeader(testEmail, testToken)).WithContext(ctx)
	rec := httptest.NewRecorder()
	stub.ServeHTTP(rec, req)
	if calls != 1 {
		t.Fatalf("the hold hook ran %d times, want once", calls)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("a held request wrote %q, want nothing", rec.Body.String())
	}
}
