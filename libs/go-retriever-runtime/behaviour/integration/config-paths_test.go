//go:build integration

package integration_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
)

// The folders that a feature file names. Each stands for a temporary folder of the scenario.
const (
	namedWorkFolder = "/work"
	namedHomeFolder = "/srv/retriever/home"
)

// pathsCase is the process that a scenario prepared for the path rules, and the paths they chose.
type pathsCase struct {
	env                      map[string]string
	catalogFlag, profileFlag string

	home, workFolder string
	chosen           configpaths.Paths
}

// realInputs returns the resolver inputs over the real working directory and file metadata. The variables are the ones of
// the case and no others, so no variable of the caller's environment reaches the resolver. Each check follows no symbolic
// link, so a link is seen as a link.
func (p *pathsCase) realInputs() configpaths.Inputs {
	return configpaths.Inputs{
		CatalogFlag: p.catalogFlag,
		ProfileFlag: p.profileFlag,
		Getenv:      func(name string) string { return p.env[name] },
		Getwd:       os.Getwd,
		Exists: func(path string) bool {
			info, err := os.Lstat(path)
			return err == nil && info.Mode().IsRegular()
		},
		IsDir: func(path string) bool {
			info, err := os.Lstat(path)
			return err == nil && info.IsDir()
		},
		IsSymlink: func(path string) bool {
			info, err := os.Lstat(path)
			return err == nil && info.Mode()&os.ModeSymlink != 0
		},
	}
}

// real returns the path on disk that stands for a path of a feature file.
func (p *pathsCase) real(named string) string {
	if rest, ok := strings.CutPrefix(named, namedHomeFolder+"/"); ok {
		return filepath.Join(p.home, rest)
	}
	if rest, ok := strings.CutPrefix(named, namedWorkFolder+"/"); ok {
		return filepath.Join(p.workFolder, rest)
	}
	return named
}

// newHome gives the process a home folder of its own.
func (w *world) newHome() {
	w.paths.home = w.tempDir()
	w.paths.env = map[string]string{"HOME": w.paths.home}
}

// profilesDir returns the profiles folder under the home folder.
func (w *world) profilesDir() string {
	return filepath.Join(w.paths.home, ".config", "retriever", "profiles")
}

// changeDirectory moves the process to dir until the scenario ends, and keeps other scenarios from moving it meanwhile.
func (w *world) changeDirectory(dir string) error {
	w.workingDirectory.Lock()
	w.restores = append(w.restores, func() error {
		w.workingDirectory.Unlock()
		return nil
	})
	previous, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("read the working directory: %w", err)
	}
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("change the working directory: %w", err)
	}
	w.restores = append(w.restores, func() error { return os.Chdir(previous) })
	return nil
}

func (w *world) registerConfigPathSteps(bind *bddsuite.Binder) {
	w.registerPathGivens(bind)
	bind.When(`^the caller resolves the paths$`, func() {
		w.paths.chosen, w.err = configpaths.Resolve(w.paths.realInputs())
	})
	w.registerPathThens(bind)
}

func (w *world) registerPathGivens(bind *bddsuite.Binder) {
	bind.Given(`^the catalog flag "([^"]*)", the variable "([^"]*)", a sources file in the working directory `+
		`"(yes|no)", and a home folder$`, w.everyCatalogRule)
	bind.Given(`^a profiles folder under the user configuration folder with the profiles "([^"]*)" and "([^"]*)", `+
		`the profile flag "([^"]*)", and the variable RETRIEVER_PROFILE "([^"]*)"$`, w.twoProfiles)
	bind.Given(`^a profiles folder with the profile "([^"]*)" that is a symbolic link and the profile flag "([^"]*)"$`,
		w.linkedProfile)
}

func (w *world) registerPathThens(bind *bddsuite.Binder) {
	bind.Then(`^the catalog path is "([^"]*)"$`, func(named string) error {
		return w.catalogPathIs(w.paths.real(named))
	})
	bind.Then(`^the profile is "([^"]*)" and the catalog path is in the folder of "([^"]*)"$`,
		func(profile, folder string) error {
			if err := w.succeeded(); err != nil {
				return err
			}
			if w.paths.chosen.Profile != profile {
				return fmt.Errorf("profile = %q, want %q", w.paths.chosen.Profile, profile)
			}
			return w.catalogPathIs(filepath.Join(w.profilesDir(), folder, "sources.yml"))
		})
	bind.Then(`^the call returns the error "(.*)" with the code "([^"]*)"$`, w.refusesWithCode)
}

func (w *world) everyCatalogRule(flag, variable, local string) error {
	w.newHome()
	w.paths.workFolder = w.tempDir()
	if err := w.changeDirectory(w.paths.workFolder); err != nil {
		return err
	}
	w.paths.catalogFlag = flag
	if variable != "" {
		w.paths.env["RETRIEVER_CATALOG"] = variable
	}
	if local == "yes" {
		return writeFiles(w.paths.workFolder, map[string]string{"sources.yml": outlineDocsYAML})
	}
	return nil
}

func (w *world) twoProfiles(first, second, flag, variable string) error {
	w.newHome()
	for _, name := range []string{first, second} {
		if err := os.MkdirAll(filepath.Join(w.profilesDir(), name), 0o750); err != nil {
			return fmt.Errorf("make profile %s: %w", name, err)
		}
	}
	w.paths.profileFlag = flag
	w.paths.env["RETRIEVER_PROFILE"] = variable
	return nil
}

func (w *world) linkedProfile(name, flag string) error {
	w.newHome()
	if err := os.MkdirAll(w.profilesDir(), 0o750); err != nil {
		return fmt.Errorf("make the profiles folder: %w", err)
	}
	if err := os.Symlink(w.tempDir(), filepath.Join(w.profilesDir(), name)); err != nil {
		return fmt.Errorf("link the profile: %w", err)
	}
	w.paths.profileFlag = flag
	return nil
}

func (w *world) catalogPathIs(file string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if w.paths.chosen.Catalog != file {
		return fmt.Errorf("catalog path = %q, want %q", w.paths.chosen.Catalog, file)
	}
	return nil
}

// refusesWithCode reports whether the call failed with the message and the stable code given.
func (w *world) refusesWithCode(message, code string) error {
	if err := holds(w.err, message); err != nil {
		return err
	}
	coded, ok := errors.AsType[interface {
		error
		ErrorCode() string
	}](w.err)
	if !ok {
		return fmt.Errorf("error %w has no stable code", w.err)
	}
	if coded.ErrorCode() != code {
		return fmt.Errorf("code = %q, want %q", coded.ErrorCode(), code)
	}
	return nil
}
