//go:build integration

package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	"github.com/wahidyankf/super-agent/libs/go-retriever-plugin/internal/process"
)

// buildHelper compiles the fixture plugin and returns its path: the host runs this copy, and the tests pin it by
// hashing these bytes.
func buildHelper(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "plugintest")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, "testdata/plugin-helper.go")
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the fixture plugin: %v\n%s", err, data)
	}
	return out
}

// pinFile returns the lower-case hex SHA-256 of the file at path.
func pinFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the fixture plugin: %v", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// helperConfig returns the Config of the fixture plugin at path, pinned by its real bytes, with the sentinel credential.
func helperConfig(t *testing.T, path, identity string) Config {
	t.Helper()
	ref, err := contract.NewPluginRef(path, pinFile(t, path))
	if err != nil {
		t.Fatalf("NewPluginRef: %v", err)
	}
	return Config{
		Plugin:          ref,
		CredentialEnv:   "EXAMPLE_WIKI_API_KEY",
		CredentialValue: "credential-sentinel-9f2a",
		IdentityEnv:     "EXAMPLE_WIKI_EMAIL",
		IdentityValue:   identity,
		Timeout:         10 * time.Second,
	}
}

// TestIntegrationPluginSeesOnlyItsOwnCredential runs the env-printing plugin for real: the child sees exactly its
// own credential variable and, when declared, its identity variable, and nothing of the caller (P3 and the second
// gate).
func TestIntegrationPluginSeesOnlyItsOwnCredential(t *testing.T) {
	helper := buildHelper(t)
	t.Setenv("PARENT_SECRET_API_KEY", "parent-secret-3d0f")
	cfg := helperConfig(t, helper, "sentinel-77@example.test")
	reply, err := Call(context.Background(), cfg, "env", nil, Seams{})
	if err != nil {
		t.Fatalf("Call error = %v, want nil", err)
	}
	var decoded struct {
		Env []string `json:"env"`
	}
	if err := json.Unmarshal(reply.Result, &decoded); err != nil {
		t.Fatalf("decode the env result: %v", err)
	}
	// The reply is redacted (P6), so the values read [REDACTED]: their presence as markers proves the child
	// saw the secrets, and the exact two names prove it saw nothing else (P3).
	want := []string{
		"EXAMPLE_WIKI_API_KEY=[REDACTED]",
		"EXAMPLE_WIKI_EMAIL=[REDACTED]",
	}
	if strings.Join(decoded.Env, "\n") != strings.Join(want, "\n") {
		t.Fatalf("plugin env = %q, want only its own credential and identity, redacted", decoded.Env)
	}
	for _, entry := range decoded.Env {
		if strings.Contains(entry, "PARENT_SECRET") || strings.Contains(entry, "parent-secret-3d0f") {
			t.Fatalf("a parent credential reached the plugin: %q", entry)
		}
	}
}

// TestIntegrationPluginOutputLeaksNoSecret runs the env-printing plugin, which echoes its environment in its reply
// and on standard error: both read [REDACTED] (P6).
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationPluginOutputLeaksNoSecret(t *testing.T) {
	helper := buildHelper(t)
	cfg := helperConfig(t, helper, "")
	reply, err := Call(context.Background(), cfg, "env", nil, Seams{})
	if err != nil {
		t.Fatalf("Call error = %v, want nil", err)
	}
	for _, text := range []string{string(reply.Result), reply.Stderr} {
		if strings.Contains(text, "credential-sentinel-9f2a") {
			t.Fatalf("a plugin output holds the secret: %q", text)
		}
		if !strings.Contains(text, "[REDACTED]") {
			t.Fatalf("a plugin output holds no redaction: %q", text)
		}
	}
}

// TestIntegrationSilentPluginIsKilled runs the never-answering plugin for real: the host kills it at the limit and
// fails with the timeout the CLI reports as 124 (P4 and the third gate).
//
//nolint:paralleltest // a real process runs under a short time limit, which parallel load can outlast.
func TestIntegrationSilentPluginIsKilled(t *testing.T) {
	helper := buildHelper(t)
	cfg := helperConfig(t, helper, "")
	cfg.Timeout = 300 * time.Millisecond
	start := time.Now()
	_, err := Call(context.Background(), cfg, "silent", nil, Seams{})
	elapsed := time.Since(start)
	if _, ok := errors.AsType[TimeoutError](err); !ok {
		t.Fatalf("Call error = %#v, want TimeoutError", err)
	}
	if elapsed > 30*time.Second {
		t.Fatalf("a silenced call took %s: the plugin was not killed", elapsed)
	}
}

// TestIntegrationPinMismatchStartsNoProcess pins other bytes for the real fixture plugin: the mismatch fails
// before any process starts (P1 and the first gate).
//
//nolint:paralleltest // it forks go build, which can hold a parallel test's freshly written plugin open: ETXTBSY.
func TestIntegrationPinMismatchStartsNoProcess(t *testing.T) {
	helper := buildHelper(t)
	ref, err := contract.NewPluginRef(helper, strings.Repeat("0", 64))
	if err != nil {
		t.Fatalf("NewPluginRef: %v", err)
	}
	cfg := Config{Plugin: ref, CredentialEnv: "EXAMPLE_WIKI_API_KEY", CredentialValue: "v", Timeout: 10 * time.Second, IdentityEnv: "", IdentityValue: ""}
	if _, err := Call(context.Background(), cfg, "env", nil, Seams{}); err == nil {
		t.Fatal("Call accepted bytes that differ from the pin")
	} else if _, ok := errors.AsType[PinMismatchError](err); !ok {
		t.Fatalf("Call error = %#v, want PinMismatchError", err)
	}
}

// TestIntegrationFloodedFrameIsRefused runs the flooding plugin for real: a frame past 1 MiB fails the call.
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationFloodedFrameIsRefused(t *testing.T) {
	helper := buildHelper(t)
	cfg := helperConfig(t, helper, "")
	if _, err := Call(context.Background(), cfg, "flood", nil, Seams{}); err == nil {
		t.Fatal("Call accepted a frame past 1 MiB")
	} else if protocol, ok := errors.AsType[ProtocolError](err); !ok || protocol.Rule != "the plugin frame is larger than 1 MiB" {
		t.Fatalf("Call error = %#v, want the frame refusal", err)
	}
}

// TestIntegrationDeadChildExitsTwo runs a plugin that exits 127 at once: the child started, so the host reports
// that it answered nothing, and the run exits 2, never 127.
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationDeadChildExitsTwo(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "plugin")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 127\n"), 0o700); err != nil {
		t.Fatalf("write the dying plugin: %v", err)
	}
	ref, err := contract.NewPluginRef(script, pinFile(t, script))
	if err != nil {
		t.Fatalf("NewPluginRef: %v", err)
	}
	cfg := Config{Plugin: ref, CredentialEnv: "EXAMPLE_WIKI_API_KEY", CredentialValue: "v", Timeout: 10 * time.Second, IdentityEnv: "", IdentityValue: ""}
	if _, err := Call(context.Background(), cfg, "env", nil, Seams{}); err == nil {
		t.Fatal("Call accepted a plugin that died at once")
	} else if _, ok := errors.AsType[ProtocolError](err); !ok {
		t.Fatalf("Call error = %#v, want ProtocolError, never the child status", err)
	}
}

// TestIntegrationGatewayServesASource runs a source through the real fixture plugin: the gateway maps the served
// collections onto domain values.
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationGatewayServesASource(t *testing.T) {
	source := integrationPluginSource(t, buildHelper(t))
	creds, err := newIntegrationCredentials("EXAMPLE_OUTLINE_API_KEY", "example-key")
	if err != nil {
		t.Fatalf("credentials: %v", err)
	}
	gw := &Gateway{Source: source, Credentials: creds, Identities: creds, Timeout: 10 * time.Second}
	collections, err := gw.ListCollections(context.Background())
	if err != nil {
		t.Fatalf("ListCollections error = %v, want nil", err)
	}
	if len(collections) != 1 || collections[0].ID != "c1" || collections[0].Name != "One" {
		t.Fatalf("collections = %+v, want the served collection", collections)
	}
}

// integrationPluginSource returns the outline source whose plugin is the helper at path, pinned by its bytes.
func integrationPluginSource(t *testing.T, helper string) contract.Source {
	t.Helper()
	ref, err := contract.NewPluginRef(helper, pinFile(t, helper))
	if err != nil {
		t.Fatalf("NewPluginRef: %v", err)
	}
	ident, err := contract.NewSourceID("docs")
	if err != nil {
		t.Fatalf("NewSourceID: %v", err)
	}
	endpoint, err := contract.NewEndpoint("https://docs.example.test")
	if err != nil {
		t.Fatalf("NewEndpoint: %v", err)
	}
	credential, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		t.Fatalf("NewCredentialRef: %v", err)
	}
	tags, err := contract.NewTagSet()
	if err != nil {
		t.Fatalf("NewTagSet: %v", err)
	}
	return contract.NewSource(ident, contract.KindOutline, tags, endpoint, credential).WithPlugin(ref)
}

// laggingCommand is the production command read by a host that falls behind: every read of the error output waits
// first, so the plugin has exited while much of its output is still in the pipe.
type laggingCommand struct{ Command }

func (c laggingCommand) StderrPipe() (io.ReadCloser, error) {
	pipe, err := c.Command.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open the lagging diagnostics: %w", err)
	}
	return laggingReader{pipe}, nil
}

// laggingReader waits before each read. The wait only has to outlast the exit of a plugin.
type laggingReader struct{ io.ReadCloser }

func (r laggingReader) Read(chunk []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	return r.ReadCloser.Read(chunk)
}

// scriptConfig writes an executable shell plugin holding body and returns its Config, pinned by its bytes.
func scriptConfig(t *testing.T, body string) Config {
	t.Helper()
	script := filepath.Join(t.TempDir(), "plugin")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nread line\n"+body), 0o700); err != nil {
		t.Fatalf("write the plugin: %v", err)
	}
	return helperConfig(t, script, "")
}

// TestIntegrationALaggingHostKeepsTheFirst64KiBOfErrorOutput writes more error output than a pipe holds, before and
// after the reply, to a host that reads it slowly: the exit of the plugin must lose none of the first 64 KiB.
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationALaggingHostKeepsTheFirst64KiBOfErrorOutput(t *testing.T) {
	const flood = "head -c 102400 /dev/zero | tr '\\0' e >&2\n"
	const answer = `printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'` + "\n"
	lagging := Seams{NewCommand: func(path, dir string, env []string) Command {
		return laggingCommand{process.New(path, dir, env)}
	}}
	for name, body := range map[string]string{"before the reply": flood + answer, "after the reply": answer + flood} {
		t.Run(name, func(t *testing.T) {
			reply, err := Call(context.Background(), scriptConfig(t, body), "env", nil, lagging)
			if err != nil {
				t.Fatalf("Call error = %v, want the reply", err)
			}
			if reply.Stderr != strings.Repeat("e", MaxStderrBytes) {
				t.Fatalf("kept error output holds %d bytes, want exactly the first 64 KiB", len(reply.Stderr))
			}
		})
	}
}

// TestIntegrationAChildHoldingTheErrorOutputDoesNotHoldTheCall answers and exits while a child of the plugin keeps
// the error output open: the wait for the output is bounded, well inside the grace that a lingering plugin gets.
//
//nolint:paralleltest // it runs a freshly written plugin copy, which a parallel test's fork can hold open: ETXTBSY.
func TestIntegrationAChildHoldingTheErrorOutputDoesNotHoldTheCall(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	cfg := scriptConfig(t, "sleep 30 &\necho $! > '"+pidFile+"'\necho note >&2\n"+
		`printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'`+"\n")
	t.Cleanup(func() { killRecorded(t, pidFile) })
	start := time.Now()
	reply, err := Call(context.Background(), cfg, "env", nil, Seams{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Call error = %v, want the reply", err)
	}
	if elapsed >= exitGrace {
		t.Fatalf("the call took %s: a child that holds the error output held the call", elapsed)
	}
	if reply.Stderr != "note\n" {
		t.Fatalf("Stderr = %q, want what the plugin wrote", reply.Stderr)
	}
}

// killRecorded ends the process whose ID the plugin wrote to path: the child this test made the plugin leave behind.
func killRecorded(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("read the child's ID: %v", err)
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Errorf("parse the child's ID: %v", err)
		return
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Errorf("end the child %d: %v", pid, err)
	}
}

// integrationCredentials resolves one credential from memory.
type integrationCredentials struct {
	name  string
	value string
}

func newIntegrationCredentials(name, value string) (*integrationCredentials, error) {
	if name == "" || value == "" {
		return nil, errors.New("a credential needs a name and a value")
	}
	return &integrationCredentials{name: name, value: value}, nil
}

func (c *integrationCredentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	if ref.Name() != c.name {
		return contract.ApiKey{}, contract.MissingKeyError{Variable: ref.Name()}
	}
	return contract.NewApiKey(ref.Name(), c.value)
}

func (c *integrationCredentials) Identity(ref contract.IdentityRef) (contract.Identity, error) {
	return contract.Identity{}, contract.MissingKeyError{Variable: ref.Name()}
}
