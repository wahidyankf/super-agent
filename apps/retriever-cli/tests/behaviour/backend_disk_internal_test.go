//go:build integration || e2e

package behaviour

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/domain"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/adapters/in/graphql"
)

// errNoBinary is the error of a process at a level without a built binary.
var errNoBinary = errors.New("the end-to-end level has no built retriever binary")

// diskBackend keeps a scenario on the real disk. The integration level runs commands in process, with the real
// environment and the working directory moved to the scenario folder; the end-to-end level runs the built binary, with
// the environment the scenario names, and leaves the process state alone.
type diskBackend struct {
	outer  *testing.T
	inProc bool
	binary string

	root     string
	cwd      string
	savedEnv []string
}

// newDiskBackend returns a disk backend for one scenario. An in-process backend moves the working directory and the
// process environment, and restores them in stop. A binary backend runs the file at binary.
func newDiskBackend(t *testing.T, inProcess bool, binary string) backend { //nolint:ireturn // the suite picks its store through the backend seam.
	t.Helper()
	return &diskBackend{outer: t, inProc: inProcess, binary: binary}
}

// start creates the scenario folder. An in-process backend also saves the working directory and the environment, and
// makes the folder the working directory.
func (d *diskBackend) start() (string, error) {
	d.root = d.outer.TempDir()
	if d.inProc {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		d.cwd = cwd
		d.savedEnv = os.Environ()
		if err := os.Chdir(d.root); err != nil {
			return "", err
		}
	}
	return d.root, nil
}

// stop restores the working directory and the process environment that start saved.
func (d *diskBackend) stop() {
	if !d.inProc {
		return
	}
	if d.cwd != "" {
		_ = os.Chdir(d.cwd) //nolint:errcheck // it restores the folder the scenario changed; nothing is left to undo on failure.
	}
	if d.savedEnv != nil {
		os.Clearenv()
		for _, kv := range d.savedEnv {
			k, v, _ := strings.Cut(kv, "=")
			_ = os.Setenv(k, v) //nolint:errcheck // it restores a saved variable; a valid saved name cannot fail.
		}
	}
}

// inProcess reports whether the backend runs commands in this process.
func (d *diskBackend) inProcess() bool { return d.inProc }

// adoptEnv makes the process environment exactly env. The credentials adapter reads secrets with os.Getenv, so a
// variable the scenario does not set must be absent from the process, not inherited from the developer's shell.
func (d *diskBackend) adoptEnv(env map[string]string) {
	os.Clearenv()
	for k, v := range env {
		_ = os.Setenv(k, v) //nolint:errcheck // the names come from the scenario table, which holds valid names.
	}
}

// getwd returns the process working directory.
func (d *diskBackend) getwd() (string, error) { return os.Getwd() }

// writeFile creates or replaces the file at name, with its folder. The file is private to its owner.
func (d *diskBackend) writeFile(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return err
	}
	return os.WriteFile(name, data, 0o600)
}

// mkdir creates the folder at name, with its parents.
func (d *diskBackend) mkdir(name string) error { return os.MkdirAll(name, 0o750) }

// readFile returns the bytes of the file at name.
func (d *diskBackend) readFile(name string) ([]byte, error) { return os.ReadFile(name) }

// regularFile reports whether a regular file exists at name, as the composition root checks it.
func (d *diskBackend) regularFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

// dirExists reports whether a real folder exists at name. Lstat is used so a symbolic link never counts as a folder.
func (d *diskBackend) dirExists(name string) bool {
	info, err := os.Lstat(name)
	return err == nil && info.IsDir()
}

// symlink makes a real symbolic link at link that points at target, as the user would create one.
func (d *diskBackend) symlink(target, link string) error { return os.Symlink(target, link) }

// isSymlink reports whether a symbolic link is at name. Lstat describes the link itself, so the link is never followed.
func (d *diskBackend) isSymlink(name string) bool {
	info, err := os.Lstat(name)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// pluginSeams returns the production plugin seams: the zero value, which the plugin package reads as the real file copy,
// the real process start, and time.After. realHost leaves its plugin seams zero in the same way.
func (d *diskBackend) pluginSeams(*world) plugin.Seams { return plugin.Seams{} }

// pluginStarts counts the plugin processes that started, through the marker file that a plugin script writes when it runs.
func (d *diskBackend) pluginStarts() int {
	if d.regularFile(filepath.Join(d.root, pluginMarker)) {
		return 1
	}
	return 0
}

// walk returns every regular file under root, keyed by slash path relative to root.
func (d *diskBackend) walk(root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return files, err
}

// dirFiles returns the regular files directly inside the folder at name. A folder that does not exist holds none.
func (d *diskBackend) dirFiles(name string) (map[string]string, error) {
	entries, err := os.ReadDir(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(name, entry.Name()))
		if err != nil {
			return nil, err
		}
		files[entry.Name()] = string(data)
	}
	return files, nil
}

// credentials reads the env file with the real environment, as the composition root does. The process environment is
// the scenario environment, because adoptEnv made it so.
func (d *diskBackend) credentials(name string, _ func(string) string) (*envfile.Credentials, error) {
	return envfile.NewWithFiles(name, os.Getenv, envfile.Files{FS: os.DirFS(filepath.Dir(name)), SameFile: os.SameFile})
}

// loadCatalog reads the catalog from the real disk, as the composition root does.
func (d *diskBackend) loadCatalog(name string, kinds domain.KindSet, digests map[string]string, profile string) (domain.Catalog, error) {
	loader, err := catalog.NewWithFiles(name, catalog.Files{FS: os.DirFS(filepath.Dir(name)), SameFile: os.SameFile}, kinds)
	if err != nil {
		return domain.Catalog{}, err
	}
	return loader.WithSpecDigests(digests).WithProfile(profile).Load()
}

// connectorsFolder returns the connector spec folder on the real disk, as the composition root opens it.
func (d *diskBackend) connectorsFolder(dir string) fs.FS { return os.DirFS(dir) }

// sink returns the Markdown sink that writes into dir on the real disk, as the composition root builds it.
func (d *diskBackend) sink(dir string) ports.ExportSink {
	return markdownfiles.New(dir, func(dir, pattern string) (markdownfiles.TempFile, error) {
		return os.CreateTemp(dir, pattern)
	}, markdownfiles.Folder{MkdirAll: os.MkdirAll, Rename: os.Rename, Remove: os.Remove})
}

// spawnServe starts the built binary as retriever serve, with the scenario environment, in the scenario folder.
func (d *diskBackend) spawnServe(state *world, argv []string) (*serveSession, error) {
	if d.binary == "" {
		return nil, errNoBinary
	}
	cmd := exec.CommandContext(context.Background(), d.binary, argv...)
	cmd.Dir = state.workdir()
	cmd.Env = state.envList()
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("start retriever serve: %w", err)
	}
	session := &serveSession{
		signal: func(sig os.Signal) error { return cmd.Process.Signal(sig) },
		end: endState{
			exited: make(chan int, 1),
			kill:   func() { _ = cmd.Process.Kill() }, //nolint:errcheck // the process may have ended already; Wait reaps it.
		},
	}
	go func() { session.end.exited <- exitCodeOf(cmd.Wait()) }()
	state.procKill = append(state.procKill, session.end.kill)
	lines := make(chan string, 16)
	go readLines(stdout, lines)
	addr, err := awaitServeLine(lines)
	if err != nil {
		return nil, err
	}
	session.addr = addr
	return session, nil
}

// spawnMCP starts the built binary as retriever mcp, with the scenario environment, in the scenario folder.
func (d *diskBackend) spawnMCP(state *world, argv []string) (*mcpSession, error) {
	if d.binary == "" {
		return nil, errNoBinary
	}
	cmd := exec.CommandContext(context.Background(), d.binary, argv...)
	cmd.Dir = state.workdir()
	cmd.Env = state.envList()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start retriever mcp: %w", err)
	}
	session := &mcpSession{
		stdin:  stdin,
		lines:  make(chan string, 64),
		signal: func(sig os.Signal) error { return cmd.Process.Signal(sig) },
		end: endState{
			exited: make(chan int, 1),
			kill:   func() { _ = cmd.Process.Kill() }, //nolint:errcheck // the process may have ended already; Wait reaps it.
		},
	}
	go func() { session.end.exited <- exitCodeOf(cmd.Wait()) }()
	go readLines(stdout, session.lines)
	state.procKill = append(state.procKill, func() {
		_ = session.stdin.Close() //nolint:errcheck // the process may have closed its input already.
		session.end.kill()
	})
	return session, nil
}

// runBinary runs the built binary once, with the scenario environment, in the scenario folder, and records its result.
// A standard output with no reader ends the process by SIGPIPE, as a closed pipe does.
func (d *diskBackend) runBinary(state *world, argv []string) error {
	if d.binary == "" {
		return errNoBinary
	}
	cmd := exec.CommandContext(context.Background(), d.binary, argv...)
	cmd.Dir = state.workdir()
	cmd.Env = state.envList()
	cmd.Stdin = strings.NewReader(state.stdin)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	if state.stdoutClosed {
		reader, writer, err := os.Pipe()
		if err != nil {
			return err
		}
		_ = reader.Close()   //nolint:errcheck // the Close of a pipe reader always returns nil.
		defer writer.Close() //nolint:errcheck // the Close of a pipe writer always returns nil.
		cmd.Stdout = writer
	}
	cmd.Stderr = &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return fmt.Errorf("start retriever: %w", err)
	}
	state.record(exitCodeOf(err), &out, &errb)
	return nil
}

// exitCodeOf returns the status of a finished process: its exit code, or 128+N when signal N ended it, as the shell
// reports it.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return -1
	}
	if st, ok := exitErr.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return 128 + int(st.Signal())
	}
	return exitErr.ExitCode()
}

// init arms the reply deadline of the disk levels: a real timer that fails a scenario whose process never answers. The
// unit level keeps the nil deadline of process_internal_test.go and arms no timer.
func init() { //nolint:gochecknoinits // the tagged build sets the seam before any test runs; a build tag has no other hook.
	replyDeadline = func() <-chan time.Time { return time.After(replyTimeout) }
}

// listenPort opens the real loopback listener of a port, as retriever serve does.
func (d *diskBackend) listenPort(port int) (net.Listener, error) { return graphql.Listen(port) }

// listenTCP opens a real listener for a stub.
func (d *diskBackend) listenTCP(network, address string) (net.Listener, error) {
	var config net.ListenConfig
	return config.Listen(context.Background(), network, address)
}

// seamClient returns the seam's client unchanged: the disk levels dial the real loopback stubs.
func (d *diskBackend) seamClient(c *http.Client) *http.Client { return c }

// httpClient returns a client with the reply timeout, which queries the real served endpoint.
func (d *diskBackend) httpClient() *http.Client { return &http.Client{Timeout: replyTimeout} }

// clockOf returns the scenario clock for an in-process level. The end-to-end level runs the built binary against stubs in
// this process, so its stubs date their certificates from the real clock the binary also reads.
func (d *diskBackend) clockOf(c *fakeClock) func() time.Time {
	if d.inProc {
		return c.Now
	}
	return time.Now
}
