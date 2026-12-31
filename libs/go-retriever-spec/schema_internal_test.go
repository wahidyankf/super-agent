package spec

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/operations"
)

// schemaDocument decodes the embedded schema as a generic JSON object.
func schemaDocument(t *testing.T) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(Schema(), &doc); err != nil {
		t.Fatalf("the embedded schema is not JSON: %v", err)
	}
	return doc
}

// TestSchemaIsADraft202012Document checks the embedded schema: it is a JSON object that declares the 2020-12 dialect and
// holds its named parts under $defs.
func TestSchemaIsADraft202012Document(t *testing.T) {
	t.Parallel()

	doc := schemaDocument(t)
	if doc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("$schema = %v; want the 2020-12 dialect", doc["$schema"])
	}
	if _, ok := doc["$defs"].(map[string]any); !ok {
		t.Fatal("the schema has no $defs")
	}
}

// TestSchemaVersionIsTheConstantOne checks that the version rule of the schema is the constant of this module.
func TestSchemaVersionIsTheConstantOne(t *testing.T) {
	t.Parallel()

	doc := schemaDocument(t)
	version := objectAt(t, objectAt(t, doc, "properties"), "version")
	if got, ok := version["const"].(float64); !ok || int(got) != Version {
		t.Fatalf("version const = %v; want %d", version["const"], Version)
	}
}

// TestSchemaReturnsACopy checks that changing the returned bytes does not change what the next call returns.
func TestSchemaReturnsACopy(t *testing.T) {
	t.Parallel()

	first := Schema()
	want := append([]byte(nil), first...)
	for i := range first {
		first[i] = 'x'
	}
	if string(Schema()) != string(want) {
		t.Fatal("a change to the returned schema reached the next call")
	}
}

// specParamKinds is the list of parameter kinds that a spec may name. A kind that would take a secret stays out. The
// collection and document ID kinds are admitted because the bundled ports claim catalog rows with them: they validate
// as an opaque ID or UUID, so they grant no power that ID and UUID do not. The IssueKey kind is admitted for the same
// reason: a path parameter that the catalog binds through its strict upper-case check. Icon, URLList, and EventList are admitted
// with exactly the catalog validation: a non-blank icon, 1 to 10 HTTPS addresses of at most 1024 characters, and at
// most 50 event names of the dotted shape, so they grant no power that a validated value does not. The list must
// match the enum of the schema, and every name must be a catalog kind.
func specParamKinds() []operations.Kind {
	return []operations.Kind{
		operations.KindID, operations.KindUUID, operations.KindShareID, operations.KindIssueKey, operations.KindCollectionID,
		operations.KindCollectionUUID, operations.KindDocumentID, operations.KindQuery, operations.KindLimit,
		operations.KindOffset, operations.KindInt, operations.KindBool, operations.KindName, operations.KindText,
		operations.KindEnum, operations.KindEnumList, operations.KindIDList, operations.KindUUIDList, operations.KindTime,
		operations.KindURL, operations.KindIndex, operations.KindColor, operations.KindIcon, operations.KindScore,
		operations.KindReason, operations.KindEmail, operations.KindEventList, operations.KindURLList,
		operations.KindDirection, operations.KindParentUUID,
	}
}

// TestSchemaParamTypesAreTheCatalogKinds checks that the parameter types of the schema are the parameter kinds of the
// operation catalog, so every adapter validates a value of a spec the same way.
func TestSchemaParamTypesAreTheCatalogKinds(t *testing.T) {
	t.Parallel()

	doc := schemaDocument(t)
	defs := objectAt(t, doc, "$defs")
	paramType, ok := defs["param_type"].(map[string]any)
	if !ok {
		t.Fatal("the schema has no param_type definition")
	}
	enum, ok := paramType["enum"].([]any)
	if !ok {
		t.Fatal("param_type has no enum")
	}
	got := make([]string, 0, len(enum))
	for _, item := range enum {
		name, isText := item.(string)
		if !isText {
			t.Fatalf("param_type enum holds %v, which is not text", item)
		}
		got = append(got, name)
	}
	want := make([]string, 0, len(specParamKinds()))
	for _, k := range specParamKinds() {
		want = append(want, string(k))
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("param_type enum = %v; want the catalog kinds %v", got, want)
	}
}

// TestRuleTextFallsBackForAnUnnamedKeyword checks that a failing keyword with no fixed text still gets a rule that
// names no value.
func TestRuleTextFallsBackForAnUnnamedKeyword(t *testing.T) {
	t.Parallel()

	if got := ruleFor("no-such-keyword"); got != fallbackRule {
		t.Fatalf("ruleFor(unknown) = %q; want the fallback", got)
	}
	if got := ruleFor("pattern"); got == fallbackRule || got == "" {
		t.Fatalf("ruleFor(pattern) = %q; want a fixed rule text", got)
	}
}

// objectAt returns the object under key, and fails the test when the value there is not an object.
func objectAt(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := object[key].(map[string]any)
	if !ok {
		t.Fatalf("%q is not an object: %v", key, object[key])
	}
	return value
}
