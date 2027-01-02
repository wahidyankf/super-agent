package unit_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// firstOp is a first-item read: its response maps the first item of the items list.
const firstOp = `  - id: example-wiki.docs.first
    summary: Read the first document.
    access: read
    method: GET
    path: /first
    response:
      first: /items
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

// listRequiredOp is a list read whose id field is required.
const listRequiredOp = `  - id: example-wiki.docs.required
    summary: List documents with a required id.
    access: read
    method: GET
    path: /required
    response:
      items: /items
      fields:
        id:
          pointer: /id
          required: true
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

// issuePageOp is an offset read with the page-end rule whose path names an issue key.
const issuePageOp = `  - id: example-wiki.issues.list
    summary: List the issues of one project.
    access: read
    method: GET
    path: /issues/{key}
    params:
      - name: key
        type: IssueKey
        in: path
        required: true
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
      - request:
          key: EX-1
        response:
          status: 200
          body:
            items:
              - id: doc-1
            isLast: true
        expect: {}
`

// hasLine reports whether a review holds a line that equals want.
func hasLine(lines []string, want string) bool {
	return slices.Contains(lines, want)
}

// lineWith returns the first line of a review that holds the text, or the empty text.
func lineWith(lines []string, text string) string {
	for _, line := range lines {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}

// operationLines counts the numbered review lines, from 1 to 5, that name an operation of the example kind.
func operationLines(lines []string) int {
	count := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "1. ") || strings.HasPrefix(line, "2. ") || strings.HasPrefix(line, "3. ") ||
			strings.HasPrefix(line, "4. ") || strings.HasPrefix(line, "5. ") {
			if strings.Contains(line, "example-wiki.") {
				count++
			}
		}
	}
	return count
}

// postCollection is a POST read whose body takes the slot collection_id.
const postCollection = `  - id: example-wiki.docs.search
    summary: Search documents by collection.
    access: read
    method: POST
    read_over_post: true
    path: /search
    body:
      collection_id: "{{collection_id}}"
    params:
      - name: collection_id
        type: Text
        in: body
        required: true
    response:
      items: /items
      fields:
        id:
          pointer: /id
    examples:
      - request:
          collection_id: col-1
        response:
          status: 200
          body:
            items:
              - id: doc-1
        expect: {}
`

// distinctive is a text that an example reply of the spec holds and that no review may show.
const distinctive = "Distinctive reply text 7431"

// shapeCase is one reply shape of the review: a valid document with one operation that uses the shape, the operation
// ID, and the word the review uses for the shape in the block of that operation.
type shapeCase struct {
	shape, doc, opID, keyword string
	bundled                   bool
}

// builtOp is a list read whose reply field builds a project key from an issue key.
const builtOp = `  - id: example-wiki.docs.built
    summary: List projects built from issue keys.
    access: read
    method: GET
    path: /built
    response:
      items: /items
      fields:
        projectKey:
          project_key: /key
    examples:
      - request: {}
        response:
          status: 200
          body:
            items:
              - key: EX-1
        expect: {}
`

// queryKeyOp is a list read whose limit parameter travels under a wire key of its own.
const queryKeyOp = `  - id: example-wiki.docs.aliased
    summary: List documents with a wire alias.
    access: read
    method: GET
    path: /aliased
    params:
      - name: limit
        type: Limit
        in: query
        required: false
        query_key: maxResults
        default: 20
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
        expect: {}
`

// reviewShapeCases are the reply shapes of the review. Each names one operation, and the review must name the operation
// and the shape in one block.
func reviewShapeCases() []shapeCase {
	return []shapeCase{
		{shape: "tree read", doc: oneOp(treeOp), opID: "example-wiki.docs.tree", keyword: "tree"},
		{shape: "merged list", doc: oneOp(shapeOp(mergeBlock(2))), opID: "example-wiki.docs.shape", keyword: "merge"},
		{shape: "first-item read", doc: oneOp(firstOp), opID: "example-wiki.docs.first", keyword: "first"},
		{shape: "document layout", doc: oneOp(docLayoutOp()), opID: "example-wiki.docs.report", keyword: "document"},
		{shape: "nested record", doc: oneOp(userRecordOp), opID: "example-wiki.docs.user", keyword: "object"},
		{shape: "open-key flag map", doc: oneOp(settingsOp), opID: "example-wiki.docs.settings", keyword: "bool"},
		{shape: "built IDs", doc: oneOp(builtOp), opID: "example-wiki.docs.built", keyword: "built"},
		{shape: "query key alias", doc: oneOp(queryKeyOp), opID: "example-wiki.docs.aliased", keyword: "maxResults"},
		{shape: "key echo", doc: oneOp(echoOp), opID: "example-wiki.docs.fetch", keyword: "echo"},
		{
			shape: "fallback read", doc: withOps(meta("example-wiki.docs.full", "{status: [404]}", "[title]"), fullOp),
			opID: "example-wiki.docs.meta", keyword: "fallback",
		},
		{shape: "issue key and page end", doc: oneOp(issuePageOp), opID: "example-wiki.issues.list", keyword: "page"},
		{shape: "required reply fields", doc: oneOp(listRequiredOp), opID: "example-wiki.docs.required", keyword: "required"},
		{shape: "body paging", doc: oneOp(bodyOffsetOp), opID: "example-wiki.docs.page", keyword: "body"},
		{shape: "POST read", doc: oneOp(postReadOp), opID: "example-wiki.docs.search", keyword: "POST"},
		{shape: "bundled mapping", doc: bundledJiraStub, opID: "jira.whoami", keyword: "catalog", bundled: true},
	}
}

// registerReviewSteps binds the steps of the review.
func (w *world) registerReviewSteps(bind *bddsuite.Binder) {
	bind.Given(`^the bundled example connector spec, which sets a timeout but no reply size$`, w.timeoutButNoReplySize)
	bind.Given(`^a valid connector spec with one POST read whose body takes the slot collection_id$`,
		w.given(change(oneOp(postCollection))))
	bind.Given(`^a valid connector spec whose example replies and names hold distinctive text values$`,
		w.distinctiveValues)
	bind.Given(`^a valid connector spec whose operation uses (.+)$`, w.usesShape)
	bind.Given(`^a valid connector spec that sets its reply size limit to (\d+) bytes$`, w.replySizeLimit)
	bind.When(`^the caller reviews the valid spec$`, w.review)
	bind.When(`^the caller reviews the valid spec twice$`, w.reviewTwice)
	w.registerReviewOutcomes(bind)
}

// registerReviewOutcomes binds what a review must and must not show.
func (w *world) registerReviewOutcomes(bind *bddsuite.Binder) {
	bind.Then(`^the first line of the review reads "([^"]*)"$`, w.firstLineReads)
	bind.Then(`^the review has a line for the endpoint that names the base path (\S+) and hosts ending in (\S+)$`,
		w.lineNames("endpoint"))
	bind.Then(`^the review has a line for the auth that names (\S+) and the variable (\S+)$`, w.lineNames("auth"))
	bind.Then(`^the review has the line "([^"]*)"$`, w.hasTheLine)
	bind.Then(`^the review lists four operations$`, w.listsFourOperations)
	bind.Then(`^the review has a POST reads block that names the operation, its POST path, and the slot (\S+)$`,
		w.postReadsBlock)
	bind.Then(`^the review has no POST reads block$`, w.noPostReadsBlock)
	bind.Then(`^the review shows no value of the spec$`, w.showsNoValue)
	bind.Then(`^the review names each variable by its name$`, w.namesEachVariable)
	bind.Then(`^the two reviews are the same text$`, w.reviewsAreTheSame)
	bind.Then(`^the review has a limits line that reads "([^"]*)" for the (?:timeout the spec sets|`+
		`reply size it does not set)$`, w.hasALineWith)
	bind.Then(`^the review states the reply size as (\d+) bytes$`, w.statesReplySize)
	bind.Then(`^the review has a block that names the operation and its (.+)$`, w.namesOperationAndShape)
}

func (w *world) timeoutButNoReplySize() error {
	if !strings.Contains(exampleWiki, "timeout_seconds:") || strings.Contains(exampleWiki, "max_reply_bytes") {
		return errors.New("the bundled example must set a timeout and no reply size")
	}
	w.use(exampleWiki)
	return nil
}

func (w *world) distinctiveValues() error {
	const held = "First document"
	if !strings.Contains(exampleWiki, held) {
		return fmt.Errorf("fixture has no text %q", held)
	}
	w.hidden = distinctive
	w.use(strings.ReplaceAll(exampleWiki, held, w.hidden))
	return nil
}

func (w *world) usesShape(name string) error {
	cases := reviewShapeCases()
	index := slices.IndexFunc(cases, func(c shapeCase) bool { return c.shape == name })
	if index < 0 {
		return fmt.Errorf("no operation is prepared for the shape %q", name)
	}
	w.shape, w.bundled = cases[index], cases[index].bundled
	w.use(w.shape.doc)
	return nil
}

func (w *world) replySizeLimit(size int) error {
	const limits = "limits:\n  timeout_seconds: 20\n"
	return w.apply(change(exampleWiki, limits, limits+fmt.Sprintf("  max_reply_bytes: %d\n", size)))
}

// reviewedModel loads the prepared document, with the loader it needs, and returns its model.
func (w *world) reviewedModel() (*spec.Spec, error) {
	load := w.validate
	if w.bundled {
		load = w.readBundled
	}
	if err := load(); err != nil {
		return nil, err
	}
	result, err := w.loaded()
	if err != nil {
		return nil, err
	}
	if err = accepted(result); err != nil {
		return nil, err
	}
	return modelOf(result)
}

func (w *world) review() error {
	model, err := w.reviewedModel()
	if err != nil {
		return err
	}
	w.reviews = []string{spec.Review(model)}
	return nil
}

func (w *world) reviewTwice() error {
	model, err := w.reviewedModel()
	if err != nil {
		return err
	}
	w.reviews = []string{spec.Review(model), spec.Review(model)}
	return nil
}

// reviewText returns the review that the When got.
func (w *world) reviewText() (string, error) {
	if len(w.reviews) == 0 {
		return "", errors.New("no When reviewed the spec")
	}
	return w.reviews[0], nil
}

// reviewLines returns the lines of that review.
func (w *world) reviewLines() ([]string, error) {
	review, err := w.reviewText()
	return strings.Split(review, "\n"), err
}

// reviewContains checks that the review holds every one of the texts.
func (w *world) reviewContains(texts ...string) error {
	review, err := w.reviewText()
	if err != nil {
		return err
	}
	for _, want := range texts {
		if !strings.Contains(review, want) {
			return fmt.Errorf("the review lacks %q:\n%s", want, review)
		}
	}
	return nil
}

func (w *world) firstLineReads(want string) error {
	got, err := w.reviewLines()
	if err != nil {
		return err
	}
	if got[0] != want {
		return fmt.Errorf("first line = %q; want %q", got[0], want)
	}
	return nil
}

// lineNames returns the step that checks that the first line with the word holds both texts.
func (w *world) lineNames(word string) func(string, string) error {
	return func(first, second string) error {
		got, err := w.reviewLines()
		if err != nil {
			return err
		}
		line := lineWith(got, word)
		if !strings.Contains(line, first) || !strings.Contains(line, second) {
			return fmt.Errorf("%s line = %q; want %s and %s", word, line, first, second)
		}
		return nil
	}
}

func (w *world) hasTheLine(want string) error {
	got, err := w.reviewLines()
	if err != nil {
		return err
	}
	if !hasLine(got, want) {
		return fmt.Errorf("the review has no line %q:\n%s", want, strings.Join(got, "\n"))
	}
	return nil
}

func (w *world) listsFourOperations() error {
	got, err := w.reviewLines()
	if err != nil {
		return err
	}
	if count := operationLines(got); count != 4 {
		return fmt.Errorf("the review lists %d operations; want 4:\n%s", count, strings.Join(got, "\n"))
	}
	return nil
}

func (w *world) postReadsBlock(slot string) error {
	return w.reviewContains("POST reads", "example-wiki.docs.search", "/v1/search", slot)
}

func (w *world) noPostReadsBlock() error {
	review, err := w.reviewText()
	if err != nil {
		return err
	}
	if strings.Contains(review, "POST reads") {
		return fmt.Errorf("the review has a POST reads block:\n%s", review)
	}
	return nil
}

func (w *world) showsNoValue() error {
	review, err := w.reviewText()
	if err != nil {
		return err
	}
	if w.hidden == "" || strings.Contains(review, w.hidden) {
		return fmt.Errorf("the review shows a value of the spec:\n%s", review)
	}
	return nil
}

func (w *world) namesEachVariable() error {
	return w.reviewContains("EXAMPLE_WIKI_API_KEY")
}

func (w *world) reviewsAreTheSame() error {
	if len(w.reviews) != 2 || w.reviews[0] != w.reviews[1] {
		return errors.New("two reviews of the same spec differ")
	}
	return nil
}

func (w *world) hasALineWith(want string) error {
	got, err := w.reviewLines()
	if err != nil {
		return err
	}
	if lineWith(got, want) == "" {
		return fmt.Errorf("no limits line reads %s:\n%s", want, strings.Join(got, "\n"))
	}
	return nil
}

func (w *world) statesReplySize(size int) error {
	return w.hasALineWith(fmt.Sprintf("reply %d bytes", size))
}

func (w *world) namesOperationAndShape(name string) error {
	if w.shape.shape != name {
		return fmt.Errorf("the Given prepared the shape %q, not %q", w.shape.shape, name)
	}
	return w.reviewContains(w.shape.opID, w.shape.keyword)
}
