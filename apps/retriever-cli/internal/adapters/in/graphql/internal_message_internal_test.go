package graphql

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/vektah/gqlparser/v2/gqlerror"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/tests/hostword"
)

// TestInternalMessageDoesNotStartWithAPrivateHostWord checks the text that an unknown resolver error sends to the
// client. The error is presented both bare and wrapped in a GraphQL error, so both paths of the presenter are
// exercised, and the message is checked by its first word in any letter case.
func TestInternalMessageDoesNotStartWithAPrivateHostWordDoesNotStartWithAPrivateHostWord(t *testing.T) {
	t.Parallel()

	present := newErrorPresenter(slog.New(slog.DiscardHandler))
	bare := present(context.Background(), errors.New("upstream detail"))
	wrapped := present(context.Background(), &gqlerror.Error{Err: errors.New("upstream detail")})
	if bare.Message != internalMessage || wrapped.Message != internalMessage {
		t.Fatalf("messages = %q and %q, want %q", bare.Message, wrapped.Message, internalMessage)
	}
	if word := hostword.LeadingWord(internalMessage); hostword.IsPrivateHostWord(word) {
		t.Errorf("internal message starts with the private host word %q: %q", word, internalMessage)
	}
}
