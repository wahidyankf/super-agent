package unit_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
)

// openLog is an in-memory folder that records each name it is asked to open. A binding uses it to show that a file was
// never read, not only that its value was not used.
type openLog struct {
	fs.FS

	opened *[]string
}

// Open records the name and opens it in the folder it wraps.
func (o openLog) Open(name string) (fs.File, error) {
	*o.opened = append(*o.opened, name)
	return o.FS.Open(name)
}

// envCase is the process and the env file that a scenario prepared, and what the reader gave back. The env file is
// named .env.local in the working directory /work.
type envCase struct {
	process map[string]string
	folder  fstest.MapFS
	// neverRead asks that a scenario opens the env file at no time.
	neverRead bool

	// The variable that the Given names, the value that it gave it, and the line that it made wrong.
	variable, value, line string

	opened, reads []string
	key           contract.ApiKey
	identity      contract.Identity
	texts         []string
}

// newEnvCase returns a process with no variable and no env file.
func newEnvCase() envCase {
	return envCase{process: map[string]string{}, folder: fstest.MapFS{}}
}

// write puts content in the env file.
func (e *envCase) write(content string) {
	e.folder = fileSet(map[string]string{".env.local": content})
}

// reader returns the env-file reader of the prepared process, which records each variable it reads.
func (e *envCase) reader() (*envfile.Credentials, error) {
	var folder fs.FS = e.folder
	if e.neverRead {
		// The wrapper hides the link check of the folder, so only a scenario without a link uses it.
		folder = openLog{FS: e.folder, opened: &e.opened}
	}
	return envfile.NewWithFiles("/work/.env.local", countingLookup(e.process, &e.reads),
		envfile.Files{FS: folder, SameFile: sameByName})
}

func (w *world) registerEnvFileSteps(bind *bddsuite.Binder) {
	w.registerEnvValueGivens(bind)
	w.registerEnvFileGivens(bind)
	w.registerEnvWhens(bind)
	w.registerEnvKeyThens(bind)
	w.registerEnvIdentityThens(bind)
}

func (w *world) registerEnvValueGivens(bind *bddsuite.Binder) {
	bind.Given(`^the variable "([^"]*)" set to "([^"]*)" in the process and to "([^"]*)" in the env file$`,
		w.setInBothPlaces)
	bind.Given(`^the variable "([^"]*)" set to "([^"]*)" in the env file and not set in the process$`, w.setInTheFile)
	bind.Given(`^the variable "([^"]*)" that is set to "([^"]*)" in the env file and not set in the process$`,
		w.setInTheFile)
	bind.Given(`^the variable "([^"]*)" set to "([^"]*)" in the env file$`, w.setInTheFile)
	bind.Given(`^no env file and the variable "([^"]*)" not set in the process$`, func(variable string) {
		w.env.variable = variable
	})
	bind.Given(`^the zero credential reference$`, func() { w.env.variable = "" })
	bind.Given(`^a key and an account address read from the environment with the values "([^"]*)" and "([^"]*)"$`,
		w.readFromTheEnvironment)
}

func (w *world) registerEnvFileGivens(bind *bddsuite.Binder) {
	bind.Given(`^an env file with the line "(.*)"$`, func(line string) { w.env.write(line + "\n") })
	bind.Given(`^an env file with the lines "([^"]*)" and "([^"]*)"$`, func(first, second string) {
		w.env.write(first + "\n" + second + "\n")
	})
	bind.Given(`^an env file whose line 2 "([^"]*)"$`, w.secondLineThat)
	bind.Given(`^an env file path that is a "([^"]*)"$`, func(kind string) error {
		mode, err := modeOf(kind)
		if err != nil {
			return err
		}
		w.env.folder = fstest.MapFS{".env.local": &fstest.MapFile{Mode: mode}}
		return nil
	})
}

func (w *world) registerEnvWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller reads the key of the variable$`, func() error { return w.readKeyOf(w.env.variable) })
	bind.When(`^the caller reads the key of the variable "([^"]*)"$`, w.readKeyOf)
	bind.When(`^the caller reads the key of the reference$`, func() error {
		reader, err := w.env.reader()
		if err != nil {
			return fmt.Errorf("make the reader: %w", err)
		}
		var zero contract.CredentialRef
		w.env.key, w.err = reader.APIKey(zero)
		return nil
	})
	bind.When(`^the caller reads the identity of the variable$`, w.readIdentity)
	bind.When(`^the caller formats the key and the address with the standard formats$`, w.formatBoth)
}

func (w *world) registerEnvKeyThens(bind *bddsuite.Binder) {
	bind.Then(`^the key is "([^"]*)"$`, w.keyIs)
	bind.Then(`^the call returns the error "([^"]*)" and no key$`, func(message string) error {
		if w.env.key.Reveal() != "" {
			return fmt.Errorf("key = %q, want no key", w.env.key.Reveal())
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns an error and no read of the environment is made$`, func() error {
		if w.err == nil {
			return errors.New("error = nil, want a refusal")
		}
		if len(w.env.reads) != 0 {
			return fmt.Errorf("the environment was read for %v, want no read", w.env.reads)
		}
		return nil
	})
	bind.Then(`^the call returns the error "([^"]*)" and the line text is not in the error$`, func(message string) error {
		if err := exactly(w.err, message); err != nil {
			return err
		}
		return omits(w.err, w.env.line)
	})
}

func (w *world) registerEnvIdentityThens(bind *bddsuite.Binder) {
	bind.Then(`^the identity is built$`, func() error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if w.env.value == "" || w.env.identity.Reveal() != w.env.value {
			return fmt.Errorf("identity = %q, want the address from the env file", w.env.identity.Reveal())
		}
		return nil
	})
	bind.Then(`^the call returns the error "([^"]*)" and the address is not in the error$`, func(message string) error {
		if err := exactly(w.err, message); err != nil {
			return err
		}
		return omits(w.err, w.env.value)
	})
	bind.Then(`^neither value appears in any formatted text$`, w.showsNoValue)
}

func (w *world) setInBothPlaces(variable, process, file string) {
	w.env.variable = variable
	w.env.process[variable] = process
	w.env.neverRead = process != ""
	w.env.write(variable + "=" + file + "\n")
}

func (w *world) setInTheFile(variable, value string) {
	w.env.variable = variable
	w.env.value = value
	w.env.write(variable + "=" + value + "\n")
}

func (w *world) secondLineThat(problem string) error {
	const secretLine = "EXAMPLE-SECRET-VALUE"
	lines := map[string]string{
		"has no equals sign":             secretLine,
		"has an unclosed quote":          `EXAMPLE_OUTLINE_API_KEY="` + secretLine,
		"has text after a closing quote": `EXAMPLE_OUTLINE_API_KEY="a" ` + secretLine,
	}
	line, known := lines[problem]
	if !known {
		return fmt.Errorf("unknown problem %q", problem)
	}
	w.env.line = line
	w.env.write("EXAMPLE_OUTLINE_API_KEY=FIRST\n" + line + "\n")
	return nil
}

func (w *world) readFromTheEnvironment(key, address string) error {
	w.env.process["EXAMPLE_OUTLINE_API_KEY"] = key
	w.env.process["EXAMPLE_JIRA_EMAIL"] = address
	w.env.variable = "EXAMPLE_JIRA_EMAIL"
	if err := w.readKeyOf("EXAMPLE_OUTLINE_API_KEY"); err != nil {
		return err
	}
	if err := w.succeeded(); err != nil {
		return err
	}
	if err := w.readIdentity(); err != nil {
		return err
	}
	return w.succeeded()
}

func (w *world) readKeyOf(variable string) error {
	ref, err := contract.NewCredentialRef(variable)
	if err != nil {
		return fmt.Errorf("make the credential reference: %w", err)
	}
	reader, err := w.env.reader()
	if err != nil {
		return fmt.Errorf("make the reader: %w", err)
	}
	w.env.key, w.err = reader.APIKey(ref)
	return nil
}

func (w *world) readIdentity() error {
	ref, err := contract.NewIdentityRef(w.env.variable)
	if err != nil {
		return fmt.Errorf("make the identity reference: %w", err)
	}
	reader, err := w.env.reader()
	if err != nil {
		return fmt.Errorf("make the reader: %w", err)
	}
	w.env.identity, w.err = reader.Identity(ref)
	return nil
}

func (w *world) formatBoth() error {
	key, identity := w.env.key, w.env.identity
	encoded, err := json.Marshal(map[string]any{"key": key, "identity": identity})
	if err != nil {
		return fmt.Errorf("encode the key and the address: %w", err)
	}
	w.env.texts = []string{
		fmt.Sprintf("%v %s %+v %#v", key, key, key, key),
		fmt.Sprintf("%v %s %+v %#v", identity, identity, identity, identity),
		string(encoded),
	}
	return nil
}

func (w *world) keyIs(want string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if w.env.key.Reveal() != want {
		return fmt.Errorf("key = %q, want %q", w.env.key.Reveal(), want)
	}
	if len(w.env.opened) != 0 {
		return fmt.Errorf("env file opened %v, want it never read", w.env.opened)
	}
	return nil
}

func (w *world) showsNoValue() error {
	if len(w.env.texts) == 0 {
		return errors.New("nothing was formatted")
	}
	for _, text := range w.env.texts {
		for _, value := range w.env.process {
			if strings.Contains(text, value) {
				return fmt.Errorf("formatted text %q holds %q", text, value)
			}
		}
	}
	return nil
}
