package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// The operations of the request safeguard scenarios.
const requestsHeaderDoc = `  - id: example-wiki.docs.one
    summary: Read one document with a constant header and a header slot.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
      - name: note
        type: Text
        in: query
        required: false
    headers:
      X-Example-Client: retriever
      X-Note: "{note}"
    response:
      fields:
        title:
          pointer: /title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
        expect:
          title: First document
`

const requestsQueryDoc = `  - id: example-wiki.docs.search
    summary: Search documents by a query text.
    access: read
    method: GET
    path: /docs
    params:
      - name: q
        type: Text
        in: query
        required: false
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          q: urgent
        response:
          status: 200
          body:
            items: [{id: doc-1}]
        expect:
          id: doc-1
`

const requestsOffsetDoc = `  - id: example-wiki.docs.page
    summary: List one page of documents by offset with a query text.
    access: read
    method: GET
    path: /docs
    params:
      - name: q
        type: Text
        in: query
        required: false
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
    pagination:
      style: offset
      max_pages: 5
      limit_param: limit
      offset_param: offset
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          q: urgent
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            items: [{id: doc-1}]
        expect:
          id: doc-1
`

const requestsPostReadDoc = `  - id: example-wiki.docs.note
    summary: Read one note sent as a POST body.
    access: read
    method: POST
    read_over_post: true
    path: /notes
    params:
      - name: title
        type: Text
        in: body
        required: true
    body:
      text: "{{title}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          title: First
        response:
          status: 200
          body:
            id: note-1
        expect:
          id: note-1
`

const requestsPathOp = `  - id: example-wiki.docs.one
    summary: Read one document.
    access: read
    method: GET
    path: /docs/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
        expect:
          title: First document
`

const (
	requestsOne    = "example-wiki.docs.one"
	requestsSearch = "example-wiki.docs.search"
	// requestsSlotText is a value with quotes, a line break, and text that looks like a slot.
	requestsSlotText = "He said \"hi\"\nand {{title}} again"
	// requestsReserved is a query value that holds reserved characters.
	requestsReserved = "a&b=c d/e?f#g"
)

// specLoad is what a scenario that only loads a spec holds: its document, what Validate returned, and the transport
// that the refused spec must never reach.
type specLoad struct {
	doc       string
	result    spec.Result
	transport *rebindTransport
}

// requestsHeaderNames returns the sorted header names of a request.
func requestsHeaderNames(h http.Header) []string {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// registerRequestSafeguardSteps binds the steps of request-safeguards.feature.
func (w *world) registerRequestSafeguardSteps(bind *bddsuite.Binder) {
	w.registerHeaderSteps(bind)
	w.registerPathAndQuerySteps(bind)
	w.registerBodyAndKeySteps(bind)
}

func (w *world) registerHeaderSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read and an environment with extra headers available$`, w.aReadWithExtraHeadersAvailable)
	bind.Then(`^the request holds only the declared headers, the accept header, and the authorization header$`, w.onlyTheReadHeaders)
	bind.Given(`^a validated read whose header slot takes a value with a line break$`, w.aReadHeaderWithALineBreak)
	bind.Then(`^the call is refused with an invalid header error and no request is sent$`, w.refusedAsAnInvalidHeader)
	bind.Given(`^a validated read with one constant header and one header slot that the caller leaves unset$`, w.aReadWithAnUnsetHeaderSlot)
	bind.Then(`^the constant header is sent as it is$`, w.theConstantHeaderIsSent)
	bind.Then(`^the unset header slot is left out of the request$`, w.theUnsetHeaderIsLeftOut)
}

func (w *world) registerPathAndQuerySteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose path slot takes the value (\.\./admin|a value with a line break|a value with a slash|a value with a percent sign)$`, w.aPathValueThatLeavesItsSegment)
	bind.Given(`^a validated read whose path slot takes a plain value$`, w.aPlainPathValue)
	bind.Then(`^the request path holds the value as one whole segment$`, w.thePathHoldsOneSegment)
	bind.Given(`^a validated read with a query parameter and a value that holds reserved characters$`, w.aQueryValueWithReservedCharacters)
	bind.Then(`^the query carries the value encoded and never spliced into the path$`, w.theQueryCarriesTheValue)
	bind.Given(`^a validated read with a declared query value and a paging value$`, w.aDeclaredQueryValueAndAPagingValue)
	bind.Then(`^the declared query value is encoded in the query$`, w.theDeclaredQueryValueIsEncoded)
	bind.Then(`^the paging value replaces the declared one$`, w.thePagingValueReplaces)
}

func (w *world) registerBodyAndKeySteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose body slot takes a value with quotes, a line break, and text that looks like a slot$`, w.aWriteBodyWithSlotText)
	bind.Then(`^the body carries the value as the text the caller gave$`, w.theBodyCarriesTheText)
	bind.Given(`^a spec whose read body holds a slot inside a longer text$`, w.aSlotInsideALongerText)
	bind.When(`^the caller loads the spec$`, w.loadsTheSpec)
	bind.Then(`^the load is refused and no request is sent$`, w.theLoadIsRefused)
	bind.Given(`^a validated read whose source answers with a redirect to another host$`, w.aReadRedirectedElsewhere)
	bind.Given(`^a validated read with a key and a replay of its example$`, w.aReadWithAKeyAndItsReplay)
	bind.Then(`^the key appears in the authorization header$`, w.theKeyIsInTheAuthorizationHeader)
	bind.Then(`^the key appears in no path, query, body, or other header$`, w.theKeyIsNowhereElse)
}

// succeedingRead keeps a read that must succeed.
func (w *world) succeedingRead(operations string, op contract.OperationID, args map[string]any, reply rebindReply) (*call, error) {
	c, err := w.prepare(operations, op, args, reply)
	if err != nil {
		return nil, err
	}
	c.succeeds = true
	return c, nil
}

func (w *world) aReadWithExtraHeadersAvailable() error {
	_, err := w.succeedingRead(readsListDoc, pagingByCursor, map[string]any{"limit": 20},
		pagingPage(pagingDocs(1, 1), map[string]any{"next_cursor": nil}))
	return err
}

func (w *world) onlyTheReadHeaders() error {
	return w.onlyExchange(func(sent wireExchange) error {
		got := strings.Join(requestsHeaderNames(sent.header), ",")
		if want := "Accept,Authorization,X-Example-Client"; got != want {
			return fmt.Errorf("the request holds headers %s, want %s", got, want)
		}
		return nil
	})
}

// headerRead keeps a read of the header operation with the arguments.
func (w *world) headerRead(args map[string]any) (*call, error) {
	return w.prepare(requestsHeaderDoc, requestsOne, args, timingTitleOK())
}

func (w *world) aReadHeaderWithALineBreak() error {
	_, err := w.headerRead(map[string]any{"id": "doc-1", "note": "line one\nline two"})
	return err
}

func (w *world) refusedAsAnInvalidHeader() error {
	return w.failsWithoutARequest(engine.ErrInvalidHeader)
}

func (w *world) aReadWithAnUnsetHeaderSlot() error {
	_, err := w.headerRead(map[string]any{"id": "doc-1"})
	return err
}

func (w *world) theConstantHeaderIsSent() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if got := sent.header.Get("X-Example-Client"); got != "retriever" {
			return fmt.Errorf("the constant header is %q, want retriever", got)
		}
		return nil
	})
}

func (w *world) theUnsetHeaderIsLeftOut() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if _, present := sent.header["X-Note"]; present {
			return errors.New("the unset header slot is sent, want it left out")
		}
		return nil
	})
}

// pathRead keeps a read whose path slot takes the value.
func (w *world) pathRead(value string) (*call, error) {
	return w.prepare(requestsPathOp, requestsOne, map[string]any{"id": value}, timingTitleOK())
}

func (w *world) aPathValueThatLeavesItsSegment(value string) error {
	values := map[string]string{
		"../admin":                    "../admin",
		"a value with a line break":   "a value with a line break\nx",
		"a value with a slash":        "a value with a slash/x",
		"a value with a percent sign": "a value with a percent sign %2e",
	}
	c, err := w.pathRead(values[value])
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrInvalidID
	return nil
}

func (w *world) aPlainPathValue() error {
	_, err := w.pathRead("doc-1")
	return err
}

func (w *world) thePathHoldsOneSegment() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if sent.path != "/v1/docs/doc-1" {
			return fmt.Errorf("the request path is %q, want the value as one whole segment", sent.path)
		}
		return nil
	})
}

func (w *world) aQueryValueWithReservedCharacters() error {
	_, err := w.prepare(requestsQueryDoc, requestsSearch, map[string]any{"q": requestsReserved},
		rebindJSON(http.StatusOK, `{"items":[]}`))
	return err
}

// onlyQuery runs check on the path and the query of the only request of each call.
func (w *world) onlyQuery(check func(path string, query url.Values) error) error {
	return w.onlyExchange(func(sent wireExchange) error {
		query, err := url.ParseQuery(sent.rawQuery)
		if err != nil {
			return err
		}
		return check(sent.path, query)
	})
}

func (w *world) theQueryCarriesTheValue() error {
	return w.onlyQuery(func(path string, query url.Values) error {
		if got := query.Get("q"); got != requestsReserved {
			return fmt.Errorf("the query carries %q, want the value as given", got)
		}
		if path != "/v1/docs" {
			return fmt.Errorf("the path is %q, want the path with no part of the value", path)
		}
		return nil
	})
}

func (w *world) aDeclaredQueryValueAndAPagingValue() error {
	_, err := w.prepare(requestsOffsetDoc, pagingByOffset, map[string]any{"q": "a b&c", "limit": 2, "offset": 99},
		pagingPage(pagingDocs(1, 1), nil))
	return err
}

func (w *world) theDeclaredQueryValueIsEncoded() error {
	return w.onlyQuery(func(_ string, query url.Values) error {
		if query.Get("q") != "a b&c" {
			return fmt.Errorf("the declared query value is %q, want it encoded and intact", query.Get("q"))
		}
		return nil
	})
}

func (w *world) thePagingValueReplaces() error {
	return w.onlyQuery(func(_ string, query url.Values) error {
		if got := query["offset"]; len(got) != 1 || got[0] != "99" {
			return fmt.Errorf("the offset is %v, want the one paging value 99", got)
		}
		return nil
	})
}

func (w *world) aWriteBodyWithSlotText() error {
	_, err := w.prepare(writesDocOp, wireCreate, map[string]any{"title": requestsSlotText},
		rebindJSON(http.StatusCreated, writesCreated))
	return err
}

func (w *world) theBodyCarriesTheText() error {
	return w.onlyBody(func(body map[string]any) error {
		if body["title"] != requestsSlotText {
			return fmt.Errorf("the body carries %q, want the text the caller gave", body["title"])
		}
		return nil
	})
}

func (w *world) aSlotInsideALongerText() error {
	doc, err := wireReplace(rebindHeader+requestsPostReadDoc, `      text: "{{title}}"`, `      text: "before {{title}} after"`)
	if err != nil {
		return err
	}
	w.load = &specLoad{doc: doc, transport: rebindReplies(rebindJSON(http.StatusOK, `{"id":"note-1"}`))}
	return nil
}

func (w *world) loadsTheSpec() error {
	if w.load == nil {
		return errors.New("the scenario prepared no spec to load")
	}
	w.load.result = spec.Validate([]byte(w.load.doc))
	return nil
}

func (w *world) theLoadIsRefused() error {
	if w.load == nil {
		return errors.New("the scenario loaded no spec")
	}
	res := w.load.result
	if !errors.Is(res.Err(), spec.ErrInvalid) {
		return fmt.Errorf("the error is %w, want the spec refusal", res.Err())
	}
	if res.Spec != nil {
		return errors.New("a spec model was returned for a document that is refused")
	}
	atBody := slices.ContainsFunc(res.Findings, func(f spec.Finding) bool {
		return f.Code == spec.CodeSpecInvalid && f.Path == "/operations/0/body/text"
	})
	if !atBody {
		return fmt.Errorf("the findings are %v, want a refusal at /operations/0/body/text", res.Findings)
	}
	if n := len(w.load.transport.seen()); n != 0 {
		return fmt.Errorf("the refused spec sent %d requests, want 0", n)
	}
	return nil
}

func (w *world) aReadRedirectedElsewhere() error {
	redirect := rebindReply{status: http.StatusFound, header: http.Header{"Location": {"https://elsewhere.example.test/docs/doc-1"}}}
	_, err := w.prepare(readsObjectDoc(""), requestsOne, map[string]any{"id": "doc-1"}, redirect)
	return err
}

func (w *world) aReadWithAKeyAndItsReplay() error {
	c, err := w.prepareStub(readsObjectDoc(""), requestsOne, map[string]any{"id": "doc-1"})
	if err != nil {
		return err
	}
	c.succeeds = true
	return nil
}

func (w *world) theKeyIsInTheAuthorizationHeader() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if !strings.Contains(sent.header.Get("Authorization"), rebindKey) {
			return errors.New("the key is not in the authorization header")
		}
		return nil
	})
}

func (w *world) theKeyIsNowhereElse() error {
	return w.onlyExchange(func(sent wireExchange) error {
		for name, values := range sent.header {
			if name != "Authorization" && strings.Contains(strings.Join(values, ","), rebindKey) {
				return fmt.Errorf("the key appears in header %s", name)
			}
		}
		if strings.Contains(sent.target, rebindKey) || strings.Contains(string(sent.body), rebindKey) {
			return errors.New("the key appears in the path, query, or body")
		}
		return nil
	})
}
