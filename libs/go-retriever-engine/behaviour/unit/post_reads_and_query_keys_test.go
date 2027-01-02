package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// The operations of the POST read and wire key scenarios.
const postQueryOp = `  - id: example-wiki.docs.query
    summary: Search documents by a JSON query.
    access: read
    method: POST
    read_over_post: true
    path: /docs/query
    params:
      - name: query
        type: Text
        in: body
        required: true
    body:
      query: "{{query}}"
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          query: first
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const postIDsOp = `  - id: example-wiki.docs.nested
    summary: Look up documents by a nested list of IDs.
    access: read
    method: POST
    read_over_post: true
    path: /docs/nested
    params:
      - name: ids
        type: IDList
        in: body
        required: true
    body: {a: {b: {c: {d: {e: {f: {g: {h: "{{ids}}"}}}}}}}}
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          ids: [doc-1]
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const postAliasOp = `  - id: example-wiki.docs.alias
    summary: List documents under an aliased page size.
    access: read
    method: GET
    path: /docs
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
        query_key: maxResults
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
        expect:
          id: doc-1
`

const postPagedAliasOp = `  - id: example-wiki.docs.page
    summary: List one page of documents by offset under aliased keys.
    access: read
    method: GET
    path: /docs/page
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 2
        query_key: pageSize
      - name: offset
        type: Offset
        in: query
        required: false
        default: 0
        query_key: startAt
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

const postCursorAliasOp = `  - id: example-wiki.docs.list
    summary: List documents by an aliased cursor.
    access: read
    method: GET
    path: /docs
    params:
      - name: cursor
        type: ID
        in: query
        required: false
        query_key: pageToken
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

const postFilterAliasOp = `  - id: example-wiki.docs.all
    summary: List every matching document, page by page.
    access: read
    method: GET
    path: /docs
    params:
      - name: filter
        type: Text
        in: query
        required: false
        query_key: q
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
      - request:
          filter: urgent
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect:
          id: doc-1
`

const postPathOp = `  - id: example-wiki.docs.get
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
	postQuery  = "example-wiki.docs.query"
	postNested = "example-wiki.docs.nested"
	postAlias  = "example-wiki.docs.alias"
	// postBodyBytes is the most bytes a rendered POST read body may hold.
	postBodyBytes = 64 * 1024
)

// registerPostReadSteps binds the steps of post-reads-and-query-keys.feature.
func (w *world) registerPostReadSteps(bind *bddsuite.Binder) {
	w.registerPostBodySteps(bind)
	w.registerWireKeySteps(bind)
}

func (w *world) registerPostBodySteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated POST read with one declared body slot$`, w.aPostReadWithOneSlot)
	bind.Then(`^its body holds the slot as a JSON value$`, w.theBodyHoldsTheSlot)
	bind.Then(`^its content type is application/json$`, w.theContentTypeIsJSON)
	bind.Given(`^a validated POST read and a call with an argument the spec does not declare$`, w.aPostReadWithAnUndeclaredArgument)
	bind.Given(`^a validated POST read whose rendered body is one byte over 64 KiB$`, w.aPostReadBodyOverTheLimit)
	bind.Given(`^a validated POST read whose slot fills a list that adds a ninth level of nesting$`, w.aPostReadBodyTooDeep)
	bind.Given(`^a hand-built model with (an access label that the matrix refuses|a POST read that breaks its rules)$`, w.aModelThatBreaksTheAccessRules)
	bind.Given(`^a hand-built model whose path parameter has a wire key$`, w.aPathParameterWithAWireKey)
}

func (w *world) registerWireKeySteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose query parameter has a wire key of its own$`, w.aReadWithAWireKey)
	bind.When(`^the caller runs the read through the replay stub$`, w.runsTheRead)
	bind.Then(`^the request carries the wire key$`, w.theRequestCarriesTheWireKey)
	bind.Then(`^the mapped record is unchanged$`, w.theMappedRecordIsUnchanged)
	bind.Given(`^a validated offset read whose offset parameter has a wire key and a replay of two pages$`, w.anAliasedOffsetRead)
	bind.Then(`^every request carries the aliased offset and the page size$`, w.theRequestsCarryThePagingKeys)
	bind.Then(`^the read stops at the short page$`, w.twoRequestsAnswerTheRead)
	bind.Given(`^a validated cursor read whose cursor parameter has a wire key and a replay of two pages$`, w.anAliasedCursorRead)
	bind.Then(`^the second request carries the cursor under the alias$`, w.theCursorTravelsUnderItsAlias)
	bind.Given(`^a validated page-all read whose filter parameter has a wire key$`, w.anAliasedFilter)
	bind.Then(`^the filter travels under its alias$`, w.theFilterTravelsUnderItsAlias)
	bind.Then(`^the fixed paging keys stay limit and offset$`, w.thePagingKeysStay)
}

// postRead keeps a read of the operation, which answers with the one page of the first document.
func (w *world) postRead(operations string, op contract.OperationID, args map[string]any) (*call, error) {
	return w.prepare(operations, op, args, pagingPage(pagingDocs(1, 1), nil))
}

// refusedPost keeps a POST read that the Then expects to be refused with the error.
func (w *world) refusedPost(operations string, op contract.OperationID, args map[string]any, wantErr error) error {
	c, err := w.postRead(operations, op, args)
	if err != nil {
		return err
	}
	c.wantErr = wantErr
	return nil
}

func (w *world) aPostReadWithOneSlot() error {
	c, err := w.postRead(postQueryOp, postQuery, map[string]any{"query": "first"})
	if err != nil {
		return err
	}
	c.succeeds = true
	return nil
}

func (w *world) theBodyHoldsTheSlot() error {
	return w.onlyBody(func(body map[string]any) error {
		if body["query"] != "first" {
			return fmt.Errorf("the body holds %v, want the slot as a JSON value", body["query"])
		}
		return nil
	})
}

// onlyExchange runs check on the only request of each call that succeeded.
func (w *world) onlyExchange(check func(wireExchange) error) error {
	return w.succeeded(func(c *call) error {
		if err := requested(c, 1); err != nil {
			return err
		}
		return check(c.requests()[0])
	})
}

func (w *world) theContentTypeIsJSON() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if got := sent.header.Get("Content-Type"); got != "application/json" {
			return fmt.Errorf("the content type is %q, want application/json", got)
		}
		return nil
	})
}

func (w *world) aPostReadWithAnUndeclaredArgument() error {
	return w.refusedPost(postQueryOp, postQuery, map[string]any{"query": "first", "extra": "x"}, contract.ErrUnknownArgument)
}

func (w *world) aPostReadBodyOverTheLimit() error {
	empty, err := json.Marshal(map[string]string{"query": ""})
	if err != nil {
		return err
	}
	text := strings.Repeat("a", postBodyBytes+1-len(empty))
	raw, err := json.Marshal(map[string]string{"query": text})
	if err != nil {
		return err
	}
	if len(raw) != postBodyBytes+1 {
		return fmt.Errorf("the rendered body is %d bytes, want 64 KiB plus one", len(raw))
	}
	return w.refusedPost(postQueryOp, postQuery, map[string]any{"query": text}, engine.ErrBodyLimit)
}

func (w *world) aPostReadBodyTooDeep() error {
	return w.refusedPost(postIDsOp, postNested, map[string]any{"ids": []string{"doc-1"}}, engine.ErrBodyLimit)
}

func (w *world) aModelThatBreaksTheAccessRules(fault string) error {
	edits := map[string]func(op *spec.Operation){
		"an access label that the matrix refuses": func(op *spec.Operation) { op.Access = "admin" },
		"a POST read that breaks its rules": func(op *spec.Operation) {
			op.Headers = map[string]string{"Content-Type": "text/plain"}
		},
	}
	return w.addFaultyBuild(fault, rebindHeader+postQueryOp, edits[fault])
}

func (w *world) aPathParameterWithAWireKey() error {
	return w.addFaultyBuild("a path alias", rebindHeader+postPathOp, func(op *spec.Operation) {
		op.Params = slices.Clone(op.Params)
		op.Params[0].QueryKey = "docId"
	})
}

func (w *world) aReadWithAWireKey() error {
	c, err := w.prepareStub(postAliasOp, postAlias, map[string]any{"limit": 2})
	if err != nil {
		return err
	}
	c.wantIDs = []string{"doc-1"}
	return nil
}

func (w *world) theRequestCarriesTheWireKey() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if !strings.Contains(sent.rawQuery, "maxResults=2") || strings.Contains(sent.rawQuery, "limit=") {
			return fmt.Errorf("the request query is %q, want the wire key maxResults", sent.rawQuery)
		}
		return nil
	})
}

func (w *world) theMappedRecordIsUnchanged() error {
	return w.succeeded(listHolds)
}

// twoPages keeps a read of the operation over two full then short pages.
func (w *world) twoPages(operations string, op contract.OperationID, args map[string]any, sent ...map[string]string) error {
	c, err := w.prepare(operations, op, args, pagingPage(pagingDocs(1, 2), nil), pagingPage(pagingDocs(3, 3), nil))
	if err != nil {
		return err
	}
	c.wantSent = sent
	return nil
}

func (w *world) anAliasedOffsetRead() error {
	return w.twoPages(postPagedAliasOp, pagingByOffset, map[string]any{"limit": 2},
		map[string]string{"startAt": "0", "pageSize": "2"}, map[string]string{"startAt": "2", "pageSize": "2"})
}

func (w *world) anAliasedCursorRead() error {
	_, err := w.prepare(postCursorAliasOp, pagingByCursor, nil,
		pagingPage(pagingDocs(1, 1), map[string]any{"next_cursor": "c2"}),
		pagingPage(pagingDocs(2, 2), map[string]any{"next_cursor": nil}))
	return err
}

// sentQuery runs check on the query of the request with the given index, out of the number of requests.
func (w *world) sentQuery(index, count int, check func(query url.Values) error) error {
	return w.succeeded(func(c *call) error {
		if err := requested(c, count); err != nil {
			return err
		}
		query, err := url.ParseQuery(c.requests()[index].rawQuery)
		if err != nil {
			return err
		}
		return check(query)
	})
}

func (w *world) theCursorTravelsUnderItsAlias() error {
	return w.sentQuery(1, 2, func(query url.Values) error {
		if query.Get("pageToken") != "c2" || query.Has("cursor") {
			return fmt.Errorf("the second request is %q, want the cursor under pageToken only", query.Encode())
		}
		return nil
	})
}

func (w *world) anAliasedFilter() error {
	return w.twoPages(postFilterAliasOp, pagingByPage, map[string]any{"filter": "urgent"})
}

// firstQuery runs check on the query of the first request, and fails when none was sent.
func (w *world) firstQuery(check func(query url.Values) error) error {
	return w.succeeded(func(c *call) error {
		sent := c.requests()
		if len(sent) == 0 {
			return errors.New("no request was sent")
		}
		query, err := url.ParseQuery(sent[0].rawQuery)
		if err != nil {
			return err
		}
		return check(query)
	})
}

func (w *world) theFilterTravelsUnderItsAlias() error {
	return w.firstQuery(func(query url.Values) error {
		if query.Get("q") != "urgent" || query.Has("filter") {
			return fmt.Errorf("the query is %q, want the filter under q only", query.Encode())
		}
		return nil
	})
}

func (w *world) thePagingKeysStay() error {
	return w.firstQuery(func(query url.Values) error {
		if !query.Has("limit") || !query.Has("offset") {
			return fmt.Errorf("the fixed paging keys limit and offset are missing from %q", query.Encode())
		}
		return nil
	})
}
