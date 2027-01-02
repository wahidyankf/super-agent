package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The operation of the key echo scenarios.
const replyEchoDoc = `  - id: example-wiki.docs.one
    summary: Read one document with a key echo.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      echo:
        param: id
        pointer: /id
      fields:
        title:
          pointer: /title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            id: doc-1
            title: First document
        expect:
          title: First document
`

const (
	// replyDefaultCap and replyLowCap are the default reply cap and the cap a scenario lowers it to, in bytes.
	replyDefaultCap = 10 << 20
	replyLowCap     = 256
	// replyDepth is a nesting depth past the cap, and replyNodes a node count above the token cap.
	replyDepth = 70
	replyNodes = 1 << 20
	// replyBudgetText is the size of one mapped text; two of them pass the output budget of one reply.
	replyBudgetText = 6 << 20
	// replyManyDigits is a number that no float holds without loss.
	replyManyDigits = "12345678901234567890123"
	// replyJSONEscape starts a JSON escape of one character by its code.
	replyJSONEscape = "\\u"
)

// replyTitleJSON returns a document reply of exactly the size in bytes.
func replyTitleJSON(size int) (string, error) {
	const prefix, suffix = `{"title":"`, `"}`
	pad := size - len(prefix) - len(suffix)
	if pad < 0 {
		return "", fmt.Errorf("the reply of %d bytes is too small", size)
	}
	body := prefix + strings.Repeat("a", pad) + suffix
	if len(body) != size {
		return "", fmt.Errorf("the reply is %d bytes, want %d", len(body), size)
	}
	return body, nil
}

// registerReplySafeguardSteps binds the steps of reply-safeguards-and-echo.feature.
func (w *world) registerReplySafeguardSteps(bind *bddsuite.Binder) {
	w.registerReplySizeSteps(bind)
	w.registerReplyContentSteps(bind)
	w.registerEchoSteps(bind)
}

func (w *world) registerReplySizeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read and a replay whose reply is one byte over the default cap$`, w.aReplyOverTheDefaultCap)
	bind.Given(`^a validated read whose spec lowers the reply cap$`, w.aLoweredReplyCap)
	bind.When(`^the caller runs the read with a reply of exactly the cap and then with one byte more$`, w.readsTwice)
	bind.Then(`^the first reply is read$`, w.theFirstReplyIsRead)
	bind.Then(`^the second fails with the reply-size error$`, w.theSecondReplyIsTooLarge)
	bind.Given(`^a validated read and a reply nested beyond the depth cap$`, w.aReplyNestedTooDeep)
	bind.Then(`^the read fails with an unexpected response and the engine does not panic$`, w.failsAsUnexpected)
	bind.Given(`^a validated read and a reply with a node count above the token cap$`, w.aReplyWithTooManyNodes)
	bind.Given(`^a validated read whose mapped text would exceed the output budget of one reply$`, w.aTextOverTheOutputBudget)
}

func (w *world) registerReplyContentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read and a reply that is (two JSON values one after another|text that is not JSON)$`, w.aReplyThatIsNotOneValue)
	bind.Given(`^a validated read whose reply text holds a bell, a null byte, and a line feed$`, w.aTextWithControlCharacters)
	bind.Then(`^the mapped text has no bell and no null byte$`, w.theTextHasNoBellAndNoNull)
	bind.Then(`^the mapped text keeps its line feed$`, w.theTextKeepsItsLineFeed)
	bind.Given(`^a validated list read and a hostile reply shape that the read must refuse$`, w.aHostileListShape)
	bind.Given(`^a validated read whose reply holds a number with many digits$`, w.aNumberWithManyDigits)
	bind.Then(`^the mapped field holds the exact number$`, w.theNumberIsExact)
}

func (w *world) registerEchoSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose reply echoes the request key and a transport error that carries the key$`, w.aKeyThatTheSourceEchoes)
	bind.Then(`^the reply holds no key$`, w.theReplyHoldsNoKey)
	bind.Given(`^a validated read with a key echo and a reply whose echo value equals the request argument$`, w.aMatchingEcho)
	bind.Then(`^the mapped record is returned$`, w.theMappedRecordIsReturned)
	bind.Given(`^a validated read with a key echo and a reply where the echo pointer (holds a different key|holds a number|holds no value)$`, w.aMismatchedEcho)
	bind.Then(`^the read fails with an unexpected response naming the echo path$`, w.failsAsUnexpectedNamingTheField)
	bind.Then(`^neither the request key nor the reply value is shown$`, w.noKeyIsShown)
	bind.Given(`^a hand-built model with a key echo on a list response$`, w.anEchoOnAList)
}

// documentReply keeps a read of one document with the extra fields, which gets the body.
func (w *world) documentReply(fields, body string) error {
	return w.preparing(readsObjectDoc(fields), requestsOne, map[string]any{"id": "doc-1"}, rebindJSON(http.StatusOK, body))
}

func (w *world) aReplyOverTheDefaultCap() error {
	return w.documentReply("", strings.Repeat(" ", replyDefaultCap+1))
}

func (w *world) aLoweredReplyCap() error {
	doc, err := wireReplace(rebindHeader+readsObjectDoc(""),
		"  timeout_seconds: 20\n", fmt.Sprintf("  timeout_seconds: 20\n  max_reply_bytes: %d\n", replyLowCap))
	if err != nil {
		return err
	}
	exact, exactErr := replyTitleJSON(replyLowCap)
	over, overErr := replyTitleJSON(replyLowCap + 1)
	if failure := errors.Join(exactErr, overErr); failure != nil {
		return failure
	}
	_, err = w.add(doc, requestsOne, map[string]any{"id": "doc-1"},
		rebindJSON(http.StatusOK, exact), rebindJSON(http.StatusOK, over))
	return err
}

// readsTwice runs each call twice on its one engine, and keeps the error of the second run apart.
func (w *world) readsTwice(ctx context.Context) error {
	return w.run(func(c *call) {
		c.record, c.err = c.eng.Read(ctx, c.op, contract.NewArgs(c.args))
		_, c.again = c.eng.Read(ctx, c.op, contract.NewArgs(c.args))
	})
}

func (w *world) theFirstReplyIsRead() error {
	return w.succeeded(func(c *call) error { return requested(c, 2) })
}

func (w *world) theSecondReplyIsTooLarge() error {
	return w.each(func(c *call) error {
		if !errors.Is(c.again, contract.ErrReplyTooLarge) {
			return fmt.Errorf("the reply one byte over the cap gives %w, want the reply-size error", c.again)
		}
		return nil
	})
}

func (w *world) aReplyNestedTooDeep() error {
	deep := `{"title":"First document","deep":` + strings.Repeat("[", replyDepth) + strings.Repeat("]", replyDepth) + "}"
	return w.documentReply("", deep)
}

func (w *world) aReplyWithTooManyNodes() error {
	return w.documentReply("", `{"title":"First document","items":[`+strings.Repeat("0,", replyNodes)+"0]}")
}

func (w *world) aReplyThatIsNotOneValue(shape string) error {
	bodies := map[string]string{
		"two JSON values one after another": `{"title":"a"}{"title":"b"}`,
		"text that is not JSON":             "not json at all",
	}
	return w.documentReply("", bodies[shape])
}

func (w *world) aTextWithControlCharacters() error {
	return w.documentReply("", `{"title":"a`+replyJSONEscape+"0007b"+replyJSONEscape+`0000c\nd"}`)
}

// mappedTitle runs check on the title of every record.
func (w *world) mappedTitle(check func(title string) error) error {
	return w.succeeded(func(c *call) error { return check(c.record.Str("title")) })
}

func (w *world) theTextHasNoBellAndNoNull() error {
	return w.mappedTitle(func(title string) error {
		if strings.ContainsRune(title, '\a') || strings.ContainsRune(title, 0) {
			return fmt.Errorf("the mapped text %q keeps a bell or a null byte", title)
		}
		return nil
	})
}

func (w *world) theTextKeepsItsLineFeed() error {
	return w.mappedTitle(func(title string) error {
		if !strings.Contains(title, "\n") {
			return fmt.Errorf("the mapped text %q lost its line feed", title)
		}
		return nil
	})
}

func (w *world) aHostileListShape() error {
	return w.preparing(readsListDoc, pagingByCursor, nil, rebindJSON(http.StatusOK, `{"items":{"id":"doc-1"},"next_cursor":null}`))
}

func (w *world) aTextOverTheOutputBudget() error {
	fields := "        body:\n          pointer: /body\n        second:\n          pointer: /body\n"
	return w.documentReply(fields, `{"title":"First document","body":"`+strings.Repeat("a", replyBudgetText)+`"}`)
}

func (w *world) aNumberWithManyDigits() error {
	return w.documentReply("        count:\n          pointer: /count\n",
		`{"title":"First document","count":`+replyManyDigits+"}")
}

func (w *world) theNumberIsExact() error {
	return w.succeeded(func(c *call) error {
		if got, _ := c.record.Get("count"); fmt.Sprint(got) != replyManyDigits {
			return fmt.Errorf("the field holds %v, want the exact number", got)
		}
		return nil
	})
}

// The step names two cases: a failing read, and a read whose reply echoes the key. The second is marked as one that
// succeeds, so each Then looks at its own.
func (w *world) aKeyThatTheSourceEchoes() error {
	failure := errors.New("the connection to the source failed with " + rebindKey)
	if err := w.preparing(readsObjectDoc(""), requestsOne, map[string]any{"id": "doc-1"}, rebindReply{err: failure}); err != nil {
		return err
	}
	echo, err := w.prepare(readsObjectDoc(""), requestsOne, map[string]any{"id": "doc-1"},
		rebindJSON(http.StatusOK, `{"title":"First document","echo":"`+rebindKey+`"}`))
	if err != nil {
		return err
	}
	echo.succeeds = true
	return nil
}

func (w *world) theReplyHoldsNoKey() error {
	checked := 0
	err := w.each(func(made *call) error {
		if !made.succeeds {
			return nil
		}
		checked++
		if made.err != nil {
			return fmt.Errorf("the read fails: %w", made.err)
		}
		if strings.Contains(fmt.Sprint(made.record.Fields()), rebindKey) {
			return errors.New("the record holds the key")
		}
		return nil
	})
	if err == nil && checked == 0 {
		return errors.New("the scenario has no reply to check")
	}
	return err
}

// echoRead keeps a read with a key echo, which gets the body.
func (w *world) echoRead(body string) (*call, error) {
	return w.prepare(replyEchoDoc, requestsOne, map[string]any{"id": "doc-1"}, rebindJSON(http.StatusOK, body))
}

func (w *world) aMatchingEcho() error {
	_, err := w.echoRead(`{"id":"doc-1","title":"First document"}`)
	return err
}

func (w *world) theMappedRecordIsReturned() error {
	return w.mappedTitle(func(title string) error {
		if title != "First document" {
			return fmt.Errorf("the record holds title %q, want the mapped record", title)
		}
		return nil
	})
}

func (w *world) aMismatchedEcho(reply string) error {
	bodies := map[string]string{
		"holds a different key": `{"id":"doc-2","title":"First document"}`,
		"holds a number":        `{"id":5,"title":"First document"}`,
		"holds no value":        `{"title":"First document"}`,
	}
	c, err := w.echoRead(bodies[reply])
	if err != nil {
		return err
	}
	c.named = "/id"
	return nil
}

func (w *world) noKeyIsShown() error {
	return w.each(func(c *call) error {
		return errors.Join(hides(c.err, "doc-1"), hides(c.err, "doc-2"))
	})
}

func (w *world) anEchoOnAList() error {
	return w.addFaultyBuild("a key echo on a list", rebindHeader+readsListDoc, func(op *spec.Operation) {
		op.Response.Echo = &spec.Echo{Param: "limit", Pointer: "/id"}
	})
}
