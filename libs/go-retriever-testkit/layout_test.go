package retrievertestkit_test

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
)

// The layout of a library: a small public API in the packages that publicPackages pins, and every other production
// package under internal/, where the compiler keeps other modules out. A library has no layer folders: a package name
// states what the package is. architecture_test.go holds the dependency rule.

// layoutFile is one Go file of the module: its path from the module root and the name of its package clause.
type layoutFile struct {
	path string
	pkg  string
}

// publicPackages returns the folders of the packages that another module may import; "." is the module root.
func publicPackages() []string {
	return []string{"bddsuite", "jirastub", "kiwistub", "memfs", "outlinestub", "sourcecontract", "synthetic"}
}

// layerNames returns the names of the layers of a hexagon, which no folder and no package of a library takes.
func layerNames() []string {
	return []string{
		"domain", "core", "application", "usecase", "usecases", "adapters", "adapter", "inbound", "outbound",
		"infrastructure", "presentation",
	}
}

// checkLayout returns one reason for each file out of place and for each pinned public package with no production
// file, sorted. It is pure: it judges the files it is given.
func checkLayout(files []layoutFile) []string {
	var out []string
	held := map[string]bool{}
	for _, file := range files {
		if reason := placeReason(file); reason != "" {
			out = append(out, file.path+": "+reason)
		}
		if !strings.HasSuffix(file.path, "_test.go") {
			held[path.Dir(file.path)] = true
		}
	}
	for _, public := range publicPackages() {
		if !held[public] {
			out = append(out, public+": this pinned public package holds no production file")
		}
	}
	sort.Strings(out)
	return out
}

// placeReason returns why a file is out of place, or "" when the layout allows it.
func placeReason(file layoutFile) string {
	dir := path.Dir(file.path)
	folders := strings.Split(dir, "/")
	for _, name := range append(folders, strings.TrimSuffix(file.pkg, "_test")) {
		if slices.Contains(layerNames(), name) {
			return fmt.Sprintf("%q names a layer; name a folder and its package after what they are", name)
		}
	}
	if strings.HasSuffix(file.path, "_test.go") || slices.Contains(folders, "internal") ||
		slices.Contains(publicPackages(), dir) {
		return ""
	}
	return "a production package outside internal/ that is not a pinned public package of the library"
}

// loadLayout returns every Go file of the embedded module tree, tests included, with its package name. The go tool
// builds nothing under testdata, so the walk skips it.
func loadLayout(t *testing.T) []layoutFile {
	t.Helper()
	var files []layoutFile
	err := fs.WalkDir(moduleSource, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		src, err := fs.ReadFile(moduleSource, name)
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

// layoutViolations returns files that break the layout, one deliberate break each.
func layoutViolations() []layoutFile {
	return []layoutFile{
		{path: "extra/extra.go", pkg: "extra"},
		{path: "pkg/extra/extra.go", pkg: "extra"},
		{path: "bddsuite/helpers/helpers.go", pkg: "helpers"},
		{path: "library.go", pkg: "library"},
		{path: "domain/model.go", pkg: "domain"},
		{path: "internal/domain/model.go", pkg: "domain"},
		{path: "internal/application/usecase.go", pkg: "application"},
		{path: "bddsuite/adapters/adapter.go", pkg: "adapters"},
		{path: "internal/adapters/inbound/server_test.go", pkg: "inbound_test"},
		{path: "internal/outbound/client.go", pkg: "outbound"},
		{path: "internal/model/model.go", pkg: "domain"},
	}
}

// layoutAllowed returns files that the layout accepts.
func layoutAllowed() []layoutFile {
	return []layoutFile{
		{path: "bddsuite/source.go", pkg: "bddsuite"},
		{path: "internal/tool/tool.go", pkg: "tool"},
		{path: "internal/tool/nested/nested.go", pkg: "nested"},
		{path: "behaviour/unit/suite_test.go", pkg: "unit_test"},
		{path: "layout_test.go", pkg: "retrievertestkit_test"},
	}
}

// TestLayoutRulesCatchViolations keeps the red case of the layout test executable: each fixture is a file out of place,
// and the check must name it.
func TestLayoutRulesCatchViolations(t *testing.T) {
	t.Parallel()
	for _, fixture := range layoutViolations() {
		t.Run(fixture.path, func(t *testing.T) {
			t.Parallel()
			if placeReason(fixture) == "" {
				t.Fatalf("the check accepted a file out of place: %+v", fixture)
			}
		})
	}
	t.Run("a pinned public package with no production file", func(t *testing.T) {
		t.Parallel()
		if got := checkLayout(nil); len(got) != len(publicPackages()) {
			t.Fatalf("each pinned package with no production file must fail once, got %q", got)
		}
	})
}

// TestLayoutRulesAllowTheLayout checks that the rules accept each place the layout gives a file.
func TestLayoutRulesAllowTheLayout(t *testing.T) {
	t.Parallel()
	for _, fixture := range layoutAllowed() {
		t.Run(fixture.path, func(t *testing.T) {
			t.Parallel()
			if reason := placeReason(fixture); reason != "" {
				t.Fatalf("the check refused %+v: %s", fixture, reason)
			}
		})
	}
}
