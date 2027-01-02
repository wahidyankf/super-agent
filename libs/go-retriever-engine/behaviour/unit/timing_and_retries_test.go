package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// errTimingWait is the error of a wait that a scenario cancels.
var errTimingWait = errors.New("the wait was cancelled")

// timingMinimumDelay is the least time the engine waits before a page after the first, and before a retry.
const timingMinimumDelay = 100 * time.Millisecond

// timingRetryAfter is a 429 reply with the Retry-After value, or with none when the value is empty.
func timingRetryAfter(value string) rebindReply {
	rep := rebindReply{status: http.StatusTooManyRequests}
	if value != "" {
		rep.header = http.Header{"Retry-After": {value}}
	}
	return rep
}

// timingTitleOK is the reply that succeeds a read of one document.
func timingTitleOK() rebindReply {
	return rebindJSON(http.StatusOK, `{"title":"First document"}`)
}

// registerTimingSteps binds the steps of timing-and-retries.feature.
func (w *world) registerTimingSteps(bind *bddsuite.Binder) {
	w.registerRetrySteps(bind)
	w.registerRateLimitSteps(bind)
	w.registerSpacingSteps(bind)
}

func (w *world) registerRetrySteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read and a replay that answers 429 with a Retry-After wait and then a success$`, w.aRetryThenSuccess)
	bind.Then(`^the read waits the Retry-After time before the second request$`, w.waitedBeforeTheSecondRequest)
	bind.Then(`^the result is mapped from the success$`, w.theResultIsTheSuccess)
	bind.Given(`^a validated read and a replay that answers 429 with a Retry-After wait of more than 60 seconds$`, w.aWaitOverSixtySeconds)
	bind.Then(`^the read fails with the retry-after-too-long error, which exits with status (\d+)$`, w.failsAsTooLongAWait)
	bind.Given(`^a validated read and a replay that answers 429 with no usable wait value$`, w.aRateLimitWithoutAWait)
	bind.Then(`^the read fails at once with the rate-limit error$`, w.failsAtOnceAsRateLimited)
}

func (w *world) registerRateLimitSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read and a source that keeps answering 429 with a usable wait$`, w.aSourceThatKeepsRateLimiting)
	bind.Then(`^the read stops after three waits$`, w.stoppedAfterThreeWaits)
	bind.Then(`^the read fails with the rate-limit error and exit status (\d+)$`, w.failsAsRateLimitedWithStatus)
	bind.Given(`^a validated read whose retry wait is cancelled$`, w.aCancelledWait)
	bind.Then(`^the read ends with the error of the cancelled wait$`, w.endsWithTheWaitError)
	bind.Given(`^a validated read whose spec lowers the time limit and a request that stalls$`, w.aStalledRead)
	bind.Then(`^the read fails as timed out with exit status (\d+)$`, w.failsAsTimedOutUnderTheLimit)
}

func (w *world) registerSpacingSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated single read and a replay that answers 429 with a short wait twice and then a success$`, w.twoShortWaits)
	bind.Then(`^the two waits are 100 ms each$`, w.theWaitsAreAsExpected)
	bind.Given(`^a validated single read and a replay that answers 429 with a wait longer than 100 ms$`, w.aLongWait)
	bind.Then(`^the retry waits the Retry-After time and nothing is added$`, w.theWaitsAreAsExpected)
	bind.Given(`^a validated (offset|cursor|page-all) read and a replay of several pages$`, w.aReadOfSeveralPages)
	bind.Then(`^the engine waits 100 ms before each page after the first$`, w.aWaitBeforeEachLaterPage)
	bind.Given(`^a validated page-all read and a replay that answers a page with a short 429 wait$`, w.aPageAllShortWait)
	bind.Then(`^the retried request waits the minimum delay of 100 ms$`, w.theWaitsAreAsExpected)
	bind.Given(`^a validated page-all read and a replay that answers a page with a 429 wait longer than 100 ms$`, w.aPageAllLongWait)
	bind.Then(`^the retried request waits the Retry-After time and nothing is added$`, w.theWaitsAreAsExpected)
}

// singleRead keeps a read of one document over the replies.
func (w *world) singleRead(replies ...rebindReply) (*call, error) {
	return w.prepare(readsObjectDoc(""), requestsOne, map[string]any{"id": "doc-1"}, replies...)
}

// waitingRead keeps a read of one document that must succeed with the waits.
func (w *world) waitingRead(waits string, replies ...rebindReply) error {
	c, err := w.singleRead(replies...)
	if err != nil {
		return err
	}
	c.succeeds, c.wantWaits = true, waits
	return nil
}

// waitsAre checks the waits that the engine asked its clock for.
func waitsAre(c *call, want string) error {
	if got := fmt.Sprint(c.clock.recordedWaits()); want == "" || got != want {
		return fmt.Errorf("the waits are %s, want %s", got, want)
	}
	return nil
}

func (w *world) theWaitsAreAsExpected() error {
	return w.succeeded(func(c *call) error { return waitsAre(c, c.wantWaits) })
}

func (w *world) aRetryThenSuccess() error {
	return w.waitingRead("[1s]", timingRetryAfter("1"), timingTitleOK())
}

func (w *world) waitedBeforeTheSecondRequest() error {
	return w.succeeded(func(c *call) error {
		if err := requested(c, 2); err != nil {
			return err
		}
		return waitsAre(c, c.wantWaits)
	})
}

func (w *world) theResultIsTheSuccess() error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str("title"); got != "First document" {
			return fmt.Errorf("the title is %q, want the mapped success", got)
		}
		return nil
	})
}

func (w *world) aWaitOverSixtySeconds() error {
	_, err := w.singleRead(timingRetryAfter("61"), timingTitleOK())
	return err
}

// failsWithoutWaiting checks the error of every call, and that the engine asked for no wait.
func (w *world) failsWithoutWaiting(target error) error {
	return w.each(func(c *call) error {
		if err := failed(c, target); err != nil {
			return err
		}
		return waitsAre(c, "[]")
	})
}

// exitsWith checks the exit status of the error of every call.
func (w *world) exitsWith(status int) error {
	return w.each(func(c *call) error {
		if got := engine.ExitStatus(c.err); got != status {
			return fmt.Errorf("exit status = %d (err %w), want %d", got, c.err, status)
		}
		return nil
	})
}

func (w *world) failsAsTooLongAWait(status int) error {
	if err := w.failsWithoutWaiting(contract.ErrRetryAfterTooLong); err != nil {
		return err
	}
	return w.exitsWith(status)
}

func (w *world) aRateLimitWithoutAWait() error {
	_, err := w.singleRead(timingRetryAfter(""), timingTitleOK())
	return err
}

func (w *world) failsAtOnceAsRateLimited() error {
	return w.failsWithoutWaiting(contract.ErrSourceRateLimited)
}

func (w *world) aSourceThatKeepsRateLimiting() error {
	_, err := w.singleRead(timingRetryAfter("1"))
	return err
}

func (w *world) stoppedAfterThreeWaits() error {
	return w.each(func(c *call) error {
		if err := requested(c, 4); err != nil {
			return err
		}
		return waitsAre(c, "[1s 1s 1s]")
	})
}

func (w *world) failsAsRateLimitedWithStatus(status int) error {
	if err := w.failsWith(contract.ErrSourceRateLimited); err != nil {
		return err
	}
	return w.exitsWith(status)
}

func (w *world) aCancelledWait() error {
	c, err := w.singleRead(timingRetryAfter("1"), timingTitleOK())
	if err != nil {
		return err
	}
	c.clock.sleepErr = errTimingWait
	return nil
}

func (w *world) endsWithTheWaitError() error {
	return w.failsWith(errTimingWait)
}

func (w *world) aStalledRead() error {
	doc, err := wireReplace(rebindHeader+readsObjectDoc(""), "timeout_seconds: 20", "timeout_seconds: 1")
	if err != nil {
		return err
	}
	c, err := w.add(doc, requestsOne, map[string]any{"id": "doc-1"}, rebindReply{stall: true})
	if err != nil {
		return err
	}
	c.clock.expired = true
	return nil
}

func (w *world) failsAsTimedOutUnderTheLimit(status int) error {
	if err := w.exitsWith(status); err != nil {
		return err
	}
	return w.each(func(c *call) error {
		if got := fmt.Sprint(c.clock.recordedLimits()); got != "[1s]" {
			return fmt.Errorf("the time limits are %s, want the lowered limit of one second", got)
		}
		return nil
	})
}

func (w *world) twoShortWaits() error {
	return w.waitingRead("[100ms 100ms]", timingRetryAfter("0"), timingRetryAfter("0"), timingTitleOK())
}

func (w *world) aLongWait() error {
	return w.waitingRead("[2s]", timingRetryAfter("2"), timingTitleOK())
}

func (w *world) aReadOfSeveralPages(paging string) error {
	var err error
	switch paging {
	case "offset":
		_, err = w.prepare(pagingOffsetOp, pagingByOffset, map[string]any{"limit": 2}, pagingThreePages()...)
	case "cursor":
		_, err = w.prepare(pagingCursorOp, pagingByCursor, nil,
			pagingPage([]string{"doc-1"}, map[string]any{"next_cursor": "c2"}),
			pagingPage([]string{"doc-2"}, map[string]any{"next_cursor": "c3"}),
			pagingPage([]string{"doc-3"}, map[string]any{"next_cursor": nil}))
	case "page-all":
		_, err = w.prepare(pagingPageAllOp, pagingByPage, nil, pagingThreePages()...)
	}
	return err
}

func (w *world) aWaitBeforeEachLaterPage() error {
	return w.succeeded(func(c *call) error {
		waits, sent := c.clock.recordedWaits(), len(c.requests())
		if sent < 2 || len(waits) != sent-1 {
			return fmt.Errorf("%d waits for %d pages, want one wait before each page after the first", len(waits), sent)
		}
		for i, wait := range waits {
			if wait != timingMinimumDelay {
				return fmt.Errorf("wait %d is %v, want 100ms", i, wait)
			}
		}
		return nil
	})
}

// pageAllRetry keeps a page-all read whose second page is first refused with the Retry-After value.
func (w *world) pageAllRetry(after, waits string) error {
	c, err := w.prepare(pagingPageAllOp, pagingByPage, nil,
		pagingPage(pagingDocs(1, 2), nil), timingRetryAfter(after), pagingPage(pagingDocs(3, 3), nil))
	if err != nil {
		return err
	}
	c.wantWaits = waits
	return nil
}

func (w *world) aPageAllShortWait() error {
	return w.pageAllRetry("0", "[100ms 100ms]")
}

func (w *world) aPageAllLongWait() error {
	return w.pageAllRetry("2", "[100ms 2s]")
}
