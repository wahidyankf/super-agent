package host

import (
	_ "embed"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// environmentSource is the source of this package's environment.go. The check reads the source, so it never reads a
// variable and never opens a file at run time.
//
//go:embed environment.go
var environmentSource string

// readEnvironmentProblems parses the source of environment.go and reports where the literal reads of ReadEnvironment do
// not agree. Each os.Getenv call must be the value of a map entry whose key is the same name, every os.Getenv call must
// be such an entry, and the entries must be exactly the names in names. An empty result means they agree.
func readEnvironmentProblems(src string, names []string) []string {
	body, err := readEnvironmentBody(src)
	if err != nil {
		return []string{err.Error()}
	}
	keyed, problems := literalReads(body)
	return append(problems, compareNames(keyed, names)...)
}

// readEnvironmentBody returns the body of ReadEnvironment in src.
func readEnvironmentBody(src string) (*ast.BlockStmt, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "environment.go", src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	for _, decl := range file.Decls {
		if fn, isFunc := decl.(*ast.FuncDecl); isFunc && fn.Name.Name == "ReadEnvironment" {
			return fn.Body, nil
		}
	}
	return nil, errors.New("ReadEnvironment is not in the source")
}

// literalReads returns the names that the keyed entries of ReadEnvironment read, and the problems of the entries: a key
// that reads another name, and an os.Getenv call that is not a keyed entry.
func literalReads(body *ast.BlockStmt) (map[string]bool, []string) {
	var problems []string
	keyed := map[string]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		entry, isEntry := node.(*ast.KeyValueExpr)
		if !isEntry {
			return true
		}
		key, isKey := stringLiteral(entry.Key)
		readName, isRead := getenvArg(entry.Value)
		if !isKey || !isRead {
			return true
		}
		keyed[key] = true
		if readName != key {
			problems = append(problems, "the entry "+key+" reads "+readName)
		}
		return true
	})
	reads := 0
	ast.Inspect(body, func(node ast.Node) bool {
		if _, isRead := getenvArg(node); isRead {
			reads++
		}
		return true
	})
	if reads != len(keyed) {
		problems = append(problems, "ReadEnvironment has "+strconv.Itoa(reads)+" os.Getenv calls outside keyed entries")
	}
	return keyed, problems
}

// compareNames reports the names that the literal reads and the name list do not share, in a stable order.
func compareNames(keyed map[string]bool, names []string) []string {
	var problems []string
	for _, name := range names {
		if !keyed[name] {
			problems = append(problems, "the name "+name+" has no read")
		}
	}
	for key := range keyed {
		if !slices.Contains(names, key) {
			problems = append(problems, "the read "+key+" is not in the name list")
		}
	}
	slices.Sort(problems)
	return problems
}

// stringLiteral returns the value of a string literal expression.
func stringLiteral(expr ast.Expr) (string, bool) {
	lit, isLit := expr.(*ast.BasicLit)
	if !isLit || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}

// getenvArg returns the name that an os.Getenv call reads, when the node is such a call.
func getenvArg(node ast.Node) (string, bool) {
	call, isCall := node.(*ast.CallExpr)
	if !isCall || len(call.Args) != 1 {
		return "", false
	}
	sel, isSel := call.Fun.(*ast.SelectorExpr)
	if !isSel || sel.Sel.Name != "Getenv" {
		return "", false
	}
	pkg, isIdent := sel.X.(*ast.Ident)
	if !isIdent || pkg.Name != "os" {
		return "", false
	}
	return stringLiteral(call.Args[0])
}

// TestReadEnvironmentReadsEachNameUnderItsOwnKey checks the real source: every name the program reads has one literal
// read under its own key, and the reads cover the snapshot names and the name list.
func TestReadEnvironmentReadsEachNameUnderItsOwnKey(t *testing.T) {
	t.Parallel()
	if problems := readEnvironmentProblems(environmentSource, snapshotNames); len(problems) != 0 {
		t.Fatalf("ReadEnvironment disagrees with its names: %s", strings.Join(problems, "; "))
	}
	if !slices.Equal(snapshotNames, wantNames) {
		t.Fatalf("snapshotNames and wantNames differ")
	}
}

// TestReadEnvironmentDriftIsReported checks that the source check fails on each kind of drift: a swapped key, an omitted
// map entry, and a name that is missing from or extra to the name list.
func TestReadEnvironmentDriftIsReported(t *testing.T) {
	t.Parallel()
	swapped := strings.Replace(environmentSource, `os.Getenv("RETRIEVER_CATALOG")`, `os.Getenv("RETRIEVER_ENV_FILE")`, 1)
	omitted := strings.Replace(environmentSource, "\t\t\"HOME\":", "\t\t// omitted:", 1)
	cases := []struct {
		name  string
		src   string
		names []string
	}{
		{"a swapped key", swapped, snapshotNames},
		{"an omitted map entry", omitted, snapshotNames},
		{"an omitted name", environmentSource, withoutName(snapshotNames, "HOME")},
		{"an extra name", environmentSource, append(slices.Clone(snapshotNames), "NOT_READ")},
	}
	for _, testCase := range cases {
		if problems := readEnvironmentProblems(testCase.src, testCase.names); len(problems) == 0 {
			t.Errorf("%s: the source check reported no problem", testCase.name)
		}
	}
	if swapped == environmentSource || omitted == environmentSource {
		t.Fatal("a drift case did not change the source")
	}
}

// withoutName returns a copy of names with name removed.
func withoutName(names []string, name string) []string {
	var out []string
	for _, n := range names {
		if n != name {
			out = append(out, n)
		}
	}
	return out
}
