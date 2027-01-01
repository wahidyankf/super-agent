//go:build integration

package integration_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
)

// envFolder returns the env-file reader over the real folder dir, whose env file is .env.local. The lookup holds only the
// variables of values, so no variable of the caller's environment reaches the read.
func envFolder(t *testing.T, dir string, values map[string]string) *envfile.Credentials {
	t.Helper()
	c, err := envfile.NewWithFiles(filepath.Join(dir, ".env.local"), envOf(values),
		envfile.Files{FS: os.DirFS(dir), SameFile: os.SameFile})
	if err != nil {
		t.Fatalf("NewWithFiles: %v", err)
	}
	return c
}

// envOf returns a lookup that holds only the variables of values.
func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// outlineKeyRef returns the reference to the Outline key variable.
func outlineKeyRef(t *testing.T) domain.CredentialRef {
	t.Helper()
	ref, err := domain.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	return ref
}

// wantKey reads the Outline key through c and fails the test unless it is want.
func wantKey(t *testing.T, c *envfile.Credentials, want string) {
	t.Helper()
	key, err := c.APIKey(outlineKeyRef(t))
	if err != nil {
		t.Fatalf("APIKey error = %v", err)
	}
	if key.Reveal() != want {
		t.Fatalf("key = %q, want %q", key.Reveal(), want)
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: The process value wins and the env file is not read
func TestTheProcessValueWinsAndTheEnvFileIsNotRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=EXAMPLE-FILE-KEY\n"})
	// The file is made unreadable. A read would fail, so a passing call shows the file was never opened.
	if err := os.Chmod(filepath.Join(dir, ".env.local"), 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	wantKey(t, envFolder(t, dir, map[string]string{"EXAMPLE_OUTLINE_API_KEY": "EXAMPLE-PROCESS-KEY"}), "EXAMPLE-PROCESS-KEY")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: The env file value is read when the process has none
func TestTheEnvFileValueIsReadWhenTheProcessHasNone(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=EXAMPLE-FILE-KEY\n"})
	wantKey(t, envFolder(t, dir, nil), "EXAMPLE-FILE-KEY")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An empty process value counts as missing, so the file value is read
func TestAnEmptyProcessValueCountsAsMissingSoTheFileValueIsRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=EXAMPLE-FILE-KEY\n"})
	wantKey(t, envFolder(t, dir, map[string]string{"EXAMPLE_OUTLINE_API_KEY": ""}), "EXAMPLE-FILE-KEY")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A key missing from both places names its variable in the error
func TestAKeyMissingFromBothPlacesNamesItsVariableInTheError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=\n"})
	_, err := envFolder(t, dir, nil).APIKey(outlineKeyRef(t))
	wantError(t, err, "EXAMPLE_OUTLINE_API_KEY is not set")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A key whose env file is absent is a missing key
func TestAKeyWhoseEnvFileIsAbsentIsAMissingKey(t *testing.T) {
	t.Parallel()

	_, err := envFolder(t, t.TempDir(), nil).APIKey(outlineKeyRef(t))
	wantError(t, err, "EXAMPLE_OUTLINE_API_KEY is not set")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A value in the env file is read with its quotes and comments taken off
func TestAValueInTheEnvFileIsReadWithItsQuotesAndCommentsTakenOff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		line  string
		value string
	}{
		{"EXAMPLE_OUTLINE_API_KEY=EXAMPLE-KEY", "EXAMPLE-KEY"},
		{"export EXAMPLE_OUTLINE_API_KEY=EXAMPLE-KEY", "EXAMPLE-KEY"},
		{`EXAMPLE_OUTLINE_API_KEY="EXAMPLE KEY"`, "EXAMPLE KEY"},
		{"EXAMPLE_OUTLINE_API_KEY=EXAMPLE-KEY # a comment", "EXAMPLE-KEY"},
	}
	for _, testCase := range cases {
		t.Run(testCase.line, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{".env.local": testCase.line + "\n"})
			wantKey(t, envFolder(t, dir, nil), testCase.value)
		})
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A repeated variable in the env file takes its last value
func TestARepeatedVariableInTheEnvFileTakesItsLastValue(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=FIRST\nEXAMPLE_OUTLINE_API_KEY=LAST\n"})
	wantKey(t, envFolder(t, dir, nil), "LAST")
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A malformed env file line is refused and the error gives its number
func TestAMalformedEnvFileLineIsRefusedAndTheErrorGivesItsNumber(t *testing.T) {
	t.Parallel()

	const secretLine = "EXAMPLE-SECRET-VALUE"
	cases := []struct {
		name   string
		line   string
		reason string
	}{
		{"has no equals sign", secretLine, "expected NAME=VALUE"},
		{"has an unclosed quote", `EXAMPLE_OUTLINE_API_KEY="` + secretLine, "unclosed quote"},
		{"has text after a closing quote", `EXAMPLE_OUTLINE_API_KEY="a" ` + secretLine, "text after a closing quote"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_OUTLINE_API_KEY=FIRST\n" + testCase.line + "\n"})
			_, err := envFolder(t, dir, nil).APIKey(outlineKeyRef(t))
			wantError(t, err, "env file line 2: "+testCase.reason)
			if strings.Contains(err.Error(), testCase.line) {
				t.Fatalf("error %q holds the line text", err.Error())
			}
		})
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An env file that is a symbolic link or a folder is refused
func TestAnEnvFileThatIsASymbolicLinkOrAFolderIsRefused(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{"symbolic link", func(t *testing.T, dir string) {
			t.Helper()

			writeFiles(t, dir, map[string]string{"real.env": "EXAMPLE_OUTLINE_API_KEY=KEY\n"})
			if err := os.Symlink(filepath.Join(dir, "real.env"), filepath.Join(dir, ".env.local")); err != nil {
				t.Fatalf("symlink: %v", err)
			}
		}},
		{"folder", func(t *testing.T, dir string) {
			t.Helper()

			if err := os.Mkdir(filepath.Join(dir, ".env.local"), 0o750); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			tc.setup(t, dir)
			_, err := envFolder(t, dir, nil).APIKey(outlineKeyRef(t))
			wantError(t, err, "env file on this machine must be a regular file, not a symlink or a folder")
		})
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: An account address held in the env file is read when the process has none
func TestAnAccountAddressHeldInTheEnvFileIsReadWhenTheProcessHasNone(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_JIRA_EMAIL=name@example.test\n"})
	ref, err := domain.NewIdentityRef("EXAMPLE_JIRA_EMAIL")
	if err != nil {
		t.Fatalf("NewIdentityRef: %v", err)
	}
	identity, err := envFolder(t, dir, nil).Identity(ref)
	if err != nil {
		t.Fatalf("Identity error = %v", err)
	}
	if identity.Reveal() != "name@example.test" {
		t.Fatalf("identity = %q, want the address from the env file", identity.Reveal())
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/env-file.feature: A malformed account address is refused, naming the variable only
func TestAMalformedAccountAddressIsRefusedNamingTheVariableOnly(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{".env.local": "EXAMPLE_JIRA_EMAIL=EXAMPLE-NOT-AN-ADDRESS\n"})
	ref, err := domain.NewIdentityRef("EXAMPLE_JIRA_EMAIL")
	if err != nil {
		t.Fatalf("NewIdentityRef: %v", err)
	}
	_, err = envFolder(t, dir, nil).Identity(ref)
	wantError(t, err, "EXAMPLE_JIRA_EMAIL is not a valid e-mail address")
	if strings.Contains(err.Error(), "EXAMPLE-NOT-AN-ADDRESS") {
		t.Fatalf("error %q holds the address", err.Error())
	}
}
