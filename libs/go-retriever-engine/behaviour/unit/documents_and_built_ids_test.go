package unit_test

import (
	"errors"
	"fmt"
	"strings"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
)

// wireIssueDocOps is the document read of one issue: a title, the metadata lines with their skip, default, valid, and join
// rules, and a description that converts from ADF under a fixed heading with an empty text.
const wireIssueDocOps = `  - id: example-wiki.issues.get
    summary: Read one issue as a document.
    access: read
    method: GET
    path: /issues/{issueKey}
    params:
      - name: issueKey
        type: IssueKey
        in: path
        required: true
    response:
      echo: { param: issueKey, pointer: /key }
      fields:
        key:
          pointer: /key
        summary:
          pointer: /fields/summary
          convert: jira-title
        projectName:
          pointer: /fields/project/name
        issuetype:
          pointer: /fields/issuetype/name
        resolution:
          pointer: /fields/resolution/name
        assignee:
          pointer: /fields/assignee/displayName
        reporter:
          pointer: /fields/reporter/displayName
        labels:
          pointer: /fields/labels
          format: strings
        parent:
          pointer: /fields/parent/key
        updated:
          pointer: /fields/updated
          convert: jira-time
        due:
          pointer: /fields/duedate
          convert: jira-date
        description:
          pointer: /fields/description
          convert: markdown-from-adf
      document:
        title: summary
        lines:
          - { label: Key, verbatim: key }
          - { label: Project, pair: { name: projectName, key: key } }
          - { label: Type, field: issuetype }
          - { label: Resolution, field: resolution, skip_empty: true }
          - { label: Assignee, field: assignee, default: Unassigned }
          - { label: Reporter, field: reporter }
          - { label: Labels, field: labels, join: ", ", skip_empty: true }
          - { label: Parent, field: parent, valid: issue_key, skip_empty: true }
          - { label: Updated, verbatim: updated }
          - { label: Due, verbatim: due, skip_empty: true }
        body: { field: description, convert: markdown-from-adf, heading: Description, empty: "(no description)" }
    examples:
      - request:
          issueKey: EXAMPLE-12
        response:
          status: 200
          body:
            key: EXAMPLE-12
            fields:
              summary: Login fails on second try
        expect:
          key: EXAMPLE-12
          summary: Login fails on second try
`

// wireBuiltOps is the issue read whose identifiers are built from its key: a project key, an issue ID, a collection ID,
// and a browse URL, next to a plain field that carries the reply's own self link.
const wireBuiltOps = `  - id: example-wiki.issues.get
    summary: Read one issue with built IDs.
    access: read
    method: GET
    path: /issues/{issueKey}
    params:
      - name: issueKey
        type: IssueKey
        in: path
        required: true
    response:
      fields:
        projectKey:
          project_key: /key
        id:
          issue_id: /key
        collectionId:
          collection_id: /key
        url:
          browse_url: /key
        self:
          pointer: /self
    examples:
      - request:
          issueKey: EXAMPLE-12
        response:
          status: 200
          body:
            key: EXAMPLE-12
            self: https://docs.example.test/rest/api/3/issue/EXAMPLE-12
        expect:
          projectKey: EXAMPLE
          id: issue-EXAMPLE-12
          collectionId: project-EXAMPLE
          url: https://docs.example.test/browse/EXAMPLE-12
`

// wireBuiltListOps is a list read whose items each carry an issue key, with the project key built from each item's key.
const wireBuiltListOps = `  - id: example-wiki.issues.list
    summary: List issues with their project keys.
    access: read
    method: GET
    path: /issues
    response:
      items: /items
      fields:
        projectKey:
          project_key: /key
        key:
          pointer: /key
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - key: ALPHA-1
        expect:
          key: ALPHA-1
          projectKey: ALPHA
`

// wireLinkOps is a read whose only field is a browse URL built from the key, so that the built URL alone can exceed a
// small reply cap while the raw reply still fits it.
const wireLinkOps = `  - id: example-wiki.issues.link
    summary: Read the browse link of one issue.
    access: read
    method: GET
    path: /issues/{issueKey}
    params:
      - name: issueKey
        type: IssueKey
        in: path
        required: true
    response:
      fields:
        url:
          browse_url: /key
    examples:
      - request:
          issueKey: EXAMPLE-12
        response:
          status: 200
          body:
            key: EXAMPLE-12
        expect:
          url: https://docs.example.test/browse/EXAMPLE-12
`

// wireIssueDocBody is a reply that holds every declared field of one issue.
const wireIssueDocBody = `{"key":"EXAMPLE-12","fields":{` +
	`"summary":"Login fails on second try",` +
	`"project":{"name":"Example Project"},` +
	`"issuetype":{"name":"Bug"},` +
	`"resolution":{"name":"Fixed"},` +
	`"assignee":{"displayName":"Ana"},` +
	`"reporter":{"displayName":"Budi"},` +
	`"labels":["one","two"],` +
	`"parent":{"key":"EXAMPLE-1"},` +
	`"updated":"2026-11-02T09:15:00.000+0700",` +
	`"duedate":"2026-12-01",` +
	`"description":{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"Hello"}]}]}` +
	`}}`

// The operations of the built-identifier specs, and the field that a broken key is reported under.
const (
	wireIssueList  = "example-wiki.issues.list"
	wireIssueLink  = "example-wiki.issues.link"
	wireBuiltField = "collectionId"
)

// wireFullDocument is the document of wireIssueDocBody.
const wireFullDocument = "# Login fails on second try\n\n" +
	"- Key: EXAMPLE-12\n" +
	"- Project: Example Project (EXAMPLE-12)\n" +
	"- Type: Bug\n" +
	"- Resolution: Fixed\n" +
	"- Assignee: Ana\n" +
	"- Reporter: Budi\n" +
	"- Labels: one, two\n" +
	"- Parent: EXAMPLE-1\n" +
	"- Updated: 2026-11-02T02:15:00Z\n" +
	"- Due: 2026-12-01\n" +
	"\n## Description\n\nHello"

// registerDocumentSteps binds the steps of documents-and-built-ids.feature.
func (w *world) registerDocumentSteps(bind *bddsuite.Binder) {
	w.registerLayoutSteps(bind)
	w.registerBuiltIDSteps(bind)
}

func (w *world) registerLayoutSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated document read whose summary and field values hold a heading and a link$`, w.aDocumentWithMarkupInItsValues)
	bind.Then(`^each value appears as the literal text the reply holds$`, w.theValuesStayLiteral)
	bind.Given(`^a validated document layout with a skipped line and a line without a skip rule, both empty$`, w.aDocumentWithEmptyLines)
	bind.Then(`^the skipped line is absent from the document$`, w.theSkippedLineIsAbsent)
	bind.Then(`^the line without a skip rule is present and empty$`, w.theOtherLineIsEmpty)
	bind.Given(`^a validated document layout whose assignee is unset and whose description is null$`, w.aDocumentWithoutAssigneeOrDescription)
	bind.Then(`^the assignee line shows the default text Unassigned$`, w.theAssigneeShowsTheDefault)
	bind.Then(`^the document ends with no trailing line break after the empty description$`, w.theDocumentEndsWithoutALineBreak)
	bind.Given(`^a validated document read of an object that holds every declared field$`, w.aDocumentOfAFullObject)
	bind.Then(`^the document holds the title, each metadata line, and the converted description in layout order$`, w.theDocumentHoldsEveryLine)
	bind.Given(`^a hand-built model with a document layout on a list response$`, w.aLayoutOnAList)
}

func (w *world) registerBuiltIDSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read with a built browse URL and a reply that plants another address in its own URL field$`, w.aReplyWithAnotherAddress)
	bind.Then(`^the browse URL carries the endpoint origin only$`, w.theBrowseURLCarriesTheOrigin)
	bind.Given(`^a validated read whose built ID field holds a key outside the issue-key shape$`, w.aKeyOutsideTheShape)
	bind.Then(`^the read fails naming the field$`, w.failsAsUnexpectedNamingTheField)
	bind.Then(`^the error does not show the planted value$`, w.theErrorDoesNotShowThePlantedValue)
	bind.Given(`^a validated read that builds a project key from a document ID and from a collection ID$`, w.aReadThatBuildsProjectKeys)
	bind.Then(`^each project key is the text before the last hyphen of its key$`, w.theProjectKeysEndBeforeTheHyphen)
	bind.Given(`^a validated read whose built ID key is (missing|held as a number)$`, w.aBuiltIDKeyThatIs)
	bind.Given(`^a validated list read whose items each carry a key$`, w.aListWithKeys)
	bind.Then(`^each item carries the project part of its own key$`, w.eachItemCarriesItsProject)
	bind.Given(`^a validated read whose built URL would exceed the output budget although the raw reply fits the cap$`, w.aBuiltURLOverTheBudget)
}

// issueRead keeps a read of one issue over the operations, whose reply has the body.
func (w *world) issueRead(operations, body string) (*call, error) {
	return w.prepare(operations, wireIssue, map[string]any{"issueKey": "EXAMPLE-12"}, rebindJSON(200, body))
}

// documentRead is issueRead over the document layout.
func (w *world) documentRead(body string) error {
	_, err := w.issueRead(wireIssueDocOps, body)
	return err
}

// document checks the Markdown document of every call that succeeded.
func (w *world) document(check func(doc string) error) error {
	return w.succeeded(func(c *call) error { return check(c.record.Str("markdown")) })
}

func (w *world) aDocumentWithMarkupInItsValues() error {
	return w.documentRead(`{"key":"EXAMPLE-12","fields":{"summary":"Fix [link](https://x.test)","issuetype":{"name":"**Bug**"}}}`)
}

func (w *world) theValuesStayLiteral() error {
	return w.document(func(doc string) error {
		for _, want := range []string{`# Fix \[link\](https://x.test)`, `- Type: \*\*Bug\*\*`} {
			if !strings.Contains(doc, want) {
				return fmt.Errorf("document %q does not hold the literal text %q", doc, want)
			}
		}
		return nil
	})
}

func (w *world) aDocumentWithEmptyLines() error {
	return w.documentRead(`{"key":"EXAMPLE-12","fields":{"summary":"Login fails"}}`)
}

func (w *world) theSkippedLineIsAbsent() error {
	return w.document(func(doc string) error {
		if strings.Contains(doc, "- Resolution:") {
			return fmt.Errorf("the skipped line is present:\n%s", doc)
		}
		return nil
	})
}

// documentHolds checks that every document holds the part.
func (w *world) documentHolds(part string) error {
	return w.document(func(doc string) error {
		if !strings.Contains(doc, part) {
			return fmt.Errorf("the document does not hold %q:\n%s", part, doc)
		}
		return nil
	})
}

func (w *world) theOtherLineIsEmpty() error {
	return w.documentHolds("- Reporter: \n")
}

func (w *world) aDocumentWithoutAssigneeOrDescription() error {
	return w.documentRead(`{"key":"EXAMPLE-12","fields":{"summary":"Login fails","assignee":null,"description":null}}`)
}

func (w *world) theAssigneeShowsTheDefault() error {
	return w.documentHolds("- Assignee: Unassigned\n")
}

func (w *world) theDocumentEndsWithoutALineBreak() error {
	return w.document(func(doc string) error {
		if !strings.HasSuffix(doc, "(no description)") {
			return fmt.Errorf("the document does not end with the empty description:\n%q", doc)
		}
		return nil
	})
}

func (w *world) aDocumentOfAFullObject() error {
	return w.documentRead(wireIssueDocBody)
}

func (w *world) theDocumentHoldsEveryLine() error {
	return w.document(func(doc string) error {
		if doc != wireFullDocument {
			return fmt.Errorf("document =\n%s\nwant\n%s", doc, wireFullDocument)
		}
		return nil
	})
}

func (w *world) aLayoutOnAList() error {
	source, err := rebindSpec(wireIssueDocOps)
	if err != nil {
		return err
	}
	layout := source.Operations[0].Response.Document
	if layout == nil {
		return errors.New("the document spec holds no layout")
	}
	return w.addFaultyBuild("a layout on a list", rebindHeader+wireBuiltListOps, func(op *spec.Operation) {
		op.Response.Document = layout
	})
}

func (w *world) aReplyWithAnotherAddress() error {
	_, err := w.issueRead(wireBuiltOps, `{"key":"EXAMPLE-12","self":"https://attacker.example/evil"}`)
	return err
}

func (w *world) theBrowseURLCarriesTheOrigin() error {
	return w.textIs("url", "https://docs.example.test/browse/EXAMPLE-12")
}

// builtIDRead keeps a read whose failure must name the built field.
func (w *world) builtIDRead(body string) (*call, error) {
	c, err := w.issueRead(wireBuiltOps, body)
	if err != nil {
		return nil, err
	}
	c.named = wireBuiltField
	return c, nil
}

func (w *world) aKeyOutsideTheShape() error {
	const planted = "not-a-key"
	c, err := w.builtIDRead(`{"key":"` + planted + `"}`)
	if err != nil {
		return err
	}
	c.planted = planted
	return nil
}

func (w *world) aReadThatBuildsProjectKeys() error {
	_, err := w.issueRead(wireBuiltOps, `{"key":"EXAMPLE-12","self":"https://docs.example.test/x"}`)
	return err
}

func (w *world) theProjectKeysEndBeforeTheHyphen() error {
	if err := w.textIs("projectKey", "EXAMPLE"); err != nil {
		return err
	}
	return w.textIs(wireBuiltField, "project-EXAMPLE")
}

func (w *world) aBuiltIDKeyThatIs(problem string) error {
	_, err := w.builtIDRead(map[string]string{
		"missing":          `{"self":"https://docs.example.test/x"}`,
		"held as a number": `{"key":12,"self":"https://docs.example.test/x"}`,
	}[problem])
	return err
}

func (w *world) aListWithKeys() error {
	return w.preparing(wireBuiltListOps, wireIssueList, nil, rebindJSON(200, `{"items":[{"key":"ALPHA-1"},{"key":"BETA-22"}]}`))
}

func (w *world) eachItemCarriesItsProject() error {
	return w.succeeded(func(c *call) error {
		items := c.record.Items()
		if len(items) != 2 {
			return fmt.Errorf("got %d items, want 2", len(items))
		}
		if items[0].Str("projectKey") != "ALPHA" || items[1].Str("projectKey") != "BETA" {
			return fmt.Errorf("project keys = %q, %q; want ALPHA, BETA", items[0].Str("projectKey"), items[1].Str("projectKey"))
		}
		return nil
	})
}

func (w *world) aBuiltURLOverTheBudget() error {
	return w.addCapped(40, wireLinkOps, wireIssueLink, map[string]any{"issueKey": "EXAMPLE-12"}, `{"key":"EXAMPLE-12"}`)
}
