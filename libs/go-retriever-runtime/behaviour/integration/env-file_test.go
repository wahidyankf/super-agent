//go:build integration

package integration_test

import (
	"fmt"
	"os"
	"path/filepath"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
)

// envCase is the process and the env file that a scenario prepared, and what the reader gave back. The env file is
// .env.local in a temporary folder.
type envCase struct {
	dir string
	// process holds the only variables that the reader sees, so no variable of the caller's environment reaches it.
	process map[string]string

	// The variable that the Given names, the value that it gave it, and the line that it made wrong.
	variable, value, line string

	key      contract.ApiKey
	identity contract.Identity
}

// envFolder returns the folder of the env file, made when first asked for.
func (w *world) envFolder() string {
	if w.env.dir == "" {
		w.env.dir = w.tempDir()
	}
	return w.env.dir
}

// writeEnv writes content as the env file.
func (w *world) writeEnv(content string) error {
	return writeFiles(w.envFolder(), map[string]string{".env.local": content})
}

// reader returns the env-file reader over the real folder and the variables of the case.
func (w *world) reader() (*envfile.Credentials, error) {
	dir := w.envFolder()
	return envfile.NewWithFiles(filepath.Join(dir, ".env.local"), func(name string) string { return w.env.process[name] },
		envfile.Files{FS: os.DirFS(dir), SameFile: os.SameFile})
}

func (w *world) registerEnvFileSteps(bind *bddsuite.Binder) {
	w.registerEnvValueGivens(bind)
	w.registerEnvFileGivens(bind)
	w.registerEnvWhens(bind)
	w.registerEnvThens(bind)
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
}

func (w *world) registerEnvFileGivens(bind *bddsuite.Binder) {
	bind.Given(`^an env file with the line "(.*)"$`, func(line string) error { return w.writeEnv(line + "\n") })
	bind.Given(`^an env file with the lines "([^"]*)" and "([^"]*)"$`, func(first, second string) error {
		return w.writeEnv(first + "\n" + second + "\n")
	})
	bind.Given(`^an env file whose line 2 "([^"]*)"$`, w.secondLineThat)
	bind.Given(`^an env file path that is a "([^"]*)"$`, func(kind string) error {
		return makeThing(filepath.Join(w.envFolder(), ".env.local"), kind, "real.env", "EXAMPLE_OUTLINE_API_KEY=KEY\n")
	})
}

func (w *world) registerEnvWhens(bind *bddsuite.Binder) {
	bind.When(`^the caller reads the key of the variable$`, func() error { return w.readKeyOf(w.env.variable) })
	bind.When(`^the caller reads the key of the variable "([^"]*)"$`, w.readKeyOf)
	bind.When(`^the caller reads the identity of the variable$`, func() error {
		ref, err := contract.NewIdentityRef(w.env.variable)
		if err != nil {
			return fmt.Errorf("make the identity reference: %w", err)
		}
		reader, err := w.reader()
		if err != nil {
			return fmt.Errorf("make the reader: %w", err)
		}
		w.env.identity, w.err = reader.Identity(ref)
		return nil
	})
}

func (w *world) registerEnvThens(bind *bddsuite.Binder) {
	bind.Then(`^the key is "([^"]*)"$`, func(want string) error {
		if err := w.succeeded(); err != nil {
			return err
		}
		if w.env.key.Reveal() != want {
			return fmt.Errorf("key = %q, want %q", w.env.key.Reveal(), want)
		}
		return nil
	})
	bind.Then(`^the call returns the error "([^"]*)" and no key$`, func(message string) error {
		if w.env.key.Reveal() != "" {
			return fmt.Errorf("key = %q, want no key", w.env.key.Reveal())
		}
		return exactly(w.err, message)
	})
	bind.Then(`^the call returns the error "([^"]*)" and the line text is not in the error$`, func(message string) error {
		if err := exactly(w.err, message); err != nil {
			return err
		}
		return omits(w.err, w.env.line)
	})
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
}

func (w *world) setInBothPlaces(variable, process, file string) error {
	w.env.variable = variable
	w.env.process[variable] = process
	if err := w.writeEnv(variable + "=" + file + "\n"); err != nil {
		return err
	}
	if process == "" {
		return nil
	}
	// The file is made unreadable. A read would fail, so a passing call shows the file was never opened.
	return os.Chmod(filepath.Join(w.envFolder(), ".env.local"), 0o000)
}

func (w *world) setInTheFile(variable, value string) error {
	w.env.variable = variable
	w.env.value = value
	return w.writeEnv(variable + "=" + value + "\n")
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
	return w.writeEnv("EXAMPLE_OUTLINE_API_KEY=FIRST\n" + line + "\n")
}

func (w *world) readKeyOf(variable string) error {
	ref, err := contract.NewCredentialRef(variable)
	if err != nil {
		return fmt.Errorf("make the credential reference: %w", err)
	}
	reader, err := w.reader()
	if err != nil {
		return fmt.Errorf("make the reader: %w", err)
	}
	w.env.key, w.err = reader.APIKey(ref)
	return nil
}
