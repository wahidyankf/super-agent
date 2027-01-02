// Package catalog loads the sources catalog, a YAML file the user names with --catalog, RETRIEVER_CATALOG, or a
// sources.yml in the working directory or the user configuration folder (see the configpaths package). The file is the
// whole catalog. A missing file is an error: the tool never invents a source.
//
// The YAML types never leave this package. Every error text names the rule that broke and never a value, because a
// catalog may hold a key pasted by mistake.
package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

// maxBytes caps the catalog file size.
const maxBytes = 64 << 10

// accessRemovedRule is the rule of a catalog that still holds the access key, which the access levels replaced. It names
// the key, a fixed word, and never the value the key holds. A catalog with the key fails at load, so the key is never
// silently accepted and ignored.
const accessRemovedRule = "unknown field \"access\": the access level was removed; remove the key and limit the source's API token instead"

// schemaVersion is the only catalog version this code reads.
const schemaVersion = 1

// Files are the file calls a load makes. FS holds the catalog file, which the loader names by the base of its path, so FS
// is the folder that holds it. The composition root passes os.DirFS of that folder; a unit test passes an in-memory
// fs.FS, so the load reads no disk. SameFile reports whether two descriptions are the same file.
type Files struct {
	FS       fs.FS
	SameFile func(a, b fs.FileInfo) bool
}

// Loader implements ports.CatalogLoader over one catalog file. It accepts the kinds of its kind set and no other.
type Loader struct {
	path    string
	files   Files
	kinds   contract.KindSet
	digests map[string]string
	pinned  map[string]bool
	// profile is the active profile name, or "" for the single catalog. A profile run refuses a credential or
	// identity name that does not start with the profile prefix, so two profiles cannot name one variable.
	profile string
}

var _ ports.CatalogLoader = (*Loader)(nil)

// SpecPinCode is the stable code of a catalog source whose spec_sha256 pin does not match the loaded spec file. The code
// is fixed, so a caller can test it without reading the text.
const SpecPinCode = "retriever.connector.spec_pin_mismatch"

// PinMismatchError reports a source whose spec_sha256 pin differs from the bytes of the loaded spec file. Its text names
// the source and the field, never a value. Code returns SpecPinCode, the stable code of the failure.
type PinMismatchError struct{}

// Error returns the rule that broke, in fixed words.
func (PinMismatchError) Error() string { return "does not match the loaded spec file" }

// Code returns SpecPinCode.
func (PinMismatchError) Code() string { return SpecPinCode }

// ErrorCode returns SpecPinCode too, so the CLI reports the pin failure with its own stable code, whatever command runs.
func (PinMismatchError) ErrorCode() string { return SpecPinCode }

// errPinNotSpecKind reports a spec_sha256 pin on a source whose kind is not a loaded spec kind.
var errPinNotSpecKind = errors.New("only for a spec kind")

// errPinFormat reports a pin that is not 64 lower-case hexadecimal characters.
var errPinFormat = errors.New("must be 64 lower-case hex characters")

// errProfilePrefix reports a credential or identity name of a profile catalog that does not start with the profile
// prefix. The text states the rule and never the name, because a name may sit beside a pasted key.
var errProfilePrefix = errors.New("must start with the profile prefix")

// profilePrefix returns the required prefix of a credential or identity name of the profile: the profile name in upper
// case, with hyphens as underscores, followed by an underscore. The profile work uses WORK_.
func profilePrefix(profile string) string {
	return strings.ToUpper(strings.ReplaceAll(profile, "-", "_")) + "_"
}

// sha256Hex is the shape of a SHA-256 digest in lower-case hexadecimal.
var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// WithSpecDigests returns the loader with the digests of the loaded spec files, one per spec kind, each the lower-case hex
// SHA-256 of the bytes that were parsed. A source may pin a spec_sha256 only when its kind has a digest here, and the pin
// must equal that digest. The map is read, never changed, and a nil map means no spec kind is loaded.
func (l *Loader) WithSpecDigests(digests map[string]string) *Loader {
	l.digests = digests
	return l
}

// WithProfile returns the loader for a run of the named profile. A profile run refuses a credential_env or identity_env
// name that does not start with the upper-case profile prefix, such as WORK_ for the work profile, with hyphens as
// underscores. The empty name keeps the single-catalog behavior: no prefix is required.
func (l *Loader) WithProfile(name string) *Loader {
	l.profile = name
	return l
}

// checkPin checks the spec_sha256 pin of a source of kind against the digests of the loaded spec files.
func checkPin(pin string, kind contract.SourceKind, digests map[string]string) error {
	digest, isSpec := digests[kind.String()]
	if !isSpec {
		return errPinNotSpecKind
	}
	if !sha256Hex.MatchString(pin) {
		return errPinFormat
	}
	if pin != digest {
		return PinMismatchError{}
	}
	return nil
}

// errRelativeCatalogPath refuses a catalog path that is not absolute.
var errRelativeCatalogPath = errors.New("the catalog path must be absolute")

// NewWithFiles returns a loader for the catalog file at path that makes its file calls through files. path must be
// absolute. A source names a kind of kinds, the set the composition root registered, and no other kind loads.
func NewWithFiles(path string, files Files, kinds contract.KindSet) (*Loader, error) {
	if !filepath.IsAbs(path) {
		return nil, errRelativeCatalogPath
	}
	return &Loader{path: path, files: files, kinds: kinds, digests: nil, pinned: nil, profile: ""}, nil
}

// Load reads the catalog file once. A missing file, a file that is not a regular file, a file that is too large, and a
// file that is invalid each return a contract.CatalogError.
func (l *Loader) Load() (contract.Catalog, error) {
	l.pinned = map[string]bool{}
	data, found, err := l.read()
	if err != nil {
		return contract.Catalog{}, err
	}
	if !found {
		return contract.Catalog{}, catalogCause("not found: set --catalog or RETRIEVER_CATALOG, or create ./sources.yml", contract.ErrCatalogMissing)
	}
	return parse(data, l.kinds, l.digests, l.pinned, l.profile)
}

// PinnedKinds returns the spec kinds that the last Load found pinned: a kind counts only when every source of that kind
// pins its spec with spec_sha256. A kind with no source is not pinned. The map is a copy, so a caller may change it.
func (l *Loader) PinnedKinds() map[string]bool {
	out := make(map[string]bool, len(l.pinned))
	maps.Copy(out, l.pinned)
	return out
}

// read returns the file bytes and whether the file exists. A missing file returns false with no error.
func (l *Loader) read() ([]byte, bool, error) {
	name := filepath.Base(l.path)
	info, err := fs.Lstat(l.files.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, catalogErr("could not check the file")
	}
	if !info.Mode().IsRegular() {
		return nil, false, catalogErr("must be a regular file, not a symlink or a folder")
	}
	catalogFile, err := l.files.FS.Open(name)
	if err != nil {
		return nil, false, catalogErr("could not open the file")
	}
	data, err := l.readOpened(catalogFile, info)
	if err = errors.Join(err, catalogFile.Close()); err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// readOpened reads the opened catalog file, after checking that it is still the file that info describes and that it
// holds at most maxBytes.
func (l *Loader) readOpened(catalogFile fs.File, info fs.FileInfo) ([]byte, error) {
	opened, err := catalogFile.Stat()
	if err != nil {
		return nil, catalogErr("could not check the file")
	}
	if !l.files.SameFile(info, opened) {
		return nil, catalogErr("changed while it was being opened")
	}
	data, err := io.ReadAll(io.LimitReader(catalogFile, maxBytes+1))
	if err != nil {
		return nil, catalogErr("could not read the file")
	}
	if len(data) > maxBytes {
		return nil, catalogErr("must be at most 64 KiB")
	}
	return data, nil
}

// fileDoc is the version 1 shape of the catalog file. Its fields are decoded and then checked by the domain.
type fileDoc struct {
	Version *int          `yaml:"version"`
	Sources []sourceEntry `yaml:"sources"`
}

// sourceEntry is one source as written.
type sourceEntry struct {
	ID            string   `yaml:"id"`
	Kind          string   `yaml:"kind"`
	Tags          []string `yaml:"tags"`
	Endpoint      string   `yaml:"endpoint"`
	CredentialEnv string   `yaml:"credential_env"`
	// IdentityEnv is the optional name of the variable that holds the source's e-mail address. A nil
	// pointer means the field is absent, which an empty value is not.
	IdentityEnv *string `yaml:"identity_env"`
	// SpecSHA256 is the optional pin of the spec file of a spec kind. A nil pointer means the field is absent. The
	// loader accepts it only for a kind with a loaded spec, and it must match that spec's digest.
	SpecSHA256 *string `yaml:"spec_sha256"`
	// Plugin is the optional pinned out-of-process program that serves the source. A nil pointer means the field is
	// absent, and the source is served by its kind's gateway with no process. A plugin is opt-in per source: only a
	// catalog source enables one, for that source only (threat P2).
	Plugin *pluginEntry `yaml:"plugin"`
}

// pluginEntry is the plugin block of one source as written: the absolute path of the program and the SHA-256 pin of
// the bytes the user approved. The host copies the file, hashes the copy, and runs the copy only when the hash
// equals the pin (threat P1).
type pluginEntry struct {
	Path   string `yaml:"path"`
	SHA256 string `yaml:"sha256"`
}

// parse decodes data strictly and maps it onto a contract.Catalog. Each source kind is resolved through kinds, and each
// spec_sha256 pin is checked against digests. pinned receives, for each kind, whether every source of that kind pins it.
// profile is the active profile name, or "" for the single catalog: a profile run refuses a credential or identity name
// that does not start with the profile prefix.
func parse(data []byte, kinds contract.KindSet, digests map[string]string, pinned map[string]bool, profile string) (contract.Catalog, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc fileDoc
	if err := dec.Decode(&doc); err != nil {
		// The access key was removed. A catalog that still names it is refused under its own rule, so the change is seen.
		if strings.Contains(err.Error(), "field access not found") {
			return contract.Catalog{}, catalogErr(accessRemovedRule)
		}
		return contract.Catalog{}, catalogErr("the file is not valid YAML, or it has an unknown or repeated field")
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return contract.Catalog{}, catalogErr("the file must hold one YAML document")
	}
	if doc.Version == nil || *doc.Version != schemaVersion {
		return contract.Catalog{}, catalogErr("version: must be 1")
	}
	list, err := toSources(doc.Sources, kinds, digests, pinned, profile)
	if err != nil {
		return contract.Catalog{}, err
	}
	cat, err := contract.NewCatalog(list)
	if err != nil {
		return contract.Catalog{}, catalogFault(err)
	}
	return cat, nil
}

// toSources maps each entry onto a source, in order, and records in pinned, for each kind, whether every source of
// that kind pins its spec.
func toSources(entries []sourceEntry, kinds contract.KindSet, digests map[string]string, pinned map[string]bool,
	profile string,
) ([]contract.Source, error) {
	list := make([]contract.Source, 0, len(entries))
	for i, entry := range entries {
		src, err := toSource(i+1, entry, kinds, digests, profile)
		if err != nil {
			return nil, err
		}
		list = append(list, src)
		name := src.Kind().String()
		pins := entry.SpecSHA256 != nil
		if seen, ok := pinned[name]; ok {
			pins = pins && seen
		}
		pinned[name] = pins
	}
	return list, nil
}

// toSource maps one entry onto the value objects. position is the 1-based source number used in the error text, kind
// is resolved through kinds, and profile is the active profile name, or "" for the single catalog.
func toSource(position int, entry sourceEntry, kinds contract.KindSet, digests map[string]string, profile string) (contract.Source, error) {
	ident, err := contract.NewSourceID(entry.ID)
	if err != nil {
		return contract.Source{}, fieldErr(position, "id", err)
	}
	kind, err := kinds.Kind(entry.Kind)
	if err != nil {
		return contract.Source{}, fieldErr(position, "kind", err)
	}
	tags, err := contract.NewTagSet(entry.Tags...)
	if err != nil {
		return contract.Source{}, fieldErr(position, "tags", err)
	}
	endpoint, err := contract.NewEndpoint(entry.Endpoint)
	if err != nil {
		if errors.Is(err, contract.ErrHTTPSRequired) {
			// A plain HTTP endpoint is refused at load, before any request, under the kind's own code.
			err = contract.KindError{Kind: kind, Err: err}
		}
		return contract.Source{}, fieldErr(position, "endpoint", err)
	}
	credential, err := contract.NewCredentialRef(entry.CredentialEnv)
	if err != nil {
		return contract.Source{}, fieldErr(position, "credential_env", err)
	}
	if !inProfile(entry.CredentialEnv, profile) {
		return contract.Source{}, fieldErr(position, "credential_env", errProfilePrefix)
	}
	return withOptionalFields(position, entry, contract.NewSource(ident, kind, tags, endpoint, credential), digests, profile)
}

// inProfile reports whether a credential or identity name fits the active profile: any name does in the single
// catalog, and in a profile run the name starts with the profile prefix.
func inProfile(name, profile string) bool {
	return profile == "" || strings.HasPrefix(name, profilePrefix(profile))
}

// withOptionalFields adds the optional fields of an entry to its source: the identity, the spec pin, and the plugin.
// A nil pointer means the field is absent; an empty value is a name that fails its rule.
func withOptionalFields(position int, entry sourceEntry, src contract.Source, digests map[string]string,
	profile string,
) (contract.Source, error) {
	if entry.IdentityEnv != nil {
		identity, err := contract.NewIdentityRef(*entry.IdentityEnv)
		if err != nil {
			return contract.Source{}, fieldErr(position, "identity_env", err)
		}
		if !inProfile(*entry.IdentityEnv, profile) {
			return contract.Source{}, fieldErr(position, "identity_env", errProfilePrefix)
		}
		src = src.WithIdentity(identity)
	}
	if entry.SpecSHA256 != nil {
		if err := checkPin(*entry.SpecSHA256, src.Kind(), digests); err != nil {
			return contract.Source{}, fieldErr(position, "spec_sha256", err)
		}
	}
	if entry.Plugin != nil {
		ref, err := contract.NewPluginRef(entry.Plugin.Path, entry.Plugin.SHA256)
		if err != nil {
			return contract.Source{}, fieldErr(position, "plugin", err)
		}
		src = src.WithPlugin(ref)
	}
	return src, nil
}

// catalogErr returns the safe catalog error with a rule that names no value. The text never holds the file path, which
// may name a personal folder.
func catalogErr(rule string) error {
	return contract.CatalogError{Message: "sources catalog: " + rule, Cause: nil}
}

// catalogCause returns the safe catalog error with the typed rule that broke as its cause, so the failure code can name
// the kind and the reason. The rule text stays the same as catalogErr's.
func catalogCause(rule string, cause error) error {
	return contract.CatalogError{Message: "sources catalog: " + rule, Cause: cause}
}

// fieldErr reports one source field that broke its rule.
func fieldErr(position int, field string, err error) error {
	return catalogCause(fmt.Sprintf("source %d %s: %s", position, field, fieldRule(err)), err)
}

// catalogFault maps a domain invariant failure onto the safe catalog error.
func catalogFault(err error) error {
	var fault contract.SourceFault
	switch {
	case errors.As(err, &fault):
		return catalogCause(fmt.Sprintf("source %d %s: %s", fault.Position, fault.Field, invariantRule(fault.Err)), fault)
	case errors.Is(err, contract.ErrEmptyCatalog):
		return catalogErr("sources: " + contract.ErrEmptyCatalog.Error())
	case errors.Is(err, contract.ErrTooManySources):
		return catalogErr("sources: " + contract.ErrTooManySources.Error())
	}
	return catalogErr("sources: invalid")
}

// fieldRule returns the rule text for a field that broke its own grammar. Each rule states the requirement and
// never a value, so the text is the same for every value a field could hold. An unknown kind lists the registered
// kinds, in the alphabetical order the set keeps.
func fieldRule(err error) string {
	if unknown, ok := errors.AsType[contract.UnknownKindError](err); ok {
		return "unknown kind (known: " + strings.Join(unknown.Known, ", ") + ")"
	}
	if errors.As(err, &PinMismatchError{}) {
		return PinMismatchError{}.Error()
	}
	for _, rule := range fieldRules() {
		if errors.Is(err, rule.err) {
			return rule.text
		}
	}
	return "invalid"
}

// fieldRuleText is the rule text of one sentinel error that a source field may break.
type fieldRuleText struct {
	err  error
	text string
}

// fieldRules returns the rule text of each sentinel error that a source field may break, in the order they are tried.
func fieldRules() []fieldRuleText {
	return []fieldRuleText{
		{contract.ErrInvalidSourceID, "must be a lowercase slug"},
		{contract.ErrInvalidTag, "must be lowercase slugs"},
		{contract.ErrTooManyTags, "at most 16 distinct tags"},
		{contract.ErrInvalidEndpoint, "must be an https host name"},
		{contract.ErrHTTPSRequired, "must be an https host name"},
		{contract.ErrInvalidCredentialRef, "must be an upper-case *_API_KEY name"},
		{contract.ErrInvalidIdentityRef, "must be an upper-case *_EMAIL name"},
		{errPinNotSpecKind, errPinNotSpecKind.Error()},
		{errPinFormat, errPinFormat.Error()},
		{errProfilePrefix, errProfilePrefix.Error()},
		{contract.ErrInvalidPluginPath, contract.ErrInvalidPluginPath.Error()},
		{contract.ErrInvalidPluginPin, contract.ErrInvalidPluginPin.Error()},
	}
}

// invariantRule returns the rule text for a catalog invariant that broke.
func invariantRule(err error) string {
	switch {
	case errors.Is(err, contract.ErrDuplicateSource):
		return "duplicate"
	case errors.Is(err, contract.ErrCredentialHostMismatch):
		return "one credential serves one host only"
	case errors.Is(err, contract.ErrIdentityHostMismatch):
		return contract.ErrIdentityHostMismatch.Error()
	case errors.Is(err, contract.ErrIdentityRequired), errors.Is(err, contract.ErrIdentityNotUsed):
		// These texts name the kind and the rule, never a value, so the typed error's own text is the rule.
		return err.Error()
	}
	return "invalid"
}
