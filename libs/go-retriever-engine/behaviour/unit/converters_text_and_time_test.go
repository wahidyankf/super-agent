package unit_test

import (
	"errors"
	"fmt"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// wireCapped returns the document of the operations with a reply cap of the given bytes.
func wireCapped(capBytes int, operations string) (string, error) {
	header, err := wireReplace(rebindHeader, "timeout_seconds: 20", fmt.Sprintf("timeout_seconds: 20\n  max_reply_bytes: %d", capBytes))
	if err != nil {
		return "", err
	}
	return header + operations, nil
}

// addCapped keeps a call over the operations with a reply cap, which answers with the body.
func (w *world) addCapped(capBytes int, operations string, op contract.OperationID, args map[string]any, body string) error {
	doc, err := wireCapped(capBytes, operations)
	if err != nil {
		return err
	}
	_, err = w.add(doc, op, args, rebindJSON(200, body))
	return err
}

// wireEditorOps are the editor-data operations: a POST read whose text field converts the editor data, with a fallback
// to the raw text, and a second field that converts the same editor data, so that a binding can make the shared budget
// run out.
const wireEditorOps = `  - id: example-wiki.comments.get
    summary: Read one comment.
    access: read
    method: POST
    read_over_post: true
    path: /comments/info
    params:
      - name: id
        type: ID
        in: body
        required: true
    body:
      id: "{{id}}"
    response:
      fields:
        id:
          pointer: /data/id
          required: true
        text:
          pointer: /data/data
          fallback_pointer: /data/text
          convert: text-from-editor-data
        again:
          pointer: /data/data
          convert: text-from-editor-data
    examples:
      - request:
          id: c1
        response:
          status: 200
          body:
            data:
              id: c1
              text: Nice
        expect:
          id: c1
          text: Nice
`

// wireHostOps is the hostname operation: a list of webhooks whose address fields keep only the host name.
const wireHostOps = `  - id: example-wiki.hooks.list
    summary: List the webhook subscriptions of the wiki.
    access: read
    method: GET
    path: /hooks
    response:
      items: /items
      fields:
        id:
          pointer: /id
          required: true
          format: id
        urlHost:
          pointer: /url
          convert: hostname
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - id: h1
                url: https://hooks.example.test/x
        expect:
          id: h1
          urlHost: hooks.example.test
`

// wireJiraOps is the Jira text operation: a read of one issue whose timestamp, date, and title use the Jira converters,
// and whose title is also mapped a second time, so that a binding can make the shared budget run out.
const wireJiraOps = `  - id: example-wiki.issues.get
    summary: Read one issue.
    access: read
    method: GET
    path: /issues/{id}
    params:
      - name: id
        type: ID
        in: path
        required: true
    response:
      fields:
        updated:
          pointer: /fields/updated
          convert: jira-time
        due:
          pointer: /fields/duedate
          convert: jira-date
        summary:
          pointer: /fields/summary
          convert: jira-title
        summary_copy:
          pointer: /fields/summary
          convert: jira-title
        meta:
          object:
            notes:
              pointer: /fields/notes
              convert: jira-title
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            fields:
              updated: "2026-11-02T09:15:00.000+0700"
              duedate: "2026-12-01"
              summary: First issue
        expect:
          updated: "2026-11-02T02:15:00Z"
          due: "2026-12-01"
          summary: First issue
`

// The operations of the converter specs.
const (
	wireComment = "example-wiki.comments.get"
	wireHooks   = "example-wiki.hooks.list"
	wireIssue   = "example-wiki.issues.get"
)

// wireJiraFields are the fields that the Jira converters map.
func wireJiraFields() []string {
	return []string{"updated", "due", "summary"}
}

// registerTextAndTimeSteps binds the steps of converters-text-and-time.feature.
func (w *world) registerTextAndTimeSteps(bind *bddsuite.Binder) {
	w.registerEditorSteps(bind)
	w.registerHostnameSteps(bind)
	w.registerJiraSteps(bind)
}

func (w *world) registerEditorSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field names the editor-data converter and a reply holding editor data$`, w.aReplyOfEditorData)
	bind.Then(`^the field holds the plain text of each block on its own line$`, w.theTextHoldsOneBlockPerLine)
	bind.Then(`^a mention appears as its label with an at sign$`, w.theMentionAppearsWithAnAtSign)
	bind.Then(`^the editor JSON does not reach the record$`, w.theEditorJSONIsAbsent)
	bind.Given(`^a validated read whose field names the editor-data converter and a reply with plain text and no editor data$`, w.aReplyOfPlainText)
	bind.Then(`^the field holds the raw text unchanged$`, w.theTextIsTheRawText)
	bind.Given(`^a validated read whose editor-data field is (missing|null)$`, w.anEditorFieldThatIs)
	bind.Given(`^a validated read whose editor-data field holds (a number|a flag)$`, w.anEditorFieldHolding)
	bind.Given(`^a validated read whose editor data converts to more text than one reply may hold$`, w.editorTextOverTheBudget)
}

func (w *world) registerHostnameSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field names the hostname converter and a reply holding a full address$`, w.aReplyOfAFullAddress)
	bind.Then(`^the field holds only the host name of the address$`, w.theFieldHoldsTheHostName)
	bind.Given(`^a validated read whose hostname field is (an address the converter cannot parse|missing)$`, w.aHostnameFieldThatIs)
	bind.Then(`^the field holds the empty text$`, w.theHostnameIsEmpty)
}

func (w *world) registerJiraSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read naming the Jira converters and a reply with a timestamp, a date, and a title$`, w.aJiraReply)
	bind.Then(`^the timestamp is an RFC 3339 time in UTC$`, w.theTimestampIsInUTC)
	bind.Then(`^the date passes through unchanged$`, w.theDatePassesThrough)
	bind.Then(`^the title stays on one line$`, w.theTitleIsOneLine)
	bind.Given(`^a validated Jira title field and a reply title longer than the limit of 255 characters$`, w.aLongJiraTitle)
	bind.Then(`^the title holds at most 255 characters$`, w.theTitleHoldsAtMost255)
	bind.Then(`^no line break, control character, or bidi override reaches the output$`, w.theTitleHoldsOnlyVisibleText)
	bind.Given(`^a validated read whose Jira date field holds a bare year$`, w.aJiraDateThatIsAYear)
	bind.Then(`^the field holds the empty text and the field is present$`, w.theFieldsAreEmptyAndPresent)
	bind.Given(`^a validated read whose Jira converter field holds a number, a flag, an object, or a list$`, w.jiraFieldsOfOtherShapes)
	bind.Then(`^each such field holds the empty text and the row is kept$`, w.theFieldsAreEmptyAndPresent)
	bind.Given(`^a validated read whose Jira converter field is missing or null in the reply$`, w.jiraFieldsMissingOrNull)
	bind.Given(`^a validated read whose Jira converter output would pass the budget of one reply$`, w.jiraTextOverTheBudget)
}

func wireEditorBody(words string) string {
	return `{"data":{"id":"c1","data":{"type":"doc","content":[` + wireParagraph(words) + `]}}}`
}

// commentCall keeps a read of one comment whose reply has the body.
func (w *world) commentCall(body string) error {
	c, err := w.prepare(wireEditorOps, wireComment, map[string]any{"id": "c1"}, rebindJSON(200, body))
	if err != nil {
		return err
	}
	c.field = "text"
	return nil
}

func (w *world) aReplyOfEditorData() error {
	return w.commentCall(`{"data":{"id":"c1","data":{"type":"doc","content":[` +
		wireParagraph("Hello") + `,` +
		`{"type":"paragraph","content":[{"type":"text","text":"Hi "},{"type":"mention","attrs":{"label":"Ana"}}]}` +
		`]}}}`)
}

// textCheck checks the text field of every call that succeeded.
func (w *world) textCheck(check func(got string) error) error {
	return w.succeeded(func(c *call) error { return check(c.record.Str("text")) })
}

// textIs checks that the named field of every call that succeeded holds the text.
func (w *world) textIs(field, want string) error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str(field); got != want {
			return fmt.Errorf("%s = %q, want %q", field, got, want)
		}
		return nil
	})
}

func (w *world) theTextHoldsOneBlockPerLine() error {
	return w.textIs("text", "Hello\nHi @Ana")
}

func (w *world) theMentionAppearsWithAnAtSign() error {
	return w.textCheck(func(got string) error {
		if !strings.Contains(got, "@Ana") {
			return fmt.Errorf("text = %q, want the mention label with an at sign", got)
		}
		return nil
	})
}

func (w *world) theEditorJSONIsAbsent() error {
	return w.textCheck(func(got string) error {
		if strings.ContainsAny(got, "{}") || strings.Contains(got, "paragraph") {
			return fmt.Errorf("the editor JSON reached the record: %q", got)
		}
		return nil
	})
}

func (w *world) aReplyOfPlainText() error {
	return w.commentCall(`{"data":{"id":"c1","text":"Nice"}}`)
}

func (w *world) theTextIsTheRawText() error {
	return w.textIs("text", "Nice")
}

func (w *world) anEditorFieldThatIs(state string) error {
	return w.commentCall(map[string]string{
		"missing": `{"data":{"id":"c1"}}`,
		"null":    `{"data":{"id":"c1","data":null}}`,
	}[state])
}

func (w *world) anEditorFieldHolding(value string) error {
	return w.commentCall(map[string]string{
		"a number": `{"data":{"id":"c1","data":7}}`,
		"a flag":   `{"data":{"id":"c1","data":true}}`,
	}[value])
}

func (w *world) editorTextOverTheBudget() error {
	body := wireEditorBody(strings.Repeat("a", 200))
	return w.addCapped(len(body), wireEditorOps, wireComment, map[string]any{"id": "c1"}, body)
}

// hookCall keeps a read of the webhook list whose reply has the body.
func (w *world) hookCall(body string) error {
	return w.preparing(wireHostOps, wireHooks, nil, rebindJSON(200, body))
}

func (w *world) aReplyOfAFullAddress() error {
	userInfo := "user" + ":" + "secret"
	return w.hookCall(`{"items":[{"id":"h1","url":"https://` + userInfo + `@hooks.example.test:8443/x?y=1"}]}`)
}

func (w *world) aHostnameFieldThatIs(state string) error {
	return w.hookCall(map[string]string{
		"an address the converter cannot parse": `{"items":[{"id":"h1","url":"::not an address"}]}`,
		"missing":                               `{"items":[{"id":"h1"}]}`,
	}[state])
}

// hostname checks the host name field of the first item of every call that succeeded.
func (w *world) hostname(want string) error {
	return w.succeeded(func(c *call) error {
		items := c.record.Items()
		if len(items) == 0 {
			return errors.New("the read returned no item")
		}
		v, present := items[0].Get("urlHost")
		if !present || v != want {
			return fmt.Errorf("urlHost = %v (present %v), want %q", v, present, want)
		}
		return nil
	})
}

func (w *world) theFieldHoldsTheHostName() error {
	return w.hostname("hooks.example.test")
}

func (w *world) theHostnameIsEmpty() error {
	return w.hostname("")
}

// issueCall keeps a read of one issue that the Jira converters map, whose reply has the body.
func (w *world) issueCall(body string) (*call, error) {
	c, err := w.prepare(wireJiraOps, wireIssue, map[string]any{"id": "doc-1"}, rebindJSON(200, body))
	if err != nil {
		return nil, err
	}
	c.fields = wireJiraFields()
	return c, nil
}

func (w *world) aJiraReply() error {
	_, err := w.issueCall(`{"fields":{"updated":"2026-11-02T09:15:00.000+0700","duedate":"2026-12-01","summary":"First\r\nissue"}}`)
	return err
}

func (w *world) theTimestampIsInUTC() error {
	return w.textIs("updated", "2026-11-02T02:15:00Z")
}

func (w *world) theDatePassesThrough() error {
	return w.textIs("due", "2026-12-01")
}

func (w *world) theTitleIsOneLine() error {
	return w.textIs("summary", "First issue")
}

// aLongJiraTitle prepares a read of a title over the limit, and one of a title with characters that may not be shown.
// The planted text of each call is the title that the read must give.
func (w *world) aLongJiraTitle() error {
	titles := []struct{ reply, want string }{
		{strings.Repeat("é", 300), strings.Repeat("é", 255)},
		{"Line one\nLine two\a" + string(rune(0x202e)) + "RTL", "Line one Line twoRTL"},
	}
	for _, title := range titles {
		c, err := w.issueCall(`{"fields":{"summary":` + quoteJSON(title.reply) + `}}`)
		if err != nil {
			return err
		}
		c.planted = title.want
	}
	return nil
}

func (w *world) theTitleHoldsAtMost255() error {
	return w.succeeded(func(c *call) error {
		got, want := len([]rune(c.record.Str("summary"))), len([]rune(c.planted))
		if got > 255 || got != want {
			return fmt.Errorf("title holds %d characters, want %d, at most 255", got, want)
		}
		return nil
	})
}

func (w *world) theTitleHoldsOnlyVisibleText() error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str("summary"); got != c.planted {
			return fmt.Errorf("summary = %q, want the visible text on one line", got)
		}
		return nil
	})
}

func (w *world) aJiraDateThatIsAYear() error {
	c, err := w.issueCall(`{"fields":{"duedate":"2026"}}`)
	if err != nil {
		return err
	}
	c.fields = []string{"due"}
	return nil
}

// theFieldsAreEmptyAndPresent checks each field that the Given of a call names.
func (w *world) theFieldsAreEmptyAndPresent() error {
	return w.succeeded(func(c *call) error {
		if len(c.fields) == 0 {
			return errors.New("the scenario names no field to check")
		}
		for _, name := range c.fields {
			v, present := c.record.Get(name)
			if !present || v != "" {
				return fmt.Errorf("%s = %v (present %v), want the empty text", name, v, present)
			}
		}
		return nil
	})
}

func (w *world) jiraFieldsOfOtherShapes() error {
	for _, shape := range []string{"5", "true", `{"a":1}`, `["x"]`} {
		if _, err := w.issueCall(`{"fields":{"updated":` + shape + `,"duedate":` + shape + `,"summary":` + shape + `}}`); err != nil {
			return fmt.Errorf("%s: %w", shape, err)
		}
	}
	return nil
}

func (w *world) jiraFieldsMissingOrNull() error {
	for _, body := range []string{`{"fields":{}}`, `{"fields":{"updated":null,"duedate":null,"summary":null}}`} {
		if _, err := w.issueCall(body); err != nil {
			return fmt.Errorf("%s: %w", body, err)
		}
	}
	return nil
}

func (w *world) jiraTextOverTheBudget() error {
	body := `{"fields":{"summary":"` + strings.Repeat(string(rune(0x1F600)), 255) + `"}}`
	return w.addCapped(len(body)+3, wireJiraOps, wireIssue, map[string]any{"id": "doc-1"}, body)
}
