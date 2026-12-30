package plugin_test

import (
	"embed"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// moduleSource is this module's own source tree. The architecture test reads it through embed, so it opens no file
// and stays a hermetic unit test that runs in the unit gate.
//
//go:embed *
var moduleSource embed.FS

// modulePath is the import path of this module.
const modulePath = "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"

// sourceFile is one production Go file of the module: its package folder, its imports, and every place it names the
// real clock.
type sourceFile struct {
	dir       string
	name      string
	imports   []string
	clockRefs []string
}

// layerRule is what one package may depend on. effects lists the effect packages of the standard library it may import,
// ownPackages the packages of this module it may import (module-relative folders), siblings the other modules of the
// repository it may import, and clock whether it may name the real clock. files overrides the rule for named files of
// the package, such as the one file that wires the production adapters.
type layerRule struct {
	role        string
	effects     []string
	ownPackages []string
	siblings    []string
	clock       bool
	files       map[string]layerRule
}

// ruleSet is the architecture of one module: the effect packages, the folders that hold no production package, and
// the rule of every production package.
type ruleSet struct {
	module   string
	effects  []string
	skipDirs []string
	packages map[string]layerRule
}

// repositoryPrefix starts the import path of every module of the repository.
const repositoryPrefix = "github.com/wahidyankf/super-agent/"

// clockNames returns the functions of package time that read or wait on the real clock.
func clockNames() []string {
	return []string{"Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTimer", "NewTicker"}
}

// effectPackages returns the standard packages that reach outside the process: the disk, the network, processes,
// signals, the logger's global output, and randomness. path/filepath is absent: the host only joins a path with it.
func effectPackages() []string {
	return []string{
		"os", "os/exec", "os/signal", "os/user", "net", "net/http", "net/http/httptest", "net/http/httptrace",
		"net/smtp", "net/rpc", "syscall", "io/ioutil", "log", "database/sql", "crypto/rand",
		"crypto/tls", "crypto/x509", "math/rand", "math/rand/v2", "unsafe", "plugin", "runtime/debug",
	}
}

// moduleRules is the architecture of the plugin module: the root package holds the host's decisions and its public
// surface, and depends on the contract only; one file, defaults.go, wires the production adapters and the real
// clock; each adapter under internal/ implements one port and imports no other adapter.
func moduleRules() ruleSet {
	contract := []string{"libs/go-retriever-contract"}
	wiring := layerRule{
		role:        "default wiring",
		ownPackages: []string{"internal/osfiles", "internal/process"},
		siblings:    contract,
		clock:       true,
	}
	return ruleSet{
		module:   modulePath,
		effects:  effectPackages(),
		skipDirs: []string{"behaviour", "scripts", "testdata"},
		packages: map[string]layerRule{
			".":                {role: "core", siblings: contract, files: map[string]layerRule{"defaults.go": wiring}},
			"internal/osfiles": {role: "file adapter", effects: []string{"os"}},
			"internal/process": {role: "process adapter", effects: []string{"os/exec", "syscall"}},
		},
	}
}

// violationFixtures returns one deliberate break of each rule of the plugin module.
func violationFixtures() []violationFixture {
	return []violationFixture{
		{"the core starts a process", sourceFile{dir: ".", name: "plugin.go", imports: []string{"os/exec"}}},
		{"the core reads the clock", sourceFile{dir: ".", name: "plugin.go", clockRefs: []string{"plugin.go:1:1"}}},
		{"the core names an adapter", sourceFile{dir: ".", name: "gateway.go", imports: []string{modulePath + "/internal/process"}}},
		{"an adapter imports another", sourceFile{dir: "internal/osfiles", name: "osfiles.go", imports: []string{modulePath + "/internal/process"}}},
		{"the file adapter starts a process", sourceFile{dir: "internal/osfiles", name: "osfiles.go", imports: []string{"os/exec"}}},
		{"the core imports the runtime", sourceFile{dir: ".", name: "plugin.go", imports: []string{repositoryPrefix + "libs/go-retriever-runtime/sources"}}},
	}
}

// parseSource reads one Go file. Its second result is false for a file the build ignores.
func parseSource(name string, src []byte) (sourceFile, bool, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return sourceFile{}, false, fmt.Errorf("parse %s: %w", name, err)
	}
	if buildIgnored(file) {
		return sourceFile{}, false, nil
	}
	imports, timeName, err := fileImports(file)
	if err != nil {
		return sourceFile{}, false, fmt.Errorf("imports of %s: %w", name, err)
	}
	out := sourceFile{dir: path.Dir(name), name: path.Base(name), imports: imports}
	if timeName != "" {
		out.clockRefs = clockReferences(fset, file, timeName)
	}
	return out, true, nil
}

// buildIgnored reports whether the file carries the ignore build constraint above its package clause.
func buildIgnored(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			return false
		}
		for _, line := range group.List {
			if strings.TrimSpace(line.Text) == "//go:build ignore" {
				return true
			}
		}
	}
	return false
}

// fileImports returns the import paths of the file and the name it gives package time, or "" when it imports none.
func fileImports(file *ast.File) ([]string, string, error) {
	imports := make([]string, 0, len(file.Imports))
	timeName := ""
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return nil, "", fmt.Errorf("unquote %s: %w", spec.Path.Value, err)
		}
		imports = append(imports, importPath)
		if importPath != "time" {
			continue
		}
		timeName = "time"
		if spec.Name != nil {
			timeName = spec.Name.Name
		}
	}
	return imports, timeName, nil
}

// clockReferences returns the position of every reference to a clock function of package time, named timeName.
func clockReferences(fset *token.FileSet, file *ast.File, timeName string) []string {
	var refs []string
	ast.Inspect(file, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		ident, isIdent := selector.X.(*ast.Ident)
		if isIdent && ident.Name == timeName && slices.Contains(clockNames(), selector.Sel.Name) {
			refs = append(refs, fset.Position(selector.Pos()).String())
		}
		return true
	})
	return refs
}

// loadSource returns every production Go file of the embedded module tree.
func loadSource(t *testing.T, rules ruleSet) []sourceFile {
	t.Helper()
	var files []sourceFile
	err := fs.WalkDir(moduleSource, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if slices.Contains(rules.skipDirs, name) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		src, err := fs.ReadFile(moduleSource, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		file, built, err := parseSource(name, src)
		if err != nil {
			return err
		}
		if built {
			files = append(files, file)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read the embedded module source: %v", err)
	}
	return files
}

// checkArchitecture returns one reason per broken rule, sorted. It is pure: it judges the files it is given.
func checkArchitecture(files []sourceFile, rules ruleSet) []string {
	var out []string
	for _, file := range files {
		where := path.Join(file.dir, file.name)
		rule, known := rules.packages[file.dir]
		if !known {
			out = append(out, fmt.Sprintf("%s: package %q has no layer in the architecture table", where, file.dir))
			continue
		}
		if override, has := rule.files[file.name]; has {
			rule = override
		}
		for _, imported := range file.imports {
			if reason := importReason(rules, rule, file.dir, imported); reason != "" {
				out = append(out, fmt.Sprintf("%s (%s) imports %s: %s", where, rule.role, imported, reason))
			}
		}
		if !rule.clock {
			for _, ref := range file.clockRefs {
				out = append(out, fmt.Sprintf("%s (%s) reads the real clock at %s; take time from a port", where, rule.role, ref))
			}
		}
	}
	sort.Strings(out)
	return out
}

// importReason returns why one import breaks the rule of its package, or "" when the import is allowed.
func importReason(rules ruleSet, rule layerRule, dir, imported string) string {
	if local, inModule := strings.CutPrefix(imported, rules.module); inModule && (local == "" || local[0] == '/') {
		return localReason(rule, dir, local)
	}
	if strings.HasPrefix(imported, repositoryPrefix) {
		return siblingReason(rule, imported)
	}
	if slices.Contains(rules.effects, imported) && !slices.Contains(rule.effects, imported) {
		return "an effect package; reach it through a port that an adapter implements"
	}
	return ""
}

// localReason judges an import of this module's own package at local, the import path after the module path.
func localReason(rule layerRule, dir, local string) string {
	target := strings.TrimPrefix(local, "/")
	if target == "" {
		target = "."
	}
	if target == dir || slices.Contains(rule.ownPackages, target) {
		return ""
	}
	return "this layer may not depend on that package of the module"
}

// siblingReason judges an import of another module of the repository.
func siblingReason(rule layerRule, imported string) string {
	for _, sibling := range rule.siblings {
		if imported == repositoryPrefix+sibling || strings.HasPrefix(imported, repositoryPrefix+sibling+"/") {
			return ""
		}
	}
	return "this layer may not depend on that module"
}

// TestArchitectureHoldsForThisModule applies the architecture table to every production file of the module.
func TestArchitectureHoldsForThisModule(t *testing.T) {
	t.Parallel()
	rules := moduleRules()
	files := loadSource(t, rules)
	if len(files) == 0 {
		t.Fatal("the embedded module source holds no production file")
	}
	for _, reason := range checkArchitecture(files, rules) {
		t.Error(reason)
	}
}

// TestArchitectureRulesCatchViolations keeps the red case of the architecture test executable: each fixture breaks
// one rule on purpose, and the check must report it.
func TestArchitectureRulesCatchViolations(t *testing.T) {
	t.Parallel()
	rules := moduleRules()
	for _, fixture := range violationFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			if got := checkArchitecture([]sourceFile{fixture.file}, rules); len(got) == 0 {
				t.Fatalf("the check accepted a file that breaks a rule: %+v", fixture.file)
			}
		})
	}
	t.Run("an unknown package", func(t *testing.T) {
		t.Parallel()
		unknown := sourceFile{dir: "nowhere/new", name: "new.go"}
		if got := checkArchitecture([]sourceFile{unknown}, rules); len(got) != 1 {
			t.Fatalf("an unclassified package must fail once, got %q", got)
		}
	})
}

// violationFixture is one deliberate break of the architecture rules.
type violationFixture struct {
	name string
	file sourceFile
}
