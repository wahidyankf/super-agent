//go:build integration

package integration_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/configpaths"
)

// realInputs returns the resolver inputs over the real working directory and file metadata. The variables are the ones of
// env and no others, so no variable of the caller's environment reaches the resolver. Each check follows no symbolic
// link, so a link is seen as a link.
func realInputs(env map[string]string) configpaths.Inputs {
	return configpaths.Inputs{
		Getenv: func(name string) string { return env[name] },
		Getwd:  os.Getwd,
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

// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: The first rule that applies sets the catalog path
func TestTheFirstRuleThatAppliesSetsTheCatalogPath(t *testing.T) {
	cases := []struct {
		name  string
		flag  string
		env   string
		atCwd bool
		path  func(home, wd string) string
	}{
		{
			"the flag wins", "/flag/sources.yml", "/env/sources.yml", true,
			func(string, string) string { return "/flag/sources.yml" },
		},
		{
			"the variable is next", "", "/env/sources.yml", true,
			func(string, string) string { return "/env/sources.yml" },
		},
		{
			"the working directory file is next", "", "", true,
			func(_, wd string) string { return filepath.Join(wd, "sources.yml") },
		},
		{
			"the user folder is last", "", "", false,
			func(home, _ string) string { return filepath.Join(home, ".config", "retriever", "sources.yml") },
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			home := t.TempDir()
			workDir := t.TempDir()
			t.Chdir(workDir)
			env := map[string]string{"HOME": home}
			if testCase.env != "" {
				env["RETRIEVER_CATALOG"] = testCase.env
			}
			if testCase.atCwd {
				writeFiles(t, workDir, map[string]string{"sources.yml": outlineDocsYAML})
			}
			in := realInputs(env)
			in.CatalogFlag = testCase.flag
			paths, err := configpaths.Resolve(in)
			if err != nil {
				t.Fatalf("Resolve error = %v", err)
			}
			if want := testCase.path(home, workDir); paths.Catalog != want {
				t.Fatalf("catalog path = %q, want %q", paths.Catalog, want)
			}
		})
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: A profile flag wins over the profile variable
func TestAProfileFlagWinsOverTheProfileVariable(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	profiles := filepath.Join(home, ".config", "retriever", "profiles")
	for _, name := range []string{"work", "home"} {
		if err := os.MkdirAll(filepath.Join(profiles, name), 0o750); err != nil {
			t.Fatalf("make profile %s: %v", name, err)
		}
	}
	in := realInputs(map[string]string{"HOME": home, "RETRIEVER_PROFILE": "home"})
	in.ProfileFlag = "work"
	paths, err := configpaths.Resolve(in)
	if err != nil {
		t.Fatalf("Resolve error = %v", err)
	}
	if paths.Profile != "work" {
		t.Fatalf("profile = %q, want work", paths.Profile)
	}
	if want := filepath.Join(profiles, "work", "sources.yml"); paths.Catalog != want {
		t.Fatalf("catalog path = %q, want %q", paths.Catalog, want)
	}
}

// @scenario specs/libs/go-retriever-runtime/behaviours/config-paths.feature: A profile folder that is a symbolic link is refused
func TestAProfileFolderThatIsASymbolicLinkIsRefused(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	profiles := filepath.Join(home, ".config", "retriever", "profiles")
	target := t.TempDir()
	if err := os.MkdirAll(profiles, 0o750); err != nil {
		t.Fatalf("make the profiles folder: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(profiles, "work")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	in := realInputs(map[string]string{"HOME": home})
	in.ProfileFlag = "work"
	_, err := configpaths.Resolve(in)
	wantContains(t, err, "the profile folder is a symbolic link, which is refused")
}
