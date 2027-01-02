package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
)

// wireADFOps are the operations of the ADF bindings: a read with a plain ADF field and a nested ADF field, and a write
// whose reply holds an ADF field. The examples are the replies the fixture would give.
//
//nolint:dupword // a reply field named body holds the ADF body
const wireADFOps = `  - id: example-wiki.docs.adf
    summary: Get one document with its ADF body as Markdown.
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
        body:
          pointer: /body
          convert: markdown-from-adf
        meta:
          object:
            notes:
              pointer: /meta/notes
              convert: markdown-from-adf
    examples:
      - request:
          id: doc-1
        response:
          status: 200
          body:
            title: First document
            body:
              type: doc
              version: 1
              content:
                - type: paragraph
                  content:
                    - type: text
                      text: Hello
        expect:
          title: First document
          body: Hello
  - id: example-wiki.docs.draft
    summary: Create a draft whose reply holds an ADF body.
    access: write
    method: POST
    path: /docs
    params:
      - name: title
        type: Name
        in: body
        required: true
    body:
      title: "{{title}}"
    response:
      fields:
        body:
          pointer: /body
          convert: markdown-from-adf
    examples:
      - request:
          title: First document
        response:
          status: 201
          body:
            body:
              type: doc
              version: 1
              content:
                - type: paragraph
                  content:
                    - type: text
                      text: Draft
        expect:
          body: Draft
`

// The operations of wireADFOps.
const (
	wireADFRead  = "example-wiki.docs.adf"
	wireADFWrite = "example-wiki.docs.draft"
)

// wirePlantedValue is a value that a reply holds where an ADF document belongs.
const wirePlantedValue = "98765"

// wireTruncated is the marker that ends a cut rendering.
const wireTruncated = "[truncated]"

// wireDeepText is the text that lies below the depth limit.
const wireDeepText = "deep-text"

// rendering is one document that a scenario renders: what its Given prepared, and what its When got back.
type rendering struct {
	name  string
	input json.RawMessage
	// wants are the parts that the output must hold.
	wants []string

	out string
	err error
}

// registerADFSteps binds the steps of converters-adf.feature.
func (w *world) registerADFSteps(bind *bddsuite.Binder) {
	w.registerADFReadSteps(bind)
	w.registerADFNodeSteps(bind)
	w.registerADFLimitSteps(bind)
}

func (w *world) registerADFReadSteps(bind *bddsuite.Binder) {
	bind.Given(`^a validated read whose field names markdown-from-adf and a reply that holds an ADF document$`, w.anADFReply)
	bind.Then(`^the field holds the document as Markdown$`, w.theFieldsHoldTheDocument)
	bind.Given(`^a validated write whose reply field names markdown-from-adf$`, w.anADFWriteReply)
	bind.Then(`^the field holds the reply document as Markdown$`, w.theFieldHoldsTheReplyDocument)
	bind.Given(`^a validated read whose optional ADF field is missing from the reply$`, w.anADFFieldThatIsMissing)
	bind.Then(`^the field is null$`, w.theFieldIsNull)
	bind.Given(`^a validated read whose ADF field holds a value that is not an ADF document$`, w.anADFFieldThatIsNotADocument)
	bind.Then(`^the error does not name the value$`, w.theErrorDoesNotShowThePlantedValue)
}

func (w *world) registerADFNodeSteps(bind *bddsuite.Binder) {
	bind.Given(`^an ADF document holding one (paragraph|heading|bullet list|ordered list|code block|blockquote|rule) node$`, w.anADFBlockNode)
	bind.Given(`^an ADF document holding one (strong mark|em mark|strike mark|link mark|mention|emoji|hardBreak|status|date) inline node or mark$`, w.anADFInlineNode)
	bind.When(`^the caller renders the document$`, w.rendersTheDocument)
	bind.When(`^the caller renders the input$`, w.rendersTheDocument)
	bind.Then(`^the output holds the Markdown form of the (paragraph|heading|bullet list|ordered list|code block|blockquote|rule) node$`, w.theOutputHoldsTheForm)
	bind.Then(`^the output holds the Markdown form of the (strong mark|em mark|strike mark|link mark|mention|emoji|hardBreak|status|date)$`, w.theOutputHoldsTheForm)
	bind.Given(`^an ADF document whose text nodes hold markup and control characters$`, w.anADFTextWithMarkup)
	bind.Then(`^every text is escaped$`, w.everyTextIsEscaped)
	bind.Then(`^every control character is removed$`, w.everyControlCharacterIsRemoved)
	bind.Given(`^an input that is not JSON or that is a JSON value that is not a document node$`, w.inputsThatAreNotADocument)
	bind.Then(`^the rendering fails with an unexpected response$`, w.theRenderingFailsAsUnexpected)
}

func (w *world) registerADFLimitSteps(bind *bddsuite.Binder) {
	bind.Given(`^an ADF document nested deeper than the depth limit$`, w.anADFTreeBelowTheDepthLimit)
	bind.Then(`^the output ends with the truncation marker$`, w.theOutputEndsWithTheMarker)
	bind.Then(`^the text below the limit is not shown$`, w.theTextBelowTheLimitIsNotShown)
	bind.Given(`^an ADF document with more nodes than the node limit$`, w.anADFWithTooManyNodes)
	bind.Then(`^the output holds the nodes that fit$`, w.theOutputHoldsTheNodesThatFit)
	bind.Then(`^the output says that it stopped$`, w.theOutputEndsWithTheMarker)
	bind.Given(`^an ADF document whose text is longer than the output cap of one MiB$`, w.anADFTextOverTheCap)
	bind.Then(`^the output is cut at a whole character below the cap$`, w.theOutputIsCutAtAWholeCharacter)
	bind.Then(`^the output ends with the marker$`, w.theOutputEndsWithTheMarker)
	bind.Given(`^an ADF document whose code block does not fit the remaining output$`, w.anADFCodeBlockThatDoesNotFit)
	bind.Then(`^the code block is absent from the output$`, w.theCodeBlockIsAbsent)
	bind.Then(`^no half-open code fence is written$`, w.noHalfOpenFenceIsWritten)
}

func wireADFDoc(node string) []byte {
	return []byte(`{"type":"doc","version":1,"content":[` + node + `]}`)
}

func wireParagraph(text string) string {
	return `{"type":"paragraph","content":[{"type":"text","text":` + quoteJSON(text) + `}]}`
}

// adfCall keeps a call of one operation of wireADFOps with the arguments of its parameters.
func (w *world) adfCall(op contract.OperationID, status int, body string) (*call, error) {
	args := map[string]any{"id": "doc-1"}
	if op == wireADFWrite {
		args = map[string]any{"title": "First document"}
	}
	c, err := w.prepare(wireADFOps, op, args, rebindJSON(status, body))
	if err != nil {
		return nil, err
	}
	c.field = "body"
	return c, nil
}

func (w *world) anADFReply() error {
	_, err := w.adfCall(wireADFRead, 200, `{"title":"First document",`+
		`"body":{"type":"doc","version":1,"content":[`+wireParagraph("Hello")+`]},`+
		`"meta":{"notes":{"type":"doc","version":1,"content":[`+wireParagraph("Checked")+`]}}}`)
	return err
}

func (w *world) theFieldsHoldTheDocument() error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str("body"); got != "Hello" {
			return fmt.Errorf("body = %q, want the Markdown of the document", got)
		}
		if got := c.record.Rec("meta").Str("notes"); got != "Checked" {
			return fmt.Errorf("meta.notes = %q, want the Markdown of the nested document", got)
		}
		return nil
	})
}

func (w *world) anADFWriteReply() error {
	_, err := w.adfCall(wireADFWrite, 201, `{"body":{"type":"doc","version":1,"content":[`+wireParagraph("Draft")+`]}}`)
	return err
}

func (w *world) theFieldHoldsTheReplyDocument() error {
	return w.succeeded(func(c *call) error {
		if got := c.record.Str("body"); got != "Draft" {
			return fmt.Errorf("body = %q, want the Markdown of the reply document", got)
		}
		return nil
	})
}

func (w *world) anADFFieldThatIsMissing() error {
	_, err := w.adfCall(wireADFRead, 200, `{"title":"First document"}`)
	return err
}

// theFieldIsNull checks the field that the Given of each call names.
func (w *world) theFieldIsNull() error {
	return w.succeeded(func(c *call) error {
		v, present := c.record.Get(c.field)
		if !present || v != nil {
			return fmt.Errorf("%s = %v (present %v), want null", c.field, v, present)
		}
		return nil
	})
}

func (w *world) anADFFieldThatIsNotADocument() error {
	c, err := w.adfCall(wireADFRead, 200, `{"title":"First document","body":`+wirePlantedValue+`}`)
	if err != nil {
		return err
	}
	c.planted = wirePlantedValue
	return nil
}

func (w *world) theErrorDoesNotShowThePlantedValue() error {
	return w.each(func(c *call) error { return hides(c.err, c.planted) })
}

// hides checks that the error has a text that does not hold the planted value.
func hides(err error, planted string) error {
	if err == nil || planted == "" {
		return errors.New("the scenario has no error text, or no planted value, to check")
	}
	if strings.Contains(err.Error(), planted) {
		return fmt.Errorf("the failure echoes the value: %q", err.Error())
	}
	return nil
}

// names checks that the error text holds the name.
func names(err error, name string) error {
	if err == nil || name == "" {
		return errors.New("the scenario has no error text, or no name, to check")
	}
	if !strings.Contains(err.Error(), name) {
		return fmt.Errorf("the failure does not name %q: %q", name, err.Error())
	}
	return nil
}

// addRendering keeps a document to render and the parts that the output must hold.
func (w *world) addRendering(name string, input json.RawMessage, wants ...string) {
	w.renderings = append(w.renderings, &rendering{name: name, input: input, wants: wants, out: "", err: nil})
}

// adfCase is one node or mark of the allow-list: its JSON and the Markdown form it renders as.
type adfCase struct{ json, want string }

func adfBlockCases() map[string]adfCase {
	return map[string]adfCase{
		"paragraph": {wireParagraph("Plain words"), "Plain words"},
		"heading":   {`{"type":"heading","attrs":{"level":1},"content":[{"type":"text","text":"Title"}]}`, "### Title"},
		"bullet list": {
			`{"type":"bulletList","content":[{"type":"listItem","content":[` + wireParagraph("Item one") + `]}]}`,
			"- Item one",
		},
		"ordered list": {`{"type":"orderedList","attrs":{"order":1},"content":[{"type":"listItem","content":[` +
			wireParagraph("First step") + `]}]}`, "1. First step"},
		"code block": {
			`{"type":"codeBlock","attrs":{"language":"go"},"content":[{"type":"text","text":"x := 1"}]}`,
			"```go\nx := 1\n```",
		},
		"blockquote": {`{"type":"blockquote","content":[` + wireParagraph("Quoted words") + `]}`, "> Quoted words"},
		"rule":       {`{"type":"rule"}`, "---"},
	}
}

func adfInlineCases() map[string]adfCase {
	return map[string]adfCase{
		"strong mark": {`{"type":"text","text":"bold","marks":[{"type":"strong"}]}`, "**bold**"},
		"em mark":     {`{"type":"text","text":"it","marks":[{"type":"em"}]}`, "*it*"},
		"strike mark": {`{"type":"text","text":"gone","marks":[{"type":"strike"}]}`, "~~gone~~"},
		"link mark": {
			`{"type":"text","text":"site","marks":[{"type":"link","attrs":{"href":"https://docs.example.test/x"}}]}`,
			"[site](<https://docs.example.test/x>)",
		},
		"mention":   {`{"type":"mention","attrs":{"text":"Ana"}}`, "@Ana"},
		"emoji":     {`{"type":"emoji","attrs":{"shortName":":smile:"}}`, ":smile:"},
		"hardBreak": {`{"type":"text","text":"line one"},{"type":"hardBreak"},{"type":"text","text":"line two"}`, "line one\\\nline two"},
		"status":    {`{"type":"status","attrs":{"text":"In progress"}}`, "[In progress]"},
		"date":      {`{"type":"date","attrs":{"timestamp":"1767225600000"}}`, "2026-01-01"},
	}
}

func (w *world) anADFBlockNode(node string) {
	item := adfBlockCases()[node]
	w.addRendering(node, wireADFDoc(item.json), item.want)
}

func (w *world) anADFInlineNode(inline string) {
	item := adfInlineCases()[inline]
	w.addRendering(inline, wireADFDoc(`{"type":"paragraph","content":[`+item.json+`]}`), item.want)
}

// everyRendering runs check on every rendering, and fails when the scenario prepared none.
func (w *world) everyRendering(check func(*rendering) error) error {
	if len(w.renderings) == 0 {
		return errors.New("the scenario prepared no document to render")
	}
	for _, r := range w.renderings {
		if err := check(r); err != nil {
			return fmt.Errorf("%s: %w", r.name, err)
		}
	}
	return nil
}

// rendered runs check on every rendering, after it showed that the rendering returned no error.
func (w *world) rendered(check func(*rendering) error) error {
	return w.everyRendering(func(r *rendering) error {
		if r.err != nil {
			return fmt.Errorf("RenderADF: %w", r.err)
		}
		return check(r)
	})
}

func (w *world) rendersTheDocument() error {
	return w.everyRendering(func(r *rendering) error {
		r.out, r.err = engine.RenderADF(r.input)
		return nil
	})
}

// holdsParts checks that the output holds every wanted part.
func holdsParts(view *rendering) error {
	if len(view.wants) == 0 {
		return errors.New("the scenario expects no part of the output")
	}
	for _, want := range view.wants {
		if !strings.Contains(view.out, want) {
			return fmt.Errorf("output %q does not hold %q", view.out, want)
		}
	}
	return nil
}

func (w *world) theOutputHoldsTheForm(form string) error {
	return w.rendered(func(r *rendering) error {
		if r.name != form {
			return fmt.Errorf("the document holds %q, and the step names %q", r.name, form)
		}
		return holdsParts(r)
	})
}

func (w *world) anADFTextWithMarkup() {
	w.addRendering("markup", wireADFDoc(wireParagraph("*bold* [x](y) <tag> \x01hidden")), `\*bold\*`, `\[x\]`, `\<tag\>`)
}

func (w *world) everyTextIsEscaped() error {
	return w.rendered(holdsParts)
}

func (w *world) everyControlCharacterIsRemoved() error {
	return w.rendered(func(r *rendering) error {
		if strings.ContainsRune(r.out, 1) {
			return fmt.Errorf("output %q keeps the control character", r.out)
		}
		return nil
	})
}

func (w *world) inputsThatAreNotADocument() {
	for _, raw := range []string{"not json", "42", "[1,2]"} {
		w.addRendering(raw, json.RawMessage(raw))
	}
}

func (w *world) theRenderingFailsAsUnexpected() error {
	return w.everyRendering(func(r *rendering) error {
		if !errors.Is(r.err, contract.ErrUnexpectedResponse) {
			return fmt.Errorf("RenderADF err = %w, want ErrUnexpectedResponse", r.err)
		}
		return nil
	})
}

func (w *world) anADFTreeBelowTheDepthLimit() {
	nested := strings.Repeat(`{"type":"blockquote","content":[`, 40) + wireParagraph(wireDeepText) + strings.Repeat("]}", 40)
	w.addRendering("deep tree", wireADFDoc(wireParagraph("top")+","+nested), "top")
}

func (w *world) theOutputEndsWithTheMarker() error {
	return w.rendered(func(r *rendering) error {
		if !strings.HasSuffix(r.out, wireTruncated) {
			return fmt.Errorf("the output of %d bytes does not end with the truncation marker", len(r.out))
		}
		return nil
	})
}

func (w *world) theTextBelowTheLimitIsNotShown() error {
	return w.rendered(func(r *rendering) error {
		if strings.Contains(r.out, wireDeepText) {
			return fmt.Errorf("output %q shows text below the depth limit", r.out)
		}
		// The text above the limit stays.
		return holdsParts(r)
	})
}

func (w *world) anADFWithTooManyNodes() {
	const piece = `{"type":"paragraph","content":[{"type":"text","text":"p"}]}`
	w.addRendering("many nodes", json.RawMessage(`{"type":"doc","content":[`+strings.Repeat(piece+",", 100009)+piece+`]}`))
}

func (w *world) theOutputHoldsTheNodesThatFit() error {
	return w.rendered(func(r *rendering) error {
		if !strings.HasPrefix(r.out, "p") {
			return fmt.Errorf("output does not start with the nodes that fit: %q", r.out[:min(len(r.out), 20)])
		}
		return nil
	})
}

func (w *world) anADFTextOverTheCap() {
	w.addRendering("long text", wireADFDoc(wireParagraph(strings.Repeat("é", 600000))))
}

func (w *world) theOutputIsCutAtAWholeCharacter() error {
	return w.rendered(func(r *rendering) error {
		if len(r.out) > engine.MaxTextBytes {
			return fmt.Errorf("output is %d bytes, over the %d cap", len(r.out), engine.MaxTextBytes)
		}
		if !utf8.ValidString(r.out) {
			return errors.New("output is cut inside a character")
		}
		return nil
	})
}

func (w *world) anADFCodeBlockThatDoesNotFit() {
	const capRoom = 1 << 20
	text := strings.Repeat("a", capRoom-13-2-100)
	code := `{"type":"codeBlock","content":[{"type":"text","text":"` + strings.Repeat("x", 200) + `"}]}`
	w.addRendering("code block", wireADFDoc(wireParagraph(text)+","+code))
}

func (w *world) theCodeBlockIsAbsent() error {
	return w.rendered(func(r *rendering) error {
		if strings.Contains(r.out, strings.Repeat("x", 200)) {
			return errors.New("the code block was written, though it does not fit")
		}
		return nil
	})
}

func (w *world) noHalfOpenFenceIsWritten() error {
	return w.rendered(func(r *rendering) error {
		if strings.Contains(r.out, "```") {
			return errors.New("the code block was written, though it does not fit")
		}
		if !strings.HasSuffix(r.out, wireTruncated) {
			return errors.New("output does not end with the marker")
		}
		return nil
	})
}
