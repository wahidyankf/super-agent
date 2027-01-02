package unit_test

import (
	"fmt"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// pageAllOp is a read of every page with a fixed page size of 25 and a cap of 20 pages, at index zero.
const pageAllOp = `  - id: example-wiki.docs.all
    summary: List every document.
    access: read
    method: GET
    path: /docs
    pagination:
      style: page-all
      page_size: 25
      max_pages: 20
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
        expect: {}
`

// offsetOp is an offset read at index zero whose page end is the last flag and a cut to the limit parameter.
const offsetOp = `  - id: example-wiki.docs.list
    summary: List documents.
    access: read
    method: GET
    path: /docs
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        default: 20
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
      last_pointer: /isLast
      cut_to_limit: limit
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
            isLast: true
        expect: {}
`

// bodyOffsetOp is an offset read sent over POST at index four, with its limit and offset in the JSON body.
const bodyOffsetOp = `  - id: example-wiki.docs.page
    summary: Page through documents with a body offset.
    access: read
    method: POST
    read_over_post: true
    path: /docs/search
    params:
      - name: limit
        type: Limit
        in: body
        required: false
        default: 20
      - name: skip
        type: Offset
        in: body
        required: false
        default: 0
    pagination:
      style: offset
      in: body
      max_pages: 5
      limit_param: limit
      offset_param: skip
    body:
      limit: "{{limit}}"
      skip: "{{skip}}"
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          limit: 20
          skip: 0
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect: {}
`

// bodyCursorOp is a cursor read sent over POST at index five, with its cursor in the JSON body.
const bodyCursorOp = `  - id: example-wiki.docs.walk
    summary: Walk documents with a body cursor.
    access: read
    method: POST
    read_over_post: true
    path: /docs/walk
    params:
      - name: cursor
        type: ID
        in: body
        required: false
    pagination:
      style: cursor
      in: body
      max_pages: 5
      cursor_param: cursor
      next_pointer: /next_cursor
    body:
      cursor: "{{cursor}}"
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
            next_cursor: null
        expect: {}
`

// hasFindingUnder reports whether the result holds a finding at a path that starts with prefix.
func hasFindingUnder(r spec.Result, prefix string) bool {
	for _, f := range r.Findings {
		if strings.HasPrefix(f.Path, prefix) {
			return true
		}
	}
	return false
}

// pageAll returns the variant of the page-all read at index zero.
func pageAll(pairs ...string) variant {
	return change(oneOp(pageAllOp), pairs...)
}

// pageAllWith returns the page-all read with one more line in its paging rule.
func pageAllWith(line string) variant {
	return pageAll("      page_size: 25\n", "      page_size: 25\n"+line)
}

// pageAllRules are the paging rules that break a page-all read, as the Examples and the scenarios name them.
func pageAllRules() map[string]variant {
	return map[string]variant{
		"omits its page size":            pageAll("      page_size: 25\n", ""),
		"sets its page cap to 0":         pageAll("      max_pages: 20", "      max_pages: 0"),
		"sets its page cap to 21":        pageAll("      max_pages: 20", "      max_pages: 21"),
		"also names a limit parameter":   pageAllWith("      limit_param: limit\n"),
		"also names an offset parameter": pageAllWith("      offset_param: offset\n"),
		"also names a cursor parameter":  pageAllWith("      cursor_param: cursor\n"),
		"also names a next-page pointer": pageAllWith("      next_pointer: /next\n"),
		"sets a last-page pointer":       pageAllWith("      last_pointer: /isLast\n"),
	}
}

// pageAllLocations are the places a page-all read may send its paging values.
func pageAllLocations() map[string]variant {
	return map[string]variant{
		"query":  pageAllWith("      in: query\n"),
		"header": pageAllWith("      in: header\n"),
		"body": pageAll("    method: GET\n", "    method: POST\n    read_over_post: true\n",
			"    path: /docs\n", "    path: /docs\n    body: {}\n", "      page_size: 25\n",
			"      page_size: 25\n      in: body\n"),
	}
}

// missingCursor is the bundled example whose first operation names a cursor parameter that it does not declare.
func missingCursor() variant {
	return change(exampleWiki, "      cursor_param: cursor\n", "      cursor_param: missing\n")
}

// pagingDocuments are the fixed Given sentences of a paged read that the bundled example or an offset read holds.
func pagingDocuments() map[string]variant {
	return map[string]variant{
		"a connector spec whose first operation names a cursor parameter that is not one of its query parameters": missingCursor(),
		"a connector spec whose first operation pages by a cursor that its parameter sends in the body": change(exampleWiki,
			"        in: query\n        required: false\n        help: The cursor of the next page.",
			"        in: body\n        required: false\n        help: The cursor of the next page."),
		"a connector spec whose offset read marks each item truncated by a next-page token": change(oneOp(offsetOp),
			"    response:\n      items: /items\n",
			"    response:\n      items: /items\n      truncated:\n        token: /next\n        last: /isLast\n"),
		"a connector spec whose cursor read marks each item truncated but names no last-page pointer": change(exampleWiki,
			"    response:\n      items: /items\n",
			"    response:\n      items: /items\n      truncated:\n        token: /next_cursor\n        last: /isLast\n"),
		"a connector spec whose cursor read has no page cap": change(exampleWiki,
			"      max_pages: 5\n      cursor_param", "      cursor_param"),
		"a connector spec whose paged read names one paging parameter in the query and another in the body": change(
			withOps(bodyOffsetOp), "      - name: limit\n        type: Limit\n        in: body",
			"      - name: limit\n        type: Limit\n        in: query"),
	}
}

// registerPaginationSteps binds the steps of the paging rules.
func (w *world) registerPaginationSteps(bind *bddsuite.Binder) {
	bind.Given(`^a connector spec whose read pages every result with a page-all rule of page size (\d+)$`, w.pageSize)
	bind.Given(`^a connector spec whose read pages every result with a page-all rule that (.+)$`,
		w.choose(pageAllRules()))
	bind.Given(`^a connector spec whose read pages every result with a page-all rule sent in the (query|body|header)$`,
		w.choose(pageAllLocations()))
	w.givenEach(bind, pagingDocuments())
	bind.Given(`^a connector spec whose body-paged offset read declares its offset parameter in the query$`,
		w.givenAfterAccepted(change(withOps(bodyOffsetOp), "      - name: skip\n        type: Offset\n        in: body",
			"      - name: skip\n        type: Offset\n        in: query")))
	bind.Given(`^a connector spec whose body-paged cursor read declares its cursor parameter in the query$`,
		w.givenAfterAccepted(change(withOps(bodyOffsetOp, bodyCursorOp),
			"      - name: cursor\n        type: ID\n        in: body",
			"      - name: cursor\n        type: ID\n        in: query")))
	bind.Given(`^a connector spec whose offset read cuts each page to a limit parameter that the operation does not `+
		`declare$`, w.givenAfterAccepted(change(oneOp(offsetOp),
		"      cut_to_limit: limit", "      cut_to_limit: missing")))
}

func (w *world) pageSize(size int) error {
	return w.apply(pageAll("      page_size: 25", fmt.Sprintf("      page_size: %d", size)))
}
