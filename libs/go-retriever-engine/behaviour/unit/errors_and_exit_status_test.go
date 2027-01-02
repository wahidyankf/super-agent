package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// registerErrorSteps binds the steps of errors-and-exit-status.feature.
func (w *world) registerErrorSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read of a source kind that fails with a known reason$`, w.aReadThatFailsWithAKnownReason)
	bind.Then(`^the failure carries the stable code for that source kind and reason$`, w.theFailureCarriesItsCode)
	bind.Given(`^a validated read whose host is refused by the network guard$`, w.aHostWithAPrivateAddress)
	bind.Then(`^the failure carries a code in the connector area$`, w.theCodeIsInTheConnectorArea)
	bind.Given(`^a failure of the kind (a timeout|a rate-limit wait|any other failure)$`, w.aFailureOfTheKind)
	bind.When(`^the caller reads the exit status of the failure$`, w.readsTheExitStatus)
	bind.Then(`^the exit status is (\d+)$`, w.theExitStatusIs)
}

// netDocumentReply keeps a read of the document of wireNetOps that gets the reply.
func (w *world) netDocumentReply(reply rebindReply) error {
	_, err := w.prepare(wireNetOps, wireNetGet, wireNetDocArgs(), reply)
	return err
}

func (w *world) aReadThatFailsWithAKnownReason() error {
	return w.netDocumentReply(rebindJSON(http.StatusNotFound, `{}`))
}

// codeIs checks the stable code of the failure of every call, which must be the target.
func (w *world) codeIs(target error, want string) error {
	return w.each(func(c *call) error {
		if got := engine.Code(rebindKind, c.err); got != want {
			return fmt.Errorf("code = %q, want %q", got, want)
		}
		return failed(c, target)
	})
}

func (w *world) theFailureCarriesItsCode() error {
	return w.codeIs(contract.ErrNotFound, "retriever.example-wiki.not_found")
}

func (w *world) theCodeIsInTheConnectorArea() error {
	if err := w.codeIs(engine.ErrNetworkRefused, "retriever.connector.network_refused"); err != nil {
		return err
	}
	return w.each(func(c *call) error {
		if code := engine.Code(rebindKind, c.err); !strings.HasPrefix(code, "retriever.connector.") {
			return fmt.Errorf("code = %q, want the connector area", code)
		}
		return nil
	})
}

func (w *world) aFailureOfTheKind(outcome string) error {
	return w.netDocumentReply(map[string]rebindReply{
		"a timeout":         {err: context.DeadlineExceeded},
		"a rate-limit wait": {status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"abc"}}},
		"any other failure": rebindJSON(http.StatusNotFound, `{}`),
	}[outcome])
}

func (w *world) readsTheExitStatus(ctx context.Context) error {
	if err := w.runsTheRead(ctx); err != nil {
		return err
	}
	return w.each(func(c *call) error {
		if c.err == nil {
			return errors.New("the read did not fail")
		}
		c.status = engine.ExitStatus(c.err)
		return nil
	})
}

func (w *world) theExitStatusIs(status int) error {
	if engine.ExitStatus(nil) != 0 {
		return errors.New("a nil error did not exit 0")
	}
	return w.each(func(c *call) error {
		if c.status != status {
			return fmt.Errorf("exit status = %d, want %d", c.status, status)
		}
		return nil
	})
}
