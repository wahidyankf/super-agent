package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The operations of the paging scenarios, one for each way of paging.
const pagingOffsetOp = `  - id: example-wiki.docs.page
    summary: List one page of documents by offset.
    access: read
    method: GET
    path: /docs/page
    params:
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
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const pagingCursorOp = `  - id: example-wiki.docs.list
    summary: List documents by cursor.
    access: read
    method: GET
    path: /docs
    params:
      - name: cursor
        type: ID
        in: query
        required: false
      - name: limit
        type: Limit
        in: query
        required: false
        default: 20
    pagination:
      style: cursor
      max_pages: 5
      cursor_param: cursor
      next_pointer: /next_cursor
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 20
        response:
          status: 200
          body:
            items:
              - id: doc-1
            next_cursor: null
        expect:
          id: doc-1
`

const pagingPageAllOp = `  - id: example-wiki.docs.all
    summary: List every document, page by page.
    access: read
    method: GET
    path: /docs
    pagination:
      style: page-all
      max_pages: 5
      page_size: 2
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const pagingPageAllBodyOp = `  - id: example-wiki.docs.search
    summary: Search documents by a filter, page by page.
    access: read
    method: POST
    read_over_post: true
    path: /docs/search
    params:
      - name: filter
        type: Text
        in: body
        required: false
    body:
      filter: "{{filter}}"
      limit: 99
    pagination:
      style: page-all
      in: body
      max_pages: 5
      page_size: 2
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          filter: active
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const pagingBodyOffsetOp = `  - id: example-wiki.docs.search
    summary: Search documents by offset in the body.
    access: read
    method: POST
    read_over_post: true
    path: /docs/search
    params:
      - name: limit
        type: Limit
        in: body
        required: false
        default: 2
      - name: offset
        type: Offset
        in: body
        required: false
        default: 0
    body:
      limit: "{{limit}}"
      offset: "{{offset}}"
    pagination:
      style: offset
      in: body
      max_pages: 20
      limit_param: limit
      offset_param: offset
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 2
          offset: 0
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const pagingBodyCursorOp = `  - id: example-wiki.docs.search
    summary: Search documents by cursor in the body.
    access: read
    method: POST
    read_over_post: true
    path: /docs/search
    params:
      - name: cursor
        type: ID
        in: body
        required: false
      - name: limit
        type: Limit
        in: body
        required: false
        default: 2
    body:
      cursor: "{{cursor}}"
      limit: "{{limit}}"
    pagination:
      style: cursor
      in: body
      max_pages: 5
      cursor_param: cursor
      next_pointer: /next_cursor
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 2
        response:
          status: 200
          body:
            items:
              - id: doc-1
            next_cursor: null
        expect:
          id: doc-1
`

const pagingTruncatedOp = `  - id: example-wiki.docs.list
    summary: List documents by cursor, with the page-end rule.
    access: read
    method: GET
    path: /docs
    params:
      - name: cursor
        type: ID
        in: query
        required: false
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
    pagination:
      style: cursor
      max_pages: 5
      cursor_param: cursor
      next_pointer: /next_cursor
      last_pointer: /isLast
      cut_to_limit: limit
    response:
      items: /items
      truncated:
        token: /next_token
        last: /isLast
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 2
        response:
          status: 200
          body:
            items:
              - id: doc-1
            isLast: true
        expect:
          id: doc-1
`

const (
	pagingByOffset = "example-wiki.docs.page"
	pagingByCursor = "example-wiki.docs.list"
	pagingByPage   = "example-wiki.docs.all"
	pagingBySearch = "example-wiki.docs.search"
	// pagingOffsetKey is the line of the offset operation after which pagingPageEnd adds a page-end rule.
	pagingOffsetKey = "      offset_param: offset\n"
	pagingPageEnd   = pagingOffsetKey + "      last_pointer: /isLast\n      cut_to_limit: limit\n"
)

// pagingVary returns the operation with one part of it changed.
func pagingVary(doc string, changes ...string) (string, error) {
	var err error
	for i := 0; i+1 < len(changes) && err == nil; i += 2 {
		doc, err = wireReplace(doc, changes[i], changes[i+1])
	}
	return doc, err
}

// pagingPage returns one page of items with the extra members of the reply.
func pagingPage(ids []string, extra map[string]any) rebindReply {
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		items = append(items, map[string]any{"id": id})
	}
	body := map[string]any{"items": items}
	maps.Copy(body, extra)
	raw, _ := json.Marshal(body) //nolint:errcheck,errchkjson // a map of strings and lists always encodes
	return rebindJSON(http.StatusOK, string(raw))
}

// pagingDocs returns the document IDs from the first number to the last.
func pagingDocs(from, to int) []string {
	var ids []string
	for i := from; i <= to; i++ {
		ids = append(ids, fmt.Sprintf("doc-%d", i))
	}
	return ids
}

// pagingFullPage returns the full page of two items with the given index.
func pagingFullPage(n int) rebindReply {
	return pagingPage(pagingDocs(2*n+1, 2*n+2), nil)
}

// pagingEndless answers every request with the next full page.
func pagingEndless() *rebindTransport {
	return rebindFunc(func(n int, _ rebindRequest) rebindReply { return pagingFullPage(n) })
}

// pagingThreePages are two full pages of two items and one short page.
func pagingThreePages() []rebindReply {
	return []rebindReply{
		pagingPage(pagingDocs(1, 2), nil),
		pagingPage(pagingDocs(3, 4), nil),
		pagingPage(pagingDocs(5, 5), nil),
	}
}

// pagingOffsets are the offsets that the requests of the three pages ask for.
func pagingOffsets(offsets ...string) []map[string]string {
	sent := make([]map[string]string, 0, len(offsets))
	for _, offset := range offsets {
		sent = append(sent, map[string]string{"offset": offset})
	}
	return sent
}

// pagedCall keeps a read of the operations over the transport.
func (w *world) pagedCall(operations string, op contract.OperationID, args map[string]any, transport *rebindTransport) (*call, error) {
	model, err := rebindSpec(operations)
	if err != nil {
		return nil, err
	}
	return w.addModel(model, op, args, transport)
}

// registerPagingSteps binds the steps of paging.feature.
func (w *world) registerPagingSteps(bind *bddsuite.Binder) {
	w.registerOffsetSteps(bind)
	w.registerCursorSteps(bind)
	w.registerPageAllSteps(bind)
	w.registerBodyPagingSteps(bind)
	w.registerPageEndSteps(bind)
}

func (w *world) registerOffsetSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated offset read and a replay of three pages, the last one short$`, w.anOffsetReadOfThreePages)
	bind.Then(`^the result holds the items of all three pages$`, w.theItemsOfAllThreePages)
	bind.Given(`^a validated offset read whose spec lowers the page cap and a source with more full pages$`, w.anOffsetReadWithALowPageCap)
	bind.Then(`^the read returns only the pages within the cap$`, w.onlyThePagesWithinTheCap)
	bind.Then(`^the result says that more rows exist$`, w.moreRowsExist)
	bind.Given(`^a validated (cursor|offset) read whose (first page|second page) fails$`, w.aPagedReadWithAFailingPage)
	bind.Then(`^the read returns the error of the failed page$`, w.theErrorOfTheFailedPage)
	bind.Then(`^no later page is requested$`, w.noLaterPageIsRequested)
	bind.Given(`^a validated (offset|cursor) read whose page holds items that are not a list$`, w.aPageWithoutAList)
	bind.Given(`^a validated offset read whose page size has no value$`, w.anOffsetReadWithoutAPageSize)
}

func (w *world) registerCursorSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated cursor read and a replay of two pages, the second one ending the cursor$`, w.aCursorReadOfTwoPages)
	bind.Then(`^the result holds the items of both pages$`, w.theItemsOfBothPages)
	bind.Then(`^no continuation is reported$`, w.noContinuation)
	bind.Given(`^a validated cursor read and a source that always returns another cursor$`, w.anEndlessCursor)
	bind.Then(`^the read stops at the page cap$`, w.theReadStopsAtThePageCap)
	bind.Then(`^the result reports no continuation$`, w.noContinuation)
	bind.Given(`^a validated cursor read whose source sends the next cursor as a whole number$`, w.aCursorThatIsAWholeNumber)
	bind.Then(`^the read follows the cursor to the next page$`, w.theReadFollowsTheCursor)
	bind.Given(`^a validated cursor read whose next cursor is an object$`, w.aCursorThatIsAnObject)
}

func (w *world) registerPageAllSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated page-all read and a replay of two full pages and one short page$`, w.aPageAllReadOfThreePages)
	bind.Given(`^a validated page-all read whose source keeps returning full pages past the cap of three$`, w.aPageAllReadPastItsCap)
	bind.Then(`^the read fails with the page-cap error after three pages$`, w.failsAtThePageCap)
	bind.Given(`^a validated page-all read whose page holds items that are not a list$`, w.aPageAllPageWithoutAList)
	bind.Then(`^the read fails with an unexpected response and returns no items$`, w.unexpectedWithoutItems)
	bind.Given(`^a validated page-all read with no body location and a replay of two query pages$`, w.aPageAllReadInTheQuery)
	bind.Then(`^each request carries the fixed offset and limit as query parameters$`, w.theRequestsCarryThePagingKeys)
	bind.Given(`^a validated page-all read with a declared filter and a declared limit in its body$`, w.aPageAllBodyRead)
	bind.Then(`^the body carries the declared filter$`, w.theBodyCarriesTheFilter)
	bind.Then(`^the paging keys replace the declared limit$`, w.thePagingKeysReplaceTheLimit)
	bind.Given(`^a hand-built page-all model whose page size has no value$`, w.aPageAllModelWithoutAPageSize)
}

func (w *world) registerBodyPagingSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated body offset read and a replay of 25 full pages against a cap of 20$`, w.aBodyOffsetReadPastItsCap)
	bind.Then(`^the read returns the first 20 pages$`, w.theFirstTwentyPages)
	bind.Then(`^the continuation names offset (\d+)$`, w.theContinuationNamesOffset)
	bind.Given(`^a validated body cursor read whose source returns the cursor it was sent$`, w.aBodyCursorThatEchoes)
	bind.Then(`^the read stops after the second page$`, w.twoRequestsAnswerTheRead)
	bind.Given(`^a validated body cursor read and a replay of two pages, the last one ending the read$`, w.aBodyCursorReadOfTwoPages)
	bind.Then(`^the second request carries the cursor of the second page in its body$`, w.theSecondBodyCarriesTheCursor)
	bind.Given(`^a validated body offset read whose offset is 2\^31$`, w.aBodyOffsetAtTheIntegerCap)
}

func (w *world) registerPageEndSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read with a page-end pointer and a full page whose last flag is true$`, w.aFullLastPage)
	bind.Then(`^one request answers the read$`, w.oneRequestAnswersTheRead)
	bind.Given(`^a validated read with a page-end pointer and a page with no last flag$`, w.aPageWithoutALastFlag)
	bind.Given(`^a validated offset read whose page-end pointer holds a last value that is not a bool$`, w.aLastFlagThatIsNotABool)
	bind.Then(`^the read fails with an unexpected response naming the pointer path$`, w.failsAsUnexpectedNamingTheField)
	bind.Given(`^a validated read with a limit of two and a page of three items$`, w.aPageOverTheLimit)
	bind.Then(`^the result holds the first two items$`, w.theFirstItems)
	bind.Then(`^the read claims a further page$`, w.moreRowsExist)
	w.registerTruncationSteps(bind)
}

func (w *world) registerTruncationSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated cursor read with a limit and a page of more items than the limit with no token$`, w.aCursorPageOverTheLimit)
	bind.Then(`^the result holds the first items of the page$`, w.theFirstItems)
	bind.Then(`^each item is marked truncated$`, w.eachItemIsTruncated)
	bind.Given(`^a validated read with a truncated field and a page whose token is set and whose last flag is false$`, w.aPageWithAToken)
	bind.Then(`^each item of the page is marked truncated$`, w.eachItemIsTruncated)
	bind.Given(`^a validated read with a truncated field and a page with no token$`, w.aPageWithoutAToken)
	bind.Then(`^each item of the page is not marked truncated$`, w.noItemIsTruncated)
	bind.Given(`^a validated read with a truncated field and a page whose token or last flag has the wrong shape$`, w.aTokenOrLastFlagOfTheWrongShape)
}

func (w *world) anOffsetReadOfThreePages() error {
	c, err := w.pagedCall(pagingOffsetOp, pagingByOffset, map[string]any{"limit": 2}, rebindReplies(pagingThreePages()...))
	if err != nil {
		return err
	}
	c.wantIDs, c.wantSent = pagingDocs(1, 5), pagingOffsets("0", "2", "4")
	return nil
}

// listHolds checks the IDs of the items in order, and each request's query keys that the Given expects.
func listHolds(made *call) error {
	if len(made.wantIDs) == 0 {
		return errors.New("the scenario expects no item")
	}
	if got := rebindIDs(made.record); !slices.Equal(got, made.wantIDs) {
		return fmt.Errorf("the items are %v, want %v", got, made.wantIDs)
	}
	return queriesHold(made)
}

// queriesHold checks the count of requests and the query keys of each against what the Given expects.
func queriesHold(made *call) error {
	sent := made.requests()
	if made.wantSent == nil {
		return nil
	}
	if len(sent) != len(made.wantSent) {
		return fmt.Errorf("the read sent %d requests, want %d", len(sent), len(made.wantSent))
	}
	for index, want := range made.wantSent {
		query, err := url.ParseQuery(sent[index].rawQuery)
		if err != nil {
			return err
		}
		for key, value := range want {
			if got := query.Get(key); got != value {
				return fmt.Errorf("request %d carries %s %q, want %q", index, key, got, value)
			}
		}
	}
	return nil
}

func (w *world) theItemsOfAllThreePages() error {
	return w.succeeded(listHolds)
}

func (w *world) theItemsOfBothPages() error {
	return w.succeeded(listHolds)
}

func (w *world) theFirstItems() error {
	return w.succeeded(listHolds)
}

// requested checks that the read succeeded and sent the number of requests.
func requested(c *call, want int) error {
	if n := len(c.requests()); n != want {
		return fmt.Errorf("the read sent %d requests, want %d", n, want)
	}
	return nil
}

func (w *world) anOffsetReadWithALowPageCap() error {
	doc, err := pagingVary(pagingOffsetOp, "max_pages: 5", "max_pages: 2")
	if err != nil {
		return err
	}
	_, err = w.pagedCall(doc, pagingByOffset, map[string]any{"limit": 2}, pagingEndless())
	return err
}

func (w *world) onlyThePagesWithinTheCap() error {
	return w.succeeded(func(c *call) error {
		if got := len(c.record.Items()); got != 4 {
			return fmt.Errorf("%d items, want the 4 items of the 2 pages", got)
		}
		return requested(c, 2)
	})
}

func (w *world) moreRowsExist() error {
	return w.succeeded(func(c *call) error {
		if page, ok := c.record.Page(); !ok || !page.HasMore {
			return errors.New("the result claims no further page, want more rows")
		}
		return nil
	})
}

// noContinuation checks that the result continues nowhere: it reports no page at all, or, for a read with a page-end
// rule, a page that claims no further one.
func (w *world) noContinuation() error {
	return w.succeeded(func(c *call) error {
		page, reported := c.record.Page()
		if c.lastPage {
			if !reported || page.HasMore {
				return errors.New("the read claims a further page, or reports no page, want a last page")
			}
			return nil
		}
		if reported {
			return errors.New("a continuation is reported, want none")
		}
		return nil
	})
}

// pagedOp returns the operation, its ID, and the arguments of a read by the style.
func pagedOp(style string) (string, contract.OperationID, map[string]any) {
	if style == "cursor" {
		return pagingCursorOp, pagingByCursor, nil
	}
	return pagingOffsetOp, pagingByOffset, map[string]any{"limit": 2}
}

func (w *world) aPagedReadWithAFailingPage(style, page string) error {
	failAt := map[string]int{"first page": 0, "second page": 1}[page]
	operations, op, args := pagedOp(style)
	made, err := w.pagedCall(operations, op, args, rebindFunc(func(count int, _ rebindRequest) rebindReply {
		if count == failAt {
			return rebindJSON(http.StatusInternalServerError, "")
		}
		if style == "cursor" {
			return pagingPage(pagingDocs(1, 1), map[string]any{"next_cursor": "c1"})
		}
		return pagingFullPage(count)
	}))
	if err != nil {
		return err
	}
	made.wantRequests = failAt + 1
	return nil
}

func (w *world) theErrorOfTheFailedPage() error {
	return w.failsWith(contract.ErrUpstreamFailure)
}

func (w *world) noLaterPageIsRequested() error {
	return w.each(func(c *call) error { return requested(c, c.wantRequests) })
}

func (w *world) aPageWithoutAList(style string) error {
	operations, op, args := pagedOp(style)
	_, err := w.pagedCall(operations, op, args, rebindReplies(rebindJSON(http.StatusOK, `{"items": "not a list"}`)))
	return err
}

func (w *world) anOffsetReadWithoutAPageSize() error {
	doc, err := pagingVary(pagingOffsetOp, "        default: 2\n      - name: offset", "      - name: offset")
	if err != nil {
		return err
	}
	c, err := w.pagedCall(doc, pagingByOffset, map[string]any{"offset": 0}, rebindReplies(pagingPage(pagingDocs(1, 2), nil)))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrInvalidLimit
	return nil
}

// cursorRead keeps a cursor read over the replies.
func (w *world) cursorRead(replies ...rebindReply) (*call, error) {
	return w.pagedCall(pagingCursorOp, pagingByCursor, nil, rebindReplies(replies...))
}

func (w *world) aCursorReadOfTwoPages() error {
	made, err := w.cursorRead(
		pagingPage([]string{"doc-1"}, map[string]any{"next_cursor": "c2"}),
		pagingPage([]string{"doc-2"}, map[string]any{"next_cursor": nil}),
	)
	if err != nil {
		return err
	}
	made.wantIDs, made.wantSent = []string{"doc-1", "doc-2"}, []map[string]string{{}, {"cursor": "c2"}}
	return nil
}

func (w *world) anEndlessCursor() error {
	_, err := w.pagedCall(pagingCursorOp, pagingByCursor, nil, rebindFunc(func(n int, _ rebindRequest) rebindReply {
		return pagingPage(pagingDocs(n+1, n+1), map[string]any{"next_cursor": fmt.Sprintf("c%d", n+1)})
	}))
	return err
}

func (w *world) theReadStopsAtThePageCap() error {
	return w.succeeded(func(c *call) error { return requested(c, 5) })
}

func (w *world) aCursorThatIsAWholeNumber() error {
	made, err := w.cursorRead(
		pagingPage([]string{"doc-1"}, map[string]any{"next_cursor": 42}),
		pagingPage([]string{"doc-2"}, nil),
	)
	if err != nil {
		return err
	}
	made.wantSent = []map[string]string{{}, {"cursor": "42"}}
	return nil
}

func (w *world) theReadFollowsTheCursor() error {
	return w.succeeded(func(c *call) error {
		if c.wantSent == nil {
			return errors.New("the scenario expects no request")
		}
		return queriesHold(c)
	})
}

func (w *world) aCursorThatIsAnObject() error {
	_, err := w.cursorRead(pagingPage([]string{"doc-1"}, map[string]any{"next_cursor": map[string]any{"value": "c2"}}))
	return err
}

func (w *world) aPageAllReadOfThreePages() error {
	c, err := w.pagedCall(pagingPageAllOp, pagingByPage, nil, rebindReplies(pagingThreePages()...))
	if err != nil {
		return err
	}
	c.wantIDs = pagingDocs(1, 5)
	return nil
}

func (w *world) aPageAllReadPastItsCap() error {
	doc, err := pagingVary(pagingPageAllOp, "max_pages: 5", "max_pages: 3")
	if err != nil {
		return err
	}
	_, err = w.pagedCall(doc, pagingByPage, nil, pagingEndless())
	return err
}

func (w *world) failsAtThePageCap() error {
	if err := w.failsWith(contract.ErrPageCapReached); err != nil {
		return err
	}
	return w.sends(3)
}

func (w *world) aPageAllPageWithoutAList() error {
	_, err := w.pagedCall(pagingPageAllOp, pagingByPage, nil,
		rebindReplies(pagingPage(pagingDocs(1, 2), nil), rebindJSON(http.StatusOK, `{"items": 7}`)))
	return err
}

func (w *world) unexpectedWithoutItems() error {
	return w.each(func(c *call) error {
		if n := len(c.record.Items()); n != 0 {
			return fmt.Errorf("%d items are returned, want none", n)
		}
		return failed(c, contract.ErrUnexpectedResponse)
	})
}

func (w *world) aPageAllReadInTheQuery() error {
	made, err := w.pagedCall(pagingPageAllOp, pagingByPage, nil,
		rebindReplies(pagingPage(pagingDocs(1, 2), nil), pagingPage(pagingDocs(3, 3), nil)))
	if err != nil {
		return err
	}
	made.wantIDs = pagingDocs(1, 3)
	made.wantSent = []map[string]string{{"limit": "2", "offset": "0"}, {"limit": "2", "offset": "2"}}
	return nil
}

func (w *world) theRequestsCarryThePagingKeys() error {
	return w.succeeded(func(c *call) error {
		if len(c.wantSent) == 0 {
			return errors.New("the scenario expects no request")
		}
		return queriesHold(c)
	})
}

func (w *world) aPageAllBodyRead() error {
	_, err := w.pagedCall(pagingPageAllBodyOp, pagingBySearch, map[string]any{"filter": "active"},
		rebindReplies(pagingPage(pagingDocs(1, 1), nil)))
	return err
}

// sentBody returns the JSON body of the request with the given index, out of the number of requests.
func sentBody(c *call, index, count int) (map[string]any, error) {
	if err := requested(c, count); err != nil {
		return nil, err
	}
	var body map[string]any
	if err := json.Unmarshal(c.requests()[index].body, &body); err != nil {
		return nil, fmt.Errorf("the body is not JSON: %w", err)
	}
	return body, nil
}

// onlyBody runs check on the body of the only request of each call.
func (w *world) onlyBody(check func(body map[string]any) error) error {
	return w.succeeded(func(c *call) error {
		body, err := sentBody(c, 0, 1)
		if err != nil {
			return err
		}
		return check(body)
	})
}

func (w *world) theBodyCarriesTheFilter() error {
	return w.onlyBody(func(body map[string]any) error {
		if body["filter"] != "active" {
			return fmt.Errorf("the body filter is %v, want the declared filter", body["filter"])
		}
		return nil
	})
}

func (w *world) thePagingKeysReplaceTheLimit() error {
	return w.onlyBody(func(body map[string]any) error {
		if body["limit"] != float64(2) || body["offset"] != float64(0) {
			return fmt.Errorf("the body carries limit %v and offset %v, want the paging keys 2 and 0", body["limit"], body["offset"])
		}
		return nil
	})
}

func (w *world) aPageAllModelWithoutAPageSize() error {
	model, err := rebindSpec(pagingPageAllOp)
	if err != nil {
		return err
	}
	model.Operations[0].Pagination.PageSize = 0
	c, err := w.addModel(model, pagingByPage, nil, rebindReplies(pagingPage(pagingDocs(1, 2), nil)))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrInvalidLimit
	return nil
}

func (w *world) aBodyOffsetReadPastItsCap() error {
	_, err := w.pagedCall(pagingBodyOffsetOp, pagingBySearch, map[string]any{"limit": 2}, pagingEndless())
	return err
}

func (w *world) theFirstTwentyPages() error {
	return w.succeeded(func(made *call) error {
		last, err := sentBody(made, 19, 20)
		if err != nil {
			return err
		}
		if last["offset"] != float64(38) {
			return fmt.Errorf("the last page asks offset %v, want 38", last["offset"])
		}
		if got := len(made.record.Items()); got != 40 {
			return fmt.Errorf("%d items, want the items of the first 20 pages", got)
		}
		return nil
	})
}

func (w *world) theContinuationNamesOffset(offset int) error {
	return w.succeeded(func(c *call) error {
		if page, ok := c.record.Page(); !ok || page.NextOffset != offset {
			return fmt.Errorf("the continuation names offset %d, want %d", page.NextOffset, offset)
		}
		return nil
	})
}

// bodyCursorRead keeps a body cursor read of two pages, whose second page sends the given next cursor.
func (w *world) bodyCursorRead(next any) error {
	_, err := w.pagedCall(pagingBodyCursorOp, pagingBySearch, nil, rebindReplies(
		pagingPage([]string{"doc-1"}, map[string]any{"next_cursor": "c1"}),
		pagingPage([]string{"doc-2"}, map[string]any{"next_cursor": next}),
	))
	return err
}

func (w *world) aBodyCursorThatEchoes() error {
	return w.bodyCursorRead("c1")
}

func (w *world) aBodyCursorReadOfTwoPages() error {
	return w.bodyCursorRead(nil)
}

func (w *world) twoRequestsAnswerTheRead() error {
	return w.succeeded(func(c *call) error { return requested(c, 2) })
}

func (w *world) theSecondBodyCarriesTheCursor() error {
	return w.succeeded(func(made *call) error {
		second, err := sentBody(made, 1, 2)
		if err != nil {
			return err
		}
		if second["cursor"] != "c1" {
			return fmt.Errorf("the second body carries cursor %v, want c1", second["cursor"])
		}
		if n := len(made.record.Items()); n != 2 {
			return fmt.Errorf("the read holds %d items, want 2", n)
		}
		return nil
	})
}

func (w *world) aBodyOffsetAtTheIntegerCap() error {
	c, err := w.pagedCall(pagingBodyOffsetOp, pagingBySearch, map[string]any{"limit": 2, "offset": 2147483648},
		rebindReplies(pagingPage(pagingDocs(1, 2), nil)))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrInvalidOffset
	return nil
}

// pageEndRead keeps an offset read with a page-end rule, over one page of the items with the extra members.
func (w *world) pageEndRead(ids []string, extra map[string]any, changes ...string) (*call, error) {
	doc, err := pagingVary(pagingOffsetOp, append([]string{pagingOffsetKey, pagingPageEnd}, changes...)...)
	if err != nil {
		return nil, err
	}
	return w.pagedCall(doc, pagingByOffset, map[string]any{"limit": 2}, rebindReplies(pagingPage(ids, extra)))
}

func (w *world) aFullLastPage() error {
	c, err := w.pageEndRead(pagingDocs(1, 2), map[string]any{"isLast": true})
	if err != nil {
		return err
	}
	c.lastPage = true
	return nil
}

func (w *world) oneRequestAnswersTheRead() error {
	return w.succeeded(func(c *call) error { return requested(c, 1) })
}

// badPageEnd keeps a page-end read whose failure must name the pointer of the last flag.
func (w *world) badPageEnd(extra map[string]any) error {
	c, err := w.pageEndRead(pagingDocs(1, 2), extra)
	if err != nil {
		return err
	}
	c.named = "/isLast"
	return nil
}

func (w *world) aPageWithoutALastFlag() error {
	return w.badPageEnd(nil)
}

func (w *world) aLastFlagThatIsNotABool() error {
	return w.badPageEnd(map[string]any{"isLast": "yes"})
}

func (w *world) aPageOverTheLimit() error {
	c, err := w.pageEndRead(pagingDocs(1, 3), map[string]any{"isLast": false}, "max_pages: 5", "max_pages: 1")
	if err != nil {
		return err
	}
	c.wantIDs = pagingDocs(1, 2)
	return nil
}

// truncatedRead keeps a cursor read with a truncated field, over one page.
func (w *world) truncatedRead(args map[string]any, ids []string, extra map[string]any) (*call, error) {
	return w.pagedCall(pagingTruncatedOp, pagingByCursor, args, rebindReplies(pagingPage(ids, extra)))
}

func (w *world) aCursorPageOverTheLimit() error {
	c, err := w.truncatedRead(map[string]any{"limit": 2}, pagingDocs(1, 3), map[string]any{"isLast": false})
	if err != nil {
		return err
	}
	c.wantIDs = pagingDocs(1, 2)
	return nil
}

// onePageOfOneItem keeps a truncated read of one item, which the Then expects back.
func (w *world) onePageOfOneItem(extra map[string]any) error {
	c, err := w.truncatedRead(nil, []string{"doc-1"}, extra)
	if err != nil {
		return err
	}
	c.wantIDs = []string{"doc-1"}
	return nil
}

func (w *world) aPageWithAToken() error {
	return w.onePageOfOneItem(map[string]any{"next_token": "tok-2", "isLast": false})
}

func (w *world) aPageWithoutAToken() error {
	return w.onePageOfOneItem(map[string]any{"isLast": false})
}

// truncatedIs checks the truncated flag of every item that the Given expects.
func (w *world) truncatedIs(want bool) error {
	return w.succeeded(func(c *call) error {
		items := c.record.Items()
		if len(items) == 0 || len(items) != len(c.wantIDs) {
			return fmt.Errorf("%d items, want %d", len(items), len(c.wantIDs))
		}
		for i, item := range items {
			if v, _ := item.Get("truncated"); v != want {
				return fmt.Errorf("item %d holds truncated %v, want %v", i, v, want)
			}
		}
		return nil
	})
}

func (w *world) eachItemIsTruncated() error {
	return w.truncatedIs(true)
}

func (w *world) noItemIsTruncated() error {
	return w.truncatedIs(false)
}

// The step names two shapes, so the Given keeps a call for each.
func (w *world) aTokenOrLastFlagOfTheWrongShape() error {
	rows := []struct {
		path  string
		extra map[string]any
	}{
		{path: "/next_token", extra: map[string]any{"next_token": 5, "isLast": false}},
		{path: "/isLast", extra: map[string]any{"next_token": "tok-2", "isLast": "no"}},
	}
	for _, row := range rows {
		c, err := w.truncatedRead(nil, []string{"doc-1"}, row.extra)
		if err != nil {
			return err
		}
		c.named = row.path
	}
	return nil
}
