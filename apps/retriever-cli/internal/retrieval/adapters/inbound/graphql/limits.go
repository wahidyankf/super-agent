package graphql

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/parser"
)

// Query limits fixed by serve-graphql.feature. A query over a limit is refused before any
// resolver runs, so no gateway is called.
const (
	maxDepth      = 5
	maxComplexity = 100
	// upstreamCost is charged for each root field that calls the source.
	upstreamCost = 40
	// fieldCost is charged for every other field.
	fieldCost = 1
	// nonFieldCost is charged for each fragment spread and inline fragment. It keeps spread-heavy queries bounded.
	nonFieldCost = 1
)

// typenameField is the one field whose name starts with two underscores that a query may read: it is not introspection.
const typenameField = "__typename"

// isUpstreamField reports whether name is a root field that calls the source. Such a root field costs upstreamCost.
func isUpstreamField(name string) bool {
	switch name {
	case "collections", "collectionTree", "document":
		return true
	}
	return false
}

var (
	// errSyntax marks a query the parser rejects. The limit check lets the executor report it.
	errSyntax = errors.New("invalid query syntax")
	// errDepthLimit reports a query nested deeper than maxDepth levels.
	errDepthLimit = fmt.Errorf("query exceeds the depth limit of %d levels", maxDepth)
	// errComplexityLimit reports a query whose cost is over maxComplexity.
	errComplexityLimit = fmt.Errorf("query exceeds the complexity limit of %d points", maxComplexity)
	// errIntrospection reports a query that reads the schema. Introspection is off.
	errIntrospection = errors.New("introspection is disabled")
)

// measureQuery parses query and returns the deepest selection nesting and the total cost of all its
// operations. Depth counts the selection sets on the deepest path, so "{ collections { id } }" has depth 2.
// It stops at the first limit it passes, so a refused query reports no full numbers.
func measureQuery(query string) (int, int, error) {
	doc, perr := parser.ParseQuery(&ast.Source{Input: query})
	if perr != nil {
		return 0, 0, fmt.Errorf("%w: %w", errSyntax, perr)
	}
	mtr := &meter{fragments: doc.Fragments}
	for _, op := range doc.Operations {
		if err := mtr.walk(op.SelectionSet, 1, true); err != nil {
			return mtr.depth, mtr.cost, err
		}
	}
	return mtr.depth, mtr.cost, nil
}

// meter accumulates the depth and cost of one query.
type meter struct {
	fragments ast.FragmentDefinitionList
	depth     int
	cost      int
}

// walk visits one selection set at nesting level. atRoot is true while the set is the operation's own root,
// including through fragments spread there, so an upstream field cannot hide behind a fragment.
// An empty set is a leaf and adds no level.
func (m *meter) walk(set ast.SelectionSet, level int, atRoot bool) error {
	if len(set) == 0 {
		return nil
	}
	if level > maxDepth {
		return errDepthLimit
	}
	if level > m.depth {
		m.depth = level
	}
	for _, sel := range set {
		if err := m.selection(sel, level, atRoot); err != nil {
			return err
		}
	}
	return nil
}

// selection charges one selection of a set at nesting level and walks what it selects.
func (m *meter) selection(sel ast.Selection, level int, atRoot bool) error {
	switch typed := sel.(type) { //nolint:exhaustive // a parsed query holds only these three selection kinds.
	case *ast.Field:
		return m.field(typed, level, atRoot)
	case *ast.InlineFragment:
		if err := m.charge(nonFieldCost); err != nil {
			return err
		}
		return m.walk(typed.SelectionSet, level+1, atRoot)
	case *ast.FragmentSpread:
		if err := m.charge(nonFieldCost); err != nil {
			return err
		}
		// An unknown fragment is left for the executor to report.
		if frag := m.fragments.ForName(typed.Name); frag != nil {
			return m.walk(frag.SelectionSet, level+1, atRoot)
		}
	}
	return nil
}

// field charges one field and walks its children. Introspection fields are refused at any level.
func (m *meter) field(field *ast.Field, level int, atRoot bool) error {
	if strings.HasPrefix(field.Name, "__") && field.Name != typenameField {
		return errIntrospection
	}
	cost := fieldCost
	if atRoot && isUpstreamField(field.Name) {
		cost = upstreamCost
	}
	if err := m.charge(cost); err != nil {
		return err
	}
	return m.walk(field.SelectionSet, level+1, false)
}

// charge adds points to the total cost and refuses the query once the total is over maxComplexity.
func (m *meter) charge(points int) error {
	m.cost += points
	if m.cost > maxComplexity {
		return errComplexityLimit
	}
	return nil
}

// limitQuery reads the JSON body, measures its query, and refuses one over the depth, cost, or
// introspection limit with 422. A body that is not one JSON object is refused with 400. A query that
// fails to parse is passed on, so the executor reports the syntax error.
func limitQuery() middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			data, err := readBody(req)
			if err != nil {
				writeErrors(writer, http.StatusBadRequest, "could not read request body")
				return
			}
			var body struct {
				Query string `json:"query"`
			}
			if err := json.Unmarshal(data, &body); err != nil {
				writeErrors(writer, http.StatusBadRequest, "invalid GraphQL request body")
				return
			}
			if _, _, err := measureQuery(body.Query); err != nil && !errors.Is(err, errSyntax) {
				writeErrors(writer, http.StatusUnprocessableEntity, err.Error())
				return
			}
			next.ServeHTTP(writer, req)
		})
	}
}
