package internal_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"testing"

	retrievercli "github.com/wahidyankf/super-agent/apps/retriever-cli"
)

// The layout of the app: one bounded context, retrieval, as a hexagon, with the composition root beside it. The domain
// of the context is the contract library, the shared kernel of the repository, so the context has no domain folder and
// the app holds no domain code. Every Go file sits in cmd/retriever, in internal/wiring, or under a layer of the
// context.
const (
	contextDir     = "internal/retrieval"
	applicationDir = contextDir + "/application"
	inboundDir     = contextDir + "/adapters/inbound"
	outboundDir    = contextDir + "/adapters/outbound"
	domainModule   = "libs/go-retriever-contract"
)

// layoutFile is one Go file of the module: its path from the module root and the name of its package clause.
type layoutFile struct {
	path string
	pkg  string
}

// contextLayers returns the folders of the context that hold production code in the app.
func contextLayers() []string {
	return []string{applicationDir, inboundDir, outboundDir}
}

// checkLayout returns one reason for each file out of place and for each layer of the context with no production file,
// sorted. It is pure: it judges the files it is given.
func checkLayout(files []layoutFile) []string {
	var out []string
	filled := map[string]bool{}
	for _, file := range files {
		if reason := placeReason(file); reason != "" {
			out = append(out, file.path+": "+reason)
			continue
		}
		if strings.HasSuffix(file.path, "_test.go") {
			continue
		}
		for _, layer := range contextLayers() {
			if strings.HasPrefix(file.path, layer+"/") {
				filled[layer] = true
			}
		}
	}
	for _, layer := range contextLayers() {
		if !filled[layer] {
			out = append(out, layer+": this layer of the context holds no production file")
		}
	}
	sort.Strings(out)
	return out
}

// placeReason returns why a file is out of place, or "" when the layout allows it.
func placeReason(file layoutFile) string {
	dir, name := path.Dir(file.path), path.Base(file.path)
	if slices.Contains(strings.Split(dir, "/"), "domain") || strings.TrimSuffix(file.pkg, "_test") == "domain" {
		return "domain code; the domain of the retrieval context is the library " + domainModule
	}
	switch {
	case dir == mainDir:
		return mainFileReason(name)
	case dir == "internal":
		return internalFileReason(name)
	case inLayoutFolder(dir):
		return ""
	default:
		return fmt.Sprintf("outside the hexagonal layout; use %s, %s/<adapter>, %s/<adapter>, or %s",
			applicationDir, inboundDir, outboundDir, wiringDir)
	}
}

// mainFileReason judges a file of the main package: one production file, main.go, and any test beside it.
func mainFileReason(name string) string {
	if name == "main.go" || strings.HasSuffix(name, "_test.go") {
		return ""
	}
	return "the main package is the thin entry point and holds only main.go; compose in " + wiringDir
}

// internalFileReason judges a file that sits in the folder internal itself.
func internalFileReason(name string) string {
	if name == "arch_test.go" || name == "layout_test.go" {
		return ""
	}
	return "the folder internal itself holds only arch_test.go and layout_test.go"
}

// inLayoutFolder reports whether a folder is the composition root or lies in a layer of the context.
func inLayoutFolder(dir string) bool {
	return dir == wiringDir || dir == applicationDir || strings.HasPrefix(dir, applicationDir+"/") ||
		strings.HasPrefix(dir, inboundDir+"/") || strings.HasPrefix(dir, outboundDir+"/")
}

// loadLayout returns every Go file of the embedded module tree, tests included, with its package name.
func loadLayout(t *testing.T) []layoutFile {
	t.Helper()
	var files []layoutFile
	err := fs.WalkDir(retrievercli.Source, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			return nil
		}
		src, err := fs.ReadFile(retrievercli.Source, name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly)
		if err != nil {
			return fmt.Errorf("parse %s: %w", name, err)
		}
		files = append(files, layoutFile{path: name, pkg: file.Name.Name})
		return nil
	})
	if err != nil {
		t.Fatalf("read the embedded module source: %v", err)
	}
	return files
}

// TestLayoutHoldsForThisModule applies the layout to every Go file of the module.
func TestLayoutHoldsForThisModule(t *testing.T) {
	t.Parallel()
	files := loadLayout(t)
	if len(files) == 0 {
		t.Fatal("the embedded module source holds no Go file")
	}
	for _, reason := range checkLayout(files) {
		t.Error(reason)
	}
}

// layoutFixtures returns files that break the layout, one deliberate break each.
func layoutFixtures() []layoutFile {
	return []layoutFile{
		{path: contextDir + "/domain/source.go", pkg: "domain"},
		{path: "internal/domain/source.go", pkg: "domain"},
		{path: outboundDir + "/host/domain/rules.go", pkg: "domain"},
		{path: wiringDir + "/model.go", pkg: "domain"},
		{path: "internal/adapters/in/cli/cli.go", pkg: "cli"},
		{path: "internal/conformance/conformance.go", pkg: "conformance"},
		{path: "internal/connectorspec/connectors_internal_test.go", pkg: "connectorspec_test"},
		{path: "internal/billing/application/charge.go", pkg: "application"},
		{path: "internal/helpers.go", pkg: "internal"},
		{path: contextDir + "/retrieval.go", pkg: "retrieval"},
		{path: contextDir + "/adapters/adapter.go", pkg: "adapters"},
		{path: inboundDir + "/server.go", pkg: "inbound"},
		{path: outboundDir + "/client.go", pkg: "outbound"},
		{path: mainDir + "/commands.go", pkg: "main"},
		{path: "cmd/other/main.go", pkg: "main"},
	}
}

// TestLayoutRulesCatchViolations keeps the red case of the layout test executable: each fixture is a file out of place,
// and the check must name it.
func TestLayoutRulesCatchViolations(t *testing.T) {
	t.Parallel()
	for _, fixture := range layoutFixtures() {
		t.Run(fixture.path, func(t *testing.T) {
			t.Parallel()
			if placeReason(fixture) == "" {
				t.Fatalf("the check accepted a file out of place: %+v", fixture)
			}
		})
	}
	t.Run("an empty context", func(t *testing.T) {
		t.Parallel()
		if got := checkLayout(nil); len(got) != len(contextLayers()) {
			t.Fatalf("each layer with no production file must fail once, got %q", got)
		}
	})
}
