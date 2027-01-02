package contract

import (
	"strings"
	"testing"
)

// TestRedirectRefusedMessageNamesNoCause checks that the message of a refused redirect is true for every cause. A redirect of the
// file request is refused too, and it does not go to another host, so the message names no host.
func TestRedirectRefusedMessageNamesNoCause(t *testing.T) {
	t.Parallel()

	if msg := ErrAttachmentRedirectRefused.Error(); strings.Contains(msg, "another host") {
		t.Fatalf("message = %q; want no mention of another host", msg)
	}
}
