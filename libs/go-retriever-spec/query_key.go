package spec

import (
	"regexp"
	"strconv"
)

// queryKeyPattern is the closed shape of a wire alias: it starts with a letter and holds letters, digits, and
// underscores only, which covers camelCase wire names such as maxResults and startAt.
var queryKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

// The fixed rules of a query alias. Each names the broken rule, never a value.
const (
	// ruleQueryKeyShape refuses an alias outside the closed shape of a wire key.
	ruleQueryKeyShape = "is not a wire key of letters, digits, and underscores starting with a letter"
	// ruleQueryKeyLocation refuses an alias on a parameter that does not travel in the query.
	ruleQueryKeyLocation = "is a query_key on a parameter that is not in the query"
	// ruleQueryKeySame refuses an alias that repeats the parameter name.
	ruleQueryKeySame = "repeats the parameter name"
	// ruleQueryKeyCollision refuses an alias that another query key of the operation already takes.
	ruleQueryKeyCollision = "repeats a query key of the operation"
)

// CheckQueryKeys returns the findings of the wire aliases of a spec model: only an in: query parameter takes one,
// the alias fits the closed shape, it never repeats the parameter name, and no two query keys of one operation share
// a wire key. The schema states the document shape for documents. The validation and the engine constructor both call
// it, so a model built by hand meets the same refusals as a document. Each finding names the field path and a fixed
// rule.
func CheckQueryKeys(s *Spec) []Finding {
	var findings []Finding
	for i, operation := range s.Operations {
		base := "/operations/" + strconv.Itoa(i)
		for j, param := range operation.Params {
			if param.QueryKey == "" {
				continue
			}
			if rule := queryKeyRule(param, operation.Params[:j]); rule != "" {
				findings = append(findings, finding(paramAt(base, j)+"/query_key", rule))
			}
		}
	}
	return findings
}

// queryKeyRule returns the rule that the wire alias of a parameter breaks, or "" when it keeps every rule. Earlier
// holds the parameters declared before it, whose wire keys the alias must not repeat.
func queryKeyRule(param Param, earlier []Param) string {
	switch {
	case param.In != inQuery:
		return ruleQueryKeyLocation
	case !queryKeyPattern.MatchString(param.QueryKey):
		return ruleQueryKeyShape
	case param.QueryKey == param.Name:
		return ruleQueryKeySame
	case wireKeyTaken(param.QueryKey, earlier):
		return ruleQueryKeyCollision
	}
	return ""
}

// wireKeyTaken reports whether a query parameter of the list already travels under the wire key: its alias, or its
// name when it has none.
func wireKeyTaken(key string, params []Param) bool {
	for _, other := range params {
		if other.In != inQuery {
			continue
		}
		wire := other.Name
		if other.QueryKey != "" {
			wire = other.QueryKey
		}
		if wire == key {
			return true
		}
	}
	return false
}
