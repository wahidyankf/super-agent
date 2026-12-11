package spec

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The caps of the engine, which a spec may only lower. The review names each cap that a spec leaves to its default.
const (
	capTimeoutSeconds = 30
	capReplyBytes     = 10485760
	capPages          = 20
)

// Review returns the plain-text review of a valid spec: the endpoint, the authentication, the limits, and one entry for
// each operation with its label, method, path, writes, and surfaces. It names each variable by its name and never shows
// a value of the spec, so a person reads what the spec can do before the engine runs it.
func Review(spec *Spec) string {
	var text strings.Builder
	fmt.Fprintf(&text, "connector spec %s, version %d\n", spec.Kind, spec.Version)
	fmt.Fprintf(&text, "summary: %s\n", spec.Summary)
	fmt.Fprintf(&text, "endpoint: %s\n", endpointLine(spec.Endpoint))
	fmt.Fprintf(&text, "auth: %s\n", authPhrase(spec.Auth))
	fmt.Fprintf(&text, "limits: %s\n", limitsLine(spec.Limits))
	fmt.Fprintf(&text, "operations: %d\n", len(spec.Operations))
	for i, op := range spec.Operations {
		fmt.Fprintf(&text, "%d. %s: %s, %s %s%s, writes %s, cli %s, mcp %s\n", i+1, op.ID, op.Access, op.Method,
			spec.Endpoint.BasePath, op.Path, yesNo(op.Access != accessRead), surfaceWord(op.CLI), surfaceWord(op.MCP))
		fmt.Fprintf(&text, "   %s\n", op.Summary)
	}
	writePostReads(&text, spec)
	writeBodyPaging(&text, spec)
	writeRequiredFields(&text, spec)
	writeNestedObjects(&text, spec)
	writeBoolMaps(&text, spec)
	writeFirstReads(&text, spec)
	writeMergedLists(&text, spec)
	writeTreeReads(&text, spec)
	writeFallbackReads(&text, spec)
	writeIssueKeys(&text, spec)
	writePageEnds(&text, spec)
	writeKeyEchoes(&text, spec)
	writeBuiltIDs(&text, spec)
	writeDocuments(&text, spec)
	writeQueryKeys(&text, spec)
	writeBundledMapping(&text, spec)
	return text.String()
}

// writePostReads writes the block of the reads that are sent as POST, one line each, with the path and the slots of the
// body. A spec with no POST read writes nothing, so its review keeps its text.
func writePostReads(text *strings.Builder, spec *Spec) {
	var posts []Operation
	for _, op := range spec.Operations {
		if op.ReadOverPost {
			posts = append(posts, op)
		}
	}
	if len(posts) == 0 {
		return
	}
	fmt.Fprintf(text, "POST reads: %d\n", len(posts))
	for i, op := range posts {
		fmt.Fprintf(text, "%d. %s: POST %s%s, body from slots: %s\n", i+1, op.ID, spec.Endpoint.BasePath, op.Path, slotsOf(op.Body))
	}
}

// writeBodyPaging writes the block of the reads that page in the JSON body, one line each, with the style, the body
// parameters the rule names, and the page cap. A spec with no body-paged read writes nothing, so its review keeps its
// text.
func writeBodyPaging(text *strings.Builder, s *Spec) {
	var body []Operation
	for _, op := range s.Operations {
		if op.Pagination != nil && op.Pagination.In == inBody {
			body = append(body, op)
		}
	}
	if len(body) == 0 {
		return
	}
	fmt.Fprintf(text, "Body paging: %d\n", len(body))
	for index, operation := range body {
		if operation.Pagination.Style == "page-all" {
			fmt.Fprintf(text, "%d. %s: page-all in body (page size %d), at most %d pages\n", index+1, operation.ID,
				operation.Pagination.PageSize, operation.Pagination.MaxPages)
			continue
		}
		fmt.Fprintf(text, "%d. %s: %s in body (%s), at most %d pages\n", index+1, operation.ID, operation.Pagination.Style,
			strings.Join(pagingParams(operation.Pagination), ", "), operation.Pagination.MaxPages)
	}
}

// writeRequiredFields writes the block of the operations with required or format-checked reply fields, one line each,
// with the required fields and each checked field with its closed format name. The fields of each list of a merge
// join the fields of their operation. A spec with no required or checked field writes nothing, so its review keeps
// its text.
func writeRequiredFields(text *strings.Builder, spec *Spec) {
	var entries []requiredEntry
	for _, operation := range spec.Operations {
		if entry, ok := requiredEntryOf(operation); ok {
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Required fields: %d\n", len(entries))
	for index, entry := range entries {
		var parts []string
		if len(entry.required) > 0 {
			parts = append(parts, "required "+strings.Join(entry.required, ", "))
		}
		if len(entry.formats) > 0 {
			parts = append(parts, "formats "+strings.Join(entry.formats, ", "))
		}
		fmt.Fprintf(text, "%d. %s: %s\n", index+1, entry.id, strings.Join(parts, "; "))
	}
}

// requiredEntry is one line of the required fields block: an operation, its required fields, and its checked fields
// with their format names, each sorted.
type requiredEntry struct {
	id       string
	required []string
	formats  []string
}

// requiredEntryOf returns the required fields line of an operation, and whether the operation has a required or
// checked field at all.
func requiredEntryOf(operation Operation) (requiredEntry, bool) {
	required := map[string]bool{}
	formats := map[string]bool{}
	for _, fields := range fieldSets(operation) {
		for name, field := range fields {
			if field.Required {
				required[name] = true
			}
			if field.Format != "" {
				formats[name+"="+field.Format] = true
			}
		}
	}
	entry := requiredEntry{
		id:       operation.ID,
		required: slices.Sorted(maps.Keys(required)),
		formats:  slices.Sorted(maps.Keys(formats)),
	}
	return entry, len(entry.required) > 0 || len(entry.formats) > 0
}

// writeNestedObjects writes the block of the operations with nested record fields, one line each, with the object
// field and each sub-field. The object fields of each list of a merge join the fields of their operation, with the
// sub-fields of every list that names the field. A spec with no object field writes nothing, so its review keeps its
// text.
func writeNestedObjects(text *strings.Builder, spec *Spec) {
	index := map[string]*nestedEntry{}
	var entries []*nestedEntry
	for _, operation := range spec.Operations {
		for _, fields := range fieldSets(operation) {
			for _, name := range sortedNames(fields) {
				if fields[name].Object == nil {
					continue
				}
				key := operation.ID + "\x00" + name
				entry, ok := index[key]
				if !ok {
					entry = &nestedEntry{id: operation.ID, field: name}
					index[key] = entry
					entries = append(entries, entry)
				}
				entry.addSubs(fields[name].Object)
			}
		}
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Nested objects: %d\n", len(entries))
	for i, entry := range entries {
		fmt.Fprintf(text, "%d. %s: %s with %s\n", i+1, entry.id, entry.field, strings.Join(entry.subs, ", "))
	}
}

// nestedEntry is one line of the nested objects block: an operation, its object field, and the sub-fields of every
// field set that names the field, in the order first seen.
type nestedEntry struct {
	id    string
	field string
	subs  []string
}

// addSubs adds the sub-fields of an object that the entry does not hold yet, in sorted order.
func (e *nestedEntry) addSubs(object map[string]Field) {
	for _, sub := range sortedNames(object) {
		if !slices.Contains(e.subs, sub) {
			e.subs = append(e.subs, sub)
		}
	}
}

// writeBoolMaps writes the block of the operations with an open-key map with closed bool values, one line each,
// with the map field and its pointer. A spec with no bool-map field writes nothing, so its review keeps its text.
func writeBoolMaps(text *strings.Builder, spec *Spec) {
	type entry struct {
		id      string
		field   string
		pointer string
	}
	var entries []entry
	for _, op := range spec.Operations {
		for _, fields := range fieldSets(op) {
			for _, name := range sortedNames(fields) {
				if fields[name].BoolMap {
					entries = append(entries, entry{id: op.ID, field: name, pointer: fields[name].Pointer})
				}
			}
		}
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Open bool maps: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: %s keeps every bool at %s, sorted\n", i+1, e.id, e.field, e.pointer)
	}
}

// writeFirstReads writes the block of the reads that map the first item of a list, one line each, with the pointer
// of the list. A spec with no first read writes nothing, so its review keeps its text.
func writeFirstReads(text *strings.Builder, spec *Spec) {
	type entry struct {
		id      string
		pointer string
	}
	var entries []entry
	for _, op := range spec.Operations {
		if op.Response.First == "" {
			continue
		}
		entries = append(entries, entry{id: op.ID, pointer: op.Response.First})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "First reads: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: first of %s\n", i+1, e.id, e.pointer)
	}
}

// writeMergedLists writes the block of the reads that merge lists, one line each, with the label field, the number
// of lists, and each list with its constant label and its items pointer. A spec with no merge read writes nothing,
// so its review keeps its text.
func writeMergedLists(text *strings.Builder, spec *Spec) {
	type entry struct {
		id         string
		labelField string
		lists      []string
	}
	var entries []entry
	for _, op := range spec.Operations {
		if op.Response.Merge == nil {
			continue
		}
		e := entry{id: op.ID, labelField: op.Response.Merge.LabelField}
		for _, l := range op.Response.Merge.Lists {
			e.lists = append(e.lists, l.Label+" of "+l.Items)
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Merged lists: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: merge %s from %d lists (%s)\n", i+1, e.id, e.labelField, len(e.lists), strings.Join(e.lists, ", "))
	}
}

// writeTreeReads writes the block of the reads that flatten a tree, one line each, with the items pointer, the
// children pointer, the computed fields, the root parent parameter when the read names one, and the depth cap. A
// spec with no tree read writes nothing, so its review keeps its text.
func writeTreeReads(text *strings.Builder, spec *Spec) {
	type entry struct {
		id         string
		items      string
		children   string
		parent     string
		depth      string
		rootParent string
		maxDepth   int
	}
	var entries []entry
	for _, operation := range spec.Operations {
		if operation.Response.Tree == nil {
			continue
		}
		t := operation.Response.Tree
		entries = append(entries, entry{
			id: operation.ID, items: operation.Response.Items, children: t.Children,
			parent: t.ParentField, depth: t.DepthField, rootParent: t.RootParentParam,
			maxDepth: t.EffectiveMaxDepth(),
		})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Tree reads: %d\n", len(entries))
	for index, entry := range entries {
		roots := ""
		if entry.rootParent != "" {
			roots = ", roots under " + entry.rootParent
		}
		fmt.Fprintf(text, "%d. %s: tree of %s with children %s, parent %s, depth %s%s, at most depth %d\n",
			index+1, entry.id, entry.items, entry.children, entry.parent, entry.depth, roots, entry.maxDepth)
	}
}

// writeFallbackReads writes the block of the reads with a declared fallback, one line each, with the target
// operation, the closed trigger, and the fill fields. A spec with no fallback read writes nothing, so its review
// keeps its text.
func writeFallbackReads(text *strings.Builder, spec *Spec) {
	type entry struct {
		id     string
		target string
		when   string
		fill   string
	}
	var entries []entry
	for _, operation := range spec.Operations {
		if operation.Fallback == nil {
			continue
		}
		cond := operation.Fallback.When.Empty + " is empty"
		if len(operation.Fallback.When.Status) > 0 {
			var statuses []string
			for _, status := range operation.Fallback.When.Status {
				statuses = append(statuses, strconv.Itoa(status))
			}
			cond = "status [" + strings.Join(statuses, ", ") + "]"
		}
		entries = append(entries, entry{
			id: operation.ID, target: operation.Fallback.Operation, when: cond,
			fill: strings.Join(operation.Fallback.Fill, ", "),
		})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Fallback reads: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: fallback to %s when %s, filling %s\n", i+1, e.id, e.target, e.when, e.fill)
	}
}

// writeIssueKeys writes the block of the reads with an IssueKey path parameter, one line each, with the parameter
// that carries the key. A spec with no issue key writes nothing, so the review keeps its text.
func writeIssueKeys(text *strings.Builder, spec *Spec) {
	type entry struct {
		id    string
		param string
	}
	var entries []entry
	for _, op := range spec.Operations {
		for _, p := range op.Params {
			if p.Type == "IssueKey" && p.In == inPath {
				entries = append(entries, entry{id: op.ID, param: p.Name})
			}
		}
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Issue keys: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: path parameter %s\n", i+1, e.id, e.param)
	}
}

// writePageEnds writes the block of the reads with the page-end rule, one line each, with the last flag, the cut
// parameter, and the truncated pointers. A spec with no page end writes nothing, so the review keeps its text.
func writePageEnds(text *strings.Builder, spec *Spec) {
	type entry struct {
		id   string
		rule string
	}
	var entries []entry
	for _, operation := range spec.Operations {
		var parts []string
		if operation.Pagination != nil {
			if operation.Pagination.LastPointer != "" {
				parts = append(parts, "last of "+operation.Pagination.LastPointer)
			}
			if operation.Pagination.CutToLimit != "" {
				parts = append(parts, "cut to "+operation.Pagination.CutToLimit)
			}
		}
		if operation.Response.Truncated != nil {
			parts = append(parts, "truncated of "+operation.Response.Truncated.Token+" and "+operation.Response.Truncated.Last)
		}
		if len(parts) == 0 {
			continue
		}
		entries = append(entries, entry{id: operation.ID, rule: strings.Join(parts, "; ")})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Page ends: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: %s\n", i+1, e.id, e.rule)
	}
}

// writeKeyEchoes writes the block of the reads with the key echo, one line each, with the parameter and the pointer
// the reply must echo. A spec with no echo writes nothing, so its review keeps its text.
func writeKeyEchoes(text *strings.Builder, spec *Spec) {
	type entry struct {
		id      string
		param   string
		pointer string
	}
	var entries []entry
	for _, op := range spec.Operations {
		if op.Response.Echo == nil {
			continue
		}
		entries = append(entries, entry{id: op.ID, param: op.Response.Echo.Param, pointer: op.Response.Echo.Pointer})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Key echoes: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: %s equals %s\n", i+1, e.id, e.param, e.pointer)
	}
}

// builtIDKind names the ID that a built field builds, for the review line.
func builtIDKind(field Field) string {
	switch {
	case field.ProjectKey != "":
		return "project key"
	case field.IssueID != "":
		return "issue ID"
	case field.CollectionID != "":
		return "collection ID"
	default:
		return "browse URL"
	}
}

// builtIDPointer names the pointer that a built field reads the key from.
func builtIDPointer(field Field) string {
	switch {
	case field.ProjectKey != "":
		return field.ProjectKey
	case field.IssueID != "":
		return field.IssueID
	case field.CollectionID != "":
		return field.CollectionID
	default:
		return field.BrowseURL
	}
}

// writeBuiltIDs writes the block of the operations with built IDs, one line each, with every built field, the ID it
// builds, and the pointer it builds it from, in field-name order. A spec with no built ID writes nothing, so its
// review keeps its text.
func writeBuiltIDs(text *strings.Builder, spec *Spec) {
	type entry struct {
		id     string
		fields []string
	}
	var entries []entry
	for _, operation := range spec.Operations {
		var parts []string
		for _, fields := range fieldSets(operation) {
			parts = append(parts, builtIDParts(fields)...)
		}
		if len(parts) == 0 {
			continue
		}
		sort.Strings(parts)
		entries = append(entries, entry{id: operation.ID, fields: parts})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Built IDs: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: %s\n", i+1, e.id, strings.Join(e.fields, "; "))
	}
}

// builtIDParts returns one part for each built field of a field set, in field-name order: the field, the ID it
// builds, and the pointer it builds it from.
func builtIDParts(fields map[string]Field) []string {
	var parts []string
	for _, name := range sortedNames(fields) {
		if field := fields[name]; isBuilt(field) {
			parts = append(parts, name+" as "+builtIDKind(field)+" of "+builtIDPointer(field))
		}
	}
	return parts
}

// writeDocuments writes the block of the reads with a document layout, one line each, with the title field, the
// line count, and the body field with its heading. A spec with no document writes nothing, so the review of a spec
// without one keeps its text.
func writeDocuments(text *strings.Builder, spec *Spec) {
	type entry struct {
		id      string
		title   string
		lines   int
		body    string
		heading string
	}
	var entries []entry
	for _, operation := range spec.Operations {
		if operation.Response.Document == nil {
			continue
		}
		doc := operation.Response.Document
		entries = append(entries, entry{
			id: operation.ID, title: doc.Title, lines: len(doc.Lines),
			body: doc.Body.Field, heading: doc.Body.Heading,
		})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Document layouts: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: title %s, %d lines, body %s as %s\n", i+1, e.id, e.title, e.lines, e.body, e.heading)
	}
}

// writeQueryKeys writes the block of the operations with wire aliases, one line each, with every aliased query
// parameter and the wire key it travels under, in declaration order. A spec with no alias writes nothing, so its
// review keeps its text.
func writeQueryKeys(text *strings.Builder, spec *Spec) {
	type entry struct {
		id     string
		fields []string
	}
	var entries []entry
	for _, operation := range spec.Operations {
		var parts []string
		for _, p := range operation.Params {
			if p.In != inQuery || p.QueryKey == "" {
				continue
			}
			parts = append(parts, p.Name+" as "+p.QueryKey)
		}
		if len(parts) == 0 {
			continue
		}
		entries = append(entries, entry{id: operation.ID, fields: parts})
	}
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "Query keys: %d\n", len(entries))
	for i, e := range entries {
		fmt.Fprintf(text, "%d. %s: %s\n", i+1, e.id, strings.Join(e.fields, ", "))
	}
}

// writeBundledMapping writes the block of the bundled ID mapping, one line each, with the catalog row that a
// claimed operation serves, and with the surfaces of an operation that no row names. A spec with no claimed row
// writes nothing, so the review of a user spec keeps its text.
func writeBundledMapping(text *strings.Builder, spec *Spec) {
	claimed := false
	for _, op := range spec.Operations {
		if op.CatalogID != "" {
			claimed = true
			break
		}
	}
	if !claimed {
		return
	}
	fmt.Fprintf(text, "Bundled mapping: %d\n", len(spec.Operations))
	for index, operation := range spec.Operations {
		if operation.CatalogID == "" {
			fmt.Fprintf(text, "%d. %s: no catalog row, cli %s, mcp %s\n", index+1, operation.ID, surfaceWord(operation.CLI),
				surfaceWord(operation.MCP))
			continue
		}
		fmt.Fprintf(text, "%d. %s: catalog %s\n", index+1, operation.ID, operation.CatalogID)
	}
}

// pagingParams returns the names of the paging parameters of a rule, in sorted order.
func pagingParams(pag *Pagination) []string {
	var out []string
	for _, name := range []string{pag.LimitParam, pag.OffsetParam, pag.CursorParam} {
		if name != "" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// slotsOf names the slots of a body in sorted order, or "none" when the body takes no slot.
func slotsOf(body map[string]any) string {
	names := map[string]bool{}
	bodySlotNames(body, names)
	if len(names) == 0 {
		return "none"
	}
	var list []string
	for name := range names {
		list = append(list, name)
	}
	sort.Strings(list)
	return strings.Join(list, ", ")
}

// endpointLine names the path prefix and the host suffixes. A spec with no host suffix binds to any host of the catalog.
func endpointLine(endpoint Endpoint) string {
	base := endpoint.BasePath
	if base == "" {
		base = "none"
	}
	if len(endpoint.HostSuffix) == 0 {
		return "base path " + base + ", hosts: any host of the catalog"
	}
	return "base path " + base + ", hosts ending in " + strings.Join(endpoint.HostSuffix, ", ")
}

// authPhrase names the authentication kind and the variables that hold the key and the account e-mail.
func authPhrase(auth Auth) string {
	switch auth.Type {
	case "basic":
		return fmt.Sprintf("basic, key variable %s, account variable %s", auth.CredentialEnv, auth.IdentityEnv)
	case "header":
		return fmt.Sprintf("header %s, key variable %s", auth.HeaderName, auth.CredentialEnv)
	}
	return "bearer, key variable " + auth.CredentialEnv
}

// limitsLine states each limit: the value the spec sets, or the cap that applies when the spec sets none.
func limitsLine(limits Limits) string {
	timeout := fmt.Sprintf("timeout %ds (cap)", capTimeoutSeconds)
	if limits.TimeoutSeconds > 0 {
		timeout = fmt.Sprintf("timeout %ds", limits.TimeoutSeconds)
	}
	reply := fmt.Sprintf("reply %d bytes (cap)", capReplyBytes)
	if limits.MaxReplyBytes > 0 {
		reply = fmt.Sprintf("reply %d bytes", limits.MaxReplyBytes)
	}
	pages := fmt.Sprintf("at most %d pages (cap)", capPages)
	if limits.MaxPages > 0 {
		pages = fmt.Sprintf("at most %d pages", limits.MaxPages)
	}
	return strings.Join([]string{timeout, reply, pages}, ", ")
}

// surfaceWord names a surface: off, on, or on under a custom name.
func surfaceWord(s Surface) string {
	switch {
	case !s.Enabled:
		return "off"
	case s.Name != "":
		return "as " + s.Name
	}
	return "on"
}

// yesNo returns yes or no.
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
