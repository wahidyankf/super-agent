//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// helperPath is the fixture plugin: one program whose behaviour the request method selects. TestMain builds it once.
//
//nolint:gochecknoglobals // TestMain builds the fixture once, and every test of the package reads its path.
var helperPath string

// TestMain builds the fixture plugin into a folder of its own, runs the tests, and removes the folder.
func TestMain(m *testing.M) {
	os.Exit(runWithFixture(m))
}

// runWithFixture builds the fixture plugin, runs the tests, removes the fixture folder, and returns the exit code. A
// failed setup logs its reason and returns 1.
func runWithFixture(m *testing.M) int {
	dir, err := os.MkdirTemp("", "retriever-plugin-fixture-")
	if err != nil {
		log.Printf("make the fixture folder: %v", err)
		return 1
	}
	defer removeFixture(dir)
	helperPath = filepath.Join(dir, "plugintest")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", helperPath, "../../testdata/plugin-helper.go")
	if out, buildErr := build.CombinedOutput(); buildErr != nil {
		log.Printf("build the fixture plugin: %v\n%s", buildErr, out)
		return 1
	}
	return m.Run()
}

// removeFixture removes the fixture folder after the run. A failure leaves a folder in the temporary area, so it is
// logged and does not change the exit code of the tests.
func removeFixture(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("remove the fixture folder: %v", err)
	}
}

// realFiles is the production plugin.Files over the real disk. It records every private folder it makes, and afterCopy
// runs with the path of the original after each copy, so a test can change the original before the check.
type realFiles struct {
	afterCopy func(original string)
	made      []string
}

func (f *realFiles) MakePrivateDir() (string, error) {
	dir, err := os.MkdirTemp("", "retriever-plugin-")
	if err == nil {
		f.made = append(f.made, dir)
	}
	return dir, err
}

func (f *realFiles) CopyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o700); err != nil {
		return err
	}
	if f.afterCopy != nil {
		f.afterCopy(src)
	}
	return nil
}

func (f *realFiles) HashFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (f *realFiles) RemoveAll(path string) error { return os.RemoveAll(path) }

// writeScript writes an executable script named name in dir and returns its path.
func writeScript(dir, name, body string) (string, error) {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		return "", fmt.Errorf("write the script %s: %w", name, err)
	}
	return path, nil
}

// sentinel is the credential value of every scenario.
const sentinel = "credential-sentinel-9f2a"

// fileSHA returns the lower-case hex SHA-256 of the file at path.
func fileSHA(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// checkedRef returns the reference to the plugin at path, pinned by its own bytes.
func checkedRef(path string) (contract.PluginRef, error) {
	pin, err := fileSHA(path)
	if err != nil {
		return contract.PluginRef{}, err
	}
	return contract.NewPluginRef(path, pin)
}

// configFor returns the call configuration of the plugin ref under a ten second limit, with the credential sentinel and
// no identity. The sentinel is not a real secret: it only has to show in the redacted output.
func configFor(ref contract.PluginRef) plugin.Config {
	return plugin.Config{
		Plugin:          ref,
		CredentialEnv:   "EXAMPLE_WIKI_API_KEY",
		CredentialValue: sentinel,
		Timeout:         10 * time.Second,
		IdentityEnv:     "",
		IdentityValue:   "",
	}
}

// fixedCredentials is a ports.Credentials and a ports.Identities that answers from memory, counting each read.
type fixedCredentials struct {
	apiReads int
	apiErr   error
	identErr error
}

func (c *fixedCredentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	c.apiReads++
	if c.apiErr != nil {
		return contract.ApiKey{}, c.apiErr
	}
	return contract.NewApiKey(ref.Name(), sentinel)
}

func (c *fixedCredentials) Identity(ref contract.IdentityRef) (contract.Identity, error) {
	if c.identErr != nil {
		return contract.Identity{}, c.identErr
	}
	return contract.NewIdentity(ref.Name(), "name@example.test")
}

// wikiSource returns the outline source "docs" served by the plugin ref, with the identity name when withIdentity is
// set.
func wikiSource(ref contract.PluginRef, withIdentity bool) (contract.Source, error) {
	ident, identErr := contract.NewSourceID("docs")
	endpoint, endpointErr := contract.NewEndpoint("https://docs.example.test")
	credential, credentialErr := contract.NewCredentialRef("EXAMPLE_WIKI_API_KEY")
	tags, tagsErr := contract.NewTagSet()
	identity, identityErr := contract.NewIdentityRef("EXAMPLE_WIKI_EMAIL")
	if err := errors.Join(identErr, endpointErr, credentialErr, tagsErr, identityErr); err != nil {
		return contract.Source{}, err
	}
	src := contract.NewSource(ident, contract.KindOutline, tags, endpoint, credential).WithPlugin(ref)
	if withIdentity {
		src = src.WithIdentity(identity)
	}
	return src, nil
}

// processGone reports whether the process pid no longer runs. A process that has died but not been reaped counts as
// gone, because it holds no resources and runs no code.
func processGone(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	// The state is the field after the command name, which sits in parentheses.
	fields := strings.Fields(string(stat[strings.LastIndex(string(stat), ")")+1:]))
	return len(fields) > 0 && fields[0] == "Z"
}

// waitUntil polls cond until it holds or the limit runs out, and reports whether it held. It is a bounded readiness
// check, not a fixed sleep.
func waitUntil(limit time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

// readPID returns the process ID written to path by a script, or 0 when the file does not hold one yet.
func readPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var pid int
	if _, err := fmt.Sscan(string(data), &pid); err != nil {
		return 0
	}
	return pid
}
