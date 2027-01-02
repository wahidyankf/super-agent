package unit_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"

	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
)

// pluginPath is the absolute path the catalog names for the plugin, and pluginBody() is the content that the pin checks.
const pluginPath = "/opt/plugins/wiki"

func pluginBody() []byte { return []byte("#!/bin/sh\necho v1\n") }

// copyPath is the private copy that Call runs: the first private folder, then the name plugin.
const copyPath = "/private/1/plugin"

// sentinel is the credential value of every scenario.
const sentinel = "credential-sentinel-9f2a"

// okFrame is one reply frame with the result object given, followed by the newline that ends a frame.
func okFrame(result string) string {
	return `{"jsonrpc":"2.0","id":1,"result":` + result + "}\n"
}

// pinOf returns the lower-case hex SHA-256 of data, the pin a catalog names for those bytes.
func pinOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// checkedRef returns the reference to the plugin whose pin matches pluginBody().
func checkedRef() (contract.PluginRef, error) {
	return contract.NewPluginRef(pluginPath, pinOf(pluginBody()))
}

// callConfig returns the configuration of one call to the checked plugin, with the credential sentinel and no identity.
// The sentinel is never a real secret: it only has to be recognisable in the redacted output.
func callConfig(timeout time.Duration) (plugin.Config, error) {
	ref, err := checkedRef()
	if err != nil {
		return plugin.Config{}, err
	}
	return plugin.Config{
		Plugin:          ref,
		CredentialEnv:   "EXAMPLE_WIKI_API_KEY",
		CredentialValue: sentinel,
		Timeout:         timeout,
		IdentityEnv:     "",
		IdentityValue:   "",
	}, nil
}

// memFiles is an in-memory plugin.Files. It holds the plugin file at pluginPath and records each private folder it
// removes. Each failure is one field, and onCopy runs after the copy is written, before the check.
type memFiles struct {
	files     map[string][]byte
	dir       string
	mkdirErr  error
	copyErr   error
	hashErr   error
	removeErr error
	onCopy    func(f *memFiles)
	removed   []string
}

// newMemFiles returns the fake with the plugin file holding body, and one private folder named /private/1.
func newMemFiles(body []byte) *memFiles {
	return &memFiles{files: map[string][]byte{pluginPath: append([]byte(nil), body...)}, dir: "/private/1"}
}

func (f *memFiles) MakePrivateDir() (string, error) {
	if f.mkdirErr != nil {
		return "", f.mkdirErr
	}
	return f.dir, nil
}

func (f *memFiles) CopyFile(src, dst string) error {
	if f.copyErr != nil {
		return f.copyErr
	}
	data, ok := f.files[src]
	if !ok {
		return errors.New("no such plugin file")
	}
	f.files[dst] = append([]byte(nil), data...)
	if f.onCopy != nil {
		f.onCopy(f)
	}
	return nil
}

func (f *memFiles) HashFile(path string) (string, error) {
	if f.hashErr != nil {
		return "", f.hashErr
	}
	data, ok := f.files[path]
	if !ok {
		return "", errors.New("no file to hash")
	}
	return pinOf(data), nil
}

func (f *memFiles) RemoveAll(path string) error {
	f.removed = append(f.removed, path)
	return f.removeErr
}

// fakeCommand is a plugin.Command that starts no process. Its pipes carry the bytes the test gives, and each failure is
// one field. holdStdout keeps the output silent and holdWait keeps the process running, until KillGroup ends it. Every
// start and kill is recorded, so a test reads what the host did.
type fakeCommand struct {
	mu sync.Mutex

	stdinErr  error
	stdoutErr error
	stderrErr error
	startErr  error
	writeErr  error
	closeErr  error

	stdout     io.Reader
	stderr     io.Reader
	holdStdout bool
	holdWait   bool

	builds     int
	path, dir  string
	env        []string
	frames     [][]byte
	groupKills int

	released    chan struct{}
	releaseOnce sync.Once
}

// newFakeCommand returns a command whose process writes stdout and nothing on its error output.
func newFakeCommand(stdout string) *fakeCommand {
	return &fakeCommand{stdout: strings.NewReader(stdout), stderr: strings.NewReader(""), released: make(chan struct{})}
}

// record notes one build of the command, with its path, working folder, and environment.
func (c *fakeCommand) record(path, dir string, env []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.builds++
	c.path, c.dir, c.env = path, dir, append([]string(nil), env...)
}

// killed reports how many times the process group was ended.
func (c *fakeCommand) killed() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.groupKills
}

// sentFrames returns a copy of the frames the host wrote to the process input.
func (c *fakeCommand) sentFrames() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([][]byte, len(c.frames))
	for i, frame := range c.frames {
		out[i] = append([]byte(nil), frame...)
	}
	return out
}

func (c *fakeCommand) StdinPipe() (io.WriteCloser, error) {
	if c.stdinErr != nil {
		return nil, c.stdinErr
	}
	return &fakeStdin{c: c}, nil
}

func (c *fakeCommand) StdoutPipe() (io.ReadCloser, error) {
	if c.stdoutErr != nil {
		return nil, c.stdoutErr
	}
	return io.NopCloser(gated{c: c, r: c.stdout}), nil
}

func (c *fakeCommand) StderrPipe() (io.ReadCloser, error) {
	if c.stderrErr != nil {
		return nil, c.stderrErr
	}
	return io.NopCloser(c.stderr), nil
}

func (c *fakeCommand) Start() error { return c.startErr }

func (c *fakeCommand) Wait() error {
	if c.holdWait {
		<-c.released
	}
	return nil
}

// KillGroup ends the fake process: it counts the kill and releases every call that waits on the process.
func (c *fakeCommand) KillGroup() error {
	c.mu.Lock()
	c.groupKills++
	c.mu.Unlock()
	c.releaseOnce.Do(func() { close(c.released) })
	return nil
}

// fakeStdin records each write to the process input, and fails with writeErr or closeErr when one is set.
type fakeStdin struct {
	c *fakeCommand
}

func (s *fakeStdin) Write(path []byte) (int, error) {
	if s.c.writeErr != nil {
		return 0, s.c.writeErr
	}
	s.c.mu.Lock()
	s.c.frames = append(s.c.frames, append([]byte(nil), path...))
	s.c.mu.Unlock()
	return len(path), nil
}

func (s *fakeStdin) Close() error { return s.c.closeErr }

// gated is the process output. While the process is held silent, a read waits for KillGroup and then ends.
type gated struct {
	c *fakeCommand
	r io.Reader
}

func (g gated) Read(p []byte) (int, error) {
	if g.c.holdStdout {
		<-g.c.released
		return 0, io.EOF
	}
	return g.r.Read(p)
}

// fakeProc is a plugin.Proc that answers from memory, for the scenarios whose failures sit above the pipes.
type fakeProc struct {
	writeErr error
	reply    []byte
	readErr  error
}

func (p *fakeProc) Write(_ []byte) error { return p.writeErr }

func (p *fakeProc) Read() ([]byte, error) {
	if p.readErr != nil {
		return nil, p.readErr
	}
	return append([]byte(nil), p.reply...), nil
}

func (p *fakeProc) Stderr() []byte { return nil }
func (p *fakeProc) Kill() error    { return nil }
func (p *fakeProc) Wait() error    { return nil }

// never is a timer that does not fire. A call whose reply arrives first never reaches its limit.
func never(time.Duration) <-chan time.Time { return make(chan time.Time) }

// fired is a timer that has already fired. A call that gets no reply reaches its limit at once.
func fired(time.Duration) <-chan time.Time {
	c := make(chan time.Time, 1)
	c <- time.Time{}
	return c
}

// graceFires fires only the wait that follows an answer, which the library bounds at five seconds. The reply then
// wins the race with the call limit, so the grace timer decides whether the process is killed.
func graceFires(d time.Duration) <-chan time.Time {
	if d == 5*time.Second {
		return fired(d)
	}
	return never(d)
}

// seamsWith returns the seams of one call: files serves the file calls, cmd is the one process the call starts, and
// after is the timer. The process is built through the command seam, so the real pipes and the real frame reader run
// over the fake.
func seamsWith(files *memFiles, cmd *fakeCommand, after func(time.Duration) <-chan time.Time) plugin.Seams {
	return plugin.Seams{
		Files: files,
		NewCommand: func(path, dir string, env []string) plugin.Command {
			cmd.record(path, dir, env)
			return cmd
		},
		After: after,
	}
}

// fakeCredentials is a ports.Credentials and a ports.Identities. Each lookup is counted, and a value set to an error
// fails the lookup with it.
type fakeCredentials struct {
	apiKey    string
	apiErr    error
	apiReads  int
	address   string
	identErr  error
	identRead int
}

func (c *fakeCredentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	c.apiReads++
	if c.apiErr != nil {
		return contract.ApiKey{}, c.apiErr
	}
	return contract.NewApiKey(ref.Name(), c.apiKey)
}

func (c *fakeCredentials) Identity(ref contract.IdentityRef) (contract.Identity, error) {
	c.identRead++
	if c.identErr != nil {
		return contract.Identity{}, c.identErr
	}
	return contract.NewIdentity(ref.Name(), c.address)
}

// wikiSource returns the outline source "docs" of the catalog, with the checked plugin when withPlugin is set and the
// identity name when withIdentity is set.
func wikiSource(withPlugin, withIdentity bool) (contract.Source, error) {
	ident, identErr := contract.NewSourceID("docs")
	endpoint, endpointErr := contract.NewEndpoint("https://docs.example.test")
	credential, credentialErr := contract.NewCredentialRef("EXAMPLE_WIKI_API_KEY")
	tags, tagsErr := contract.NewTagSet()
	identity, identityErr := contract.NewIdentityRef("EXAMPLE_WIKI_EMAIL")
	ref, refErr := checkedRef()
	if err := errors.Join(identErr, endpointErr, credentialErr, tagsErr, identityErr, refErr); err != nil {
		return contract.Source{}, err
	}
	src := contract.NewSource(ident, contract.KindOutline, tags, endpoint, credential)
	if withIdentity {
		src = src.WithIdentity(identity)
	}
	if withPlugin {
		src = src.WithPlugin(ref)
	}
	return src, nil
}
