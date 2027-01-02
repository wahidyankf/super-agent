//go:build integration

package envfile

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
)

// outlineKey returns the revealed key for source, failing the test on any error.
func outlineKey(t *testing.T, c *Credentials) string {
	t.Helper()
	key, err := c.APIKey(outlineRef(t))
	if err != nil {
		t.Fatalf("APIKey(outline): %v", err)
	}
	return key.Reveal()
}

// missingKey reports whether err is the MissingKeyError that names the Outline variable.
func missingKey(err error) bool {
	var missing contract.MissingKeyError
	return errors.As(err, &missing) && missing.Variable == outlineVariable
}

func TestAPIKeyPrefersTheProcessEnvironment(t *testing.T) {
	t.Parallel()

	root := newRoot(t, outlineVariable+"=file-value\n")
	if got := outlineKey(t, newCredentials(t, root, map[string]string{outlineVariable: "env-value"})); got != "env-value" {
		t.Fatalf("key = %q, want the process value %q", got, "env-value")
	}
}

func TestAPIKeyReadsTheRepositoryEnvFileWhenTheEnvironmentIsUnset(t *testing.T) {
	t.Parallel()

	root := newRoot(t, outlineVariable+"=file-value\n")
	if got := outlineKey(t, newCredentials(t, root, nil)); got != "file-value" {
		t.Fatalf("key = %q, want the file value %q", got, "file-value")
	}
}

func TestAPIKeyReadsTheFileWhenTheEnvironmentValueIsEmpty(t *testing.T) {
	t.Parallel()

	root := newRoot(t, outlineVariable+"=file-value\n")
	if got := outlineKey(t, newCredentials(t, root, map[string]string{outlineVariable: ""})); got != "file-value" {
		t.Fatalf("key = %q, want the file value %q", got, "file-value")
	}
}

func TestAPIKeyReadsAQuotedFileValue(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "# local settings\nexport "+outlineVariable+`="file-value" # note`+"\n")
	if got := outlineKey(t, newCredentials(t, root, nil)); got != "file-value" {
		t.Fatalf("key = %q, want %q", got, "file-value")
	}
}

func TestAPIKeyNamesTheVariableWhenMissingEverywhere(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "")
	_, err := newCredentials(t, root, nil).APIKey(outlineRef(t))
	if !missingKey(err) {
		t.Fatalf("APIKey error = %v, want a MissingKeyError for %s", err, outlineVariable)
	}
	if want := outlineVariable + " is not set"; err.Error() != want {
		t.Fatalf("error text = %q, want %q", err.Error(), want)
	}
}

func TestAPIKeyTreatsAnEmptyFileValueAsMissing(t *testing.T) {
	t.Parallel()

	root := newRoot(t, outlineVariable+"=\n")
	if _, err := newCredentials(t, root, nil).APIKey(outlineRef(t)); !missingKey(err) {
		t.Fatalf("APIKey error = %v, want a MissingKeyError", err)
	}
}

func TestAPIKeyTreatsAFileWithoutTheVariableAsMissing(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "OTHER_SETTING=x\n")
	if _, err := newCredentials(t, root, nil).APIKey(outlineRef(t)); !missingKey(err) {
		t.Fatalf("APIKey error = %v, want a MissingKeyError", err)
	}
}

func TestAPIKeyRefusesTheZeroReference(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "")
	if _, err := newCredentials(t, root, nil).APIKey(contract.CredentialRef{}); !errors.Is(err, contract.ErrInvalidCredentialRef) {
		t.Fatalf("APIKey(zero) error = %v, want ErrInvalidCredentialRef", err)
	}
}

func TestAPIKeyReadsOnlyTheNamedVariable(t *testing.T) {
	t.Parallel()

	ref, err := contract.NewCredentialRef("NAMED_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	_, err = newCredentials(t, newRoot(t, ""), map[string]string{"OTHER_API_KEY": "other-value"}).APIKey(ref)
	var missing contract.MissingKeyError
	if !errors.As(err, &missing) || missing.Variable != "NAMED_API_KEY" {
		t.Fatalf("APIKey error = %v, want the named variable reported missing", err)
	}
}

func TestAPIKeyRefusesAnEnvFileThatIsASymlinkOutsideTheRoot(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "")
	outside := filepath.Join(t.TempDir(), "outside.env")
	mustWrite(t, outside, outlineVariable+"="+sentinel+"\n")
	mustSymlink(t, outside, filepath.Join(root, envFileName))

	_, err := newCredentials(t, root, nil).APIKey(outlineRef(t))
	if err == nil || missingKey(err) {
		t.Fatalf("APIKey error = %v, want a refusal of the symlinked file", err)
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatalf("refusal text leaks the value: %q", err.Error())
	}
}

func TestAPIKeyRefusesAnEnvFileThatIsAFolder(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "")
	mustMkdir(t, filepath.Join(root, envFileName))
	if _, err := newCredentials(t, root, nil).APIKey(outlineRef(t)); err == nil || missingKey(err) {
		t.Fatalf("APIKey error = %v, want a refusal of a folder", err)
	}
}

func TestAPIKeyReportsAnUnreadableEnvFileWithoutItsContent(t *testing.T) {
	t.Parallel()

	// A path under a regular file fails to stat with ENOTDIR for every user, root included, so the read fails without a
	// permission bit. The file holds the sentinel, which the error must not echo.
	root := newRoot(t, outlineVariable+"="+sentinel+"\n")
	blocked, err := newReal(filepath.Join(root, envFileName, "unreadable"), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = blocked.APIKey(outlineRef(t))
	if err == nil || missingKey(err) {
		t.Fatalf("APIKey error = %v, want a read failure", err)
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatalf("read failure leaks the value: %q", err.Error())
	}
}

// TestAPIKeyErrorsNeverShowTheValue proves that a malformed file holding the sentinel fails without echoing it.
func TestAPIKeyErrorsNeverShowTheValue(t *testing.T) {
	t.Parallel()

	root := newRoot(t, outlineVariable+"="+sentinel+"\nbroken "+sentinel+"\n")

	_, err := newCredentials(t, root, nil).APIKey(outlineRef(t))
	if err == nil {
		t.Fatal("APIKey accepted a malformed file, want an error")
	}
	for _, text := range []string{err.Error(), fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err)} {
		if strings.Contains(text, sentinel) {
			t.Fatalf("error text leaks the value: %q", text)
		}
	}
}

// TestAPIKeyFormattingNeverShowsTheValue proves the key stays redacted in every formatting path,
// including when it comes from the process environment.
func TestAPIKeyFormattingNeverShowsTheValue(t *testing.T) {
	t.Parallel()

	root := newRoot(t, "")
	key, err := newCredentials(t, root, map[string]string{outlineVariable: sentinel}).APIKey(outlineRef(t))
	if err != nil {
		t.Fatalf("APIKey: %v", err)
	}
	for _, text := range []string{
		fmt.Sprintf("%v", key),
		fmt.Sprintf("%+v", key),
		fmt.Sprintf("%#v", key),
		fmt.Sprintf("%s", key),
	} {
		if strings.Contains(text, sentinel) {
			t.Fatalf("formatted key leaks the value: %q", text)
		}
	}
}
