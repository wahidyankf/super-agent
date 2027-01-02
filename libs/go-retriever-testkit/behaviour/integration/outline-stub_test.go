//go:build integration

package integration_test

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
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/outlinestub"
)

// outlineState is the Outline command and the Outline stub of one scenario, and the CA file written.
type outlineState struct {
	command outlineCommandState

	stub *outlinestub.Stub
	path string

	data []byte
	// versions holds the replies of the calls without a version header, with version 2, and with version 3.
	versions [][]byte
}

// outlineStubWith gives the scenario an Outline stub with the data, started over TLS.
func (w *world) outlineStubWith(opts ...outlinestub.Option) {
	w.outline.stub = outlinestub.Start(w.t, opts...)
}

// documentsStub gives the scenario an Outline stub with the documents.
func (w *world) documentsStub(documents ...outlinestub.Document) {
	w.outlineStubWith(outlinestub.WithDocuments(documents...))
}

// registerOutlineSteps binds the steps of the Outline API stub that cross a boundary of the machine.
func (w *world) registerOutlineSteps(bind *bddsuite.Binder) {
	w.registerOutlineDataGivens(bind)
	w.registerOutlineReplyGivens(bind)
	w.registerOutlineCallSteps(bind)
	w.registerOutlineOutcomeSteps(bind)
	bind.Given(`^the Outline stub started over TLS$`, func() { w.outlineStubWith() })
	bind.When(`^the caller writes the certificate of the stub to a file$`, w.writesTheCAFile)
	bind.Then(`^the file holds the PEM certificate and the file is readable by its owner only$`, w.holdsAnOwnerOnlyCertificate)
}

func (w *world) writesTheCAFile() error {
	path, err := w.outline.stub.WriteCAFile(w.t.TempDir())
	if err != nil {
		return fmt.Errorf("write the CA file: %w", err)
	}
	w.outline.path = path
	return nil
}

func (w *world) holdsAnOwnerOnlyCertificate() error {
	data, err := os.ReadFile(w.outline.path)
	if err != nil {
		return fmt.Errorf("read the CA file: %w", err)
	}
	want, err := w.outline.stub.CAPEM()
	if err != nil {
		return fmt.Errorf("read the PEM of the stub: %w", err)
	}
	if !bytes.Equal(data, want) {
		return errors.New("the CA file does not hold the certificate of the stub")
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("the CA file does not hold a PEM certificate")
	}
	info, err := os.Stat(w.outline.path)
	if err != nil {
		return fmt.Errorf("stat the CA file: %w", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		return fmt.Errorf("the CA file mode is %o, want owner only 600", mode)
	}
	return nil
}

// outlineSend makes one call of an Outline method over TLS to the stub. A nil body sends no body, and version is the
// X-API-Version header when it is set.
func (w *world) outlineSend(verb, method, version string, body any) (callReply, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return callReply{}, fmt.Errorf("encode the body: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	header := map[string]string{"Content-Type": "application/json", "X-Api-Version": version}
	return send(context.Background(), w.outline.stub.Client(), verb, w.outline.stub.URL()+"/api/"+method, header, reader)
}

// outlineRequest sends one request of a method, and keeps the reply.
func (w *world) outlineRequest(verb, method string, body any) error {
	reply, err := w.outlineSend(verb, method, "", body)
	if err != nil {
		return err
	}
	w.status, w.outline.data = reply.status, reply.body
	return nil
}

// outlinePost calls a method as the Outline API does.
func (w *world) outlinePost(method string, body any) error {
	return w.outlineRequest(http.MethodPost, method, body)
}

// page is the parameters of a call for the first entries.
func page(limit int) map[string]any { return map[string]any{"offset": 0, "limit": limit} }

// decodeOutline decodes a reply into a generic object.
func decodeOutline(data []byte) (map[string]any, error) {
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("the reply is not JSON: %w: %s", err, data)
	}
	return obj, nil
}

func (w *world) registerOutlineDataGivens(bind *bddsuite.Binder) {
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
}

func (w *world) registerOutlineCallSteps(bind *bddsuite.Binder) {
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
}

func (w *world) registerOutlineOutcomeSteps(bind *bddsuite.Binder) {
	bind.Then(`^the stub answers the collections of the page and echoes the offset and limit of the page$`, w.answersThePage)
	bind.Then(`^the child document is nested under its parent document$`, w.childIsNested)
	bind.Then(`^the stub answers the document in the shape the header asks for$`, w.answersEachShape)
	bind.Then(`^the stub answers one page of documents and names the next page$`, w.answersOnePageAndNamesTheNext)
	bind.Then(`^the stub answers the documents whose title or body holds the term$`, func() error { return w.answersDocuments(2) })
	bind.Then(`^the stub answers no document$`, func() error { return w.answersDocuments(0) })
	bind.Then(`^the stub answers with the status (\d+) and the text "([^"]*)"$`, w.answersWithStatusAndText)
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
		reply, err := w.outlineSend(http.MethodPost, "documents.info", version, map[string]any{"id": id})
		if err != nil {
			return err
		}
		w.outline.versions = append(w.outline.versions, reply.body)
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
	other, err := w.outlineSend(http.MethodPost, "collections.list", "", page(1))
	if err != nil {
		return err
	}
	if other.status != http.StatusOK {
		return fmt.Errorf("another method answered %d, want 200", other.status)
	}
	return nil
}
