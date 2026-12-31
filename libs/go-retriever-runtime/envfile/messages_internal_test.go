package envfile

import (
	"io/fs"
	"strings"
	"testing"
)

// privateHostWord reports whether word is one of the words the release screen reads as a private host suffix: local,
// internal, lan, or intranet. This module keeps its own list, because a library cannot import the app's test helper.
func privateHostWord(word string) bool {
	switch word {
	case "local", "internal", "lan", "intranet":
		return true
	}
	return false
}

// leadingWord returns the ASCII letters that text begins with, in lower case.
func leadingWord(text string) string {
	end := 0
	for end < len(text) && (text[end] >= 'a' && text[end] <= 'z' || text[end] >= 'A' && text[end] <= 'Z') {
		end++
	}
	return strings.ToLower(text[:end])
}

// assertNoPrivateHostStart fails the test when the message of err, or the text after its first colon, starts with a
// private host word, in any letter case. A composed message has a fixed prefix and a reason, so both parts are checked.
func assertNoPrivateHostStart(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("no error to check")
	}
	msg := err.Error()
	parts := []string{msg}
	if _, reason, ok := strings.Cut(msg, ": "); ok {
		parts = append(parts, reason)
	}
	for _, part := range parts {
		if word := leadingWord(part); privateHostWord(word) {
			t.Errorf("error %q starts with the private host word %q", msg, word)
		}
	}
}

// namedError is one error that the env file reader returns, with the case that produced it.
type namedError struct {
	name string
	err  error
}

// dotenvErrors returns the errors of the dotenv text, and of the constructor for a relative path.
func dotenvErrors() []namedError {
	_, malformed := lookup(strings.NewReader("NOEQUALS\n"), "X")
	_, unclosed := lookup(strings.NewReader("X=\"open\n"), "X")
	_, trailing := lookup(strings.NewReader("X=\"a\" b\n"), "X")
	_, readFault := lookup(failingReader{}, "X")
	_, relative := NewWithFiles("relative/.env.local", noEnvironment, fakeFiles(nil, nil))
	return []namedError{
		{name: "a malformed line", err: malformed},
		{name: "an unclosed quote", err: unclosed},
		{name: "text after a closing quote", err: trailing},
		{name: "a read fault in the text", err: readFault},
		{name: "a relative path", err: relative},
	}
}

// keyErrorOf builds the reader over an absolute path with the given fake files and returns the error of the key read.
func keyErrorOf(t *testing.T, files Files) error {
	t.Helper()
	c, err := NewWithFiles("/work/project/.env.local", noEnvironment, files)
	if err != nil {
		t.Fatalf("NewWithFiles: %v", err)
	}
	_, err = c.APIKey(outlineKeyRef(t))
	return err
}

// fileErrors returns the errors of the env file itself: a folder, a symbolic link, a file that changed while it was
// opened, and a fault of each file call.
func fileErrors(t *testing.T) []namedError {
	t.Helper()
	changed := &fakeOpenFile{r: strings.NewReader("X=1\n"), info: fakeFileInfo{}}
	changedFiles := Files{
		FS:       fakeFS{check: statReturning(fakeFileInfo{}), open: openReturning(changed)},
		SameFile: func(_, _ fs.FileInfo) bool { return false },
	}
	statFault := &fakeOpenFile{r: strings.NewReader("X=1\n"), info: fakeFileInfo{}, statErr: errFault}
	statOK := statReturning(fakeFileInfo{})
	checkFault := func(string) (fs.FileInfo, error) { return nil, errFault }
	openFault := func(string) (fs.File, error) { return nil, errFault }
	return []namedError{
		{name: "a folder", err: keyErrorOf(t, fakeFiles(statReturning(fakeFileInfo{mode: fs.ModeDir}), nil))},
		{name: "a symbolic link", err: keyErrorOf(t, fakeFiles(statReturning(fakeFileInfo{mode: fs.ModeSymlink}), nil))},
		{name: "a file that changed while it was opened", err: keyErrorOf(t, changedFiles)},
		{name: "a check fault", err: keyErrorOf(t, fakeFiles(checkFault, nil))},
		{name: "an open fault", err: keyErrorOf(t, fakeFiles(statReturning(fakeFileInfo{}), openFault))},
		{name: "a stat fault on the open file", err: keyErrorOf(t, fakeFiles(statOK, openReturning(statFault)))},
	}
}

// TestEnvFileErrorsDoNotStartWithAPrivateHostWord checks the text of each error that the reader returns for a bad env
// file, by its whole message and by the text after its first colon, in any letter case. Every path that produces one of
// the messages is run, so a message restored to its old wording fails here.
func TestEnvFileErrorsDoNotStartWithAPrivateHostWord(t *testing.T) {
	t.Parallel()

	for _, tc := range append(dotenvErrors(), fileErrors(t)...) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertNoPrivateHostStart(t, tc.err)
		})
	}
}
