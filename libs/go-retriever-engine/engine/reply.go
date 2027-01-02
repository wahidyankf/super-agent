package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// decodeReply decodes one whole JSON value with the caps of the engine: a nesting depth of 64 and 1,048,576 tokens. A
// reply that holds more than one value, a value cut off, or a value past a cap is an unexpected response, and its text
// is never repeated. A reply with a tree decodes to the higher tree cap instead; see decodeReplyFor.
func decodeReply(raw []byte) (any, error) {
	return decodeReplyWith(raw, maxJSONDepth, maxJSONNodes)
}

// decodeReplyFor decodes one whole JSON value with the caps of the operation: a reply with a tree decodes to the
// fixed higher depth of treeJSONDepth, because each tree level takes two JSON levels, and any other reply decodes to
// the caps of the engine. No spec field sets the higher cap, and no other reply changes.
func decodeReplyFor(o spec.Operation, raw []byte) (any, error) {
	if o.Response.Tree != nil {
		return decodeReplyWith(raw, treeJSONDepth, maxJSONNodes)
	}
	return decodeReply(raw)
}

// decodeReplyWith decodes raw as exactly one JSON value, with numbers kept as text so a large integer is not rounded. It
// then measures the value against the caps. The measure counts the tokens that a JSON scanner would see: a container has
// two, the brackets, and each object key has one more.
func decodeReplyWith(raw []byte, depthCap, nodeCap int) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, contract.ErrUnexpectedResponse
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, contract.ErrUnexpectedResponse
	}
	nodes, deepest := shapeOf(value, 0)
	if nodes > nodeCap || deepest > depthCap {
		return nil, contract.ErrUnexpectedResponse
	}
	return value, nil
}

// shapeOf returns the number of tokens of a decoded value, and the deepest level of its containers. A scalar at the top
// is level 0, and each container adds one level to the values inside it.
func shapeOf(v any, depth int) (int, int) {
	switch typed := v.(type) {
	case []any:
		nodes, deepest := 2, depth+1
		for _, item := range typed {
			n, d := shapeOf(item, depth+1)
			nodes += n
			deepest = max(deepest, d)
		}
		return nodes, deepest
	case map[string]any:
		nodes, deepest := 2, depth+1
		for _, item := range typed {
			n, d := shapeOf(item, depth+1)
			nodes += 1 + n
			deepest = max(deepest, d)
		}
		return nodes, deepest
	default:
		return 1, depth
	}
}

// pointerValue returns the value at a JSON pointer, as RFC 6901 defines it. An empty pointer is the whole document. An
// array index is only digits, with no sign and no leading zero, and a pointer that does not start with a slash finds
// nothing.
func pointerValue(doc any, pointer string) (any, bool) {
	if pointer == "" {
		return doc, true
	}
	if !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	cur := doc
	for raw := range strings.SplitSeq(pointer[1:], "/") {
		seg := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, ok := arrayIndex(seg, len(node))
			if !ok {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

// arrayIndex parses an array index of a pointer, and reports whether it names an item of an array of length n.
func arrayIndex(seg string, length int) (int, bool) {
	if seg == "" || (len(seg) > 1 && seg[0] == '0') {
		return 0, false
	}
	for _, c := range seg {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	idx, err := strconv.Atoi(seg)
	if err != nil || idx >= length {
		return 0, false
	}
	return idx, true
}

// cleanText removes the control characters of a text, except the tab and the line feed, and charges its length to the
// output budget. The budget is shared by every field of one read, so a read cannot build more text than one reply may
// hold.
func cleanText(s string, budget *int) (string, error) {
	var builder strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) && r != '\t' && r != '\n' {
			continue
		}
		builder.WriteRune(r)
	}
	out := builder.String()
	if len(out) > *budget {
		return "", contract.ErrReplyTooLarge
	}
	*budget -= len(out)
	return out, nil
}

// scalarOf returns the Go value of one JSON scalar: nil, a bool, an int for a whole number, or a text. An object or a
// list is not a field value, so it is an unexpected response.
func scalarOf(v any, budget *int) (any, error) {
	switch typed := v.(type) {
	case nil:
		return nil, nil //nolint:nilnil // a JSON null is a null value, which is not an error
	case bool:
		return typed, nil
	case string:
		return cleanText(typed, budget)
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return int(n), nil
		}
		return cleanText(typed.String(), budget)
	default:
		return nil, contract.ErrUnexpectedResponse
	}
}

// derefPointers returns the value that one field maps: the value at its pointer, or at its fallback pointer when the
// pointer finds nothing, so one field maps the wrapped and the unwrapped shapes of a reply. A pointer that finds an
// explicit null wins, so the fallback serves only the shape that lacks the pointer, never a second guess inside one
// shape.
func derefPointers(obj map[string]any, f spec.Field) (any, bool) {
	if raw, found := pointerValue(obj, f.Pointer); found {
		return raw, true
	}
	if f.FallbackPointer != "" {
		return pointerValue(obj, f.FallbackPointer)
	}
	return nil, false
}

// mapRecord maps one JSON object to a record, with one field for each declared field, in name order. A built ID
// field builds its value from the issue key at its pointer instead, sharing one closed check, and the browse URL
// joins the endpoint origin, never a URL the reply carries. A required field
// with a missing, null, or empty value fails the read, and a format-checked field whose value is not of the named
// shape fails it too. Either failure names the field and never the value, and no partial record is returned. A field
// that holds an object maps one nested record instead, with the same rules for each declared sub-field; a pointer that
// reaches an object or a list is refused, so a whole object is never copied. The reply tree is dropped after mapping:
// no value of a record aliases it.
func mapRecord(fields map[string]spec.Field, obj map[string]any, budget *int, base string) (contract.Record, error) {
	names := sortedKeys(fields)
	out := make([]contract.Field, 0, len(names))
	for _, name := range names {
		value, err := mapField(name, fields[name], obj, budget, base)
		if err != nil {
			return contract.Record{}, err
		}
		out = append(out, contract.Field{Name: name, Value: value})
	}
	return contract.NewRecord(out...), nil
}

// mapField returns the value of one response field of an object: a built ID, a bool map, a nested record, or a
// converted scalar whose format is checked. A required field that is missing fails.
func mapField(name string, field spec.Field, obj map[string]any, budget *int, base string) (any, error) {
	switch {
	case isBuiltField(field):
		return builtValue(name, field, obj, base, budget)
	case field.BoolMap:
		return mapBoolMap(name, field, obj)
	case field.Object != nil:
		return mapObject(name, field.Object, obj, budget, base)
	}
	raw, found := derefPointers(obj, field)
	if field.Required && isMissingValue(raw, found) {
		return nil, fieldError(name)
	}
	value, err := fieldValue(field, raw, budget)
	if err != nil {
		return nil, err
	}
	if formatErr := checkFormat(name, field.Format, value); formatErr != nil {
		return nil, formatErr
	}
	return value, nil
}

// fieldValue maps one reply value to a field value: a strings field reads a
// list of strings, an editor-data converter reads the plain text of editor JSON,
// an ADF converter renders the document to Markdown, a Jira converter maps a
// timestamp, a date, or a title to text with any other value mapping to the empty
// text, any other field reads one scalar, and a hostname converter keeps the host
// of an address. A value the reply holds as another shape is an unexpected
// response, which names the field and never the value, except for the Jira
// converters, which keep the row with an empty field.
func fieldValue(field spec.Field, raw any, budget *int) (any, error) {
	if field.Format == formatStrings {
		return stringsValue(raw, budget)
	}
	if field.Convert == "text-from-editor-data" {
		return editorText(raw, budget)
	}
	if field.Convert == "markdown-from-adf" {
		return adfConvert(raw, budget)
	}
	if field.Convert == "jira-time" {
		return jiraTime(raw, budget)
	}
	if field.Convert == "jira-date" {
		return jiraDate(raw, budget)
	}
	if field.Convert == "jira-title" {
		return jiraTitle(raw, budget)
	}
	value, err := scalarOf(raw, budget)
	if err != nil {
		return nil, err
	}
	if field.Convert == "hostname" {
		return hostOf(value), nil
	}
	return value, nil
}

// stringsValue maps a reply list to the texts it holds, in order. A missing
// or null value maps to null, like any other missing optional field. A value
// that is not a list, or an element that is not a string, is an unexpected
// response, so a whole list is never copied. Each text is charged to the
// shared output budget, like any mapped text.
func stringsValue(raw any, budget *int) (any, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // a missing or null value maps to null, which is not an error
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, contract.ErrUnexpectedResponse
	}
	out := make([]any, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			return nil, contract.ErrUnexpectedResponse
		}
		c, err := cleanText(s, budget)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// hostOf returns the host name of an address, without the path, the query,
// the port, or the user name. An address that does not parse, or that names
// no host, maps to the empty text, so a broken address never reaches the
// answer. A missing value maps to the empty text too, as the Go connectors
// read a missing address.
func hostOf(v any) any {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname()
}

// mapObject maps one nested record field to a record, with one value for each declared sub-field, in name order. Each
// sub-field follows the scalar rules, and its failure names the dotted path, never the value. A pointer that reaches
// an object or a list is refused, so a whole object is never copied.
func mapObject(field string, sub map[string]spec.Field, obj map[string]any, budget *int, base string) (contract.Record, error) {
	names := sortedKeys(sub)
	out := make([]contract.Field, 0, len(names))
	for _, name := range names {
		subField := sub[name]
		path := field + "." + name
		if isBuiltField(subField) {
			v, err := builtValue(path, subField, obj, base, budget)
			if err != nil {
				return contract.Record{}, err
			}
			out = append(out, contract.Field{Name: name, Value: v})
			continue
		}
		raw, found := derefPointers(obj, subField)
		if subField.Required && isMissingValue(raw, found) {
			return contract.Record{}, fieldError(path)
		}
		value, err := fieldValue(subField, raw, budget)
		if err != nil {
			return contract.Record{}, fieldError(path)
		}
		if err := checkFormat(path, subField.Format, value); err != nil {
			return contract.Record{}, err
		}
		out = append(out, contract.Field{Name: name, Value: value})
	}
	return contract.NewRecord(out...), nil
}

// mapBoolMap maps one open-key map with closed bool values to a record, keeping every key the reply holds, verbatim,
// in sorted order, like the Go projection of the Outline notification writes. Each value must be a flag: a value that
// is not a bool fails the read as an unexpected response naming the dotted path, never dropped. A missing or null map
// answers an empty record, unless the field is required. A value that is not an object fails naming the field.
func mapBoolMap(field string, f spec.Field, obj map[string]any) (contract.Record, error) {
	raw, found := derefPointers(obj, f)
	if !found || raw == nil {
		if f.Required {
			return contract.Record{}, fieldError(field)
		}
		return contract.NewRecord(), nil
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return contract.Record{}, fieldError(field)
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]contract.Field, 0, len(names))
	for _, name := range names {
		on, ok := fields[name].(bool)
		if !ok {
			return contract.Record{}, fieldError(field + "." + name)
		}
		out = append(out, contract.Field{Name: name, Value: on})
	}
	return contract.NewRecord(out...), nil
}

// isMissingValue reports whether a reply holds no value for a required field: the pointer names nothing, or the value
// is null or empty text.
func isMissingValue(raw any, found bool) bool {
	return !found || raw == nil || raw == ""
}

// checkFormat checks a mapped value against the closed format name of its field: id, uuid, share-id, or strings, with
// the checks of the operation catalog. A null value has no shape to check, so only a present value is checked. The
// failure names the field and never the value.
func checkFormat(name, format string, value any) error {
	if format == "" || value == nil {
		return nil
	}
	if format == formatStrings {
		return checkStrings(name, value)
	}
	text, ok := value.(string)
	if !ok {
		return fieldError(name)
	}
	var err error
	switch format {
	case "id":
		err = contract.ValidateID(text)
	case "uuid":
		err = contract.ValidateUUID(text)
	case "share-id":
		err = contract.ValidateShareID(text)
	default:
		return fieldError(name)
	}
	if err != nil {
		return fieldError(name)
	}
	return nil
}

// checkStrings checks a mapped value against the strings format: every element
// of the list is a string. A value the mapper built always passes, so this
// guards the shape, never the content.
func checkStrings(name string, v any) error {
	arr, ok := v.([]any)
	if !ok {
		return fieldError(name)
	}
	for _, item := range arr {
		if _, ok := item.(string); !ok {
			return fieldError(name)
		}
	}
	return nil
}

// fieldError returns the unexpected-response failure of one reply field. It names the field and never the value, so a
// value the reply carries never reaches a message. It matches ErrUnexpectedResponse, so its code stays
// unexpected_response on every surface.
func fieldError(name string) error {
	return fmt.Errorf("field %s: %w", name, contract.ErrUnexpectedResponse)
}

// listItems maps the list of a reply to records. The items pointer must name a list, and each item must be an object.
func listItems(operation spec.Operation, root any, budget *int, base string) ([]contract.Record, error) {
	list, found := pointerValue(root, operation.Response.Items)
	arr, isList := list.([]any)
	if !found || !isList {
		return nil, contract.ErrUnexpectedResponse
	}
	out := make([]contract.Record, 0, len(arr))
	for _, item := range arr {
		obj, isObject := item.(map[string]any)
		if !isObject {
			return nil, contract.ErrUnexpectedResponse
		}
		rec, err := mapRecord(operation.Response.Fields, obj, budget, base)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// firstRecord maps the first item of the list at the first pointer to one record, with the field pointers read
// relative to the item. An empty list ends with contract.ErrNotFound, and no partial record is returned. A value that
// is not a list, or an item that is not an object, is an unexpected response.
func firstRecord(operation spec.Operation, root any, budget *int, base string) (contract.Record, error) {
	list, found := pointerValue(root, operation.Response.First)
	arr, isList := list.([]any)
	if !found || !isList {
		return contract.Record{}, contract.ErrUnexpectedResponse
	}
	if len(arr) == 0 {
		return contract.Record{}, contract.ErrNotFound
	}
	obj, isObject := arr[0].(map[string]any)
	if !isObject {
		return contract.Record{}, contract.ErrUnexpectedResponse
	}
	return mapRecord(operation.Response.Fields, obj, budget, base)
}

// mergeRecords maps the lists of a merge read to one list, in the declared list order and then in the reply order.
// Each item is mapped with the fields of its own list, and the label field is set to the constant label of the list,
// beating a reply field of the same name. The output budget is shared by every list, so a merge cannot build more
// output than one list may hold.
func mergeRecords(o spec.Operation, root any, budget *int, base string) ([]contract.Record, error) {
	merge := o.Response.Merge
	out := make([]contract.Record, 0)
	for _, mergeList := range merge.Lists {
		list, found := pointerValue(root, mergeList.Items)
		arr, isList := list.([]any)
		if !found || !isList {
			return nil, contract.ErrUnexpectedResponse
		}
		for _, item := range arr {
			obj, isObject := item.(map[string]any)
			if !isObject {
				return nil, contract.ErrUnexpectedResponse
			}
			rec, err := mapRecord(mergeList.Fields, obj, budget, base)
			if err != nil {
				return nil, err
			}
			rec, err = withMergeLabel(rec, merge.LabelField, mergeList.Label, budget)
			if err != nil {
				return nil, err
			}
			out = append(out, rec)
		}
	}
	return out, nil
}

// withComputedField sets a computed field on a mapped record, beating a mapped reply field of the same name. Text
// is charged to the shared output budget, like any mapped text, so a computed copy cannot build more output than one
// reply may hold.
func withComputedField(rec contract.Record, name string, value any, budget *int) (contract.Record, error) {
	if s, isText := value.(string); isText {
		if len(s) > *budget {
			return contract.Record{}, contract.ErrReplyTooLarge
		}
		*budget -= len(s)
	}
	fields := rec.Fields()
	for i, f := range fields {
		if f.Name == name {
			fields[i].Value = value
			return contract.NewRecord(fields...), nil
		}
	}
	fields = append(fields, contract.Field{Name: name, Value: value})
	sort.Slice(fields, func(i, j int) bool { return fields[i].Name < fields[j].Name })
	return contract.NewRecord(fields...), nil
}

// withMergeLabel sets the label field of a merged record to the constant label of its list, beating a mapped reply
// field of the same name. The label is charged to the shared output budget, like any mapped text.
func withMergeLabel(rec contract.Record, name, label string, budget *int) (contract.Record, error) {
	return withComputedField(rec, name, label, budget)
}

// treeRecords flattens the tree at the items pointer depth first, computing the parent and the depth of each node,
// and only these two fields. Each node maps with the fields of the response, and the computed fields beat a mapped
// reply field of the same name. The parent of a node is the id of its parent node: null for a top node, or the value
// of the root parent parameter when the read names one. The depth counts from 0. A node deeper than the depth cap,
// and the nodes below it, is left out, as the Go connector does today. A missing or null children value ends the
// branch, but a children value that is not a list, or a child that is not an object, is an unexpected response. The
// walk is a flat loop with no recursion, and the output shares the budget of any list, so a deep or wide tree cannot
// build without bound.
func treeRecords(operation spec.Operation, args contract.Args, root any, budget *int, base string) ([]contract.Record, error) {
	list, found := pointerValue(root, operation.Response.Items)
	arr, isList := list.([]any)
	if !found || !isList {
		return nil, contract.ErrUnexpectedResponse
	}
	tree := operation.Response.Tree
	var rootParent any
	if tree.RootParentParam != "" {
		rootParent = args.Values()[tree.RootParentParam]
	}
	maxDepth := tree.EffectiveMaxDepth()
	stack, err := pushTreeNodes(make([]treeFrame, 0, len(arr)), arr, nil, 0)
	if err != nil {
		return nil, err
	}
	var out []contract.Record
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.depth > maxDepth {
			continue
		}
		rec, children, err := treeRecord(operation, top, rootParent, budget, base)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
		recordID, _ := rec.Get("id")
		if stack, err = pushTreeNodes(stack, children, recordID, top.depth+1); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// treeFrame is one node of a tree waiting on the walk stack, with the ID of its parent and its depth.
type treeFrame struct {
	node   map[string]any
	parent any
	depth  int
}

// pushTreeNodes pushes the nodes onto the walk stack in reverse, so the first node is walked first. A node that is not
// an object is an unexpected response.
func pushTreeNodes(stack []treeFrame, nodes []any, parent any, depth int) ([]treeFrame, error) {
	for _, node := range slices.Backward(nodes) {
		obj, isObject := node.(map[string]any)
		if !isObject {
			return nil, contract.ErrUnexpectedResponse
		}
		stack = append(stack, treeFrame{node: obj, parent: parent, depth: depth})
	}
	return stack, nil
}

// treeRecord maps one node of a tree with its parent and depth fields, and returns its children. A node at depth 0
// takes the root parent that the caller gave.
func treeRecord(operation spec.Operation, top treeFrame, rootParent any, budget *int, base string) (contract.Record, []any, error) {
	tree := operation.Response.Tree
	rec, err := mapRecord(operation.Response.Fields, top.node, budget, base)
	if err != nil {
		return contract.Record{}, nil, err
	}
	parent := top.parent
	if top.depth == 0 {
		parent = rootParent
	}
	if rec, err = withComputedField(rec, tree.ParentField, parent, budget); err != nil {
		return contract.Record{}, nil, err
	}
	if rec, err = withComputedField(rec, tree.DepthField, top.depth, budget); err != nil {
		return contract.Record{}, nil, err
	}
	children, found, err := treeChildren(top.node, tree.Children)
	if err != nil {
		return contract.Record{}, nil, err
	}
	if !found {
		return rec, nil, nil
	}
	return rec, children, nil
}

// treeChildren returns the child nodes at the children pointer of one tree node. A missing or null value ends the
// branch with no children. A value that is not a list is an unexpected response.
func treeChildren(node map[string]any, pointer string) ([]any, bool, error) {
	raw, found := pointerValue(node, pointer)
	if !found || raw == nil {
		return nil, false, nil
	}
	children, isList := raw.([]any)
	if !isList {
		return nil, false, contract.ErrUnexpectedResponse
	}
	return children, true, nil
}

// pageItems maps one page of a paged read: a tree page flattens depth first, a merged page merges its lists, and any
// other page maps its list. A merged read concatenates the merged items of its pages in page order.
func pageItems(operation spec.Operation, args contract.Args, root any, budget *int, base string) ([]contract.Record, error) {
	if operation.Response.Tree != nil {
		return treeRecords(operation, args, root, budget, base)
	}
	if operation.Response.Merge != nil {
		return mergeRecords(operation, root, budget, base)
	}
	return listItems(operation, root, budget, base)
}

// plainValue returns the Go value of a spec default or example value: a whole number as an int, and any other number as
// its text. Other values pass through.
func plainValue(value any) any {
	if n, ok := value.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
		return n.String()
	}
	return value
}
