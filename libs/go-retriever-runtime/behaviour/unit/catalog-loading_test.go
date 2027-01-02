package unit_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing/fstest"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
)

// outlineDocsYAML is a valid catalog with one outline source named docs.
const outlineDocsYAML = `version: 1
sources:
  - id: docs
    kind: outline
    endpoint: https://docs.example.test
    credential_env: EXAMPLE_OUTLINE_API_KEY
`

// specDigest is the digest of the loaded spec file in these bindings. A pin is compared with the text, so no real hash
// is needed.
const specDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// catalogCase is the catalog file that a scenario prepared, and what its load gave back.
type catalogCase struct {
	// The loader as prepared. Without a file in folder, the catalog file is absent.
	path    string
	folder  fstest.MapFS
	kinds   contract.KindSet
	digests map[string]string

	// What the Given put in the file: a value that no error may hold, and the plugin path of a source.
	value      string
	pluginPath string

	// What the When got back.
	loader *catalog.Loader
	loaded contract.Catalog
	pinned map[string]bool
}

// newCatalogCase returns the absent catalog file /work/sources.yml with the built-in kinds.
func newCatalogCase() catalogCase {
	return catalogCase{path: "/work/sources.yml", folder: fstest.MapFS{}, kinds: contract.BuiltinKinds()}
}

// write puts content in the catalog file.
func (c *catalogCase) write(content string) {
	c.folder = fileSet(map[string]string{path.Base(c.path): content})
}

// newLoader returns the loader of the prepared file, which reads the in-memory folder.
func (c *catalogCase) newLoader() (*catalog.Loader, error) {
	return catalog.NewWithFiles(c.path, catalog.Files{FS: c.folder, SameFile: sameByName}, c.kinds)
}

// padToSize returns the catalog with a YAML comment that fills it to exactly size bytes. A comment is ignored by the
// parser, so the catalog keeps its one source.
func padToSize(yaml string, size int) string {
	base := yaml + "# "
	return base + strings.Repeat("x", size-len(base))
}

// specKind returns the built-in kinds plus one spec kind, which a loaded spec file registers.
func specKind(name string) (contract.KindSet, error) {
	return contract.NewKindSet(
		contract.KindDefinition{Name: "outline", Display: "Outline", UsesIdentity: false},
		contract.KindDefinition{Name: "kiwi", Display: "Kiwi", UsesIdentity: false},
		contract.KindDefinition{Name: "jira", Display: "Jira", UsesIdentity: true},
		contract.KindDefinition{Name: name, Display: "", UsesIdentity: false},
	)
}

// specSourceYAML returns a catalog with one source of the spec kind that pins the given spec_sha256 value.
func specSourceYAML(kind, pin string) string {
	return `version: 1
sources:
  - id: wiki
    kind: ` + kind + `
    endpoint: https://wiki.example.test
    credential_env: EXAMPLE_ACME_API_KEY
    spec_sha256: ` + pin + `
`
}

// outlineYAML returns a catalog with one outline source of the ID and credential variable given, plus the lines of rest.
func outlineYAML(id, credential, rest string) string {
	return `version: 1
sources:
  - id: ` + id + `
    kind: outline
    endpoint: https://docs.example.test
    credential_env: ` + credential + `
` + rest
}

// pluginYAML returns a catalog with one outline source that has a plugin block of the path and digest given.
func pluginYAML(id, pluginPath, digest string) string {
	return outlineYAML(id, "EXAMPLE_OUTLINE_API_KEY", `    plugin:
      path: `+pluginPath+`
      sha256: `+digest+`
`)
}

func (w *world) registerCatalogSteps(bind *bddsuite.Binder) {
	w.registerCatalogFileGivens(bind)
	w.registerCatalogPinGivens(bind)
	w.registerCatalogSourceGivens(bind)
	w.registerCatalogWhens(bind)
	w.registerCatalogRefusals(bind)
	w.registerCatalogResults(bind)
}

func (w *world) registerCatalogFileGivens(bind *bddsuite.Binder) {
	bind.Given(`^no catalog file at the path "([^"]*)"$`, func(file string) { w.catalog.path = file })
	bind.Given(`^a catalog file with two outline sources "([^"]*)" and "([^"]*)"$`, w.twoOutlineSources)
	bind.Given(`^the catalog path "([^"]*)" that is a "([^"]*)"$`, w.catalogPathThatIs)
	bind.Given(`^the catalog path "([^"]*)"$`, func(file string) { w.catalog.path = file })
	bind.Given(`^a catalog file of "(\d+)" bytes$`, func(size int) {
		w.catalog.write(padToSize(outlineDocsYAML, size))
	})
	bind.Given(`^a catalog file with a source that holds the field "([^"]*)" with the value "([^"]*)"$`,
		func(field, value string) {
			w.catalog.value = value
			w.catalog.write(outlineDocsYAML + "    " + field + ": " + value + "\n")
		})
	bind.Given(`^a catalog file that "([^"]*)"$`, w.catalogThat)
	bind.Given(`^a catalog file with the version (\d+)$`, func(version string) {
		w.catalog.write(strings.Replace(outlineDocsYAML, "version: 1", "version: "+version, 1))
	})
	bind.Given(`^a catalog file with two YAML documents$`, func() {
		w.catalog.write(outlineDocsYAML + "---\nversion: 1\n")
	})
	bind.Given(`^a catalog file with the kind "([^"]*)"$`, func(kind string) {
		w.catalog.value = kind
		w.catalog.write(strings.Replace(outlineDocsYAML, "kind: outline", "kind: "+kind, 1))
	})
}

func (w *world) registerCatalogPinGivens(bind *bddsuite.Binder) {
	bind.Given(`^a catalog with the spec kind "([^"]*)" whose source pins the spec digest of the loaded spec file$`,
		func(kind string) error { return w.specSourcePins(kind, specDigest) })
	bind.Given(`^a catalog with the spec kind "([^"]*)" whose source pins a digest that differs from the loaded spec file$`,
		func(kind string) error { return w.specSourcePins(kind, strings.Repeat("b", 64)) })
	bind.Given(`^a catalog with the spec kind "([^"]*)" whose source pins the value "([^"]*)"$`, w.specSourcePins)
	bind.Given(`^a catalog with the outline source "([^"]*)" that pins a spec digest$`, func(id string) {
		w.catalog.digests = map[string]string{"acme": specDigest}
		w.catalog.write(outlineYAML(id, "EXAMPLE_OUTLINE_API_KEY", "    spec_sha256: "+specDigest+"\n"))
	})
	bind.Given(`^a catalog with two sources of the spec kind "([^"]*)", one pinning its spec and one not$`,
		w.twoSpecSourcesOnePins)
	bind.Given(`^a catalog with no source of the spec kind "([^"]*)"$`, func(kind string) error {
		w.catalog.write(outlineDocsYAML)
		return w.useSpecKind(kind)
	})
}

func (w *world) registerCatalogSourceGivens(bind *bddsuite.Binder) {
	bind.Given(`^a catalog file with one source of the kind "([^"]*)" and a kind set of outline and kiwi only$`,
		w.sourceOfAnUnregisteredKind)
	bind.Given(`^a catalog with the outline source "([^"]*)" that has a plugin block with the absolute path `+
		`"([^"]*)" and a valid pin, and the outline source "([^"]*)" with no plugin block$`, w.onePluginSourceAndOnePlain)
	bind.Given(`^a catalog with the outline source "([^"]*)" whose plugin block "has the relative path "([^"]*)""$`,
		func(id, relative string) { w.catalog.write(pluginYAML(id, relative, strings.Repeat("c", 64))) })
	bind.Given(`^a catalog with the outline source "([^"]*)" whose plugin block "has a pin of (\d+) hex characters"$`,
		func(id string, digits int) {
			w.catalog.write(pluginYAML(id, "/opt/retriever/plugins/example", strings.Repeat("c", digits)))
		})
	bind.Given(`^a profile "([^"]*)" catalog with the outline source "([^"]*)" whose credential is "([^"]*)"$`,
		func(profile, id, credential string) {
			w.catalog.path = "/profiles/" + profile + "/sources.yml"
			w.catalog.write(outlineYAML(id, credential, ""))
		})
	bind.Given(`^a catalog with the outline source "([^"]*)" whose credential is "([^"]*)"$`,
		func(id, credential string) { w.catalog.write(outlineYAML(id, credential, "")) })
	bind.Given(`^a catalog with two jira sources on the host "([^"]*)" that share the identity "([^"]*)"$`,
		w.twoJiraSources)
}

func (w *world) registerCatalogWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller loads the catalog$`, func() error { return w.load("") })
	bind.When(`^the caller loads the catalog with no profile$`, func() error { return w.load("") })
	bind.When(`^the caller loads the catalog for the profile "([^"]*)"$`, w.load)
	bind.When(`^the caller loads the catalog with the spec digests$`, func() error {
		if len(w.catalog.digests) == 0 {
			return errors.New("the scenario prepared no spec digest")
		}
		return w.load("")
	})
	bind.When(`^the caller makes the loader for the path$`, func() {
		w.catalog.loader, w.err = w.catalog.newLoader()
	})
	bind.When(`^the caller reads the pinned kinds after the load$`, func() error {
		if err := w.load(""); err != nil {
			return err
		}
		w.catalog.pinned = w.catalog.loader.PinnedKinds()
		return w.succeeded()
	})
}

func (w *world) registerCatalogRefusals(bind *bddsuite.Binder) {
	bind.Then(`^the call returns the error "(.*)" and no catalog$`, func(message string) error {
		return errors.Join(holds(w.err, message), w.noCatalog())
	})
	bind.Then(`^the call returns the error "([^"]*)" and no loader$`, w.refusesTheLoader)
	bind.Then(`^the call returns the error "(.*)" and the value is not in the error$`, func(message string) error {
		// A step line keeps the backslash that a feature file writes before a quote.
		return errors.Join(holds(w.err, strings.ReplaceAll(message, `\"`, `"`)), omits(w.err, w.catalog.value))
	})
	bind.Then(`^the call returns an error that states "([^"]*)" and no catalog$`, func(rule string) error {
		return errors.Join(holds(w.err, rule), w.noCatalog())
	})
	bind.Then(`^the call returns the unknown source kind error and no catalog$`, w.refusesTheUnknownKind)
	bind.Then(`^the call fails with the code "([^"]*)" and no catalog$`, w.refusesThePinWithCode)
	bind.Then(`^the call returns an error and no catalog$`, func() error {
		if w.err == nil {
			return errors.New("load error = nil, want the catalog refused")
		}
		return w.noCatalog()
	})
	bind.Then(`^the call returns an error and the error text does not hold "([^"]*)"$`, func(value string) error {
		return omits(w.err, value)
	})
}

func (w *world) registerCatalogResults(bind *bddsuite.Binder) {
	bind.Then(`^the catalog holds the sources "([^"]*)" and "([^"]*)" and no other$`, func(first, second string) error {
		return w.holdsSources(first + "," + second)
	})
	bind.Then(`^the catalog holds the source "([^"]*)"$`, w.holdsSources)
	bind.Then(`^the catalog holds the source$`, func() error { return w.holdsCount(1) })
	bind.Then(`^the catalog holds the two sources$`, func() error { return w.holdsCount(2) })
	bind.Then(`^the result is "the catalog is loaded"$`, func() error { return w.holdsCount(1) })
	bind.Then(`^the result is "the call returns an error that states "([^"]*)""$`, func(rule string) error {
		return holds(w.err, rule)
	})
	bind.Then(`^the kind "([^"]*)" is not pinned$`, func(kind string) error {
		if w.catalog.pinned == nil {
			return errors.New("the pinned kinds were not read")
		}
		if w.catalog.pinned[kind] {
			return fmt.Errorf("%s is pinned, want it not pinned", kind)
		}
		return nil
	})
	bind.Then(`^"([^"]*)" has a plugin and "([^"]*)" has none$`, w.hasAPluginOnlyOn)
}

func (w *world) twoOutlineSources(first, second string) {
	w.catalog.write(outlineYAML(first, "EXAMPLE_OUTLINE_API_KEY", `  - id: `+second+`
    kind: outline
    endpoint: https://wiki.example.test
    credential_env: EXAMPLE_WIKI_API_KEY
`))
}

func (w *world) catalogPathThatIs(file, kind string) error {
	mode, err := modeOf(kind)
	if err != nil {
		return err
	}
	w.catalog.path = file
	w.catalog.folder = fstest.MapFS{path.Base(file): &fstest.MapFile{Mode: mode}}
	return nil
}

// modeOf returns the file mode of the thing that a feature file names at a path.
func modeOf(kind string) (fs.FileMode, error) {
	switch kind {
	case "symbolic link":
		return fs.ModeSymlink, nil
	case "folder":
		return fs.ModeDir, nil
	default:
		return 0, fmt.Errorf("unknown kind of path %q", kind)
	}
}

func (w *world) catalogThat(problem string) error {
	contents := map[string]string{
		"is not valid YAML":      "version: [1\n",
		"holds an unknown field": outlineDocsYAML + "unknown: 1\n",
		"holds a repeated field": "version: 1\nversion: 1\nsources: []\n",
	}
	content, known := contents[problem]
	if !known {
		return fmt.Errorf("unknown problem %q", problem)
	}
	w.catalog.write(content)
	return nil
}

func (w *world) useSpecKind(kind string) error {
	kinds, err := specKind(kind)
	if err != nil {
		return fmt.Errorf("make the kind set: %w", err)
	}
	w.catalog.kinds = kinds
	return nil
}

func (w *world) specSourcePins(kind, pin string) error {
	w.catalog.digests = map[string]string{kind: specDigest}
	w.catalog.write(specSourceYAML(kind, pin))
	return w.useSpecKind(kind)
}

func (w *world) twoSpecSourcesOnePins(kind string) error {
	w.catalog.digests = map[string]string{kind: specDigest}
	w.catalog.write(`version: 1
sources:
  - id: wiki-a
    kind: ` + kind + `
    endpoint: https://wiki-a.example.test
    credential_env: EXAMPLE_ACME_A_API_KEY
    spec_sha256: ` + specDigest + `
  - id: wiki-b
    kind: ` + kind + `
    endpoint: https://wiki-b.example.test
    credential_env: EXAMPLE_ACME_B_API_KEY
`)
	return w.useSpecKind(kind)
}

func (w *world) sourceOfAnUnregisteredKind(kind string) error {
	kinds, err := contract.NewKindSet(
		contract.KindDefinition{Name: "outline", Display: "Outline", UsesIdentity: false},
		contract.KindDefinition{Name: "kiwi", Display: "Kiwi", UsesIdentity: false},
	)
	if err != nil {
		return fmt.Errorf("make the kind set: %w", err)
	}
	w.catalog.kinds = kinds
	w.catalog.write(strings.Replace(outlineDocsYAML, "kind: outline", "kind: "+kind, 1))
	return nil
}

func (w *world) onePluginSourceAndOnePlain(withPlugin, pluginPath, plain string) {
	w.catalog.pluginPath = pluginPath
	w.catalog.write(pluginYAML(withPlugin, pluginPath, strings.Repeat("c", 64)) + `  - id: ` + plain + `
    kind: outline
    endpoint: https://wiki.example.test
    credential_env: EXAMPLE_WIKI_API_KEY
`)
}

func (w *world) twoJiraSources(host, identity string) {
	source := func(id string) string {
		return `  - id: ` + id + `
    kind: jira
    endpoint: https://` + host + `
    credential_env: EXAMPLE_JIRA_API_KEY
    identity_env: ` + identity + `
`
	}
	w.catalog.write("version: 1\nsources:\n" + source("jira-a") + source("jira-b"))
}

// load loads the prepared catalog for the profile, which is empty for a run with no profile.
func (w *world) load(profile string) error {
	loader, err := w.catalog.newLoader()
	if err != nil {
		return fmt.Errorf("make the loader: %w", err)
	}
	w.catalog.loader = loader.WithSpecDigests(w.catalog.digests).WithProfile(profile)
	w.catalog.loaded, w.err = w.catalog.loader.Load()
	return nil
}

func (w *world) noCatalog() error {
	if count := len(w.catalog.loaded.All()); count != 0 {
		return fmt.Errorf("catalog holds %d sources, want none", count)
	}
	return nil
}

func (w *world) refusesTheLoader(message string) error {
	if w.catalog.loader != nil {
		return fmt.Errorf("loader = %v, want none", w.catalog.loader)
	}
	return exactly(w.err, message)
}

func (w *world) refusesTheUnknownKind() error {
	if _, ok := errors.AsType[contract.UnknownKindError](w.err); !ok {
		return fmt.Errorf("error = %w, want the unknown source kind error", w.err)
	}
	return w.noCatalog()
}

func (w *world) refusesThePinWithCode(code string) error {
	pin, ok := errors.AsType[catalog.PinMismatchError](w.err)
	if !ok {
		return fmt.Errorf("error = %w, want the spec pin mismatch", w.err)
	}
	if pin.Code() != code {
		return fmt.Errorf("code = %q, want %q", pin.Code(), code)
	}
	return w.noCatalog()
}

// holdsCount reports whether the load gave a catalog of count sources.
func (w *world) holdsCount(count int) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if got := len(w.catalog.loaded.All()); got != count {
		return fmt.Errorf("catalog holds %d sources, want %d", got, count)
	}
	return nil
}

// holdsSources reports whether the load gave a catalog of exactly the IDs in list, which commas separate.
func (w *world) holdsSources(list string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	ids := make([]string, 0, len(w.catalog.loaded.All()))
	for _, source := range w.catalog.loaded.All() {
		ids = append(ids, source.ID().String())
	}
	if got := strings.Join(ids, ","); got != list {
		return fmt.Errorf("sources = %q, want %q and no other", got, list)
	}
	return nil
}

func (w *world) hasAPluginOnlyOn(withPlugin, plain string) error {
	if err := w.holdsSources(withPlugin + "," + plain); err != nil {
		return err
	}
	plugins := map[string]string{}
	for _, source := range w.catalog.loaded.All() {
		plugins[source.ID().String()] = source.Plugin().Path()
	}
	if w.catalog.pluginPath == "" || plugins[withPlugin] != w.catalog.pluginPath {
		return fmt.Errorf("%s plugin = %q, want the enabled plugin", withPlugin, plugins[withPlugin])
	}
	if plugins[plain] != "" {
		return fmt.Errorf("%s plugin = %q, want none", plain, plugins[plain])
	}
	return nil
}
