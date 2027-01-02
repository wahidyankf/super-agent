package connectorspec

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"maps"
	"slices"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"
)

// bundledSpecs is the tree of the embedded bundled specs. E9 carries no spec yet, so the tree holds only the note of
// the folder; the ports add one spec file per bundled kind. The embedded bytes come from go:embed, so no file, flag,
// or catalog field reaches the exception of ParseBundled.
//
//go:embed bundled
var bundledSpecs embed.FS

// Rules of the embedded set. They are fixed words, so the text never names a value.
const (
	ruleKindShadow        = "shadows a bundled spec"
	ruleBundledUnreadable = "could not be read"
	ruleBundledMissing    = "leaves a row of the kind without an operation"
)

// LoadBundled loads the embedded bundled specs in name order, and it builds the set the run registers for them. E9
// carries no spec, so it loads an empty set.
func LoadBundled() (Set, error) {
	return loadBundledFrom(bundledSpecs, "bundled")
}

// loadBundledFrom reads the bundled specs of one file system, so tests feed it in-memory files. The embedded tree is
// compiled in; a failure to read it breaks the build invariant and stops start-up.
func loadBundledFrom(fsys fs.FS, dir string) (Set, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return Set{}, &Error{File: dir, Rule: ruleBundledUnreadable, Path: ""}
	}
	var files []specfolder.File
	for _, entry := range entries {
		if !isBundledSpecName(entry.Name()) {
			continue
		}
		data, err := fs.ReadFile(fsys, dir+"/"+entry.Name())
		if err != nil {
			return Set{}, &Error{File: entry.Name(), Rule: ruleBundledUnreadable, Path: ""}
		}
		sum := sha256.Sum256(data)
		files = append(files, specfolder.File{Name: entry.Name(), Data: data, Digest: hex.EncodeToString(sum[:])})
	}
	return loadBundled(files)
}

// isBundledSpecName reports whether a file name has the extension of a spec file.
func isBundledSpecName(name string) bool {
	return strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")
}

// loadBundled validates the bundled spec files and builds the set the run registers for them. Each file goes through
// ParseBundled, so a bundled kind keeps every rule of a user spec except the built-in kind. One file holds each
// bundled kind, so a spec may not claim a row another spec of the kind already claims: a second file of the kind is
// refused, and a repeated claim inside one file never leaves ParseBundled. The claimed operations of each kind cover
// every read row of that kind in the built-in catalog, so the catalog row stays the single source of each surface. A
// bundled kind is a built-in kind, which every user set registers, so the set needs no row of its own.
func loadBundled(files []specfolder.File) (Set, error) {
	set := Set{
		Digests:    map[string]string{},
		Specs:      nil,
		Kinds:      contract.KindSet{},
		Operations: operations.Catalog{},
		CLIRows:    nil,
	}
	var defs []contract.KindDefinition
	var models []*spec.Spec
	names := make([]string, 0, len(files))
	for _, file := range files {
		res := spec.ParseBundled(file.Data)
		if !res.Valid() {
			first := res.Findings[0]
			return Set{}, &Error{File: file.Name, Path: first.Path, Rule: first.Rule}
		}
		model := res.Spec
		if _, taken := set.Digests[model.Kind]; taken {
			return Set{}, &Error{File: file.Name, Path: kindPath, Rule: ruleKindDuplicate}
		}
		if _, err := contract.BuiltinKinds().Kind(model.Kind); err != nil {
			defs = append(defs, contract.KindDefinition{
				Name:         model.Kind,
				UsesIdentity: model.Auth.Type == "basic",
				Display:      "",
			})
		}
		set.Specs = append(set.Specs, Spec{
			File:   file.Name,
			Digest: file.Digest,
			Model:  model,
			Kind:   contract.SourceKind{},
		})
		set.Digests[model.Kind] = file.Digest
		models = append(models, model)
		names = append(names, file.Name)
	}
	set.Kinds = kindSet(defs)
	for i := range set.Specs {
		set.Specs[i].Kind = mustKind(set.Kinds, set.Specs[i].Model.Kind)
	}
	set.Operations = buildCatalog(set.Kinds, nil)
	if err := checkBundledCoverage(names, models, set.Kinds); err != nil {
		return Set{}, err
	}
	return set, nil
}

// unclaimedChangeRows are the Outline change rows that no bundled operation claims. Pull request 17 claimed every
// change row, so the set is empty; the Outline gateway runs every claimed change row on the engine. The set stays, so
// a future port that cannot claim a row names it here instead of silently dropping it, and the coverage test names
// the set exactly.
//
//nolint:gochecknoglobals // the documented set of unclaimed rows, which only the coverage check reads.
var unclaimedChangeRows = map[string]bool{}

// checkBundledCoverage refuses a bundled kind that leaves a catalog row of the kind without an operation, except for
// the documented unclaimed change rows. The rows come from the built-in catalog in catalog order, and the first file
// of the kind answers for the gap, so the text names no value and stays put while rows move. Pull request 17 claims
// every Outline row, so the unclaimed set is empty.
func checkBundledCoverage(names []string, models []*spec.Spec, kinds contract.KindSet) *Error {
	claimed := map[string]map[string]bool{}
	first := map[string]string{}
	for f, model := range models {
		if _, ok := claimed[model.Kind]; !ok {
			claimed[model.Kind] = map[string]bool{}
			first[model.Kind] = names[f]
		}
		for _, op := range model.Operations {
			if op.CatalogID != "" {
				claimed[model.Kind][op.CatalogID] = true
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(claimed)) {
		for _, row := range operations.RowsOf(mustKind(kinds, kind)) {
			if !claimed[kind][string(row.ID)] && !unclaimedChangeRows[string(row.ID)] {
				return &Error{File: first[kind], Rule: ruleBundledMissing, Path: ""}
			}
		}
	}
	return nil
}

// Merge joins the user-folder set with the embedded bundled set. A user spec whose kind the embedded set claims
// stops start-up, because the embedded bytes are the source for that kind. Otherwise the merged set holds every
// spec of both sets: the embedded specs claim built-in kinds, which the user set registers with its rows, so the
// merged set keeps the user's kinds, rows, and command rows, and adds the bundled specs and digests.
func Merge(user, bundled Set) (Set, error) {
	claimed := make(map[string]bool, len(bundled.Specs))
	for _, sp := range bundled.Specs {
		claimed[sp.Model.Kind] = true
	}
	for _, sp := range user.Specs {
		if claimed[sp.Model.Kind] {
			return Set{}, &Error{File: sp.File, Path: kindPath, Rule: ruleKindShadow}
		}
	}
	out := Set{
		Specs:      append(append([]Spec{}, user.Specs...), bundled.Specs...),
		Kinds:      user.Kinds,
		Operations: user.Operations,
		CLIRows:    append([]operations.Row{}, user.CLIRows...),
		Digests:    maps.Clone(user.Digests),
	}
	maps.Copy(out.Digests, bundled.Digests)
	return out, nil
}
