package host

import (
	"slices"
	"testing"
)

// wantNames lists every name the program reads by name. The environment contract in repo-config.yml and the template
// must declare the same names.
var wantNames = []string{ //nolint:gochecknoglobals // a read-only list the tests share.
	"EXAMPLE_JIRA_API_TOKEN", "EXAMPLE_JIRA_EMAIL", "EXAMPLE_KIWI_API_KEY", "EXAMPLE_OUTLINE_API_KEY",
	"HOME", "RETRIEVER_CATALOG", "RETRIEVER_ENV_FILE", "RETRIEVER_JIRA_TEST_BASE_URL",
	"RETRIEVER_JIRA_TEST_CA_FILE", "RETRIEVER_JIRA_TEST_TIMEOUT", "RETRIEVER_KIWI_TEST_BASE_URL",
	"RETRIEVER_KIWI_TEST_CA_FILE", "RETRIEVER_KIWI_TEST_TIMEOUT", "RETRIEVER_OUTLINE_TEST_BASE_URL",
	"RETRIEVER_OUTLINE_TEST_CA_FILE", "RETRIEVER_OUTLINE_TEST_TIMEOUT", "RETRIEVER_PROFILE",
	"RETRIEVER_READ_ONLY", "XDG_CONFIG_HOME",
}

// lookupOf returns a lookup that holds the given values and reads every other name as unset.
func lookupOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// TestReadEnvironmentSnapshotsExactlyTheProgramNames pins the names that the startup read covers.
func TestReadEnvironmentSnapshotsExactlyTheProgramNames(t *testing.T) {
	t.Parallel()
	got := make([]string, 0, len(wantNames))
	for name := range ReadEnvironment().snapshot {
		got = append(got, name)
	}
	slices.Sort(got)
	if !slices.Equal(got, wantNames) {
		t.Fatalf("ReadEnvironment snapshots %q, want %q", got, wantNames)
	}
}

// TestEnvironmentServesProgramNamesFromItsSnapshotAndOtherNamesLive checks the split of the lookup: a program name reads
// the snapshot, and any other name (a credential name a catalog gives) reads the live environment.
func TestEnvironmentServesProgramNamesFromItsSnapshotAndOtherNamesLive(t *testing.T) {
	t.Parallel()
	values := map[string]string{}
	for _, name := range wantNames {
		values[name] = "value-of-" + name
	}
	values["CATALOG_KEY_API_KEY"] = "catalog-value"
	env := EnvironmentOf(lookupOf(values))
	for _, name := range wantNames {
		if got := env.Lookup(name); got != "value-of-"+name {
			t.Errorf("Lookup(%s) = %q, want the snapshot value", name, got)
		}
	}
	if got := env.Lookup("CATALOG_KEY_API_KEY"); got != "catalog-value" {
		t.Errorf("Lookup of a catalog name = %q, want the live value", got)
	}
}

// TestReadOnlyEnabledRule checks the switch: empty, 0, or false in any letter case leaves writes on.
func TestReadOnlyEnabledRule(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "0", "false", "FALSE", "False"} {
		if EnvironmentOf(lookupOf(map[string]string{"RETRIEVER_READ_ONLY": value})).ReadOnly {
			t.Errorf("RETRIEVER_READ_ONLY=%q turned read-only mode on", value)
		}
	}
	for _, value := range []string{"1", "2", "true", "TRUE", "yes", "no"} {
		if !EnvironmentOf(lookupOf(map[string]string{"RETRIEVER_READ_ONLY": value})).ReadOnly {
			t.Errorf("RETRIEVER_READ_ONLY=%q left read-only mode off", value)
		}
	}
}
