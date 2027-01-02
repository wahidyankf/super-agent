package graphql

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	gql "github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/gqlerror"
	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// internalMessage is the only text returned for an error outside the typed set. The raw text of such an
// error can carry upstream detail, so it is logged by type only and never sent.
const internalMessage = "an internal error"

// errResolverPanicked is the error a recovered resolver panic becomes. The presenter sends it as internalMessage.
var errResolverPanicked = errors.New("resolver panicked")

// publicMessage returns the fixed text of a typed error. ok is false for any other error, which then
// gets internalMessage. A missing key names the variable and never a value.
func publicMessage(err error) (string, bool) {
	if missing, ok := errors.AsType[contract.MissingKeyError](err); ok {
		return missing.Error(), true
	}
	if invalidIdentity, ok := errors.AsType[contract.InvalidIdentityError](err); ok {
		return invalidIdentity.Error(), true
	}
	if unknown, ok := errors.AsType[contract.UnknownSourceError](err); ok {
		return fmt.Sprintf("unknown source %q", unknown.ID), true
	}
	if ambiguous, ok := errors.AsType[contract.AmbiguousSourceError](err); ok {
		return fmt.Sprintf("more than one %s source exists (%s); pass the source argument", ambiguous.Kind, strings.Join(ambiguous.IDs, ", ")), true
	}
	if noSource, ok := errors.AsType[contract.NoSourceOfKindError](err); ok {
		return noSource.Error(), true
	}
	return fixedText(err)
}

// fixedText returns the fixed text of a raw no-source sentinel, of a kind-named error whose kind has a public text, or of
// a public sentinel of the domain. ok is false for any other error, which then gets internalMessage.
func fixedText(err error) (string, bool) {
	if errors.Is(err, contract.ErrNoSourceOfKind) {
		// A raw sentinel names no kind, so it gets the default kind's text.
		return "no outline source is configured", true
	}
	if kindErr, ok := errors.AsType[contract.KindError](err); ok {
		if text, ok := kindErr.PublicText(); ok {
			return text, true
		}
	}
	for _, typed := range contract.PublicErrors() {
		if errors.Is(err, typed) {
			return typed.Error(), true
		}
	}
	return internalMessage, false
}

// newErrorPresenter returns the presenter for resolver errors. A GraphQL error that gqlgen built keeps its
// message, because it names only the query. Any other error is mapped to its typed text, and an unknown one
// is logged by type and sent as internalMessage.
func newErrorPresenter(logger *slog.Logger) func(context.Context, error) *gqlerror.Error {
	return func(ctx context.Context, err error) *gqlerror.Error {
		// gqlgen wraps every resolver error in a gqlerror whose Err is the resolver's error. The wrapper's
		// Message is that error's raw text, so the wrapped error is mapped, never the wrapper's message.
		inner := err
		if gqlErr, ok := errors.AsType[*gqlerror.Error](err); ok {
			if gqlErr.Err == nil {
				return gqlErr
			}
			inner = gqlErr.Err
		}
		msg, ok := publicMessage(inner)
		if !ok {
			logger.Warn("graphql resolver failed", "error_type", fmt.Sprintf("%T", inner))
		}
		return &gqlerror.Error{Message: msg, Path: gql.GetPath(ctx)}
	}
}

// recoverPanic turns a resolver panic into an error. The panic value is logged by type only, because it
// can carry anything, the key included.
func recoverPanic(logger *slog.Logger) gql.RecoverFunc {
	return func(_ context.Context, panicValue any) error {
		logger.Error("graphql resolver panicked", "panic_type", fmt.Sprintf("%T", panicValue))
		return errResolverPanicked
	}
}

// writeErrors writes a refusal as standard GraphQL error JSON, {"errors":[{"message":...}]}, with the given
// status. Only fixed messages reach it, so no raw text can leak. strconv.Quote escapes the quotes and
// backslashes of a message, which is all a fixed message can hold, and it cannot fail, so the body is built
// from constant parts with no error branch.
func writeErrors(w http.ResponseWriter, status int, message string) {
	body := `{"errors":[{"message":` + strconv.Quote(message) + `}]}`
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := io.WriteString(w, body); err != nil {
		// The client has gone, so there is no one left to report the failure to.
		return
	}
}
