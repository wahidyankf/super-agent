// Package sourcecontract states the behaviour every ports.SourceGateway must show.
// One suite runs against each implementation: the in-memory fake in this package,
// the Outline adapter driven by its stub server, and the Kiwi adapter driven by its
// stub server. A gateway is built from a Wiring, which describes the dataset to serve
// and the failure to answer with.
//
// Expected values are written out as literals in this file. They do not come from
// any implementation, so an implementation cannot pass by sharing its own mistake.
// A source whose IDs, URLs, or Markdown differ from the standard dataset describes
// those differences in a Profile, and the suite maps its expectations through it.
package sourcecontract

import (
	"context"
	"errors"
	"fmt"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// MissingKeyVariable is the variable a missing-key error names. The suite checks
// the error type, and a factory that builds a missing-key fault uses this name.
const MissingKeyVariable = "EXAMPLE_OUTLINE_API_KEY"

// Collection is one collection of a dataset.
type Collection struct {
	ID   string
	Name string
}

// Document is one document of a dataset. ParentID is "" for a root document.
// Siblings are listed in slice order, and that order is the tree order.
type Document struct {
	ID           string
	CollectionID string
	ParentID     string
	Title        string
	URL          string
	Markdown     string
}

// Dataset is the wiki a gateway must serve.
type Dataset struct {
	Collections []Collection
	Documents   []Document
}

// Fault names a failure the source must answer every call with.
type Fault int

const (
	// FaultNone means the source serves the dataset normally.
	FaultNone Fault = iota
	// FaultKeyRejected answers every call as HTTP 401, which maps to contract.ErrKeyRejected.
	FaultKeyRejected
	// FaultAccessDenied answers every call as HTTP 403, which maps to contract.ErrAccessDenied.
	FaultAccessDenied
	// FaultMissingKey gives no key, which maps to a contract.MissingKeyError.
	FaultMissingKey
	// FaultUpstream answers every call as HTTP 500, which maps to contract.ErrUpstreamFailure.
	FaultUpstream
)

// Wiring is what the suite gives a factory: the dataset to serve and the fault to answer with.
type Wiring struct {
	Dataset Dataset
	Fault   Fault
}

// Profile describes one source to the suite. The suite states its expectations with the
// standard dataset's IDs, and the profile maps them to the source's own.
type Profile struct {
	// MissingKeyVariable is the variable that a missing-key error must name.
	MissingKeyVariable string
	// SourceID maps a standard-dataset ID, such as col-tree or doc-2, to the source's ID for the same object. It also
	// maps the IDs that name a missing object, so those are absent from the source as well.
	SourceID func(contractID string) string
	// URL is the URL that the source reports for a document.
	URL func(d Document) string
	// Markdown is the Markdown that the source reports for a document.
	Markdown func(d Document) string
	// Catalog runs the read operations of the Outline catalog. Only the Outline source serves them.
	Catalog bool
}

// OutlineProfile is the profile of the Outline source, whose IDs, URLs, and Markdown are the standard dataset's own.
func OutlineProfile() Profile {
	return Profile{
		MissingKeyVariable: MissingKeyVariable,
		SourceID:           func(id string) string { return id },
		URL:                func(d Document) string { return d.URL },
		Markdown:           func(d Document) string { return d.Markdown },
		Catalog:            true,
	}
}

// StandardDataset is the wiki the main cases run against. It has 30 collections,
// so listing needs two pages of 25 and a short page. Collection col-tree holds a
// three-level tree, and collection col-empty holds no documents.
func StandardDataset() Dataset {
	collections := []Collection{
		{ID: "col-tree", Name: "Tree Collection"},
		{ID: "col-empty", Name: "Empty Collection"},
	}
	for i := 3; i <= 30; i++ {
		collections = append(collections, Collection{
			ID:   fmt.Sprintf("col-%02d", i),
			Name: fmt.Sprintf("Collection %02d", i),
		})
	}
	return Dataset{
		Collections: collections,
		Documents: []Document{
			{ID: "doc-1", CollectionID: "col-tree", Title: "Getting Started", URL: "/doc/getting-started", Markdown: "# Getting Started\n\nWelcome.\n", ParentID: ""},
			{ID: "doc-2", CollectionID: "col-tree", ParentID: "doc-1", Title: "Setup", URL: "/doc/setup", Markdown: "# Setup\n\nRun the steps.\n"},
			//nolint:dupword // the heading and the first word of the body are the same word
			{ID: "doc-3", CollectionID: "col-tree", ParentID: "doc-2", Title: "Install", URL: "/doc/install", Markdown: "# Install\n\nInstall it.\n"},
			{ID: "doc-4", CollectionID: "col-tree", ParentID: "doc-1", Title: "Access", URL: "/doc/access", Markdown: "# Access\n\nAsk for access.\n"},
			{ID: "doc-5", CollectionID: "col-tree", Title: "Policies", URL: "/doc/policies", Markdown: "# Policies\n\nRead the policies.\n", ParentID: ""},
			{ID: "doc-6", CollectionID: "col-03", Title: "Elsewhere", URL: "/doc/elsewhere", Markdown: "# Elsewhere\n\nAnother collection.\n", ParentID: ""},
		},
	}
}

// Run asserts the SourceGateway contract for the Outline source. newGateway builds a fresh gateway for
// each subtest from a Wiring, and registers any cleanup on the subtest's t.
func Run(t *testing.T, newGateway func(t *testing.T, w Wiring) ports.SourceGateway) {
	t.Helper()
	RunWith(t, OutlineProfile(), newGateway)
}

// RunWith asserts the SourceGateway contract for the source that p describes. Each assertion is a subtest, and
// newGateway builds the gateway for each subtest from that subtest's t.
func RunWith(t *testing.T, p Profile, newGateway func(t *testing.T, w Wiring) ports.SourceGateway) {
	t.Helper()
	for _, c := range newSuite(p, StandardDataset()).checks() {
		t.Run(c.name, func(t *testing.T) {
			t.Helper()
			c.run(func(w Wiring) ports.SourceGateway { return newGateway(t, w) }, t)
		})
	}
}

// reporter receives the first mismatch of a check. *testing.T satisfies it, so a subtest fails on the mismatch and
// stops there. A unit test passes a recorder instead, so each mismatch path runs without failing the test that checks it.
type reporter interface {
	Helper()
	Fatalf(format string, args ...any)
}

// opener builds a fresh gateway for a Wiring.
type opener func(w Wiring) ports.SourceGateway

// check is one named assertion of the contract. It reports its first mismatch to the reporter and returns.
type check struct {
	name string
	run  func(open opener, r reporter)
}

// suite is what the checks need: the profile of the source, and the standard dataset that supplies the expectations.
type suite struct {
	p        Profile
	standard Dataset
}

// standardWiring serves the standard dataset with no fault.
func (s suite) standardWiring() Wiring {
	return Wiring{Dataset: s.standard, Fault: FaultNone}
}

// newSuite returns the checks for the source that p describes, with the expectations taken from standard.
func newSuite(p Profile, standard Dataset) suite {
	return suite{p: p, standard: standard}
}

// checks lists the assertions of the contract in order. The catalog reads follow when the source serves them.
func (s suite) checks() []check {
	list := []check{
		{"lists every collection across pages", s.listsEveryCollection},
		{"lists nothing for an empty wiki", s.listsNothingForEmptyWiki},
		{"flattens a tree depth first with parent and depth", s.flattensTree},
		{"returns an empty tree for a collection with no documents", s.emptyTree},
		{"reports an unknown collection as not found", s.unknownCollection},
		{"returns a document with its title, url, collection and markdown", s.returnsDocument},
		{"reports an unknown document as not found", s.unknownDocument},
		{"reports a rejected key on every call", s.keyRejected},
		{"reports denied access on every call", s.accessDenied},
		{"reports a missing key by naming the variable on every call", s.missingKey},
		{"reports an upstream failure on every call", s.upstreamFailure},
	}
	if s.p.Catalog {
		list = append(list, s.readChecks()...)
	}
	return list
}

// listsEveryCollection checks that ListCollections returns every standard collection, in order, under the source's IDs.
func (s suite) listsEveryCollection(open opener, report reporter) {
	got, err := open(s.standardWiring()).ListCollections(context.Background())
	if err != nil {
		report.Fatalf("ListCollections: %v", err)
		return
	}
	if len(got) != len(s.standard.Collections) {
		report.Fatalf("ListCollections returned %d collections, want %d", len(got), len(s.standard.Collections))
		return
	}
	for i, want := range s.standard.Collections {
		if got[i].ID != s.p.SourceID(want.ID) || got[i].Name != want.Name {
			report.Fatalf("collection %d = {%q %q}, want {%q %q}", i, got[i].ID, got[i].Name, s.p.SourceID(want.ID), want.Name)
			return
		}
	}
}

// listsNothingForEmptyWiki checks that ListCollections over an empty dataset returns no collection and no error.
func (s suite) listsNothingForEmptyWiki(open opener, report reporter) {
	got, err := open(Wiring{Dataset: Dataset{Collections: nil, Documents: nil}, Fault: FaultNone}).ListCollections(context.Background())
	if err != nil {
		report.Fatalf("ListCollections: %v", err)
		return
	}
	if len(got) != 0 {
		report.Fatalf("ListCollections returned %d collections for an empty wiki, want 0", len(got))
	}
}

// flattensTree checks that CollectionTree of col-tree lists its documents depth first, with parent IDs and depths.
func (s suite) flattensTree(open opener, report reporter) {
	id, ok := s.collectionID(report, s.p.SourceID("col-tree"))
	if !ok {
		return
	}
	got, err := open(s.standardWiring()).CollectionTree(context.Background(), id)
	if err != nil {
		report.Fatalf("CollectionTree: %v", err)
		return
	}
	want := []treeNodeWant{
		{"doc-1", "Getting Started", "", 0},
		{"doc-2", "Setup", "doc-1", 1},
		{"doc-3", "Install", "doc-2", 2},
		{"doc-4", "Access", "doc-1", 1},
		{"doc-5", "Policies", "", 0},
	}
	if len(got) != len(want) {
		report.Fatalf("CollectionTree returned %d nodes, want %d", len(got), len(want))
		return
	}
	for index, wantNode := range want {
		if !s.treeNodeIs(report, index, got[index], wantNode) {
			return
		}
	}
}

// treeNodeWant is one node that flattensTree expects, in dataset IDs.
type treeNodeWant struct {
	id, title string
	parent    string // "" means a root, with a nil ParentID
	depth     int
}

// treeNodeIs reports whether the node at index is the node want names, and fails the check when it is not.
func (s suite) treeNodeIs(report reporter, index int, node contract.TreeNode, wantNode treeNodeWant) bool {
	doc, ok := s.document(report, wantNode.id)
	if !ok {
		return false
	}
	if node.ID != s.p.SourceID(wantNode.id) || node.Title != wantNode.title || node.URL != s.p.URL(doc) || node.Depth != wantNode.depth {
		report.Fatalf("node %d = {%q %q %q depth %d}, want {%q %q %q depth %d}",
			index, node.ID, node.Title, node.URL, node.Depth, s.p.SourceID(wantNode.id), wantNode.title, s.p.URL(doc), wantNode.depth)
		return false
	}
	if wantNode.parent == "" {
		if node.ParentID != nil {
			report.Fatalf("node %d (%s) ParentID = %q, want nil for a root", index, wantNode.id, *node.ParentID)
			return false
		}
		return true
	}
	if node.ParentID == nil || *node.ParentID != s.p.SourceID(wantNode.parent) {
		report.Fatalf("node %d (%s) ParentID = %v, want %q", index, wantNode.id, node.ParentID, s.p.SourceID(wantNode.parent))
		return false
	}
	return true
}

// emptyTree checks that CollectionTree of col-empty returns no node.
func (s suite) emptyTree(open opener, report reporter) {
	id, ok := s.collectionID(report, s.p.SourceID("col-empty"))
	if !ok {
		return
	}
	got, err := open(s.standardWiring()).CollectionTree(context.Background(), id)
	if err != nil {
		report.Fatalf("CollectionTree: %v", err)
		return
	}
	if len(got) != 0 {
		report.Fatalf("CollectionTree returned %d nodes for an empty collection, want 0", len(got))
	}
}

// unknownCollection checks that CollectionTree of a missing collection fails as not found.
func (s suite) unknownCollection(open opener, report reporter) {
	id, ok := s.collectionID(report, s.p.SourceID("col-missing"))
	if !ok {
		return
	}
	_, err := open(s.standardWiring()).CollectionTree(context.Background(), id)
	if !errors.Is(err, contract.ErrCollectionNotFound) {
		report.Fatalf("CollectionTree error = %v, want ErrCollectionNotFound", err)
	}
}

// returnsDocument checks that Document of doc-2 returns its title, URL, collection, and Markdown.
func (s suite) returnsDocument(open opener, report reporter) {
	documentID, ok := s.documentID(report, s.p.SourceID("doc-2"))
	if !ok {
		return
	}
	doc, ok := s.document(report, "doc-2")
	if !ok {
		return
	}
	got, err := open(s.standardWiring()).Document(context.Background(), documentID)
	if err != nil {
		report.Fatalf("Document: %v", err)
		return
	}
	want := contract.SourceDocument{
		ID:           s.p.SourceID("doc-2"),
		Title:        "Setup",
		URL:          s.p.URL(doc),
		Markdown:     s.p.Markdown(doc),
		CollectionID: s.p.SourceID("col-tree"),
	}
	if got != want {
		report.Fatalf("Document = %+v, want %+v", got, want)
	}
}

// unknownDocument checks that Document of a missing document fails as not found.
func (s suite) unknownDocument(open opener, report reporter) {
	id, ok := s.documentID(report, s.p.SourceID("doc-missing"))
	if !ok {
		return
	}
	_, err := open(s.standardWiring()).Document(context.Background(), id)
	if !errors.Is(err, contract.ErrDocumentNotFound) {
		report.Fatalf("Document error = %v, want ErrDocumentNotFound", err)
	}
}

// keyRejected checks that every call fails with ErrKeyRejected when the key is refused.
func (s suite) keyRejected(open opener, r reporter) {
	s.assertAllCalls(r, open(Wiring{Dataset: s.standard, Fault: FaultKeyRejected}), isError(contract.ErrKeyRejected), "ErrKeyRejected")
}

// accessDenied checks that every call fails with ErrAccessDenied when access is refused.
func (s suite) accessDenied(open opener, r reporter) {
	s.assertAllCalls(r, open(Wiring{Dataset: s.standard, Fault: FaultAccessDenied}), isError(contract.ErrAccessDenied), "ErrAccessDenied")
}

// missingKey checks that every call fails with a MissingKeyError that names the profile's variable.
func (s suite) missingKey(open opener, r reporter) {
	match := func(err error) bool {
		var missing contract.MissingKeyError
		return errors.As(err, &missing) && missing.Variable == s.p.MissingKeyVariable
	}
	s.assertAllCalls(r, open(Wiring{Dataset: s.standard, Fault: FaultMissingKey}), match, "MissingKeyError naming "+s.p.MissingKeyVariable)
}

// upstreamFailure checks that every call fails with ErrUpstreamFailure when the source answers with a server error.
func (s suite) upstreamFailure(open opener, r reporter) {
	s.assertAllCalls(r, open(Wiring{Dataset: s.standard, Fault: FaultUpstream}), isError(contract.ErrUpstreamFailure), "ErrUpstreamFailure")
}

// assertAllCalls checks that each of the three gateway calls fails with an error that match accepts.
func (s suite) assertAllCalls(report reporter, sourceGateway ports.SourceGateway, match func(error) bool, want string) {
	report.Helper()
	ctx := context.Background()
	if _, err := sourceGateway.ListCollections(ctx); !match(err) {
		report.Fatalf("ListCollections error = %v, want %s", err, want)
		return
	}
	id, found := s.collectionID(report, s.p.SourceID("col-tree"))
	if !found {
		return
	}
	if _, err := sourceGateway.CollectionTree(ctx, id); !match(err) {
		report.Fatalf("CollectionTree error = %v, want %s", err, want)
		return
	}
	docID, found := s.documentID(report, s.p.SourceID("doc-1"))
	if !found {
		return
	}
	if _, err := sourceGateway.Document(ctx, docID); !match(err) {
		report.Fatalf("Document error = %v, want %s", err, want)
	}
}

// isError returns a matcher that accepts an error which wraps target.
func isError(target error) func(error) bool {
	return func(err error) bool { return errors.Is(err, target) }
}

// collectionID returns the collection ID that raw names, or reports that the profile maps to an invalid one.
func (s suite) collectionID(r reporter, raw string) (contract.CollectionID, bool) {
	r.Helper()
	id, err := contract.NewCollectionID(raw)
	if err != nil {
		r.Fatalf("NewCollectionID(%q): %v", raw, err)
		return contract.CollectionID{}, false
	}
	return id, true
}

// documentID returns the document ID that raw names, or reports that the profile maps to an invalid one.
func (s suite) documentID(r reporter, raw string) (contract.DocumentID, bool) {
	r.Helper()
	id, err := contract.NewDocumentID(raw)
	if err != nil {
		r.Fatalf("NewDocumentID(%q): %v", raw, err)
		return contract.DocumentID{}, false
	}
	return id, true
}

// document returns the standard dataset's document with the contract ID, or reports that the dataset has none.
func (s suite) document(report reporter, sourceID string) (Document, bool) {
	report.Helper()
	for _, doc := range s.standard.Documents {
		if doc.ID == sourceID {
			return doc, true
		}
	}
	report.Fatalf("the standard dataset has no document %q", sourceID)
	return Document{}, false
}
