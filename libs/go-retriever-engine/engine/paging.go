package engine

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"strconv"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// pageCap returns the most pages one read may take. The built-in cap is 20. A spec may lower it, at the limits or at the
// operation, and never raise it.
func (e *Engine) pageCap(o spec.Operation) int {
	return capInt(capInt(maxPages, e.model.Limits.MaxPages), o.Pagination.MaxPages)
}

// maxOffsetValue is one past the largest page offset: the offset is a non-negative integer below 2^31. The binder
// refuses a negative offset for an Offset parameter, and the loop below refuses an offset at or past this cap.
const maxOffsetValue = 1 << 31

// readOffset walks an offset read. It asks for pages of the limit argument, moves the offset on by each page, and stops
// at the first short page. At the page cap it returns the pages it has, with a continuation that names the next offset.
// With in: body the paging values travel in the JSON body instead of the query.
func (e *Engine) readOffset(ctx context.Context, operation spec.Operation, args contract.Args, budget *int) (contract.Record, error) {
	pag := operation.Pagination
	limit := args.Int(pag.LimitParam)
	if limit < 1 {
		return contract.Record{}, contract.ErrInvalidLimit
	}
	offset := args.Int(pag.OffsetParam)
	var records []contract.Record
	var last contract.Page
	cut := cutOf(operation, args)
	for i := range e.pageCap(operation) {
		if err := e.pageWait(ctx, i); err != nil {
			return contract.Record{}, err
		}
		if offset >= maxOffsetValue {
			return contract.Record{}, contract.ErrInvalidOffset
		}
		root, err := e.fetchOffsetPage(ctx, operation, args, limit, offset)
		if err != nil {
			return contract.Record{}, err
		}
		items, err := pageItems(operation, args, root, budget, e.base)
		if err != nil {
			return contract.Record{}, err
		}
		items, cutMore := cutPage(items, cut)
		records = append(records, items...)
		page, done, err := offsetPage(root, pag.LastPointer, offset, limit, len(items), cutMore)
		if err != nil {
			return contract.Record{}, err
		}
		last = page
		if done {
			break
		}
		offset += len(items)
	}
	return contract.NewList(records).WithPage(last), nil
}

// pageWait waits the least delay between two page requests. The first page does not wait.
func (e *Engine) pageWait(ctx context.Context, index int) error {
	if index == 0 {
		return nil
	}
	return e.ports.Clock.Sleep(ctx, pageAllMinDelay)
}

// fetchOffsetPage fetches the page at the offset, with the limit and the offset in the body or in the query, as the
// spec places them.
func (e *Engine) fetchOffsetPage(ctx context.Context, operation spec.Operation, args contract.Args, limit, offset int) (any, error) {
	pag := operation.Pagination
	if pag.In == inBody {
		return e.fetch(ctx, operation, argsWith(args, map[string]any{
			pag.LimitParam:  limit,
			pag.OffsetParam: offset,
		}), nil)
	}
	extra := url.Values{
		pageWireKey(operation, pag.LimitParam):  {strconv.Itoa(limit)},
		pageWireKey(operation, pag.OffsetParam): {strconv.Itoa(offset)},
	}
	return e.fetch(ctx, operation, args, extra)
}

// offsetPage returns the page of one offset reply of count items, and whether it is the last page. A spec with a
// last-page pointer reads the flag from the reply, and a cut page still has more; any other spec ends at a page
// shorter than the limit.
func offsetPage(root any, lastPointer string, offset, limit, count int, cutMore bool) (contract.Page, bool, error) {
	if lastPointer == "" {
		return contract.NewPage(offset, limit, count), count < limit, nil
	}
	lastFlag, err := lastOf(root, lastPointer)
	if err != nil {
		return contract.Page{}, false, err
	}
	page := contract.Page{Paged: true, Offset: offset, HasMore: !lastFlag || cutMore, NextOffset: offset + count}
	return page, lastFlag && !cutMore, nil
}

// readCursor walks a cursor read. It sends the cursor of each page after the first, and it follows the next cursor of
// the reply until that cursor is null or empty. A next cursor that repeats one already sent ends the read too, so a
// reply that never advances cannot run to the cap. At the page cap it returns the pages it has, with no continuation.
// With in: body the cursor travels in the JSON body instead of the query.
func (e *Engine) readCursor(ctx context.Context, operation spec.Operation, args contract.Args, budget *int) (contract.Record, error) {
	var records []contract.Record
	cursor := ""
	sent := map[string]bool{}
	for i := range e.pageCap(operation) {
		if err := e.pageWait(ctx, i); err != nil {
			return contract.Record{}, err
		}
		if sent[cursor] {
			break
		}
		sent[cursor] = true
		root, err := e.fetchCursorPage(ctx, operation, args, cursor)
		if err != nil {
			return contract.Record{}, err
		}
		items, err := e.cursorItems(operation, args, root, budget)
		if err != nil {
			return contract.Record{}, err
		}
		records = append(records, items...)
		next, found := pointerValue(root, operation.Pagination.NextPointer)
		cursor, err = cursorText(next, found)
		if err != nil {
			return contract.Record{}, err
		}
		if cursor == "" {
			break
		}
	}
	return contract.NewList(records), nil
}

// fetchCursorPage fetches the page after the cursor, with the cursor in the body or in the query, as the spec places
// it. The first page sends no cursor.
func (e *Engine) fetchCursorPage(ctx context.Context, operation spec.Operation, args contract.Args, cursor string) (any, error) {
	pag := operation.Pagination
	if pag.In == inBody {
		vals := args.Values()
		if cursor != "" {
			vals[pag.CursorParam] = cursor
		}
		return e.fetch(ctx, operation, contract.NewArgs(vals), nil)
	}
	var extra url.Values
	if cursor != "" {
		extra = url.Values{pageWireKey(operation, pag.CursorParam): {cursor}}
	}
	return e.fetch(ctx, operation, args, extra)
}

// cursorItems maps the items of one cursor page, cut to the caller's limit. When the spec declares a truncated flag,
// each item carries it.
func (e *Engine) cursorItems(operation spec.Operation, args contract.Args, root any, budget *int) ([]contract.Record, error) {
	items, err := pageItems(operation, args, root, budget, e.base)
	if err != nil {
		return nil, err
	}
	items, cutMore := cutPage(items, cutOf(operation, args))
	if operation.Response.Truncated == nil {
		return items, nil
	}
	flag, err := truncatedOf(root, *operation.Response.Truncated, cutMore)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i], err = withComputedField(items[i], truncatedField, flag, budget)
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

// pageAllLimitKey and pageAllOffsetKey are the fixed paging keys of a page-all read. The operation declares no page
// parameters, so the engine sends these names itself, in the query or in the JSON body per the rule, mirroring the
// fixed page body of the Go reader.
const (
	pageAllLimitKey  = "limit"
	pageAllOffsetKey = "offset"
)

// pageAllMinDelay is the least time between two requests of a read, mirroring the request pacing of the Go gateway
// the rule replaces. The engine waits the whole delay before every page after the first, and it tops a shorter 429
// wait up to the delay; a longer wait already covers it. It paces page-all, offset, and cursor reads alike, and every
// retry, so one source never sees two requests at once. The test clock advances a wait at once.
const pageAllMinDelay = 100 * time.Millisecond

// readPageAll reads every page of a page-all read: pages of the rule's fixed size until a short page, with no
// continuation. At the page cap it fails with the page-cap error, mirroring the Go reader, instead of returning the
// pages it has. With in: body the paging keys join the JSON body; a body the rule declares stays, and the paging
// keys beat a declared key of the same name, so the walk cannot be steered off its pages.
func (e *Engine) readPageAll(ctx context.Context, operation spec.Operation, args contract.Args, budget *int) (contract.Record, error) {
	pag := operation.Pagination
	if pag.PageSize < 1 || pag.PageSize > 100 {
		return contract.Record{}, contract.ErrInvalidLimit
	}
	size := pag.PageSize
	var records []contract.Record
	for index := 0; ; index++ {
		if index == e.pageCap(operation) {
			return contract.Record{}, contract.ErrPageCapReached
		}
		if err := e.pageWait(ctx, index); err != nil {
			return contract.Record{}, err
		}
		root, err := e.fetchPageAllPage(ctx, operation, args, index*size, size)
		if err != nil {
			return contract.Record{}, err
		}
		items, err := pageItems(operation, args, root, budget, e.base)
		if err != nil {
			return contract.Record{}, err
		}
		records = append(records, items...)
		if len(items) < size {
			break
		}
	}
	return contract.NewList(records), nil
}

// fetchPageAllPage fetches the page at the offset, with the fixed page size, in the body or in the query.
func (e *Engine) fetchPageAllPage(ctx context.Context, operation spec.Operation, args contract.Args, offset, size int) (any, error) {
	if operation.Pagination.In == inBody {
		return e.fetch(ctx, withPageBody(operation, offset, size), args, nil)
	}
	extra := url.Values{
		pageAllLimitKey:  {strconv.Itoa(size)},
		pageAllOffsetKey: {strconv.Itoa(offset)},
	}
	return e.fetch(ctx, operation, args, extra)
}

// withPageBody returns the operation with the paging keys of one page-all page joined into its JSON body. The
// declared body stays, and the paging keys beat a declared key of the same name, so the declared document cannot
// move the walk off its pages.
func withPageBody(operation spec.Operation, offset, size int) spec.Operation {
	body := map[string]any{
		pageAllOffsetKey: offset,
		pageAllLimitKey:  size,
	}
	for k, v := range operation.Body {
		if k != pageAllOffsetKey && k != pageAllLimitKey {
			body[k] = v
		}
	}
	operation.Body = body
	return operation
}

// argsWith returns the args with the given values set, so one page of a body-paged read renders its paging values
// into the JSON body. The query keeps only the declared query parameters, so the values travel in the body alone.
func argsWith(args contract.Args, set map[string]any) contract.Args {
	vals := args.Values()
	maps.Copy(vals, set)
	return contract.NewArgs(vals)
}

// cursorText returns the text of a next cursor. A missing or null cursor is the empty text, which ends the read. A cursor
// is a string or a whole number, and any other value is an unexpected response.
func cursorText(next any, found bool) (string, error) {
	if !found || next == nil {
		return "", nil
	}
	switch x := next.(type) {
	case string:
		return x, nil
	case json.Number:
		return x.String(), nil
	default:
		return "", contract.ErrUnexpectedResponse
	}
}
