package spec

import (
	"strconv"
)

// DocumentMarkdownField is the output field that a document layout renders: the Markdown body of the read. A read
// with a document declares no field of that name; the layout computes it, and an example may expect it exactly
// then, like the computed parent and depth fields of a tree read.
const DocumentMarkdownField = "markdown"

// The fixed separator of a joined line. No other separator loads.
const documentJoinSeparator = ", "

// The closed valid check of a document line: the issue-key shape.
const documentValidIssueKey = "issue_key"

// The fixed rules of the document layout. Each names the broken rule, never a value.
const (
	// ruleDocumentShape refuses a document on anything but a read of one object: a list, a first-item, a merge, a
	// tree, a paged, or a write response takes none.
	ruleDocumentShape = "needs a read of one object"
	// ruleDocumentBoth refuses a markdown field with a document: the layout renders into markdown itself, so a read
	// names one body only.
	ruleDocumentBoth = "names markdown with a document"
	// ruleDocumentField refuses a title, line, or body that names no field of the operation.
	ruleDocumentField = "names no field of the operation"
	// ruleDocumentRecord refuses a title, line, or body that names a nested record or bool map: the layout renders
	// text and string lists only.
	ruleDocumentRecord = "names a nested record or bool map"
	// ruleDocumentLine refuses a line with no closed kind: each line names one of field, verbatim, and pair.
	ruleDocumentLine = "needs one of field, verbatim, and pair"
	// ruleDocumentJoinLine refuses a join on a verbatim or pair line: a join rides a field line only.
	ruleDocumentJoinLine = "needs a field line"
	// ruleDocumentJoinList refuses a join that is not the fixed separator of a strings field.
	ruleDocumentJoinList = "is not the fixed separator of a strings field"
	// ruleDocumentStrings refuses a strings field where no join renders it: the title, a verbatim line, a pair, and
	// the body take no list.
	ruleDocumentStrings = "needs a join for a strings field"
	// ruleDocumentScalar refuses a default, skip, or valid check on a pair line: only a field or verbatim line
	// takes one.
	ruleDocumentScalar = "needs a field or verbatim line"
	// ruleDocumentConvert refuses a body whose converter is not the converter of its field: the body declares how
	// the value was converted.
	ruleDocumentConvert = "needs a field with the same converter"
	// ruleDocumentValid refuses a valid check that is not the issue-key check.
	ruleDocumentValid = "is not the issue-key check"
)

// CheckDocument returns the findings of the document layouts of a spec model: only a read of one object declares
// one, never with a markdown field of its own, every title, line, and body names a scalar field of the operation,
// each line names one closed kind, a join renders a strings field with the fixed separator, and the body converter
// matches the converter of its field. The schema states the document shape for documents. The validation and the
// engine constructor both call it, so a model built by hand meets the same refusals as a document. Each finding
// names the field path and a fixed rule.
func CheckDocument(s *Spec) []Finding {
	var findings []Finding
	for i, op := range s.Operations {
		if op.Response.Document == nil {
			continue
		}
		findings = append(findings, checkDocument(op, "/operations/"+strconv.Itoa(i)+"/response/document")...)
	}
	return findings
}

// checkDocument checks the document layout of one operation against its own fields.
func checkDocument(operation Operation, base string) []Finding {
	if operation.Access != accessRead || !isObjectRead(operation) {
		return []Finding{finding(base, ruleDocumentShape)}
	}
	var findings []Finding
	if operation.Response.Markdown != "" {
		findings = append(findings, finding(base, ruleDocumentBoth))
	}
	doc := operation.Response.Document
	findings = append(findings, checkDocumentField(operation, base+"/title", doc.Title, false)...)
	for i, line := range doc.Lines {
		findings = append(findings, checkDocumentLine(operation, base+"/lines/"+strconv.Itoa(i), line)...)
	}
	findings = append(findings, checkDocumentBody(operation, base+"/body", doc.Body)...)
	return findings
}

// checkDocumentLine checks one metadata line: exactly one closed kind, field references that name scalar fields of
// the operation, a join on the fixed separator of a strings field, and no default, skip, or valid check on a pair.
func checkDocumentLine(operation Operation, base string, line DocLine) []Finding {
	if documentLineKinds(line) != 1 {
		return []Finding{finding(base, ruleDocumentLine)}
	}
	if line.Pair != nil {
		return checkDocumentPair(operation, base, line)
	}
	name, pointer, join := line.Field, base+"/field", true
	if line.Verbatim != "" {
		name, pointer, join = line.Verbatim, base+"/verbatim", false
	}
	var findings []Finding
	findings = append(findings, checkDocumentField(operation, pointer, name, join)...)
	findings = append(findings, checkDocumentJoin(operation, base, line, name)...)
	if line.Valid != "" && line.Valid != documentValidIssueKey {
		findings = append(findings, finding(base+"/valid", ruleDocumentValid))
	}
	return findings
}

// documentLineKinds returns how many of the closed kinds a metadata line sets: a field, a verbatim field, and a pair.
func documentLineKinds(line DocLine) int {
	kinds := 0
	for _, kind := range []string{line.Field, line.Verbatim} {
		if kind != "" {
			kinds++
		}
	}
	if line.Pair != nil {
		kinds++
	}
	return kinds
}

// checkDocumentPair checks a pair line: both references name scalar fields of the operation, and the line sets no
// default, skip, valid check, or join, which only a single field takes.
func checkDocumentPair(operation Operation, base string, line DocLine) []Finding {
	var findings []Finding
	findings = append(findings, checkDocumentField(operation, base+"/pair/name", line.Pair.Name, false)...)
	findings = append(findings, checkDocumentField(operation, base+"/pair/key", line.Pair.Key, false)...)
	if line.Default != "" {
		findings = append(findings, finding(base+"/default", ruleDocumentScalar))
	}
	if line.SkipEmpty {
		findings = append(findings, finding(base+"/skip_empty", ruleDocumentScalar))
	}
	if line.Valid != "" {
		findings = append(findings, finding(base+"/valid", ruleDocumentScalar))
	}
	if line.Join != "" {
		findings = append(findings, finding(base+"/join", ruleDocumentJoinLine))
	}
	return findings
}

// checkDocumentJoin checks the join of a field line: a verbatim line takes none, and a join uses the fixed separator
// on a strings field.
func checkDocumentJoin(operation Operation, base string, line DocLine, name string) []Finding {
	switch {
	case line.Join == "":
		return nil
	case line.Verbatim != "":
		return []Finding{finding(base+"/join", ruleDocumentJoinLine)}
	case line.Join != documentJoinSeparator:
		return []Finding{finding(base+"/join", ruleDocumentJoinList)}
	}
	if field, ok := operation.Response.Fields[name]; ok && field.Format != "strings" {
		return []Finding{finding(base+"/join", ruleDocumentJoinList)}
	}
	return nil
}

// checkDocumentField checks that a document reference names a scalar field of the operation: no missing field, no
// nested record or bool map, and no strings field where no join renders it. With join, the caller checks the join
// itself.
func checkDocumentField(op Operation, pointer, name string, join bool) []Finding {
	field, ok := op.Response.Fields[name]
	if !ok {
		return []Finding{finding(pointer, ruleDocumentField)}
	}
	if field.Object != nil || field.BoolMap {
		return []Finding{finding(pointer, ruleDocumentRecord)}
	}
	if field.Format == "strings" && !join {
		return []Finding{finding(pointer, ruleDocumentStrings)}
	}
	return nil
}

// checkDocumentBody checks the description body: the field names a scalar field of the operation, and the converter
// matches the converter of its field.
func checkDocumentBody(op Operation, base string, body DocBody) []Finding {
	var fs []Finding
	fs = append(fs, checkDocumentField(op, base+"/field", body.Field, false)...)
	if f, ok := op.Response.Fields[body.Field]; ok && f.Convert != body.Convert {
		fs = append(fs, finding(base+"/convert", ruleDocumentConvert))
	}
	return fs
}
