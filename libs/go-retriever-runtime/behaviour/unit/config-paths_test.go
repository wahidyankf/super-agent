package unit_test

import (
	"errors"
	"fmt"

	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/bddsuite"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
)

// homeFolder is the home folder of a scenario that has one, unless its sentence names another.
const homeFolder = "/srv/retriever/home"

// pathsCase is the process that a scenario prepared for the path rules, and the paths they chose. Each existence check
// is a map lookup, so no disk is read.
type pathsCase struct {
	env     map[string]string
	present map[string]bool
	flags   configpaths.Inputs

	// The working directory, and the failure to read it.
	cwd    string
	cwdErr error

	// folders holds the real folders when the scenario has a profiles folder, and symlink is the one symbolic link.
	folders map[string]bool
	symlink string

	chosen configpaths.Paths
}

// newPathsCase returns a process with no variable and no file, in the working directory /work.
func newPathsCase() pathsCase {
	return pathsCase{env: map[string]string{}, present: map[string]bool{}, cwd: "/work"}
}

// inputs returns the resolver inputs of the prepared process.
func (p *pathsCase) inputs() configpaths.Inputs {
	inputs := p.flags
	inputs.Getenv = lookup(p.env)
	inputs.Getwd = func() (string, error) { return p.cwd, p.cwdErr }
	inputs.Exists = func(path string) bool { return p.present[path] }
	if p.folders != nil {
		inputs.IsDir = func(path string) bool { return p.folders[path] }
		inputs.IsSymlink = func(path string) bool { return p.symlink != "" && path == p.symlink }
	}
	return inputs
}

// profilesDir returns the profiles folder under the home folder.
func profilesDir() string { return homeFolder + "/.config/retriever/profiles" }

// addProfiles gives the process a home folder whose user configuration folder holds the profiles folder, with one
// folder for each name.
func (p *pathsCase) addProfiles(names ...string) {
	p.env["HOME"] = homeFolder
	p.folders = map[string]bool{profilesDir(): true}
	for _, name := range names {
		p.folders[profilesDir()+"/"+name] = true
	}
}

func (w *world) registerConfigPathSteps(bind *bddsuite.Binder) {
	w.registerPathRuleGivens(bind)
	w.registerRefusedEnvironmentGivens(bind)
	w.registerProfileGivens(bind)
	bind.When(`^the caller resolves the paths$`, w.resolvePaths)
	bind.When(`^the caller resolves the connectors folder$`, w.resolvePaths)
	w.registerPathThens(bind)
}

func (w *world) registerPathRuleGivens(bind *bddsuite.Binder) {
	bind.Given(`^the catalog flag "([^"]*)", the variable "([^"]*)", a sources file in the working directory `+
		`"(yes|no)", and a home folder$`, w.everyCatalogRule)
	bind.Given(`^the catalog variable set to "([^"]*)" and no flag$`, func(value string) {
		w.paths.env["HOME"] = homeFolder
		w.paths.env["RETRIEVER_CATALOG"] = value
		w.paths.present["/work/sources.yml"] = true
	})
	bind.Given(`^the catalog flag "([^"]*)" and the working directory "([^"]*)"$`, func(flag, cwd string) {
		w.paths.env["HOME"] = homeFolder
		w.paths.flags.CatalogFlag = flag
		w.paths.cwd = cwd
	})
	bind.Given(`^the variable XDG_CONFIG_HOME set to "([^"]*)" and the home folder "([^"]*)" and no sources file `+
		`in the working directory$`, func(xdg, home string) {
		w.paths.env["HOME"] = home
		if xdg != "" {
			w.paths.env["XDG_CONFIG_HOME"] = xdg
		}
	})
	bind.Given(`^the connectors flag "([^"]*)" and the variable XDG_CONFIG_HOME set to "([^"]*)"$`,
		func(flag, xdg string) {
			w.paths.env["HOME"] = homeFolder
			w.paths.env["XDG_CONFIG_HOME"] = xdg
			w.paths.flags.ConnectorsFlag = flag
		})
}

func (w *world) registerRefusedEnvironmentGivens(bind *bddsuite.Binder) {
	bind.Given(`^an unreadable working directory and no catalog flag or variable$`, func() {
		w.paths.env["HOME"] = homeFolder
		w.paths.cwd = ""
		w.paths.cwdErr = errors.New("permission denied")
	})
	bind.Given(`^no catalog flag, no catalog variable, no sources file in the working directory, and no home folder$`,
		func() { w.paths.env = map[string]string{} })
	bind.Given(`^the catalog flag "([^"]*)" and the env file flag "([^"]*)" and no home folder$`, w.flagsWithoutAHome)
	bind.Given(`^no XDG_CONFIG_HOME and no home folder, the catalog flag "([^"]*)", and the env file flag "([^"]*)"$`,
		w.flagsWithoutAHome)
}

func (w *world) registerProfileGivens(bind *bddsuite.Binder) {
	bind.Given(`^a profiles folder under the user configuration folder with the profiles "([^"]*)" and "([^"]*)", `+
		`the profile flag "([^"]*)", and the variable RETRIEVER_PROFILE "([^"]*)"$`,
		func(first, second, flag, variable string) {
			w.paths.addProfiles(first, second)
			w.paths.flags.ProfileFlag = flag
			w.paths.env["RETRIEVER_PROFILE"] = variable
		})
	bind.Given(`^a profiles folder with the profile "([^"]*)" and the variable RETRIEVER_PROFILE "([^"]*)" `+
		`and no profile flag$`, func(name, variable string) {
		w.paths.addProfiles(name)
		w.paths.env["RETRIEVER_PROFILE"] = variable
	})
	bind.Given(`^a profiles folder with the profiles "([^"]*)" and "([^"]*)" and no profile flag or variable$`,
		func(first, second string) { w.paths.addProfiles(first, second) })
	bind.Given(`^a profiles folder with the profile flag "([^"]*)"$`, func(flag string) {
		w.paths.addProfiles()
		w.paths.flags.ProfileFlag = flag
	})
	bind.Given(`^a profiles folder with the profile "([^"]*)" and the catalog flag "([^"]*)"$`,
		func(name, catalogFlag string) {
			w.paths.addProfiles(name)
			w.paths.flags.ProfileFlag = name
			w.paths.flags.CatalogFlag = catalogFlag
		})
	bind.Given(`^no profiles folder and the profile flag "([^"]*)"$`, func(flag string) {
		w.paths.env["HOME"] = homeFolder
		w.paths.flags.ProfileFlag = flag
	})
	bind.Given(`^a profiles folder with the profile "([^"]*)" that is a symbolic link and the profile flag "([^"]*)"$`,
		func(name, flag string) {
			w.paths.addProfiles(name)
			w.paths.symlink = profilesDir() + "/" + name
			w.paths.flags.ProfileFlag = flag
		})
}

func (w *world) registerPathThens(bind *bddsuite.Binder) {
	bind.Then(`^the catalog path is "([^"]*)"$`, w.catalogPathIs)
	bind.Then(`^the catalog path follows the next rule$`, func() error {
		// The next rule after the variable is the sources file of the working directory.
		return w.catalogPathIs("/work/sources.yml")
	})
	bind.Then(`^the catalog path is "([^"]*)" and the env file path is "([^"]*)"$`, func(file, envFile string) error {
		if err := w.catalogPathIs(file); err != nil {
			return err
		}
		if w.paths.chosen.EnvFile != envFile {
			return fmt.Errorf("env file path = %q, want %q", w.paths.chosen.EnvFile, envFile)
		}
		return nil
	})
	bind.Then(`^the profile is "([^"]*)"$`, w.profileIs)
	bind.Then(`^the profile is "([^"]*)" and the catalog path is in the folder of "([^"]*)"$`,
		func(profile, folder string) error {
			if err := w.profileIs(profile); err != nil {
				return err
			}
			return w.catalogPathIs(profilesDir() + "/" + folder + "/sources.yml")
		})
	bind.Then(`^the call returns the error "(.*)" with the code "([^"]*)"$`, w.refusesWithCode)
	bind.Then(`^the connectors folder is "([^"]*)"$`, w.connectorsFolderIs)
	bind.Then(`^the connectors folder is empty and no error is returned$`, func() error {
		return w.connectorsFolderIs("")
	})
}

func (w *world) everyCatalogRule(flag, variable, local string) {
	w.paths.env["HOME"] = homeFolder
	w.paths.flags.CatalogFlag = flag
	if variable != "" {
		w.paths.env["RETRIEVER_CATALOG"] = variable
	}
	if local == "yes" {
		w.paths.present["/work/sources.yml"] = true
	}
}

func (w *world) flagsWithoutAHome(catalogFlag, envFileFlag string) {
	w.paths.flags.CatalogFlag = catalogFlag
	w.paths.flags.EnvFileFlag = envFileFlag
}

func (w *world) resolvePaths() {
	w.paths.chosen, w.err = configpaths.Resolve(w.paths.inputs())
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

func (w *world) profileIs(profile string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if w.paths.chosen.Profile != profile {
		return fmt.Errorf("profile = %q, want %q", w.paths.chosen.Profile, profile)
	}
	return nil
}

func (w *world) connectorsFolderIs(folder string) error {
	if err := w.succeeded(); err != nil {
		return err
	}
	if w.paths.chosen.Connectors != folder {
		return fmt.Errorf("connectors folder = %q, want %q", w.paths.chosen.Connectors, folder)
	}
	return nil
}

// refusesWithCode reports whether the call failed with exactly the message and the stable code given.
func (w *world) refusesWithCode(message, code string) error {
	if err := exactly(w.err, message); err != nil {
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
