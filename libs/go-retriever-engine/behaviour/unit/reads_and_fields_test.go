package unit_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// The operations of the read scenarios.
const readsListDoc = `  - id: example-wiki.docs.list
    summary: List documents.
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
    headers:
      X-Example-Client: retriever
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
        title:
          pointer: /title
    examples:
      - request:
          limit: 20
        response:
          status: 200
          body:
            items:
              - id: doc-1
                title: First document
            next_cursor: null
        expect:
          id: doc-1
          title: First document
`

const readsObjectHead = `  - id: example-wiki.docs.one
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
`

const readsObjectExamples = `    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            body: Hello
        expect:
          title: First document
`

// readsObjectDoc is the operation that reads one document, with the extra fields.
func readsObjectDoc(fields string) string {
	return readsObjectHead + fields + readsObjectExamples
}

const readsFirstDoc = `  - id: example-wiki.docs.first
    summary: Read the first document of a list.
    access: read
    method: GET
    path: /docs/first
    response:
      first: /data
      fields:
        id:
          pointer: /id
        title:
          pointer: /title
    examples:
      - request: {}
        response:
          status: 200
          body:
            data:
              - id: doc-1
                title: First document
        expect:
          id: doc-1
          title: First document
`

const readsIssueDoc = `  - id: example-wiki.issues.get
    summary: Read one issue.
    access: read
    method: GET
    path: /issues/{key}
    params:
      - name: key
        type: IssueKey
        in: path
        required: true
    response:
      fields:
        title:
          pointer: /title
    examples:
      - request:
          key: PROJ-1
        response:
          status: 200
          body:
            title: First issue
        expect:
          title: First issue
`

const readsValueDoc = `  - id: example-wiki.pages.find
    summary: Find pages by their icon, redirect addresses, and events.
    access: read
    method: GET
    path: /pages
    params:
      - name: icon
        type: Icon
        in: query
        required: false
      - name: urls
        type: URLList
        in: query
        required: false
      - name: events
        type: EventList
        in: query
        required: false
    response:
      fields:
        id:
          pointer: /id
    examples:
      - request:
          icon: star
          urls: [https://docs.example.test/callback]
          events: [documents.create]
        response:
          status: 200
          body:
            id: page-1
        expect:
          id: page-1
`

const (
	readsFirst = "example-wiki.docs.first"
	readsIssue = "example-wiki.issues.get"
	readsFind  = "example-wiki.pages.find"
	// readsEmail is an address that the reply holds and no field declares.
	readsEmail = "ann@example.test"
	// readsRefused is a value that the field refuses, and that no failure may show.
	readsRefused = "not valid!"

	// The fields that a scenario adds to the document operation.
	readsIDField       = "        id:\n          pointer: /id\n          format: id\n"
	readsLabelsField   = "        labels:\n          pointer: /labels\n          format: strings\n"
	readsFlagsField    = "        flags:\n          pointer: /flags\n          bool_map: true\n"
	readsRequiredTitle = "        title:\n          pointer: /title\n"
)

// readsValue returns a value of the closed format.
func readsValue(format string) string {
	values := map[string]string{
		"id":       "doc-1",
		"uuid":     "123e4567-e89b-12d3-a456-426614174000",
		"share-id": "share-a1-b2",
	}
	return values[format]
}

// registerReadSteps binds the steps of reads-and-fields.feature.
func (w *world) registerReadSteps(bind *bddsuite.Binder) {
	w.registerDeclaredReadSteps(bind)
	w.registerFirstAndRequiredSteps(bind)
	w.registerFormatSteps(bind)
	w.registerStringsAndRecordSteps(bind)
	w.registerFlagMapSteps(bind)
	w.registerRefusedCallSteps(bind)
	w.registerAcceptedCallSteps(bind)
}

func (w *world) registerDeclaredReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^the validated example spec and a replay of its list example$`, w.aReplayOfTheListExample)
	bind.When(`^the caller runs the list read$`, w.runsTheRead)
	bind.Then(`^one request is sent with the declared method, path, and header$`, w.theDeclaredRequestIsSent)
	bind.Then(`^the result holds each declared field of the list items$`, w.theListItemsHoldEachField)
	bind.Given(`^the validated example spec and a replay of its single-document example$`, w.aReplayOfTheDocumentExample)
	bind.When(`^the caller runs the object read$`, w.runsTheRead)
	bind.Then(`^the result holds each declared field of the object$`, w.theObjectHoldsEachField)
	bind.Given(`^a validated object read whose reply is a list$`, w.anObjectReplyThatIsAList)
	bind.Then(`^the read fails with an unexpected response and returns no record$`, w.unexpectedWithoutARecord)
	bind.Given(`^a validated read whose declared field holds an object in the reply$`, w.aScalarThatHoldsAnObject)
	bind.Then(`^the read fails and returns no record$`, w.failsWithoutARecord)
}

func (w *world) registerFirstAndRequiredSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated first-item read and a reply with two items$`, w.aFirstItemReadOfTwoItems)
	bind.Then(`^the result holds the fields of the first item only$`, w.theFirstItemOnly)
	bind.Given(`^a validated first-item read and a reply with an empty list$`, w.aFirstItemReadOfNoItems)
	bind.Then(`^the read fails with the not-found code of its kind and returns no record$`, w.notFoundWithoutARecord)
	bind.Given(`^a validated first-item read whose first pointer holds (an object|a text)$`, w.aFirstPointerWithoutAList)
	bind.Given(`^a validated read whose required field is (missing|null|empty) in the reply$`, w.aRequiredFieldThatIs)
	bind.Given(`^a validated list read whose second item lacks a required value$`, w.aListItemWithoutARequiredValue)
	bind.Then(`^the read fails with an unexpected response and returns no partial list$`, w.unexpectedWithoutItems)
}

func (w *world) registerFormatSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose id field names the format id and the reply holds a value of another shape$`, w.anIDOfAnotherShape)
	bind.Given(`^a validated read whose field names the format (id|uuid|share-id)$`, w.aFieldOfTheFormat)
	bind.When(`^the caller runs the read with a reply value of the (id|uuid|share-id) form$`, w.readsAValueOfTheForm)
	bind.Then(`^the field holds the value$`, w.theFieldHoldsTheValue)
	bind.Given(`^a validated read whose reply holds a value that a field refuses$`, w.aRefusedReplyValue)
	bind.Then(`^the error names the field path$`, w.theErrorNamesTheFieldPath)
	bind.Then(`^the error does not show the value of the reply$`, w.theErrorHidesThePlantedValue)
}

func (w *world) registerStringsAndRecordSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field is a strings field and the reply holds a list of strings$`, w.aListOfStrings)
	bind.Then(`^the field holds the strings in reply order$`, w.theStringsKeepTheirOrder)
	bind.Given(`^a validated read whose strings field holds (a list with a number in it|a value that is not a list)$`, w.stringsThatAreNotStrings)
	bind.Given(`^a validated read whose optional strings field is missing from the reply$`, w.aMissingStringsField)
	bind.Then(`^the strings field is null$`, w.theStringsFieldIsNull)
	bind.Then(`^the record holds every declared field$`, w.theRecordHoldsEveryField)
	bind.Given(`^a validated read with a nested record field and a reply that holds an extra e-mail address in the record$`, w.aNestedRecordWithAnExtraAddress)
	bind.Then(`^the nested record holds the declared sub-fields only$`, w.theNestedRecordHoldsDeclaredFields)
	bind.Then(`^the e-mail address reaches no output, no error, and no log$`, w.theAddressReachesNoOutput)
	bind.Given(`^a validated nested record whose sub-field points at an object in the reply$`, w.aSubFieldAtAnObject)
	bind.Then(`^the read fails with an unexpected response naming the dotted path of the sub-field$`, w.failsAsUnexpectedNamingTheField)
	bind.Then(`^no record is returned$`, w.noRecordIsReturned)
	bind.Given(`^a validated nested record whose required sub-field is missing in the reply$`, w.aMissingSubField)
}

func (w *world) registerFlagMapSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field is an open flag map and a reply with three keys$`, w.aFlagMapOfThreeKeys)
	bind.Then(`^the field holds the three keys in sorted order with their flag values$`, w.theFlagsAreSorted)
	bind.Given(`^a validated read whose field is an open flag map and a reply with an empty object$`, w.anEmptyFlagMap)
	bind.Then(`^the field holds an empty record and the read succeeds$`, w.theFlagMapIsEmpty)
	bind.Given(`^a validated read whose flag map holds (a number|a text) under one key$`, w.aFlagThatIsNotAFlag)
	bind.Then(`^the read fails with an unexpected response naming the dotted path of the key$`, w.failsAsUnexpectedNamingTheField)
	bind.Then(`^the value is not kept in the record$`, w.noRecordIsReturned)
	bind.Given(`^a validated read with an optional flag map and a reply that lacks it$`, w.anAbsentOptionalFlagMap)
	bind.Then(`^the flag map is an empty record$`, w.theFlagMapIsEmpty)
	bind.Given(`^a validated read with a required flag map and a reply that lacks it$`, w.anAbsentRequiredFlagMap)
	bind.Given(`^a validated read whose flag map has a fallback pointer and a reply that holds only the fallback object$`, w.aFlagMapInTheFallbackShape)
	bind.Then(`^the flag map holds the flags of the fallback object$`, w.theFlagsAreTheFallback)
}

func (w *world) registerRefusedCallSteps(bind *bddsuite.Binder) {
	bind.When(`^the caller runs a read with an argument the spec does not declare$`, w.readsWithAnUndeclaredArgument)
	bind.Given(`^the validated example spec and a call with (a missing required path argument|a path argument of the wrong kind)$`, w.aBadPathArgument)
	bind.Given(`^a read whose path takes an issue key and the caller passes (a lower-case key|a key with a separator)$`, w.aKeyThatIsNotCanonical)
	bind.Then(`^the call fails with invalid document ID and no request is sent$`, w.refusedWithoutARequest)
	bind.Then(`^the error does not show the key$`, w.theErrorHidesThePlantedValue)
	bind.Given(`^a read with an (icon|URL list|event list) argument of the value (a blank icon|a redirect address that is not HTTPS|an event name that is neither a star nor dotted)$`, w.aRefusedParameterValue)
	bind.Then(`^the call is refused by the catalog and no request is sent$`, w.refusedWithoutARequest)
}

func (w *world) registerAcceptedCallSteps(bind *bddsuite.Binder) {
	bind.Given(`^a read whose path takes an issue key and the caller passes a canonical key$`, w.aCanonicalKey)
	bind.Given(`^a read with a valid icon, URL list, and event list argument$`, w.validCatalogValues)
	bind.Then(`^the replay answers the rendered request and the read succeeds$`, w.theReplayAnswers)
}

// documentBody keeps a read of one document with the extra fields, which gets the body.
func (w *world) documentBody(fields, body string) (*call, error) {
	return w.prepare(readsObjectDoc(fields), requestsOne, map[string]any{"id": "doc-1"}, rebindJSON(http.StatusOK, body))
}

// namedReply is documentBody for a read whose failure must name the path.
func (w *world) namedReply(fields, body, named string) error {
	c, err := w.documentBody(fields, body)
	if err != nil {
		return err
	}
	c.named = named
	return nil
}

func (w *world) aReplayOfTheListExample() error {
	_, err := w.prepareStub(readsListDoc, pagingByCursor, map[string]any{"limit": 20})
	return err
}

func (w *world) theDeclaredRequestIsSent() error {
	return w.onlyExchange(func(sent wireExchange) error {
		if sent.method != http.MethodGet || sent.path != "/v1/docs" || sent.header.Get("X-Example-Client") != "retriever" {
			return fmt.Errorf("the request is %s %s with client %q, want the declared method, path, and header",
				sent.method, sent.path, sent.header.Get("X-Example-Client"))
		}
		return nil
	})
}

func (w *world) theListItemsHoldEachField() error {
	return w.succeeded(func(c *call) error {
		items := c.record.Items()
		if len(items) != 1 || items[0].Str("id") != "doc-1" || items[0].Str("title") != "First document" {
			return fmt.Errorf("the items do not hold each declared field: %d items", len(items))
		}
		return nil
	})
}

func (w *world) aReplayOfTheDocumentExample() error {
	_, err := w.prepareStub(readsObjectDoc("        body:\n          pointer: /body\n"), requestsOne, map[string]any{"id": "doc-1"})
	return err
}

func (w *world) theObjectHoldsEachField() error {
	return w.succeeded(func(c *call) error {
		if c.record.Str("title") != "First document" || c.record.Str("body") != "Hello" {
			return fmt.Errorf("the record holds title %q and body %q, want both declared fields", c.record.Str("title"), c.record.Str("body"))
		}
		return nil
	})
}

func (w *world) anObjectReplyThatIsAList() error {
	_, err := w.documentBody("", `[{"title":"First document"}]`)
	return err
}

// recordIsEmpty checks that the call returned no field.
func recordIsEmpty(c *call) error {
	if n := len(c.record.Fields()); n != 0 {
		return fmt.Errorf("a record of %d fields is returned, want none", n)
	}
	return nil
}

func (w *world) noRecordIsReturned() error {
	return w.each(recordIsEmpty)
}

func (w *world) unexpectedWithoutARecord() error {
	if err := w.failsAsUnexpected(); err != nil {
		return err
	}
	return w.noRecordIsReturned()
}

func (w *world) aScalarThatHoldsAnObject() error {
	_, err := w.documentBody("", `{"title":{"text":"First document"}}`)
	return err
}

func (w *world) failsWithoutARecord() error {
	return w.each(func(c *call) error {
		if c.err == nil {
			return errors.New("the read returns no error, want a failure")
		}
		return recordIsEmpty(c)
	})
}

// firstRead keeps a first-item read, which gets the body.
func (w *world) firstRead(body string) error {
	return w.preparing(readsFirstDoc, readsFirst, nil, rebindJSON(http.StatusOK, body))
}

func (w *world) aFirstItemReadOfTwoItems() error {
	return w.firstRead(`{"data":[{"id":"doc-1","title":"First document"},{"id":"doc-2","title":"Second"}]}`)
}

func (w *world) theFirstItemOnly() error {
	return w.succeeded(func(c *call) error {
		if c.record.IsList() || c.record.Str("id") != "doc-1" || c.record.Str("title") != "First document" {
			return fmt.Errorf("the record holds id %q, want the fields of item zero only", c.record.Str("id"))
		}
		return nil
	})
}

func (w *world) aFirstItemReadOfNoItems() error {
	return w.firstRead(`{"data":[]}`)
}

func (w *world) notFoundWithoutARecord() error {
	if err := w.failsAsNotFound(); err != nil {
		return err
	}
	return w.noRecordIsReturned()
}

func (w *world) aFirstPointerWithoutAList(value string) error {
	bodies := map[string]string{"an object": `{"data":{"id":"doc-1"}}`, "a text": `{"data":"doc-1"}`}
	return w.firstRead(bodies[value])
}

func (w *world) aRequiredFieldThatIs(state string) error {
	bodies := map[string]string{
		"missing": `{"body":"Hello"}`,
		"null":    `{"title":null,"body":"Hello"}`,
		"empty":   `{"title":"","body":"Hello"}`,
	}
	doc, err := wireReplace(readsObjectDoc(""), readsRequiredTitle, readsRequiredTitle+"          required: true\n")
	if err != nil {
		return err
	}
	return w.preparing(doc, requestsOne, map[string]any{"id": "doc-1"}, rebindJSON(http.StatusOK, bodies[state]))
}

func (w *world) aListItemWithoutARequiredValue() error {
	doc, err := wireReplace(readsListDoc, readsRequiredTitle, readsRequiredTitle+"          required: true\n")
	if err != nil {
		return err
	}
	return w.preparing(doc, pagingByCursor, nil, rebindJSON(http.StatusOK,
		`{"items":[{"id":"doc-1","title":"First"},{"id":"doc-2"}],"next_cursor":null}`))
}

func (w *world) anIDOfAnotherShape() error {
	_, err := w.documentBody(readsIDField, `{"id":7,"title":"First document"}`)
	return err
}

// The Given names the format and the When sends the reply, so the call is prepared by the When.
func (w *world) aFieldOfTheFormat(format string) error {
	w.formatField = fmt.Sprintf("        value:\n          pointer: /value\n          format: %s\n", format)
	return nil
}

func (w *world) readsAValueOfTheForm(ctx context.Context, format string) error {
	if w.formatField == "" {
		return errors.New("the scenario named no field format")
	}
	c, err := w.documentBody(w.formatField, fmt.Sprintf(`{"title":"First document","value":%q}`, readsValue(format)))
	if err != nil {
		return err
	}
	c.named = readsValue(format)
	return w.runsTheRead(ctx)
}

func (w *world) theFieldHoldsTheValue() error {
	return w.succeeded(func(c *call) error {
		if c.named == "" || c.record.Str("value") != c.named {
			return fmt.Errorf("the field holds %q, want %q", c.record.Str("value"), c.named)
		}
		return nil
	})
}

func (w *world) aRefusedReplyValue() error {
	c, err := w.documentBody(strings.Replace(readsIDField, "id:", "doc_id:", 1),
		`{"id":"`+readsRefused+`","title":"First document"}`)
	if err != nil {
		return err
	}
	c.named, c.planted = "doc_id", readsRefused
	return nil
}

func (w *world) theErrorNamesTheFieldPath() error {
	return w.each(func(c *call) error { return names(c.err, c.named) })
}

func (w *world) theErrorHidesThePlantedValue() error {
	return w.each(func(c *call) error { return hides(c.err, c.planted) })
}

func (w *world) aListOfStrings() error {
	_, err := w.documentBody(readsLabelsField, `{"title":"First document","labels":["b","a"]}`)
	return err
}

func (w *world) theStringsKeepTheirOrder() error {
	return w.succeeded(func(c *call) error {
		if got, _ := c.record.Get("labels"); fmt.Sprint(got) != "[b a]" {
			return fmt.Errorf("the strings field holds %v, want the reply order b then a", got)
		}
		return nil
	})
}

func (w *world) stringsThatAreNotStrings(reply string) error {
	bodies := map[string]string{
		"a list with a number in it": `{"title":"First document","labels":["a",1]}`,
		"a value that is not a list": `{"title":"First document","labels":"a"}`,
	}
	_, err := w.documentBody(readsLabelsField, bodies[reply])
	return err
}

func (w *world) aMissingStringsField() error {
	_, err := w.documentBody(readsLabelsField, `{"title":"First document"}`)
	return err
}

func (w *world) theStringsFieldIsNull() error {
	return w.fieldIsNull("labels")
}

func (w *world) theRecordHoldsEveryField() error {
	return w.succeeded(func(c *call) error {
		if c.record.Str("title") != "First document" || len(c.record.Fields()) != 2 {
			return fmt.Errorf("the record holds %d fields, want every declared field", len(c.record.Fields()))
		}
		return nil
	})
}

func (w *world) aNestedRecordWithAnExtraAddress() error {
	_, err := w.documentBody("        author:\n          object:\n            name:\n              pointer: /author/name\n",
		`{"title":"First document","author":{"name":"Ann","email":"`+readsEmail+`"}}`)
	return err
}

func (w *world) theNestedRecordHoldsDeclaredFields() error {
	return w.succeeded(func(c *call) error {
		nested := c.record.Rec("author")
		if len(nested.Fields()) != 1 || nested.Str("name") != "Ann" {
			return fmt.Errorf("the nested record holds %d fields, want the declared name only", len(nested.Fields()))
		}
		return nil
	})
}

func (w *world) theAddressReachesNoOutput() error {
	return w.succeeded(func(c *call) error {
		if strings.Contains(fmt.Sprintf("%v", c.record.Fields()), readsEmail) {
			return errors.New("the e-mail address reaches the output")
		}
		return nil
	})
}

func (w *world) aSubFieldAtAnObject() error {
	return w.namedReply("        author:\n          object:\n            info:\n              pointer: /author\n",
		`{"title":"First document","author":{"name":"Ann"}}`, "author.info")
}

func (w *world) aMissingSubField() error {
	return w.namedReply("        author:\n          object:\n            name:\n              pointer: /author/name\n              required: true\n",
		`{"title":"First document","author":{"email":"`+readsEmail+`"}}`, "author.name")
}

// flagsRead keeps a read of one document with a flag map, which gets the body.
func (w *world) flagsRead(body string) error {
	_, err := w.documentBody(readsFlagsField, body)
	return err
}

func (w *world) aFlagMapOfThreeKeys() error {
	return w.flagsRead(`{"title":"First document","flags":{"zeta":true,"alpha":false,"mid":true}}`)
}

func (w *world) theFlagsAreSorted() error {
	return w.succeeded(func(c *call) error {
		flags := c.record.Rec("flags").Fields()
		got := make([]string, 0, len(flags))
		for _, f := range flags {
			got = append(got, fmt.Sprintf("%s=%v", f.Name, f.Value))
		}
		if want := "alpha=false,mid=true,zeta=true"; strings.Join(got, ",") != want {
			return fmt.Errorf("the flags are %v, want %s", got, want)
		}
		return nil
	})
}

func (w *world) anEmptyFlagMap() error {
	return w.flagsRead(`{"title":"First document","flags":{}}`)
}

func (w *world) anAbsentOptionalFlagMap() error {
	return w.flagsRead(`{"title":"First document"}`)
}

func (w *world) theFlagMapIsEmpty() error {
	return w.succeeded(func(c *call) error {
		v, ok := c.record.Get("flags")
		flags, isRecord := v.(contract.Record)
		if !ok || !isRecord || len(flags.Fields()) != 0 {
			return fmt.Errorf("the flag map is %v, want an empty record", v)
		}
		return nil
	})
}

func (w *world) aFlagThatIsNotAFlag(value string) error {
	bodies := map[string]string{
		"a number": `{"title":"First document","flags":{"alpha":5}}`,
		"a text":   `{"title":"First document","flags":{"alpha":"yes"}}`,
	}
	return w.namedReply(readsFlagsField, bodies[value], "flags.alpha")
}

func (w *world) anAbsentRequiredFlagMap() error {
	return w.namedReply(readsFlagsField+"          required: true\n", `{"title":"First document"}`, "flags")
}

func (w *world) aFlagMapInTheFallbackShape() error {
	_, err := w.documentBody("        flags:\n          pointer: /flags_v2\n          fallback_pointer: /flags\n          bool_map: true\n",
		`{"title":"First document","flags":{"alpha":true}}`)
	return err
}

func (w *world) theFlagsAreTheFallback() error {
	return w.succeeded(func(c *call) error {
		if v, _ := c.record.Rec("flags").Get("alpha"); v != true {
			return fmt.Errorf("the flag map holds alpha %v, want the fallback flags", v)
		}
		return nil
	})
}

// The Given is the example spec of the construction scenarios. The When adds the argument to its call, and also reads
// one document with it, so both a list read and a document read are refused.
func (w *world) readsWithAnUndeclaredArgument(ctx context.Context) error {
	if _, err := w.documentBody("", `{"title":"First document"}`); err != nil {
		return err
	}
	for _, c := range w.calls {
		if c.args == nil {
			c.args = map[string]any{}
		}
		c.args["extra"] = "x"
		c.wantErr = contract.ErrUnknownArgument
	}
	return w.runsTheRead(ctx)
}

// refusedRead keeps a call that the Then expects to be refused with the error.
func (w *world) refusedRead(operations string, op contract.OperationID, args map[string]any, wantErr error) (*call, error) {
	c, err := w.prepare(operations, op, args, rebindJSON(http.StatusOK, `{"title":"First document","id":"page-1"}`))
	if err != nil {
		return nil, err
	}
	c.wantErr = wantErr
	return c, nil
}

func (w *world) aBadPathArgument(problem string) error {
	args, wantErr := map[string]any{}, contract.ErrMissingArgument
	if problem == "a path argument of the wrong kind" {
		args, wantErr = map[string]any{"id": 42}, contract.ErrInvalidID
	}
	_, err := w.refusedRead(readsObjectDoc(""), requestsOne, args, wantErr)
	return err
}

func (w *world) aKeyThatIsNotCanonical(kind string) error {
	key := map[string]string{"a lower-case key": "proj-1", "a key with a separator": "PROJ/1"}[kind]
	c, err := w.refusedRead(readsIssueDoc, readsIssue, map[string]any{"key": key}, contract.ErrInvalidDocumentID)
	if err != nil {
		return err
	}
	c.planted = key
	return nil
}

func (w *world) aRefusedParameterValue(kind, _ string) error {
	rows := map[string]struct {
		name    string
		value   any
		wantErr error
	}{
		"icon":       {name: "icon", value: "   ", wantErr: contract.ErrInvalidIcon},
		"URL list":   {name: "urls", value: []string{"http://docs.example.test/callback"}, wantErr: contract.ErrInvalidURL},
		"event list": {name: "events", value: []string{"bogus"}, wantErr: contract.ErrInvalidName},
	}
	row := rows[kind]
	_, err := w.refusedRead(readsValueDoc, readsFind, map[string]any{row.name: row.value}, row.wantErr)
	return err
}

// replayRead keeps a read that the replay answers, and the field the reply of the example holds.
func (w *world) replayRead(operations string, op contract.OperationID, args map[string]any, field, value string) error {
	c, err := w.prepareStub(operations, op, args)
	if err != nil {
		return err
	}
	c.field, c.named = field, value
	return nil
}

func (w *world) aCanonicalKey() error {
	return w.replayRead(readsIssueDoc, readsIssue, map[string]any{"key": "PROJ-1"}, "title", "First issue")
}

func (w *world) validCatalogValues() error {
	return w.replayRead(readsValueDoc, readsFind, map[string]any{
		"icon":   "star",
		"urls":   []string{"https://docs.example.test/callback"},
		"events": []string{"documents.create"},
	}, "id", "page-1")
}

func (w *world) theReplayAnswers() error {
	return w.succeeded(func(c *call) error {
		if c.named == "" || c.record.Str(c.field) != c.named || len(c.requests()) != 1 {
			return errors.New("the replay did not answer the rendered request")
		}
		return nil
	})
}
