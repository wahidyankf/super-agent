// Package engine runs the operations of a validated connector spec against one source. It renders each request from the
// spec, authenticates it with a key that the caller supplies through a port, sends it over HTTPS with the safeguards of
// ADR 001, and maps the reply to the declared fields. Reads and writes share those safeguards. A write is sent once, and
// a name that a write declares is resolved by one read first. It reads no environment variable, no file, and no process:
// the caller passes the key, the identity, the clock, and the dialer through Ports. The HTML converter is not served
// yet, and an operation that needs it fails with a stable unsupported error before any request is sent.
package engine

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// The limits that a spec may only lower. A spec value above the default is ignored, and a zero value keeps the default.
const (
	// defaultTimeout is the time limit of one request.
	defaultTimeout = 30 * time.Second
	// defaultMaxReply is the size limit of one reply, in bytes: 10 MiB.
	defaultMaxReply = 10 << 20
	// maxPages is the most pages one read may take.
	maxPages = 20
	// maxRetries is the most times a rate-limited read is sent again after its first try.
	maxRetries = 3
	// maxRetryAfter is the longest wait, in seconds, that a Retry-After header may ask for.
	maxRetryAfter = 60
	// maxJSONDepth is the deepest nesting of arrays and objects that a reply may hold.
	maxJSONDepth = 64
	// maxJSONNodes is the most JSON tokens that a reply may hold.
	maxJSONNodes = 1 << 20
	// treeJSONDepth is the fixed decode depth of a reply with a tree: 146 levels, which covers a tree of 70 levels.
	// Each tree level takes two JSON levels, an array and an object, and the six levels above that cover the reply
	// envelope, the same slack the S9 cap keeps for 65 tree levels. No spec field sets it, so the owner can still
	// veto it at review.
	treeJSONDepth = 146
)

// The words of a spec that the engine compares against.
const (
	accessRead    = "read"
	inBody        = "body"
	formatStrings = "strings"
	pagingNone    = "none"
)

// Clock supplies the time limit of one request and the waits between two tries. A test passes a fake, so no unit test
// reads the real clock or starts a timer.
type Clock interface {
	// WithTimeout returns a context that ends after d, and the function that releases it.
	WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc)
	// Sleep waits for d, or until ctx ends. When ctx ends first, it returns the context's error.
	Sleep(ctx context.Context, d time.Duration) error
}

// Network is the two calls that reach a source: a lookup of a host name and a dial to one address. The composition root
// passes the real calls, and a test passes fakes. The engine checks every address before it dials it.
type Network struct {
	// Lookup returns the addresses of a host name.
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	// Dial connects to one address. The engine passes only an address that the check has accepted, as an IP literal.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// Ports are the outbound ports of the engine. Credentials and Clock are always needed. Identities is needed for basic
// authentication. Either Transport or both Network calls are needed, and Roots is optional.
type Ports struct {
	// Credentials supplies the API key that the source names. The engine reads it for each request and never keeps it.
	Credentials ports.Credentials
	// Identities supplies the account address that basic authentication needs.
	Identities ports.Identities
	// Clock supplies the time limit of each request and the waits.
	Clock Clock
	// Network reaches the source when no Transport is given. The engine dials only the addresses it has checked.
	Network Network
	// Transport carries the requests in place of the guarded transport. A test passes the replay stub here.
	Transport http.RoundTripper
	// Roots is the pool of certificate authorities for the source, or nil for the system pool.
	Roots *x509.CertPool
}

// Option tunes an engine when it is built.
type Option func(*Engine)

// AllowPrivateNetwork lets the source resolve to a private, loopback, or link-local address. Only the catalog may set it,
// never a spec. An IP literal, localhost, an unspecified address, and a multicast address stay refused.
func AllowPrivateNetwork() Option {
	return func(e *Engine) { e.allowPrivate = true }
}

// WithTimeout overrides the time limit of one request. The composition root passes the test seam's timeout, so the
// engine bounds a request the same way the gateway it replaces does. A zero or negative value keeps the model limit.
func WithTimeout(d time.Duration) Option {
	return func(e *Engine) {
		if d > 0 {
			e.timeout = d
		}
	}
}

// Engine runs the reads of one spec against one source. It is safe for one caller at a time.
type Engine struct {
	model        *spec.Spec
	src          contract.Source
	ports        Ports
	client       *http.Client
	base         string
	ops          map[contract.OperationID]spec.Operation
	roles        map[string]spec.Operation
	allowPrivate bool
	timeout      time.Duration
	maxReply     int
}

var (
	_ ports.SourceReader  = (*Engine)(nil)
	_ ports.SourceGateway = (*Engine)(nil)
)

// New builds an engine for one source of a validated spec. It refuses a source of another kind, a host that the spec's
// host suffixes do not bind, a port that is missing, and a model that the spec rules would refuse.
func New(model *spec.Spec, src contract.Source, ports Ports, opts ...Option) (*Engine, error) {
	if err := checkNew(model, src, ports); err != nil {
		return nil, err
	}
	if err := checkSpecShape(model); err != nil {
		return nil, err
	}
	built := &Engine{
		model:    model,
		src:      src,
		ports:    ports,
		base:     "https://" + src.Endpoint().Host(),
		ops:      make(map[contract.OperationID]spec.Operation, len(model.Operations)),
		roles:    make(map[string]spec.Operation),
		timeout:  capDuration(model.Limits.TimeoutSeconds),
		maxReply: capInt(defaultMaxReply, model.Limits.MaxReplyBytes),
	}
	for _, opt := range opts {
		opt(built)
	}
	rt := ports.Transport
	if rt == nil {
		rt = guardedTransport(ports.Network, built.allowPrivate, ports.Roots)
	}
	built.client = &http.Client{Transport: rt, CheckRedirect: refuseRedirects}
	for _, o := range model.Operations {
		built.ops[contract.OperationID(o.ID)] = o
		if o.Role != "" && o.Access == accessRead {
			built.roles[o.Role] = o
		}
	}
	return built, nil
}

// checkNew refuses what New cannot build an engine from, in this order: a missing model, credential port, or clock; a
// source of another kind or on a host the spec does not bind; and a missing port that the spec or the transport needs.
func checkNew(model *spec.Spec, src contract.Source, ports Ports) error {
	if model == nil || ports.Credentials == nil || ports.Clock == nil {
		return ErrNotConfigured
	}
	if err := checkSource(model, src); err != nil {
		return err
	}
	return checkPorts(model, ports)
}

// checkSource refuses a source of another kind than the spec, or on a host that the spec does not bind.
func checkSource(model *spec.Spec, src contract.Source) error {
	if model.Kind != src.Kind().String() {
		return contract.ErrWrongSourceKind
	}
	if !bindsHost(model.Endpoint.HostSuffix, src.Endpoint().Host()) {
		return contract.ErrInvalidEndpoint
	}
	return nil
}

// checkPorts refuses basic authentication with no identity port, and an engine with neither a transport nor a whole
// network port.
func checkPorts(model *spec.Spec, ports Ports) error {
	if model.Auth.Type == "basic" && ports.Identities == nil {
		return ErrNotConfigured
	}
	if ports.Transport == nil && (ports.Network.Lookup == nil || ports.Network.Dial == nil) {
		return ErrNotConfigured
	}
	return nil
}

// refuseRedirects stops the client at the first redirect, so the 3xx reply is read and refused, never followed.
func refuseRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// Read runs one read operation of the spec with its validated arguments. A write is refused, and a lookup or the HTML
// converter fails before any request is sent. An argument the spec does not declare, or one of the wrong kind, fails the
// same way.
func (e *Engine) Read(ctx context.Context, op contract.OperationID, args contract.Args) (contract.Record, error) {
	operation, ok := e.ops[op]
	if !ok {
		return contract.Record{}, contract.ErrUnsupportedOperation
	}
	if operation.Access != accessRead {
		return contract.Record{}, contract.ErrWrongOperationClass
	}
	bound, err := operations.Bind(rowOf(operation), args.Values())
	if err != nil {
		return contract.Record{}, err
	}
	if err := unsupported(operation); err != nil {
		return contract.Record{}, err
	}
	return e.run(ctx, operation, bound)
}

// ListCollections returns the collections of the source, read by the spec's list-collections operation.
func (e *Engine) ListCollections(ctx context.Context) ([]contract.Collection, error) {
	rec, err := e.roleRead(ctx, "list-collections", "", "")
	if err != nil {
		return nil, err
	}
	var out []contract.Collection
	for _, item := range rec.Items() {
		out = append(out, contract.Collection{ID: item.Str("id"), Name: item.Str("name")})
	}
	return out, nil
}

// CollectionTree returns the documents of one collection, read by the spec's collection-tree operation. The depth and
// the parent are read from the fields depth and parent_id, when the spec declares them. The spec names its parameters and
// fields in snake case, so the role names the parameter collection_id.
func (e *Engine) CollectionTree(ctx context.Context, id contract.CollectionID) ([]contract.TreeNode, error) {
	rec, err := e.roleRead(ctx, "collection-tree", "collection_id", id.String())
	if err != nil {
		return nil, err
	}
	var out []contract.TreeNode
	for _, item := range rec.Items() {
		node := contract.TreeNode{
			ID:       item.Str("id"),
			Title:    item.Str("title"),
			URL:      item.Str("url"),
			ParentID: nil,
			Depth:    0,
		}
		if d, ok := item.Get("depth"); ok {
			if depth, isInt := d.(int); isInt {
				node.Depth = depth
			}
		}
		if parent, ok := item.Get("parent_id"); ok {
			if p, isText := parent.(string); isText {
				node.ParentID = &p
			}
		}
		out = append(out, node)
	}
	return out, nil
}

// Document returns one document, read by the spec's get-document operation.
func (e *Engine) Document(ctx context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	rec, err := e.roleRead(ctx, "get-document", "document_id", id.String())
	if err != nil {
		return contract.SourceDocument{}, err
	}
	return contract.SourceDocument{
		ID:           rec.Str("id"),
		Title:        rec.Str("title"),
		URL:          rec.Str("url"),
		Markdown:     rec.Str("markdown"),
		CollectionID: rec.Str("collection_id"),
	}, nil
}

// roleRead runs the read operation that the spec gives a gateway role. The one identifier is passed under the parameter
// name the role needs, and a role with no parameter takes none.
func (e *Engine) roleRead(ctx context.Context, role, param, value string) (contract.Record, error) {
	operation, ok := e.roles[role]
	if !ok {
		return contract.Record{}, contract.ErrUnsupportedOperation
	}
	var raw map[string]any
	if param != "" {
		raw = map[string]any{param: value}
	}
	return e.Read(ctx, contract.OperationID(operation.ID), contract.NewArgs(raw))
}

// run sends the request of a bound read, follows its pages, and maps the reply. The output budget is shared by every
// page of one read, so a read cannot build more output than one reply may hold. A read with a declared fallback runs
// under runWithFallback instead, so both requests share the time limit.
func (e *Engine) run(ctx context.Context, operation spec.Operation, args contract.Args) (contract.Record, error) {
	budget := e.maxReply
	if operation.Fallback != nil {
		return e.runWithFallback(ctx, operation, args, &budget)
	}
	switch pagingStyle(operation) {
	case "offset":
		return e.readOffset(ctx, operation, args, &budget)
	case "cursor":
		return e.readCursor(ctx, operation, args, &budget)
	case "page-all":
		return e.readPageAll(ctx, operation, args, &budget)
	}
	root, err := e.fetch(ctx, operation, args, nil)
	if err != nil {
		return contract.Record{}, err
	}
	return mapReply(operation, args, root, &budget, e.base)
}

// fetch renders the request of one page and sends it. A refused argument or header fails here, before any request.
func (e *Engine) fetch(ctx context.Context, o spec.Operation, args contract.Args, extra url.Values) (any, error) {
	root, _, err := e.fetchFull(ctx, o, args, extra)
	return root, err
}

// fetchFull renders the request of one page, sends it, and returns the decoded reply with the status of the last
// reply it received, or zero when no reply arrived. A refused argument or header fails here, before any request.
func (e *Engine) fetchFull(ctx context.Context, o spec.Operation, args contract.Args, extra url.Values) (any, int, error) {
	req, err := renderRequest(e.model.Endpoint.BasePath, o, args, extra)
	if err != nil {
		return nil, 0, err
	}
	return e.sendFull(ctx, o, req)
}

// unsupported refuses a read that needs a part the engine does not serve: the HTML converter, or a lookup, which only a
// write may declare. It returns nil for a read that the engine serves.
func unsupported(o spec.Operation) error {
	if err := converterUnsupported(o); err != nil {
		return err
	}
	for _, p := range o.Params {
		if p.Resolve != nil {
			return contract.ErrUnsupportedOperation
		}
	}
	return nil
}

// converterUnsupported refuses an operation whose reply needs a Markdown converter the engine does not serve. Only the
// HTML converter is unserved, so an operation naming it fails closed before any request is sent. The ADF, hostname,
// editor-data, and Jira converters are served, so they never refuse. The fields of each list of a merge meet the same
// refusal.
func converterUnsupported(operation spec.Operation) error {
	for _, f := range operation.Response.Fields {
		if f.Convert == "markdown-from-html" {
			return contract.ErrUnsupportedOperation
		}
	}
	if operation.Response.Merge != nil {
		for _, l := range operation.Response.Merge.Lists {
			for _, f := range l.Fields {
				if f.Convert == "markdown-from-html" {
					return contract.ErrUnsupportedOperation
				}
			}
		}
	}
	return nil
}

// mapReply maps a reply to a list, to the first item of a list, to a merged list, to a flattened tree, or to one
// object, by which shape the operation names. A response holds at most one of items, first, and merge, and a tree
// rides on items. A read of one object with the key echo checks the mapped reply after mapping: the text at the
// pointer must equal the request argument exactly. A read of one object with a document renders the layout from the
// mapped record into the markdown output field.
func mapReply(operation spec.Operation, args contract.Args, root any, budget *int, base string) (contract.Record, error) {
	if operation.Response.First != "" {
		return firstRecord(operation, root, budget, base)
	}
	if operation.Response.Merge != nil {
		items, err := mergeRecords(operation, root, budget, base)
		if err != nil {
			return contract.Record{}, err
		}
		return contract.NewList(items), nil
	}
	if operation.Response.Items != "" {
		items, err := pageItems(operation, args, root, budget, base)
		if err != nil {
			return contract.Record{}, err
		}
		return contract.NewList(items), nil
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return contract.Record{}, contract.ErrUnexpectedResponse
	}
	rec, err := mapRecord(operation.Response.Fields, obj, budget, base)
	if err != nil {
		return contract.Record{}, err
	}
	if err := checkEchoValue(operation, args, root); err != nil {
		return contract.Record{}, err
	}
	if operation.Response.Document != nil {
		return renderDocument(operation, rec, budget)
	}
	return rec, nil
}

// pagingStyle returns the paging style of an operation, and "none" when it has no paging.
func pagingStyle(o spec.Operation) string {
	if o.Pagination == nil {
		return pagingNone
	}
	return o.Pagination.Style
}

// bindsHost reports whether a host ends with one of the suffixes of the spec. A spec with no suffix binds every host.
func bindsHost(suffixes []string, host string) bool {
	if len(suffixes) == 0 {
		return true
	}
	for _, suffix := range suffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// capDuration returns the spec's time limit in seconds when it is lower than the default timeout, and the default
// timeout otherwise.
func capDuration(seconds int) time.Duration {
	if seconds > 0 && time.Duration(seconds)*time.Second < defaultTimeout {
		return time.Duration(seconds) * time.Second
	}
	return defaultTimeout
}

// capInt returns the spec's value when it is positive and lower than the default, and the default otherwise.
func capInt(def, value int) int {
	if value > 0 && value < def {
		return value
	}
	return def
}

// reservedHeaders returns the header names that no spec may set, because the engine sets the key, the host, the
// length, and the cookies itself. The names compare without case.
func reservedHeaders() []string {
	return []string{"authorization", "cookie", "host", "content-length"}
}

// reservedHeader reports whether a header name is one that a spec may not set.
func reservedHeader(name string) bool {
	lower := strings.ToLower(name)
	return slices.Contains(reservedHeaders(), lower)
}

// checkSpecShape refuses a model that a validated spec would refuse. A model built by hand goes through the same rules,
// so it cannot send a path, a header, or a pointer that the spec does not allow. The finding names the field path only.
// The access matrix and the rules of a POST read are re-checked here too, so a label that the matrix forbids never reaches
// a request.
func checkSpecShape(model *spec.Spec) error {
	findings := spec.CheckAccessMatrix(model)
	findings = append(findings, spec.CheckObjectFields(model)...)
	findings = append(findings, spec.CheckResponseShape(model)...)
	findings = append(findings, spec.CheckMerge(model)...)
	findings = append(findings, spec.CheckTree(model)...)
	findings = append(findings, spec.CheckFallback(model)...)
	findings = append(findings, spec.CheckPageEnd(model)...)
	findings = append(findings, spec.CheckEcho(model)...)
	findings = append(findings, spec.CheckBuiltFields(model)...)
	findings = append(findings, spec.CheckDocument(model)...)
	findings = append(findings, spec.CheckQueryKeys(model)...)
	for i, operation := range model.Operations {
		findings = append(findings, operationShapeFindings("/operations/"+strconv.Itoa(i), operation)...)
	}
	if len(findings) > 0 {
		return &spec.InvalidError{Findings: findings}
	}
	return nil
}

// operationShapeFindings returns the findings of one operation of a model: its path, its headers, its pointers, and
// the formats of its fields. base is the pointer of the operation in the spec.
func operationShapeFindings(base string, operation spec.Operation) []spec.Finding {
	var findings []spec.Finding
	if !pathOK(operation.Path) {
		findings = append(findings, specFinding(base+"/path", "has a segment that is not a literal or one whole slot"))
	}
	for name := range operation.Headers {
		if reservedHeader(name) {
			findings = append(findings, specFinding(base+"/headers", "names a header that the engine sets itself"))
		}
	}
	for _, pointer := range pointersOf(operation) {
		if pointer != "" && !strings.HasPrefix(pointer, "/") {
			findings = append(findings, specFinding(base+"/response", "has a pointer that does not start with a slash"))
		}
	}
	for name, f := range operation.Response.Fields {
		if !knownFormat(f.Format) {
			findings = append(findings, specFinding(base+"/response/fields/"+name+"/format", "is not id, uuid, share-id, or strings"))
		}
	}
	return findings
}

// knownFormat reports whether a field format is one the engine maps: none, id, uuid, share-id, or strings.
func knownFormat(format string) bool {
	switch format {
	case "", "id", "uuid", "share-id", formatStrings:
		return true
	}
	return false
}

// pathOK reports whether every segment of a path is a literal or one whole slot, and no segment starts with a dot.
func pathOK(path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	for seg := range strings.SplitSeq(path[1:], "/") {
		if strings.HasPrefix(seg, ".") {
			return false
		}
		if strings.ContainsAny(seg, "{}") && !slotPattern.MatchString(seg) {
			return false
		}
	}
	return true
}

// pointersOf returns every JSON pointer that a read of the operation names: the items list, the first list, the
// lists of a merge with the pointers of each of their fields, the fields with the pointers of each nested sub-field,
// the key echo pointer, the built ID pointers, and the cursor. The label field of a merge is a constant, never a
// pointer.
func pointersOf(operation spec.Operation) []string {
	out := []string{operation.Response.Items, operation.Response.First}
	if operation.Response.Echo != nil {
		out = append(out, operation.Response.Echo.Pointer)
	}
	for _, f := range operation.Response.Fields {
		out = append(out, fieldPointers(f)...)
	}
	if operation.Response.Merge != nil {
		for _, l := range operation.Response.Merge.Lists {
			out = append(out, l.Items)
			for _, f := range l.Fields {
				out = append(out, fieldPointers(f)...)
			}
		}
	}
	if operation.Response.Tree != nil {
		out = append(out, operation.Response.Tree.Children)
	}
	if operation.Pagination != nil {
		out = append(out, operation.Pagination.NextPointer)
		out = append(out, operation.Pagination.LastPointer)
	}
	if operation.Response.Truncated != nil {
		out = append(out, operation.Response.Truncated.Token, operation.Response.Truncated.Last)
	}
	return out
}

// fieldPointers returns every JSON pointer that one response field names: its pointer, its fallback pointer, its
// built ID pointer, and the pointers of each nested sub-field.
func fieldPointers(f spec.Field) []string {
	const pointersPerField = 6
	out := make([]string, 0, pointersPerField*(1+len(f.Object)))
	out = append(out, f.Pointer, f.FallbackPointer, f.ProjectKey, f.IssueID, f.CollectionID, f.BrowseURL)
	for _, name := range sortedKeys(f.Object) {
		sub := f.Object[name]
		out = append(out, sub.Pointer, sub.FallbackPointer, sub.ProjectKey, sub.IssueID, sub.CollectionID, sub.BrowseURL)
	}
	return out
}

// specFinding builds a finding of the spec's stable code, at a path, with a fixed rule.
func specFinding(path, rule string) spec.Finding {
	return spec.Finding{Code: spec.CodeSpecInvalid, Path: path, Rule: rule}
}

// sortedKeys returns the names of a field map in order, so every record is built in one order.
func sortedKeys(fields map[string]spec.Field) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
