package unit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

const outlineBase = "https://outline.invalid/api/"

// outlineCall makes one call of an Outline method through the in-process transport of stub. A nil body sends no body, and
// version is the X-API-Version header when it is set.
func outlineCall(stub *outlinestub.Stub, verb, method, version string, body any) (callReply, []byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return callReply{}, nil, fmt.Errorf("encode the body: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(context.Background(), verb, outlineBase+method, reader)
	if err != nil {
		return callReply{}, nil, fmt.Errorf("build the request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if version != "" {
		req.Header.Set("X-Api-Version", version)
	}
	client := &http.Client{Transport: stub.RoundTripper()}
	resp, err := client.Do(req)
	if err != nil {
		return callReply{}, nil, fmt.Errorf("call %s %s: %w", verb, method, err)
	}
	data, readErr := io.ReadAll(resp.Body)
	if err := errors.Join(readErr, resp.Body.Close()); err != nil {
		return callReply{}, nil, fmt.Errorf("read the reply: %w", err)
	}
	return callReply{StatusCode: resp.StatusCode, Header: resp.Header}, data, nil
}

// newOutlineStub returns an in-process stub with the fixed clock and the given data.
func newOutlineStub(opts ...outlinestub.Option) *outlinestub.Stub {
	all := append([]outlinestub.Option{outlinestub.WithClock(fixedClock)}, opts...)
	return outlinestub.New(all...)
}

// decodeOutline decodes a reply into a generic object.
func decodeOutline(data []byte) (map[string]any, error) {
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("the reply is not JSON: %w: %s", err, data)
	}
	return obj, nil
}

// caWrite is one call of the recording CA writer.
type caWrite struct {
	name string
	data []byte
	perm os.FileMode
}

// outlineState is the Outline stub of one scenario, and what its calls got.
type outlineState struct {
	command outlineCommandState

	stub *outlinestub.Stub
	data []byte
	// versions holds the replies of the calls without a version header, with version 2, and with version 3.
	versions [][]byte
	checked  error
	written  []caWrite
	path     string
}

// outlineStubWith gives the scenario an Outline stub with the data.
func (w *world) outlineStubWith(opts ...outlinestub.Option) { w.outline.stub = newOutlineStub(opts...) }

// documentsStub gives the scenario an Outline stub with the documents.
func (w *world) documentsStub(documents ...outlinestub.Document) {
	w.outlineStubWith(outlinestub.WithDocuments(documents...))
}

// outlineRequest sends one request of a method, and keeps the reply.
func (w *world) outlineRequest(verb, method string, body any) error {
	reply, data, err := outlineCall(w.outline.stub, verb, method, "", body)
	if err != nil {
		return err
	}
	w.status, w.outline.data = reply.StatusCode, data
	return nil
}

// outlinePost calls a method as the Outline API does.
func (w *world) outlinePost(method string, body any) error {
	return w.outlineRequest(http.MethodPost, method, body)
}

// page is the parameters of a call for the first entries.
func page(limit int) map[string]any { return map[string]any{"offset": 0, "limit": limit} }

// registerOutlineSteps binds the steps of the Outline API stub.
func (w *world) registerOutlineSteps(bind *bddsuite.Binder) {
	w.registerOutlineGivens(bind)
	w.registerOutlineReplyGivens(bind)
	w.registerOutlineWhens(bind)
	w.registerOutlineThens(bind)
}

func (w *world) registerOutlineGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub with its collections$`, func() {
		collections := append([]outlinestub.Collection{{ID: "c1", Name: "Eng"}}, outlinestub.NumberedCollections(2)...)
		w.outlineStubWith(outlinestub.WithCollections(collections...))
	})
	bind.Given(`^the Outline stub with a collection holding a document and a child document$`, func() {
		w.outlineStubWith(
			outlinestub.WithCollections(outlinestub.Collection{ID: "c1", Name: "Eng"}),
			outlinestub.WithDocuments(
				outlinestub.Document{ID: "doc-1", CollectionID: "c1", Title: "Parent", URL: "/doc/p", Markdown: "# P", ParentID: ""},
				outlinestub.Document{ID: "doc-2", CollectionID: "c1", ParentID: "doc-1", Title: "Child", URL: "/doc/c", Markdown: "# C"},
			),
		)
	})
	bind.Given(`^the Outline stub with the document "([^"]*)"$`, func(id string) {
		w.documentsStub(outlinestub.Document{ID: id, CollectionID: "c1", Title: "Notes", Markdown: "# Notes", ParentID: "", URL: ""})
	})
	bind.Given(`^the Outline stub with the document "([^"]*)" that has the Markdown "([^"]*)"$`, func(id, markdown string) {
		w.documentsStub(outlinestub.Document{ID: id, CollectionID: "c1", Markdown: markdown, ParentID: "", Title: "", URL: ""})
		w.expect = append(w.expect, func() error { return w.exportsTheMarkdown(markdown) })
	})
	bind.Given(`^the Outline stub with more documents than one page holds$`, func() {
		w.documentsStub(
			outlinestub.Document{ID: "doc-1", CollectionID: "c1", Title: "One", Markdown: "1", ParentID: "", URL: ""},
			outlinestub.Document{ID: "doc-2", CollectionID: "c1", Title: "Two", Markdown: "2", ParentID: "", URL: ""},
			outlinestub.Document{ID: "doc-3", CollectionID: "c1", Title: "Three", Markdown: "3", ParentID: "", URL: ""},
		)
	})
	bind.Given(`^the Outline stub with the documents "([^"]*)" and "([^"]*)" whose bodies hold "([^"]*)"$`, func(first, second, body string) {
		w.documentsStub(
			outlinestub.Document{ID: "doc-1", CollectionID: "c1", Title: first, Markdown: body, ParentID: "", URL: ""},
			outlinestub.Document{ID: "doc-2", CollectionID: "c1", Title: second, Markdown: body, ParentID: "", URL: ""},
		)
	})
	bind.Given(`^the Outline stub with the document "([^"]*)" whose body holds "([^"]*)" and no title holds it$`, func(title, body string) {
		w.documentsStub(outlinestub.Document{ID: "doc-1", CollectionID: "c1", Title: title, Markdown: body, ParentID: "", URL: ""})
	})
}

func (w *world) registerOutlineReplyGivens(bind *bddsuite.Binder) {
	bind.Given(`^the Outline stub with its replies$`, func() {
		w.outlineStubWith(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
	})
	bind.Given(`^the Outline stub with the reply of the collections info method set to the status (\d+) and the body "(.*)"$`, func(status int, escaped string) {
		body := strings.ReplaceAll(escaped, `\"`, `"`)
		w.outlineStubWith()
		w.outline.stub.SetReply("collections.info", status, body)
		w.expect = append(w.expect, func() error {
			if string(w.outline.data) != body {
				return fmt.Errorf("body %s; want the set body %s", w.outline.data, body)
			}
			return nil
		})
	})
	bind.Given(`^the Outline stub with a fault of the status (\d+) for the documents info method$`, func(status int) {
		w.outlineStubWith(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
		w.outline.stub.SetFault(outlinestub.Fault{Method: "documents.info", Status: status})
		w.expect = append(w.expect, w.anotherMethodAnswers)
	})
	bind.Given(`^a reply of the collections list method that holds the key "([^"]*)"$`, w.aReplyWithTheKey)
	bind.Given(`^a reply of the collections list method that holds only the keys the presenters send$`, w.aReplyOfThePresenters)
	bind.Given(`^the Outline stub started over TLS$`, w.startedOverTLS)
}

func (w *world) registerOutlineWhens(bind *bddsuite.Binder) {
	bind.When(`^the client calls the collections list method$`, func() error { return w.outlinePost("collections.list", page(2)) })
	bind.When(`^the client calls the collections info method with the ID "([^"]*)"$`, func(id string) error {
		return w.outlinePost("collections.info", map[string]any{"id": id})
	})
	bind.When(`^the client calls the collections documents method for the collection$`, func() error {
		return w.outlinePost("collections.documents", map[string]any{"id": "c1"})
	})
	bind.When(`^the client calls the documents info method for "([^"]*)" with the version header$`, w.callsEachVersion)
	bind.When(`^the client calls the documents export method with the ID "([^"]*)"$`, func(id string) error {
		return w.outlinePost("documents.export", map[string]any{"id": id})
	})
	bind.When(`^the client calls the documents list method$`, func() error { return w.outlinePost("documents.list", page(2)) })
	bind.When(`^the client searches for "([^"]*)"$`, func(term string) error {
		return w.outlinePost("documents.search", map[string]any{"query": term, "offset": 0, "limit": 25})
	})
	bind.When(`^the client searches the titles for "([^"]*)"$`, func(term string) error {
		return w.outlinePost("documents.search_titles", map[string]any{"query": term, "offset": 0, "limit": 25})
	})
	bind.When(`^the client sends a "([^"]*)" request to the collections list method$`, func(verb string) error {
		return w.outlineRequest(verb, "collections.list", nil)
	})
	bind.When(`^the client calls the method "([^"]*)" that the stub does not offer$`, func(method string) error {
		return w.outlinePost(method, map[string]any{})
	})
	bind.When(`^the client calls the documents info method$`, func() error {
		return w.outlinePost("documents.info", map[string]any{"id": "doc-1"})
	})
	bind.When(`^the stub checks the keys of the reply against the router keys$`, func() {
		w.outline.checked = outlinestub.CheckReplyKeys("collections.list", w.outline.data)
	})
	bind.When(`^the caller writes the certificate of the stub to a file$`, w.writesTheCAFile)
}

func (w *world) registerOutlineThens(bind *bddsuite.Binder) {
	bind.Then(`^the stub answers the collections of the page and echoes the offset and limit of the page$`, w.answersThePage)
	bind.Then(`^the child document is nested under its parent document$`, w.childIsNested)
	bind.Then(`^the stub answers the document in the shape the header asks for$`, w.answersEachShape)
	bind.Then(`^the stub answers one page of documents and names the next page$`, w.answersOnePageAndNamesTheNext)
	bind.Then(`^the stub answers the documents whose title or body holds the term$`, func() error { return w.answersDocuments(2) })
	bind.Then(`^the stub answers no document$`, func() error { return w.answersDocuments(0) })
	bind.Then(`^the stub answers with the status (\d+) and the text "([^"]*)"$`, w.answersWithStatusAndText)
	bind.Then(`^the check refuses the reply$`, w.checkRefuses)
	bind.Then(`^the check accepts the reply$`, w.checkAccepts)
	bind.Then(`^the file holds the PEM certificate and the file is readable by its owner only$`, w.holdsAnOwnerOnlyCertificate)
}

// pageOf returns the entries and the pagination of the page in the last reply.
func (w *world) pageOf() ([]any, map[string]any, error) {
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return nil, nil, err
	}
	items, err := as[[]any](obj["data"])
	if err != nil {
		return nil, nil, err
	}
	pagination, err := as[map[string]any](obj["pagination"])
	if err != nil {
		return nil, nil, err
	}
	return items, pagination, nil
}

func (w *world) answersThePage() error {
	if w.status != http.StatusOK {
		return fmt.Errorf("status = %d, want 200", w.status)
	}
	items, pagination, err := w.pageOf()
	if err != nil {
		return err
	}
	if len(items) != 2 || pagination["offset"] != float64(0) || pagination["limit"] != float64(2) {
		return fmt.Errorf("the page holds %d items and pagination %v", len(items), pagination)
	}
	return nil
}

// objectAt returns the object that the keys lead to, from the object.
func objectAt(obj map[string]any, keys ...string) (map[string]any, error) {
	for _, key := range keys {
		next, err := as[map[string]any](obj[key])
		if err != nil {
			return nil, fmt.Errorf("the reply holds no object %q: %w", key, err)
		}
		obj = next
	}
	return obj, nil
}

// onlyObject returns the one object of a list.
func onlyObject(value any) (map[string]any, error) {
	list, err := as[[]any](value)
	if err != nil {
		return nil, err
	}
	if len(list) != 1 {
		return nil, fmt.Errorf("the list holds %d objects, want 1", len(list))
	}
	return as[map[string]any](list[0])
}

func (w *world) childIsNested() error {
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return err
	}
	root, err := onlyObject(obj["data"])
	if err != nil {
		return fmt.Errorf("the tree holds no single parent: %w", err)
	}
	child, err := onlyObject(root["children"])
	if err != nil {
		return fmt.Errorf("the parent holds no single child: %w", err)
	}
	if child["id"] != "doc-2" {
		return fmt.Errorf("the child is %v, want doc-2", child["id"])
	}
	return nil
}

// callsEachVersion reads the document without a version header, with version 2, and with version 3.
func (w *world) callsEachVersion(id string) error {
	for _, version := range []string{"", "2", "3"} {
		_, data, err := outlineCall(w.outline.stub, http.MethodPost, "documents.info", version, map[string]any{"id": id})
		if err != nil {
			return err
		}
		w.outline.versions = append(w.outline.versions, data)
	}
	return nil
}

// versionReply returns the object at the keys of the reply of one version.
func (w *world) versionReply(i int, keys ...string) (map[string]any, error) {
	obj, err := decodeOutline(w.outline.versions[i])
	if err != nil {
		return nil, err
	}
	return objectAt(obj, keys...)
}

func (w *world) answersEachShape() error {
	plain, err := w.versionReply(0, "data")
	if err != nil {
		return err
	}
	if plain["text"] != "# Notes" {
		return fmt.Errorf("the unversioned reply does not carry the text: %s", w.outline.versions[0])
	}
	second, err := w.versionReply(1, "data", "document")
	if err != nil {
		return err
	}
	if second["text"] != "# Notes" {
		return fmt.Errorf("the version 2 reply does not wrap the document with its text: %s", w.outline.versions[1])
	}
	third, err := w.versionReply(2, "data", "document")
	if err != nil {
		return err
	}
	if _, ok := third["text"]; ok {
		return fmt.Errorf("the version 3 reply carries the text: %s", w.outline.versions[2])
	}
	editor, err := objectAt(third, "data")
	if err != nil {
		return err
	}
	if editor["type"] != "doc" {
		return fmt.Errorf("the version 3 reply holds no editor data: %s", w.outline.versions[2])
	}
	return nil
}

// exportsTheMarkdown checks that a successful export holds the Markdown of the document.
func (w *world) exportsTheMarkdown(markdown string) error {
	if w.status != http.StatusOK {
		return nil
	}
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return err
	}
	if obj["data"] != markdown {
		return fmt.Errorf("the export is %s, want the Markdown", w.outline.data)
	}
	return nil
}

func (w *world) answersOnePageAndNamesTheNext() error {
	items, pagination, err := w.pageOf()
	if err != nil {
		return err
	}
	if len(items) != 2 {
		return fmt.Errorf("the page holds %d documents, want 2", len(items))
	}
	next, err := as[string](pagination["nextPath"])
	if err != nil {
		return err
	}
	if next == "" {
		return errors.New("the page does not name the next page")
	}
	return nil
}

// answersDocuments checks how many documents the last reply holds.
func (w *world) answersDocuments(want int) error {
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return err
	}
	items, err := as[[]any](obj["data"])
	if err != nil {
		return err
	}
	if len(items) != want {
		return fmt.Errorf("the search answered %d documents, want %d", len(items), want)
	}
	return nil
}

func (w *world) answersWithStatusAndText(status int, text string) error {
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return err
	}
	if w.status != status || obj["message"] != text {
		return fmt.Errorf("status %d and body %s; want %d %s", w.status, w.outline.data, status, text)
	}
	return nil
}

// anotherMethodAnswers checks that a method the fault does not name still answers.
func (w *world) anotherMethodAnswers() error {
	other, _, err := outlineCall(w.outline.stub, http.MethodPost, "collections.list", "", page(1))
	if err != nil {
		return err
	}
	if other.StatusCode != http.StatusOK {
		return fmt.Errorf("another method answered %d, want 200", other.StatusCode)
	}
	return nil
}

// aReplyOfThePresenters reads a reply of the collections list, with the keys the presenters send.
func (w *world) aReplyOfThePresenters() error {
	w.outlineStubWith(outlinestub.WithCollections(outlinestub.NumberedCollections(1)...))
	return w.outlinePost("collections.list", page(1))
}

// aReplyWithTheKey adds the key to a reply of the presenters.
func (w *world) aReplyWithTheKey(key string) error {
	if err := w.aReplyOfThePresenters(); err != nil {
		return err
	}
	obj, err := decodeOutline(w.outline.data)
	if err != nil {
		return err
	}
	obj[key] = true
	reply, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("encode the reply: %w", err)
	}
	w.outline.data = reply
	return nil
}

func (w *world) checkRefuses() error {
	if w.outline.checked == nil {
		return errors.New("the check accepted a key the router does not send")
	}
	return nil
}

func (w *world) checkAccepts() error {
	if w.outline.checked != nil {
		return fmt.Errorf("the check refused a reply with the presenters' keys: %w", w.outline.checked)
	}
	return nil
}

// startedOverTLS starts the stub on a fake listener with a recording CA writer, so it opens no socket and no file.
func (w *world) startedOverTLS() {
	record := func(name string, data []byte, perm os.FileMode) error {
		w.outline.written = append(w.outline.written, caWrite{name: name, data: append([]byte(nil), data...), perm: perm})
		return nil
	}
	w.outline.stub = outlinestub.Start(w.t,
		outlinestub.WithListener(newFakeListener().listen),
		outlinestub.WithCertificateRandom(&fixedRandom{}),
		outlinestub.WithCertificateClock(fixedClock),
		outlinestub.WithCAWriter(record),
	)
}

func (w *world) writesTheCAFile() error {
	path, err := w.outline.stub.WriteCAFile(filepath.Join("unit", "ca"))
	if err != nil {
		return fmt.Errorf("write the CA file: %w", err)
	}
	w.outline.path = path
	return nil
}

func (w *world) holdsAnOwnerOnlyCertificate() error {
	written := w.outline.written
	if len(written) != 1 || written[0].name != w.outline.path {
		return fmt.Errorf("the writer was called %d times with %v", len(written), written)
	}
	if written[0].perm != 0o600 {
		return fmt.Errorf("the file mode is %o, want owner only 600", written[0].perm)
	}
	block, _ := pem.Decode(written[0].data)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("the file does not hold a PEM certificate")
	}
	return nil
}
