package host

import (
	_ "embed"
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
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "environment.go", src, 0)
	if err != nil {
		return []string{"parse: " + err.Error()}
	}
	var body *ast.BlockStmt
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "ReadEnvironment" {
			body = fn.Body
		}
	}
	if body == nil {
		return []string{"ReadEnvironment is not in the source"}
	}
	var problems []string
	keyed := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := stringLiteral(kv.Key)
		if !ok {
			return true
		}
		if name, ok := getenvArg(kv.Value); ok {
			keyed[key] = true
			if name != key {
				problems = append(problems, "the entry "+key+" reads "+name)
			}
		}
		return true
	})
	reads := 0
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := getenvArg(n); ok {
			reads++
		}
		return true
	})
	if reads != len(keyed) {
		problems = append(problems, "ReadEnvironment has "+strconv.Itoa(reads)+" os.Getenv calls outside keyed entries")
	}
	var got []string
	for key := range keyed {
		got = append(got, key)
	}
	slices.Sort(got)
	want := slices.Clone(names)
	slices.Sort(want)
	for _, name := range want {
		if !slices.Contains(got, name) {
			problems = append(problems, "the name "+name+" has no read")
		}
	}
	for _, name := range got {
		if !slices.Contains(want, name) {
			problems = append(problems, "the read "+name+" is not in the name list")
		}
	}
	return problems
}

// stringLiteral returns the value of a string literal expression.
func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}

// getenvArg returns the name that an os.Getenv call reads, when the node is such a call.
func getenvArg(node ast.Node) (string, bool) {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Getenv" {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "os" || len(call.Args) != 1 {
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
	for _, tc := range cases {
		if problems := readEnvironmentProblems(tc.src, tc.names); len(problems) == 0 {
			t.Errorf("%s: the source check reported no problem", tc.name)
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
