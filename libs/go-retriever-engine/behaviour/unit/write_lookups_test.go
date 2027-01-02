package unit_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The operations of the lookup reads.
const lookupFindDoc = `  - id: example-wiki.categories.find
    summary: Find categories by name.
    access: read
    method: GET
    path: /categories
    params:
      - name: name
        type: Text
        in: query
        required: false
    response:
      items: /items
      fields:
        id:
          pointer: /id
        name:
          pointer: /name
    examples:
      - request:
          name: Engineering
        response:
          status: 200
          body:
            items: [{id: 7, name: Engineering}]
        expect:
          id: 7
`

const lookupListDoc = `  - id: example-wiki.categories.list
    summary: List categories.
    access: read
    method: GET
    path: /categories
    response:
      items: /items
      fields:
        id:
          pointer: /id
        name:
          pointer: /name
    examples:
      - request: {}
        response:
          status: 200
          body:
            items: [{id: 7, name: Engineering}]
        expect:
          id: 7
`

const lookupTeamDoc = `  - id: example-wiki.categories.team
    summary: Find categories by name for one team.
    access: read
    method: GET
    path: /categories
    params:
      - name: name
        type: Text
        in: query
        required: false
      - name: team
        type: Text
        in: query
        required: false
    response:
      items: /items
      fields:
        id:
          pointer: /id
        name:
          pointer: /name
    examples:
      - request:
          name: Engineering
          team: ops
        response:
          status: 200
          body:
            items: [{id: 7, name: Engineering}]
        expect:
          id: 7
`

const lookupPagedDoc = `  - id: example-wiki.categories.paged
    summary: List categories page by page.
    access: read
    method: GET
    path: /categories
    pagination:
      style: page-all
      max_pages: 5
      page_size: 2
    response:
      items: /items
      fields:
        id:
          pointer: /id
        name:
          pointer: /name
    examples:
      - request: {}
        response:
          status: 200
          body:
            items: [{id: 7, name: Engineering}]
        expect:
          id: 7
`

// lookupWriteDoc is a write whose category is looked up by name through the read operation.
func lookupWriteDoc(read, required string) string {
	return `  - id: example-wiki.docs.assign
    summary: Assign a document to a category by its name.
    access: write
    method: POST
    path: /docs/assign
    params:
      - name: category
        type: Text
        in: body
        required: ` + required + `
        resolve:
          operation: ` + read + `
          field: name
      - name: team
        type: Text
        in: body
        required: false
    body:
      category: "{{category}}"
      team: "{{team}}"
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          category: Engineering
        response:
          status: 201
          body:
            id: doc-9
        expect:
          id: doc-9
`
}

// lookupReply returns a reply of the lookup read with the given categories, as the JSON of its items.

const (
	lookupAssign = "example-wiki.docs.assign"
	lookupFind   = "example-wiki.categories.find"
	lookupList   = "example-wiki.categories.list"
)

// lookupReply is the reply of a lookup read that holds the items.
func lookupReply(items string) rebindReply {
	return rebindJSON(http.StatusOK, `{"items":[`+items+`]}`)
}

// registerWriteLookupSteps binds the steps of write-lookups.feature.
func (w *world) registerWriteLookupSteps(bind *bddsuite.Binder) {
	w.registerLookupOutcomeSteps(bind)
	w.registerLookupArgumentSteps(bind)
}

func (w *world) registerLookupOutcomeSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose parameter is looked up by name and the lookup finds one entry$`, w.aLookupThatFindsOne)
	bind.Then(`^the write carries the ID of the matched entry and not the name$`, w.theWriteCarriesTheMatchedID)
	bind.Given(`^a validated write whose lookup finds (two entries|no entry)$`, w.aLookupWithoutASingleMatch)
	bind.Then(`^the write fails with the unresolved-name error$`, w.failsAsUnresolved)
	bind.Then(`^no write request is sent$`, w.onlyReadsAreSent)
	bind.Given(`^a validated write whose lookup read fails$`, w.aFailingLookupRead)
	bind.Then(`^the write fails with the error of the failed read$`, w.failsAsTheReadDid)
	bind.Given(`^a write whose parameter is looked up through a paged read$`, w.aPagedLookup)
	bind.Then(`^the write is refused and no request is sent$`, w.refusedWithoutARequest)
}

func (w *world) registerLookupArgumentSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated write whose lookup read declares no parameter of the field's name$`, w.aLookupReadWithoutANameParameter)
	bind.Then(`^the lookup read runs with no name$`, w.theLookupSendsNoName)
	bind.Then(`^the one entry that matches is found by its field$`, w.theEntryIsFoundByItsField)
	bind.Given(`^a validated write whose lookup finds an entry with a text ID$`, w.aLookupWithATextID)
	bind.Then(`^the write carries the text ID as it came$`, w.theWriteCarriesTheTextID)
	bind.Given(`^a validated write whose optional lookup parameter the caller leaves unset$`, w.anUnsetLookupParameter)
	bind.Then(`^no lookup read runs$`, w.onlyTheWriteRuns)
	bind.Given(`^a validated write whose lookup read declares a parameter that the caller also sets$`, w.aLookupReadWithTheCallersParameter)
	bind.Then(`^the lookup read carries the caller's argument$`, w.theLookupCarriesTheArgument)
	bind.Then(`^the write keeps its own argument too$`, w.theWriteKeepsItsArgument)
}

// assign keeps the write that assigns a document to a category by its name, over the lookup read. The replies are the
// lookup's, then the write's success.
func (w *world) assign(read, readDoc string, args map[string]any, lookup ...rebindReply) (*call, error) {
	replies := append(slices.Clone(lookup), rebindJSON(http.StatusCreated, writesCreated))
	return w.prepare(lookupWriteDoc(read, "true")+readDoc, lookupAssign, args, replies...)
}

// assigning is assign for a category of the given name, whose lookup answers with the items.
func (w *world) assigning(read, readDoc, category, items, want string) error {
	c, err := w.assign(read, readDoc, map[string]any{"category": category}, lookupReply(items))
	if err != nil {
		return err
	}
	c.named = want
	return nil
}

func (w *world) aLookupThatFindsOne() error {
	return w.assigning(lookupFind, lookupFindDoc, "Engineering",
		`{"id":7,"name":"Engineering"},{"id":8,"name":"Marketing"}`, "7")
}

// categoryIs checks the category that the write carries against the one the Given expects.
func (w *world) categoryIs() error {
	return w.lastBody(func(c *call, body map[string]any) error {
		if got := fmt.Sprint(body["category"]); c.named == "" || got != c.named {
			return fmt.Errorf("the write carries %s, want %s", got, c.named)
		}
		return nil
	})
}

func (w *world) theWriteCarriesTheMatchedID() error {
	return w.categoryIs()
}

func (w *world) aLookupWithoutASingleMatch(matches string) error {
	items := map[string]string{
		"two entries": `{"id":7,"name":"Engineering"},{"id":8,"name":"Engineering"}`,
		"no entry":    `{"id":7,"name":"Marketing"}`,
	}
	return w.assigning(lookupFind, lookupFindDoc, "Engineering", items[matches], "")
}

func (w *world) failsAsUnresolved() error {
	return w.failsWith(contract.ErrUnresolvedName)
}

// onlyReadsAreSent checks that the lookup read ran and that no request changed the wiki.
func (w *world) onlyReadsAreSent() error {
	return w.each(func(c *call) error {
		sent := c.requests()
		if len(sent) == 0 {
			return errors.New("no lookup read was sent")
		}
		for _, r := range sent {
			if r.method != http.MethodGet {
				return fmt.Errorf("a %s was sent, want only the lookup read", r.method)
			}
		}
		return nil
	})
}

func (w *world) aFailingLookupRead() error {
	_, err := w.assign(lookupFind, lookupFindDoc, map[string]any{"category": "Engineering"}, timingRetryAfter(""))
	return err
}

func (w *world) failsAsTheReadDid() error {
	return w.failsWith(contract.ErrSourceRateLimited)
}

func (w *world) aPagedLookup() error {
	c, err := w.assign("example-wiki.categories.paged", lookupPagedDoc,
		map[string]any{"category": "Engineering"}, lookupReply(`{"id":7,"name":"Engineering"}`))
	if err != nil {
		return err
	}
	c.wantErr = contract.ErrUnsupportedOperation
	return nil
}

func (w *world) aLookupReadWithoutANameParameter() error {
	return w.assigning(lookupList, lookupListDoc, "Marketing",
		`{"id":7,"name":"Engineering"},{"id":8,"name":"Marketing"}`, "8")
}

// lookupRead runs check on the first of the two requests, which is the lookup read.
func (w *world) lookupRead(check func(query url.Values) error) error {
	return w.sentQuery(0, 2, check)
}

func (w *world) theLookupSendsNoName() error {
	return w.lookupRead(func(query url.Values) error {
		if query.Has("name") {
			return fmt.Errorf("the lookup read sends %q, want no name in the read", query.Encode())
		}
		return nil
	})
}

func (w *world) theEntryIsFoundByItsField() error {
	return w.categoryIs()
}

func (w *world) aLookupWithATextID() error {
	return w.assigning(lookupList, lookupListDoc, "Engineering", `{"id":"cat-7","name":"Engineering"}`, "cat-7")
}

func (w *world) theWriteCarriesTheTextID() error {
	return w.lastBody(func(c *call, body map[string]any) error {
		if body["category"] != c.named {
			return fmt.Errorf("the write carries %v, want the text ID as it came", body["category"])
		}
		return nil
	})
}

func (w *world) anUnsetLookupParameter() error {
	c, err := w.prepare(lookupWriteDoc(lookupFind, "false")+lookupFindDoc, lookupAssign, map[string]any{},
		rebindJSON(http.StatusCreated, writesCreated))
	if err != nil {
		return err
	}
	c.field = "category"
	return nil
}

func (w *world) onlyTheWriteRuns() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if sent.method != http.MethodPost {
			return fmt.Errorf("the request is a %s, want only the write", sent.method)
		}
		return nil
	})
}

func (w *world) aLookupReadWithTheCallersParameter() error {
	_, err := w.assign("example-wiki.categories.team", lookupTeamDoc,
		map[string]any{"category": "Engineering", "team": "ops"}, lookupReply(`{"id":7,"name":"Engineering"}`))
	return err
}

func (w *world) theLookupCarriesTheArgument() error {
	return w.lookupRead(func(query url.Values) error {
		if got := query.Get("team"); got != "ops" {
			return fmt.Errorf("the lookup read carries team %q, want the caller's argument", got)
		}
		return nil
	})
}

func (w *world) theWriteKeepsItsArgument() error {
	return w.lastBody(func(_ *call, body map[string]any) error {
		if body["team"] != "ops" || fmt.Sprint(body["category"]) != "7" {
			return fmt.Errorf("the write body holds team %v and category %v, want its own team argument and the ID",
				body["team"], body["category"])
		}
		return nil
	})
}
