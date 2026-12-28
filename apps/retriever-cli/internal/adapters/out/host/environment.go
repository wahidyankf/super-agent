package host

import (
	"os"
	"strings"
)

// Environment is the process environment that the program reads. ReadEnvironment reads every name the program reads by
// name once, at startup. The composition root passes the lookup inward, so no package below it reads the operating
// system. A name that a user's catalog gives is read live, because no startup read can name it.
type Environment struct {
	snapshot map[string]string
	live     func(string) string
	// ReadOnly is the read-only switch of the run.
	ReadOnly bool
}

// snapshotNames lists the names that EnvironmentOf reads through its lookup. It matches the literal reads in
// ReadEnvironment, which the environment contract checks.
//
//nolint:gochecknoglobals // a read-only list; nothing assigns it after package load.
var snapshotNames = []string{
	"EXAMPLE_JIRA_API_TOKEN", "EXAMPLE_JIRA_EMAIL", "EXAMPLE_KIWI_API_KEY", "EXAMPLE_OUTLINE_API_KEY",
	"HOME", "RETRIEVER_CATALOG", "RETRIEVER_ENV_FILE", "RETRIEVER_JIRA_TEST_BASE_URL",
	"RETRIEVER_JIRA_TEST_CA_FILE", "RETRIEVER_JIRA_TEST_TIMEOUT", "RETRIEVER_KIWI_TEST_BASE_URL",
	"RETRIEVER_KIWI_TEST_CA_FILE", "RETRIEVER_KIWI_TEST_TIMEOUT", "RETRIEVER_OUTLINE_TEST_BASE_URL",
	"RETRIEVER_OUTLINE_TEST_CA_FILE", "RETRIEVER_OUTLINE_TEST_TIMEOUT", "RETRIEVER_PROFILE",
	"RETRIEVER_READ_ONLY", "XDG_CONFIG_HOME",
}

// ReadEnvironment reads, at startup, every name the program reads by name. Each name has its own literal os.Getenv
// call here, so the environment contract in repo-config.yml can see the read. The file of these calls is the one file
// that contract lists.
func ReadEnvironment() Environment {
	return newEnvironment(map[string]string{
		"EXAMPLE_JIRA_API_TOKEN":          os.Getenv("EXAMPLE_JIRA_API_TOKEN"),
		"EXAMPLE_JIRA_EMAIL":              os.Getenv("EXAMPLE_JIRA_EMAIL"),
		"EXAMPLE_KIWI_API_KEY":            os.Getenv("EXAMPLE_KIWI_API_KEY"),
		"EXAMPLE_OUTLINE_API_KEY":         os.Getenv("EXAMPLE_OUTLINE_API_KEY"),
		"HOME":                            os.Getenv("HOME"),
		"RETRIEVER_CATALOG":               os.Getenv("RETRIEVER_CATALOG"),
		"RETRIEVER_ENV_FILE":              os.Getenv("RETRIEVER_ENV_FILE"),
		"RETRIEVER_JIRA_TEST_BASE_URL":    os.Getenv("RETRIEVER_JIRA_TEST_BASE_URL"),
		"RETRIEVER_JIRA_TEST_CA_FILE":     os.Getenv("RETRIEVER_JIRA_TEST_CA_FILE"),
		"RETRIEVER_JIRA_TEST_TIMEOUT":     os.Getenv("RETRIEVER_JIRA_TEST_TIMEOUT"),
		"RETRIEVER_KIWI_TEST_BASE_URL":    os.Getenv("RETRIEVER_KIWI_TEST_BASE_URL"),
		"RETRIEVER_KIWI_TEST_CA_FILE":     os.Getenv("RETRIEVER_KIWI_TEST_CA_FILE"),
		"RETRIEVER_KIWI_TEST_TIMEOUT":     os.Getenv("RETRIEVER_KIWI_TEST_TIMEOUT"),
		"RETRIEVER_OUTLINE_TEST_BASE_URL": os.Getenv("RETRIEVER_OUTLINE_TEST_BASE_URL"),
		"RETRIEVER_OUTLINE_TEST_CA_FILE":  os.Getenv("RETRIEVER_OUTLINE_TEST_CA_FILE"),
		"RETRIEVER_OUTLINE_TEST_TIMEOUT":  os.Getenv("RETRIEVER_OUTLINE_TEST_TIMEOUT"),
		"RETRIEVER_PROFILE":               os.Getenv("RETRIEVER_PROFILE"),
		"RETRIEVER_READ_ONLY":             os.Getenv("RETRIEVER_READ_ONLY"),
		"XDG_CONFIG_HOME":                 os.Getenv("XDG_CONFIG_HOME"),
	}, os.Getenv)
}

// EnvironmentOf returns the environment that the lookup holds. It reads each name the program reads through the lookup,
// so a test passes fake values, and the composition root reads the real process through ReadEnvironment.
func EnvironmentOf(lookup func(string) string) Environment {
	snapshot := make(map[string]string, len(snapshotNames))
	for _, name := range snapshotNames {
		snapshot[name] = lookup(name)
	}
	return newEnvironment(snapshot, lookup)
}

// newEnvironment builds the environment of one snapshot.
func newEnvironment(snapshot map[string]string, live func(string) string) Environment {
	return Environment{snapshot: snapshot, live: live, ReadOnly: readOnlyOn(snapshot["RETRIEVER_READ_ONLY"])}
}

// Lookup returns the value of one name. A name the program reads comes from the startup snapshot. Any other name, such as
// a credential name that a catalog gives, is read from the live environment.
func (e Environment) Lookup(name string) string {
	if value, ok := e.snapshot[name]; ok {
		return value
	}
	return e.live(name)
}

// ReadOnlyEnabled reports whether the lookup turns read-only mode on. A value that is empty, 0, or false in any letter
// case leaves writes on, and every other value turns them off.
func ReadOnlyEnabled(lookup func(string) string) bool {
	return readOnlyOn(lookup("RETRIEVER_READ_ONLY"))
}

// readOnlyOn applies the read-only rule to one value.
func readOnlyOn(value string) bool {
	switch {
	case value == "", value == "0", strings.EqualFold(value, "false"):
		return false
	default:
		return true
	}
}
