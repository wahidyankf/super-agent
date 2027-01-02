package spec

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// The slot patterns of a spec. A path slot sits inside a path, a header slot is the whole value of a header, and a body
// slot is the whole string of a body value.
var (
	pathSlotPattern   = regexp.MustCompile(`\{([a-z][a-zA-Z0-9_]{0,63})\}`)
	headerSlotPattern = regexp.MustCompile(`^\{([a-z][a-zA-Z0-9_]{0,63})\}$`)
	bodySlotPattern   = regexp.MustCompile(`^\{\{([a-z][a-zA-Z0-9_]{0,63})\}\}$`)
)

// semanticFindings checks the rules that a JSON Schema cannot state, because each one compares two fields of one
// document: the kind against the built-in sources, the operation ids against the kind, the slots against the parameters,
// the pagination and resolve names against the operations, and the examples against the fields. It runs only on a
// document that passed the schema.
func semanticFindings(s *Spec) []Finding {
	var fs []Finding
	if _, err := contract.BuiltinKinds().Kind(s.Kind); err == nil {
		fs = append(fs, finding("/kind", "is the kind of a built-in source"))
	}
	return append(fs, sharedSemanticFindings(s)...)
}

// sharedSemanticFindings checks every rule that both entries share: everything semanticFindings checks except the
// built-in kind, which only the user-folder entry refuses.
func sharedSemanticFindings(spec *Spec) []Finding {
	var findings []Finding
	findings = append(findings, CheckAccessMatrix(spec)...)
	findings = append(findings, CheckObjectFields(spec)...)
	findings = append(findings, CheckResponseShape(spec)...)
	findings = append(findings, CheckMerge(spec)...)
	findings = append(findings, CheckTree(spec)...)
	findings = append(findings, CheckFallback(spec)...)
	findings = append(findings, CheckPageEnd(spec)...)
	findings = append(findings, CheckEcho(spec)...)
	findings = append(findings, CheckBuiltFields(spec)...)
	findings = append(findings, CheckDocument(spec)...)
	findings = append(findings, CheckQueryKeys(spec)...)
	index := make(map[string]int, len(spec.Operations))
	for position, operation := range spec.Operations {
		at := "/operations/" + strconv.Itoa(position) + "/id"
		if !strings.HasPrefix(operation.ID, spec.Kind+".") {
			findings = append(findings, finding(at, "does not start with the kind of the spec"))
		}
		if _, repeated := index[operation.ID]; repeated {
			findings = append(findings, finding(at, "repeats an operation id"))
			continue
		}
		index[operation.ID] = position
	}
	for i := range spec.Operations {
		findings = append(findings, checkOperation(spec, i, index)...)
	}
	return findings
}

// checkOperation checks one operation against its own parameters and the other operations of the spec.
func checkOperation(spec *Spec, i int, index map[string]int) []Finding {
	operation := spec.Operations[i]
	base := "/operations/" + strconv.Itoa(i)
	params, findings := uniqueParams(operation, base)
	findings = append(findings, checkPath(operation, base, params)...)
	findings = append(findings, checkBody(operation.Body, base+"/body", params)...)
	findings = append(findings, checkHeaders(operation, base, params)...)
	findings = append(findings, checkPagination(operation, base, params)...)
	for j, p := range operation.Params {
		if p.Resolve != nil {
			findings = append(findings, checkResolve(spec, index, paramAt(base, j)+"/resolve", p.Resolve)...)
		}
	}
	if md := operation.Response.Markdown; md != "" {
		if _, ok := operation.Response.Fields[md]; !ok {
			findings = append(findings, finding(base+"/response/markdown", "names no field of the operation"))
		}
	}
	return append(findings, checkExamples(operation, base, params)...)
}

// uniqueParams returns the parameters of an operation by name, with a finding for each name that repeats. The first
// parameter of a repeated name is the one kept.
func uniqueParams(operation Operation, base string) (map[string]Param, []Finding) {
	var findings []Finding
	params := make(map[string]Param, len(operation.Params))
	for j, p := range operation.Params {
		if _, repeated := params[p.Name]; repeated {
			findings = append(findings, finding(paramAt(base, j)+"/name", "repeats a parameter name"))
			continue
		}
		params[p.Name] = p
	}
	return params, findings
}

// checkHeaders checks that no header of an operation is one the engine sets itself, and that a header slot names a
// parameter of the operation.
func checkHeaders(operation Operation, base string, params map[string]Param) []Finding {
	var findings []Finding
	for name, value := range operation.Headers {
		if reservedHeader(name) {
			findings = append(findings, finding(base+"/headers/"+safeName(name), reservedRule))
		}
		if m := headerSlotPattern.FindStringSubmatch(value); m != nil {
			if _, ok := params[m[1]]; !ok {
				findings = append(findings, finding(base+"/headers/"+safeName(name), "names no parameter of the operation"))
			}
		}
	}
	return findings
}

// paramAt returns the path of parameter j of the operation at base.
func paramAt(base string, j int) string {
	return base + "/params/" + strconv.Itoa(j)
}

// checkPath checks that each {name} slot of the path has a path parameter of that name, and that each path parameter
// is used by the path.
func checkPath(operation Operation, base string, params map[string]Param) []Finding {
	var findings []Finding
	used := make(map[string]bool)
	for _, m := range pathSlotPattern.FindAllStringSubmatch(operation.Path, -1) {
		used[m[1]] = true
		if p, ok := params[m[1]]; !ok || p.In != inPath {
			findings = append(findings, finding(base+"/path", "has a slot with no path parameter of that name"))
		}
	}
	for j, p := range operation.Params {
		if p.In == inPath && !used[p.Name] {
			findings = append(findings, finding(paramAt(base, j)+"/name", "is a path parameter that the path does not use"))
		}
	}
	return findings
}

// checkBody checks each {{name}} slot of a body value against the body parameters, at every depth of the body.
func checkBody(value any, pointer string, params map[string]Param) []Finding {
	switch typed := value.(type) {
	case string:
		m := bodySlotPattern.FindStringSubmatch(typed)
		if m == nil {
			return nil
		}
		if p, ok := params[m[1]]; ok && p.In == inBody {
			return nil
		}
		return []Finding{finding(pointer, "names no body parameter of the operation")}
	case map[string]any:
		var fs []Finding
		for key, child := range typed {
			fs = append(fs, checkBody(child, pointer+"/"+safeName(key), params)...)
		}
		return fs
	case []any:
		var fs []Finding
		for j, child := range typed {
			fs = append(fs, checkBody(child, pointer+"/"+strconv.Itoa(j), params)...)
		}
		return fs
	}
	return nil
}

// checkPagination checks that each named paging parameter of a paged read is a parameter of the operation in the
// location the rule names: query, or body with in: body. A rule cannot mix locations. A page-all rule names no
// paging parameter at all, because the operation declares none, and its fixed page size is between 1 and 100.
func checkPagination(operation Operation, base string, params map[string]Param) []Finding {
	if operation.Pagination == nil {
		return nil
	}
	loc := operation.Pagination.In
	if loc == "" {
		loc = inQuery
	}
	if loc != inQuery && loc != inBody {
		return []Finding{finding(base+"/pagination/in", "is neither query nor body")}
	}
	if operation.Pagination.Style == "page-all" {
		return checkPageAll(operation.Pagination, base)
	}
	var out []Finding
	names := map[string]string{
		"limit_param":  operation.Pagination.LimitParam,
		"offset_param": operation.Pagination.OffsetParam,
		"cursor_param": operation.Pagination.CursorParam,
	}
	for field, name := range names {
		if name == "" {
			continue
		}
		if p, ok := params[name]; !ok || p.In != loc {
			out = append(out, finding(base+"/pagination/"+field, "names no "+loc+" parameter of the operation"))
		}
	}
	return out
}

// checkPageAll checks a page-all rule: it names no paging parameter, because the operation declares none, and its
// fixed page size is between 1 and 100.
func checkPageAll(pagination *Pagination, base string) []Finding {
	var findings []Finding
	named := []struct{ field, value string }{
		{"cursor_param", pagination.CursorParam},
		{"limit_param", pagination.LimitParam},
		{"next_pointer", pagination.NextPointer},
		{"offset_param", pagination.OffsetParam},
	}
	for _, p := range named {
		if p.value != "" {
			findings = append(findings, finding(base+"/pagination/"+p.field, "names a paging parameter of a page-all rule"))
		}
	}
	if pagination.PageSize < 1 || pagination.PageSize > 100 {
		findings = append(findings, finding(base+"/pagination/page_size", "is not a page size from 1 to 100"))
	}
	return findings
}

// checkResolve checks that a resolve names a read operation of the spec and a field that the read returns.
func checkResolve(s *Spec, index map[string]int, pointer string, r *Resolve) []Finding {
	k, ok := index[r.Operation]
	if !ok || s.Operations[k].Access != accessRead {
		return []Finding{finding(pointer+"/operation", "names no read operation of the spec")}
	}
	if _, ok := s.Operations[k].Response.Fields[r.Field]; !ok {
		return []Finding{finding(pointer+"/field", "names no field of the read operation")}
	}
	return nil
}

// checkExamples checks that each example request names a parameter of the operation, and that each expectation names a
// field of its response. For a merge response the expectation may name the label field or a field of any list. For
// a tree response the expectation may name the computed parent and depth fields too.
func checkExamples(operation Operation, base string, params map[string]Param) []Finding {
	var findings []Finding
	mergeFields, treeFields := exampleOutputs(operation)
	for j, example := range operation.Examples {
		pointer := base + "/examples/" + strconv.Itoa(j)
		for key := range example.Request {
			if _, ok := params[key]; !ok {
				findings = append(findings, finding(pointer+"/request/"+safeName(key), "names no parameter of the operation"))
			}
		}
		for key := range example.Expect {
			if !expectNames(operation, key, mergeFields, treeFields) {
				findings = append(findings, finding(pointer+"/expect/"+safeName(key), "names no field of the operation"))
			}
		}
		for key := range example.Response.Headers {
			if reservedHeader(key) {
				findings = append(findings, finding(pointer+"/response/headers/"+safeName(key), reservedRule))
			}
		}
	}
	return findings
}

// exampleOutputs returns the output fields of a merge response and of a tree response. Each is nil when the
// response has no such shape.
func exampleOutputs(operation Operation) (map[string]bool, map[string]bool) {
	var mergeFields, treeFields map[string]bool
	if operation.Response.Merge != nil {
		mergeFields = mergeOutputFields(operation)
	}
	if operation.Response.Tree != nil {
		treeFields = treeOutputFields(operation)
	}
	return mergeFields, treeFields
}

// expectNames reports whether an example expectation may name the key: the truncated flag and the document text when
// the response declares them, else an output field of a merge or a tree response, else a field of the response.
func expectNames(operation Operation, key string, mergeFields, treeFields map[string]bool) bool {
	if key == truncatedField && operation.Response.Truncated != nil {
		return true
	}
	if key == DocumentMarkdownField && operation.Response.Document != nil {
		return true
	}
	if mergeFields != nil {
		return mergeFields[key]
	}
	if treeFields != nil {
		return treeFields[key]
	}
	_, ok := operation.Response.Fields[key]
	return ok
}

// maxObjectFields is the most sub-fields one nested record field holds.
const maxObjectFields = 32

// The limits of a merge block: two to eight lists, and a label of at most 32 characters.
const (
	minMergeLists = 2
	maxMergeLists = 8
	maxMergeLabel = 32
)

// The fixed rules of a nested record field. Each names the broken rule, never a value.
const (
	ruleObjectScalar = "is an object field with a scalar keyword"
	ruleObjectCount  = "does not hold 1 to 32 sub-fields"
	ruleObjectDepth  = "nests an object inside an object"
	// ruleFallbackPointer is the rule of a scalar field whose fallback pointer has no pointer to fall back from.
	ruleFallbackPointer = "names a fallback pointer with no pointer to fall back from"
	// The fixed rules of an open-key map with closed bool values. Each names the broken rule, never a value.
	ruleBoolMapScalar  = "is a bool map with a scalar keyword"
	ruleBoolMapDepth   = "nests a bool map inside an object"
	ruleBoolMapPointer = "is a bool map with no pointer"
)

// CheckObjectFields returns the findings of the nested record fields of a spec model: an object field takes no scalar
// keyword of its own, it holds 1 to 32 sub-fields, and a sub-field holds no object of its own, so a record nests one
// level only. The schema states the same rules for documents. The validation and the engine constructor both call it,
// so a model built by hand meets the same refusals as a document. Each finding names the field path and a fixed rule.
// The fields of each list of a merge meet the same rules at their own path.
func CheckObjectFields(s *Spec) []Finding {
	return checkEachField(s, checkObjectField)
}

// checkEachField runs check on every response field of every operation, in field-name order, and then on the fields
// of each list of a merge, each at its own path. It returns the findings in that order.
func checkEachField(s *Spec, check func(pointer string, field Field) []Finding) []Finding {
	var findings []Finding
	for i, operation := range s.Operations {
		base := "/operations/" + strconv.Itoa(i) + "/response"
		findings = append(findings, checkFieldSet(base+"/fields", operation.Response.Fields, check)...)
		if operation.Response.Merge == nil {
			continue
		}
		for li, mergeList := range operation.Response.Merge.Lists {
			lbase := base + "/merge/lists/" + strconv.Itoa(li) + "/fields"
			findings = append(findings, checkFieldSet(lbase, mergeList.Fields, check)...)
		}
	}
	return findings
}

// checkFieldSet runs check on each field of a set, in field-name order, at the path of the set and the field name.
func checkFieldSet(base string, fields map[string]Field, check func(pointer string, field Field) []Finding) []Finding {
	findings := make([]Finding, 0, len(fields))
	for _, name := range sortedNames(fields) {
		findings = append(findings, check(base+"/"+safeName(name), fields[name])...)
	}
	return findings
}

// sortedNames returns the names of a field set in sorted order.
func sortedNames(fields map[string]Field) []string {
	return slices.Sorted(maps.Keys(fields))
}

// fieldSets returns the field sets of an operation: its response fields, then the fields of each list of a merge, in
// list order.
func fieldSets(operation Operation) []map[string]Field {
	sets := []map[string]Field{operation.Response.Fields}
	if operation.Response.Merge != nil {
		for _, mergeList := range operation.Response.Merge.Lists {
			sets = append(sets, mergeList.Fields)
		}
	}
	return sets
}

// checkObjectField checks one response field. A scalar field passes with no finding, unless its fallback pointer
// has no pointer to fall back from. A bool-map field passes under its own rule.
func checkObjectField(pointer string, field Field) []Finding {
	if field.BoolMap {
		return checkBoolMapField(pointer, field)
	}
	if field.Object == nil {
		if field.FallbackPointer != "" && field.Pointer == "" {
			return []Finding{finding(pointer+"/fallback_pointer", ruleFallbackPointer)}
		}
		return nil
	}
	if hasScalarKeyword(field) {
		return []Finding{finding(pointer, ruleObjectScalar)}
	}
	if len(field.Object) < 1 || len(field.Object) > maxObjectFields {
		return []Finding{finding(pointer+"/object", ruleObjectCount)}
	}
	return checkSubFields(pointer, field.Object)
}

// checkSubFields checks the sub-fields of an object field, in name order: none holds an object or a bool map of its
// own, so a record nests one level only.
func checkSubFields(pointer string, object map[string]Field) []Finding {
	var findings []Finding
	for _, name := range sortedNames(object) {
		sub := pointer + "/object/" + safeName(name)
		if object[name].Object != nil {
			findings = append(findings, finding(sub+"/object", ruleObjectDepth))
		}
		if object[name].BoolMap {
			findings = append(findings, finding(sub+"/bool_map", ruleBoolMapDepth))
		}
	}
	return findings
}

// hasScalarKeyword reports whether a field sets a keyword that only a scalar field takes: a pointer, a fallback
// pointer, the required flag, a format, or a converter.
func hasScalarKeyword(field Field) bool {
	return field.Pointer != "" || field.FallbackPointer != "" || field.Required || field.Format != "" ||
		field.Convert != ""
}

// checkBoolMapField checks one open-key map with closed bool values: it reads the reply object at its pointer, so
// the pointer is required, and it takes no format, converter, or object of its own.
func checkBoolMapField(at string, f Field) []Finding {
	if f.Pointer == "" {
		return []Finding{finding(at, ruleBoolMapPointer)}
	}
	if f.Format != "" || f.Convert != "" || f.Object != nil {
		return []Finding{finding(at, ruleBoolMapScalar)}
	}
	return nil
}

// ruleResponseShape is the rule of a response that names more than one reply shape. A response holds at most one of
// items, first, and merge, so naming two is refused.
const ruleResponseShape = "names more than one of items, first, and merge"

// The fixed rules of a merge block. Each names the broken rule, never a value.
const (
	ruleMergeCount      = "does not hold 2 to 8 lists"
	ruleMergeLabel      = "is not a label of lowercase letters and hyphens of at most 32 characters"
	ruleMergeLabelField = "is not a field name"
)

// The patterns of a merge block: a label of lowercase letters and hyphens, and a label field of the field-name form.
var (
	mergeLabelPattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	mergeFieldPattern = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]{0,63}$`)
)

// CheckMerge returns the findings of the merge blocks of a spec model: two to eight lists, a label of lowercase
// letters and hyphens of at most 32 characters on each list, and a label field of the field-name form. The schema
// states the same rules for documents. The validation and the engine constructor both call it, so a model built by
// hand meets the same refusals as a document. Each finding names the field path and a fixed rule.
func CheckMerge(s *Spec) []Finding {
	var findings []Finding
	for i, op := range s.Operations {
		merge := op.Response.Merge
		if merge == nil {
			continue
		}
		base := "/operations/" + strconv.Itoa(i) + "/response/merge"
		if len(merge.Lists) < minMergeLists || len(merge.Lists) > maxMergeLists {
			findings = append(findings, finding(base+"/lists", ruleMergeCount))
		}
		if !mergeFieldPattern.MatchString(merge.LabelField) {
			findings = append(findings, finding(base+"/label_field", ruleMergeLabelField))
		}
		for li, l := range merge.Lists {
			if len(l.Label) > maxMergeLabel || !mergeLabelPattern.MatchString(l.Label) {
				findings = append(findings, finding(base+"/lists/"+strconv.Itoa(li)+"/label", ruleMergeLabel))
			}
		}
	}
	return findings
}

// mergeOutputFields returns the output fields of a merge operation: the label field and every field of every list.
func mergeOutputFields(operation Operation) map[string]bool {
	out := map[string]bool{}
	if operation.Response.Merge == nil {
		return out
	}
	out[operation.Response.Merge.LabelField] = true
	for _, l := range operation.Response.Merge.Lists {
		for name := range l.Fields {
			out[name] = true
		}
	}
	return out
}

// CheckResponseShape returns the findings of the responses of a spec model that name more than one reply shape. The
// schema states the same rule for documents. The validation and the engine constructor both call it, so a model built
// by hand meets the same refusal as a document. Each finding names the response path and a fixed rule.
func CheckResponseShape(s *Spec) []Finding {
	var findings []Finding
	for index, operation := range s.Operations {
		shapes := 0
		if operation.Response.Items != "" {
			shapes++
		}
		if operation.Response.First != "" {
			shapes++
		}
		if operation.Response.Merge != nil {
			shapes++
		}
		if shapes > 1 {
			findings = append(findings, finding("/operations/"+strconv.Itoa(index)+"/response", ruleResponseShape))
		}
	}
	return findings
}

// The fixed rules of a tree block. Each names the broken rule, never a value.
const (
	ruleTreeNeedsItems = "needs items"
	ruleTreeMaxDepth   = "is above the depth cap of 64"
	ruleTreeNeedsID    = "needs a required id field"
)

// CheckTree returns the findings of the tree blocks of a spec model: a tree rides on items, the depth cap is at
// most 64, and the response holds a required id field, because the parent of a node is the id of its parent node.
// The schema states the shape rules for documents. The validation and the engine constructor both call it, so a
// model built by hand meets the same refusals as a document. Each finding names the field path and a fixed rule.
func CheckTree(s *Spec) []Finding {
	var findings []Finding
	for i, operation := range s.Operations {
		tree := operation.Response.Tree
		if tree == nil {
			continue
		}
		base := "/operations/" + strconv.Itoa(i) + "/response/tree"
		if operation.Response.Items == "" {
			findings = append(findings, finding(base, ruleTreeNeedsItems))
		}
		if tree.MaxDepth > treeDepthCap {
			findings = append(findings, finding(base+"/max_depth", ruleTreeMaxDepth))
		}
		if id, ok := operation.Response.Fields["id"]; !ok || !id.Required {
			findings = append(findings, finding(base, ruleTreeNeedsID))
		}
	}
	return findings
}

// treeOutputFields returns the output fields of a tree operation: every mapped field with the computed parent and
// depth fields, which no pointer reads.
func treeOutputFields(operation Operation) map[string]bool {
	out := map[string]bool{}
	for name := range operation.Response.Fields {
		out[name] = true
	}
	if operation.Response.Tree != nil {
		out[operation.Response.Tree.ParentField] = true
		out[operation.Response.Tree.DepthField] = true
	}
	return out
}

// The fixed rules of a fallback block. Each names the broken rule, never a value.
const (
	ruleFallbackRead       = "needs a read operation"
	ruleFallbackShape      = "needs a read of one object without pages"
	ruleFallbackTarget     = "names no read operation of the spec"
	ruleFallbackChain      = "names an operation with a fallback of its own"
	ruleFallbackParams     = "names an operation with a parameter the first operation does not declare"
	ruleFallbackWhen       = "needs exactly one closed trigger"
	ruleFallbackField      = "names no field of the operation"
	ruleFallbackObject     = "names an object field"
	ruleFallbackStatus     = "is not an HTTP status"
	ruleFallbackFill       = "names no field of the operation"
	ruleFallbackFillTarget = "names no field of the fallback operation"
	ruleFallbackFillEmpty  = "names no output field"
)

// CheckFallback returns the findings of the fallback blocks of a spec model: the source and the target are reads of
// one object without pages, the target has no fallback of its own so a chain of two fallbacks is refused, the
// target declares only parameters the first operation also declares, when is exactly one closed trigger, and every
// fill field is a field of both operations. The schema states the document shape for documents. The validation and
// the engine constructor both call it, so a model built by hand meets the same refusals as a document. Each finding
// names the field path and a fixed rule. The triggers empty and status are owner proposals that the owner can still
// veto at review.
func CheckFallback(spec *Spec) []Finding {
	index := make(map[string]int, len(spec.Operations))
	for i, op := range spec.Operations {
		if _, repeated := index[op.ID]; !repeated {
			index[op.ID] = i
		}
	}
	var findings []Finding
	for i, op := range spec.Operations {
		if op.Fallback == nil {
			continue
		}
		findings = append(findings, checkFallbackOp(spec, index, i, op)...)
	}
	return findings
}

// checkFallbackOp checks the fallback block of one operation against its own fields and the target operation.
func checkFallbackOp(spec *Spec, index map[string]int, i int, operation Operation) []Finding {
	var findings []Finding
	fallback := operation.Fallback
	base := "/operations/" + strconv.Itoa(i)
	if operation.Access != accessRead {
		findings = append(findings, finding(base+"/fallback", ruleFallbackRead))
	}
	if !isObjectRead(operation) {
		findings = append(findings, finding(base+"/fallback", ruleFallbackShape))
	}
	k, ok := index[fallback.Operation]
	if !ok || spec.Operations[k].Access != accessRead {
		return append(findings, finding(base+"/fallback/operation", ruleFallbackTarget))
	}
	target := spec.Operations[k]
	findings = append(findings, checkFallbackTarget(operation, target, base)...)
	findings = append(findings, checkFallbackWhen(operation, base, fallback)...)
	return append(findings, checkFallbackFill(operation, target, base, fallback.Fill)...)
}

// checkFallbackTarget checks the target read of a fallback: it has no fallback of its own, it reads one object, and
// it takes no parameter that the operation lacks.
func checkFallbackTarget(operation, target Operation, base string) []Finding {
	var findings []Finding
	if target.Fallback != nil {
		findings = append(findings, finding(base+"/fallback/operation", ruleFallbackChain))
	}
	if !isObjectRead(target) {
		findings = append(findings, finding(base+"/fallback/operation", ruleFallbackShape))
	}
	names := make(map[string]bool, len(operation.Params))
	for _, p := range operation.Params {
		names[p.Name] = true
	}
	for _, p := range target.Params {
		if !names[p.Name] {
			findings = append(findings, finding(base+"/fallback/operation", ruleFallbackParams))
			break
		}
	}
	return findings
}

// checkFallbackFill checks the fill list of a fallback: it is not empty, and each name is a field of both the
// operation and the target read.
func checkFallbackFill(operation, target Operation, base string, fill []string) []Finding {
	var findings []Finding
	if len(fill) == 0 {
		findings = append(findings, finding(base+"/fallback/fill", ruleFallbackFillEmpty))
	}
	for _, name := range fill {
		if _, ok := operation.Response.Fields[name]; !ok {
			findings = append(findings, finding(base+"/fallback/fill", ruleFallbackFill))
		} else if _, ok := target.Response.Fields[name]; !ok {
			findings = append(findings, finding(base+"/fallback/fill", ruleFallbackFillTarget))
		}
	}
	return findings
}

// checkFallbackWhen checks the trigger of a fallback: exactly one of the closed triggers empty and status is set,
// the empty field is a scalar field of the read, and every status is an HTTP status.
func checkFallbackWhen(op Operation, base string, fallback *Fallback) []Finding {
	if (fallback.When.Empty == "") == (len(fallback.When.Status) == 0) {
		return []Finding{finding(base+"/fallback/when", ruleFallbackWhen)}
	}
	if fallback.When.Empty != "" {
		f, ok := op.Response.Fields[fallback.When.Empty]
		if !ok {
			return []Finding{finding(base+"/fallback/when/empty", ruleFallbackField)}
		}
		if f.Object != nil {
			return []Finding{finding(base+"/fallback/when/empty", ruleFallbackObject)}
		}
		return nil
	}
	var findings []Finding
	for j, status := range fallback.When.Status {
		if status < 100 || status > 599 {
			findings = append(findings, finding(base+"/fallback/when/status/"+strconv.Itoa(j), ruleFallbackStatus))
		}
	}
	return findings
}

// isObjectRead reports whether the operation is an unpaged read of one object: no items list, no first item, no
// merge, no tree, and no pages. Only such a read takes or serves a fallback, so the fill fields of the target map
// onto the fields of the first record one by one.
func isObjectRead(op Operation) bool {
	return op.Pagination == nil && op.Response.Items == "" && op.Response.First == "" &&
		op.Response.Merge == nil && op.Response.Tree == nil
}

// reservedRule is the rule of a header that the engine sets itself, so no spec may name it.
const reservedRule = "names a header that the engine sets itself"

// reservedHeader reports whether a header name is one that no spec may set. The engine alone sets the key, the host,
// the length of the body, and the cookies, so a spec that names one is refused. The names compare without case.
func reservedHeader(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "cookie", "host", "content-length":
		return true
	}
	return false
}
