package spec

import "strconv"

// truncatedField is the output field that the truncated block computes on each item of a cursor read. An example may
// expect it exactly when the response declares the block, like the computed parent and depth fields of a tree read.
const truncatedField = "truncated"

// The fixed rules of the page-end block: the last flag, the cut to the limit, and the computed truncated flag. Each
// names the broken rule, never a value.
const (
	// rulePageEndStyle refuses a last flag or a cut on a walk that names no page parameters.
	rulePageEndStyle = "needs an offset or cursor rule"
	// ruleCutToLimitParam refuses a cut that names no parameter of the operation.
	ruleCutToLimitParam = "names no parameter of the operation"
	// ruleCutToLimitKind refuses a cut that names a parameter of another kind.
	ruleCutToLimitKind = "is not a Limit or Int parameter"
	// ruleTruncatedRule refuses a truncated block without the cursor rule that declares the last flag.
	ruleTruncatedRule = "needs a cursor rule that declares last_pointer"
)

// CheckPageEnd returns the findings of the page-end blocks of a spec model: the last flag and the cut ride an offset
// or cursor walk, the cut names a Limit or Int parameter of the operation, and the truncated block rides a cursor
// rule that declares the last flag. The schema states the document shape for documents. The validation and the engine
// constructor both call it, so a model built by hand meets the same refusals as a document. Each finding names the
// field path and a fixed rule.
func CheckPageEnd(s *Spec) []Finding {
	findings := make([]Finding, 0, len(s.Operations))
	for i, operation := range s.Operations {
		findings = append(findings, checkPageEnd(operation, "/operations/"+strconv.Itoa(i))...)
	}
	return findings
}

// checkPageEnd checks the page-end block of one operation against its own parameters and pagination rule.
func checkPageEnd(operation Operation, base string) []Finding {
	var findings []Finding
	pag := operation.Pagination
	if pag != nil {
		findings = append(findings, checkPageEndStyle(operation, base, pag)...)
	}
	if operation.Response.Truncated != nil && (pag == nil || pag.Style != styleCursor || pag.LastPointer == "") {
		findings = append(findings, finding(base+"/response/truncated", ruleTruncatedRule))
	}
	return findings
}

// checkPageEndStyle checks the last flag and the cut of a pagination rule: both ride an offset or cursor walk, and the
// cut names a parameter of the operation.
func checkPageEndStyle(operation Operation, base string, pag *Pagination) []Finding {
	if pag.Style == styleOffset || pag.Style == styleCursor {
		if pag.CutToLimit != "" {
			return checkCutToLimit(operation, base, pag)
		}
		return nil
	}
	var findings []Finding
	if pag.LastPointer != "" {
		findings = append(findings, finding(base+"/pagination/last_pointer", rulePageEndStyle))
	}
	if pag.CutToLimit != "" {
		findings = append(findings, finding(base+"/pagination/cut_to_limit", rulePageEndStyle))
	}
	return findings
}

// checkCutToLimit checks that the cut names a Limit or Int parameter of the operation, which the engine reads for the
// page size to keep. The named parameter travels nowhere: its value alone cuts the page.
func checkCutToLimit(op Operation, base string, pag *Pagination) []Finding {
	for j := range op.Params {
		if op.Params[j].Name != pag.CutToLimit {
			continue
		}
		if op.Params[j].Type != "Limit" && op.Params[j].Type != "Int" {
			return []Finding{finding(base+"/pagination/cut_to_limit", ruleCutToLimitKind)}
		}
		return nil
	}
	return []Finding{finding(base+"/pagination/cut_to_limit", ruleCutToLimitParam)}
}
