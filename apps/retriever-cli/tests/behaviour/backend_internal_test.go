package behaviour

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net" //nolint:depguard // the net types and in-memory pipes only; this file opens no socket.
	"net/http"
	"path"
	"sort"
	"strings"
	"testing"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
	"github.com/wahidyankf/super-agent/libs/go-retriever-testkit/memfs"
)

// backend is where one level keeps a scenario: its files, its working directory, the process environment, and the
// production adapters that read them. Every path it takes is absolute. The unit level keeps all of it in memory, so its
// scenarios read and write no disk and change no process state. The integration and end-to-end levels keep it on disk,
// in the files of backend_disk_internal_test.go, which the build tags select.
type backend interface { //nolint:interfacebloat // the one seam between the scenario steps and the memory or disk store.
	// start creates the scenario folder and returns its absolute path.
	start() (string, error)
	// stop undoes start: it restores the working directory and the process environment of an in-process level.
	stop()
	// inProcess reports whether commands run in this process, rather than as the built binary.
	inProcess() bool
	// adoptEnv makes the process environment hold exactly env. Only the disk level reads the process environment.
	adoptEnv(env map[string]string)
	// getwd returns the working directory of the in-process level.
	getwd() (string, error)
	// writeFile creates or replaces the file at path, with its folder.
	writeFile(path string, data []byte) error
	// mkdir creates the folder at path, with its parents.
	mkdir(path string) error
	// readFile returns the bytes of the file at path.
	readFile(path string) ([]byte, error)
	// regularFile reports whether a regular file exists at path.
	regularFile(path string) bool
	// dirExists reports whether a real folder exists at path, following no symbolic link.
	dirExists(path string) bool
	// symlink makes a symbolic link at link that points at target. The target is never checked, and the link is never followed.
	symlink(target, link string) error
	// isSymlink reports whether a symbolic link is at path. The link itself is described, never followed.
	isSymlink(path string) bool
	// pluginSeams returns the file, process, and timer seams of one plugin call at this level.
	pluginSeams(w *world) plugin.Seams
	// pluginStarts returns how many plugin processes started in the scenario.
	pluginStarts() int
	// walk returns the regular files under root, keyed by slash path relative to root.
	walk(root string) (map[string]string, error)
	// dirFiles returns the regular files directly inside the folder at path. A missing folder holds none.
	dirFiles(path string) (map[string]string, error)
	// credentials returns the env-file reader of the file at path, which reads the environment through getenv.
	credentials(path string, getenv func(string) string) (*envfile.Credentials, error)
	// loadCatalog reads the sources catalog at path, and accepts the kinds of the set given. Each spec_sha256 pin is checked
	// against digests, the digests of the loaded spec files. An empty profile applies no profile rule.
	loadCatalog(path string, kinds contract.KindSet, digests map[string]string, profile string) (contract.Catalog, error)
	// connectorsFolder returns the connector spec folder at dir as a file system. A missing folder fails when it is listed.
	connectorsFolder(dir string) fs.FS
	// sink returns the export sink that writes into dir.
	sink(dir string) ports.ExportSink
	// attachmentFiles returns the attachment disk of this level.
	attachmentFiles() ports.AttachmentFiles
	// spawnServe starts retriever serve as the built binary. Only the end-to-end level has a binary.
	spawnServe(w *world, argv []string) (*serveSession, error)
	// spawnMCP starts retriever mcp as the built binary.
	spawnMCP(w *world, argv []string) (*mcpSession, error)
	// runBinary runs the built binary once and records its result.
	runBinary(w *world, argv []string) error
	// listenPort opens the loopback listener of a port, as retriever serve does.
	listenPort(port int) (net.Listener, error)
	// listenTCP opens a listener for a stub, which asks for a free loopback port.
	listenTCP(network, address string) (net.Listener, error)
	// seamClient returns the client a seam gateway uses, given the client that the seam reader built.
	seamClient(c *http.Client) *http.Client
	// httpClient returns the client a scenario uses to query the served endpoint.
	httpClient() *http.Client
	// certificateClock returns the clock a stub dates its certificate with, given the scenario clock. It is the clock that
	// the client of the level verifies with, which is not always the clock that stamps the requests.
	certificateClock(c *fakeClock) func() time.Time
}

// errNoProcess is the error of a process at a level that runs commands in this process.
var errNoProcess = errors.New("this level runs commands in process and starts no binary")

// memRoot is the scenario folder of the in-memory level. It is absolute, as the configuration rules require.
const memRoot = "/scenario"

// memoryBackend is the in-memory level's backend. Its files live in one memfs tree, and the working directory is the
// scenario folder. No disk, environment, or child process is touched.
type memoryBackend struct {
	files *memfs.FS
	net   *memNet
	// links maps the clean path of each symbolic link to its target. The tree holds no link entry, so a link is kept here.
	links map[string]string
	// pluginStarted counts the fake plugin starts of the scenario, which run no process.
	pluginStarted int
}

// newMemoryBackend returns an empty in-memory backend for one scenario.
func newMemoryBackend(*testing.T) backend { //nolint:ireturn // the suite picks its store through the backend seam.
	return &memoryBackend{files: memfs.New(), net: newMemNet(nil), links: map[string]string{}}
}

// start creates the scenario folder in the tree and returns it.
func (m *memoryBackend) start() (string, error) {
	if err := m.files.MkdirAll(memRoot); err != nil {
		return "", err
	}
	return memRoot, nil
}

// stop does nothing, because the in-memory level changed no process state.
func (m *memoryBackend) stop() {}

// inProcess reports true: the in-memory level runs every command in this process.
func (m *memoryBackend) inProcess() bool { return true }

// adoptEnv does nothing. The in-memory level reads the scenario environment through the getenv it is given.
func (m *memoryBackend) adoptEnv(map[string]string) {}

// getwd returns the scenario folder, which is the working directory of the in-memory level.
func (m *memoryBackend) getwd() (string, error) { return memRoot, nil }

// writeFile stores data at path, creating its folder first.
func (m *memoryBackend) writeFile(name string, data []byte) error {
	if err := m.files.MkdirAll(path.Dir(name)); err != nil {
		return err
	}
	return m.files.WriteFile(name, data)
}

// mkdir creates the folder at name.
func (m *memoryBackend) mkdir(name string) error { return m.files.MkdirAll(name) }

// readFile returns the bytes stored at name.
func (m *memoryBackend) readFile(name string) ([]byte, error) { return m.files.ReadFile(name) }

// regularFile reports whether a regular file is stored at name.
func (m *memoryBackend) regularFile(name string) bool { return m.files.IsRegular(name) }

// dirExists reports whether a folder is stored at name. The description comes from Lstat, so a link never counts.
func (m *memoryBackend) dirExists(name string) bool {
	info, err := m.files.Lstat(name)
	return err == nil && info != nil && info.IsDir()
}

// symlink records a link at link that points at target. The folder that holds the link must exist, and nothing else may
// be stored at link, as the operating system requires.
func (m *memoryBackend) symlink(target, link string) error {
	if _, err := m.files.Lstat(path.Dir(link)); err != nil {
		return err
	}
	if _, err := m.files.Lstat(link); err == nil {
		return fmt.Errorf("symlink %s: the path exists", link)
	}
	m.links[path.Clean(link)] = target
	return nil
}

// isSymlink reports whether a link is recorded at name.
func (m *memoryBackend) isSymlink(name string) bool {
	_, ok := m.links[path.Clean(name)]
	return ok
}

// pluginSeams returns the plugin seams of the unit level: the file calls work on the in-memory tree, the start is a fake
// that answers the scenario's reply and counts every start, and the timer never fires. No real file or process is touched.
func (m *memoryBackend) pluginSeams(state *world) plugin.Seams {
	return plugin.Seams{
		Files: memPluginFiles{be: m},
		Start: func(string, string, []string) (plugin.Proc, error) {
			m.pluginStarted++
			if state.pluginFile == nil || state.pluginFile.broken {
				return nil, errPluginCannotStart
			}
			return memPluginProc{reply: []byte(state.pluginFile.reply)}, nil
		},
		After: func(time.Duration) <-chan time.Time { return make(chan time.Time) },
	}
}

// pluginStarts returns the number of fake plugin starts.
func (m *memoryBackend) pluginStarts() int { return m.pluginStarted }

// walk returns every file under root.
func (m *memoryBackend) walk(root string) (map[string]string, error) {
	files, err := m.files.Walk(root)
	if err != nil {
		return nil, err
	}
	return toText(files), nil
}

// dirFiles returns the files directly inside the folder at name.
func (m *memoryBackend) dirFiles(name string) (map[string]string, error) {
	files, err := m.files.Files(name)
	if err != nil {
		return nil, err
	}
	return toText(files), nil
}

// toText turns the bytes of each file into text.
func toText(files map[string][]byte) map[string]string {
	text := make(map[string]string, len(files))
	for name, data := range files {
		text[name] = string(data)
	}
	return text
}

// credentials reads the env file through the given lookup and the in-memory files, as envfile.NewWithFiles does.
func (m *memoryBackend) credentials(name string, getenv func(string) string) (*envfile.Credentials, error) {
	return envfile.NewWithFiles(name, getenv, envfile.Files{FS: m.files.Folder(path.Dir(name)), SameFile: m.files.SameFile})
}

// loadCatalog reads the catalog from the in-memory tree, as catalog.NewWithFiles does, through the folder of the file.
func (m *memoryBackend) loadCatalog(name string, kinds contract.KindSet, digests map[string]string, profile string) (contract.Catalog, error) {
	loader, err := catalog.NewWithFiles(name, catalog.Files{
		FS:       m.files.Folder(path.Dir(name)),
		SameFile: m.files.SameFile,
	}, kinds)
	if err != nil {
		return contract.Catalog{}, err
	}
	return loader.WithSpecDigests(digests).WithProfile(profile).Load()
}

// connectorsFolder returns the in-memory spec folder at dir, which lists and reads its files as a disk folder does.
func (m *memoryBackend) connectorsFolder(dir string) fs.FS {
	return memFolder{files: m.files, dir: dir}
}

// memFolder is the in-memory spec folder. It lists the regular files directly inside dir, so fs.ReadDir works on it as on
// a disk folder. The tree's own folder view cannot list a folder, because it opens a folder as a file, so the listing is
// here.
type memFolder struct {
	files *memfs.FS
	dir   string
}

// Open opens the entry name under the folder.
func (f memFolder) Open(name string) (fs.File, error) {
	return f.files.Open(path.Join(f.dir, name))
}

// ReadDir lists the regular files directly inside the folder, in name order. A folder that does not exist fails with
// fs.ErrNotExist, and a name that is a file fails as a folder that cannot be read.
func (f memFolder) ReadDir(name string) ([]fs.DirEntry, error) {
	dir := path.Join(f.dir, name)
	if _, err := f.files.Lstat(dir); err != nil {
		return nil, err
	}
	listed, err := f.files.Files(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(listed))
	for entry := range listed {
		names = append(names, entry)
	}
	sort.Strings(names)
	entries := make([]fs.DirEntry, 0, len(names))
	for _, entry := range names {
		info, err := f.files.Lstat(path.Join(dir, entry))
		if err != nil {
			return nil, err
		}
		entries = append(entries, fs.FileInfoToDirEntry(info))
	}
	return entries, nil
}

// sink returns an export sink that stores each exported file in the in-memory tree. A relative folder is taken from the
// working directory, which is the scenario folder, as the Markdown sink takes it from the process working directory.
func (m *memoryBackend) sink(dir string) ports.ExportSink {
	if dir != "" && !path.IsAbs(dir) {
		dir = path.Join(memRoot, dir)
	}
	return &memorySink{files: m.files, dir: dir}
}

// spawnServe fails: the in-memory level has no binary to start.
func (m *memoryBackend) spawnServe(*world, []string) (*serveSession, error) { return nil, errNoProcess }

// spawnMCP fails: the in-memory level has no binary to start.
func (m *memoryBackend) spawnMCP(*world, []string) (*mcpSession, error) { return nil, errNoProcess }

// runBinary fails: the in-memory level has no binary to run.
func (m *memoryBackend) runBinary(*world, []string) error { return errNoProcess }

// memorySink is the export sink of the in-memory level. It keeps the contract of the Markdown sink: a file name must be
// one plain name that ends in .md, a write replaces a file of the same name, and the folder is created on the first
// write. The integration level runs the real sink on the same scenarios.
type memorySink struct {
	files *memfs.FS
	dir   string
}

// Write stores data as the named file in the sink's folder, and returns the path it stored.
func (s *memorySink) Write(_ context.Context, name string, data []byte) (string, error) {
	if s.dir == "" {
		return "", markdownfiles.ErrNoFolder
	}
	if err := checkExportName(name); err != nil {
		return "", err
	}
	if err := s.files.MkdirAll(s.dir); err != nil {
		return "", fmt.Errorf("creating the export folder: %w", err)
	}
	target := path.Join(s.dir, name)
	if err := s.files.WriteFile(target, data); err != nil {
		return "", fmt.Errorf("placing the export: %w", err)
	}
	return target, nil
}

// checkExportName accepts one plain file name ending in .md, as the Markdown sink does.
func checkExportName(name string) error {
	switch {
	case name == "", name == ".", name == "..":
		return markdownfiles.ErrBadName
	case strings.ContainsAny(name, "/\\\x00"):
		return markdownfiles.ErrBadName
	case !strings.HasSuffix(name, ".md") || len(name) <= len(".md"):
		return markdownfiles.ErrBadName
	}
	return nil
}

// listenPort opens the loopback listener of a port in the scenario's in-memory network.
func (m *memoryBackend) listenPort(port int) (net.Listener, error) { return m.net.listenPort(port) }

// listenTCP opens a stub's listener in the scenario's in-memory network.
func (m *memoryBackend) listenTCP(network, address string) (net.Listener, error) {
	return m.net.open(network, address)
}

// seamClient returns the seam's client with its dialer replaced by the in-memory network.
func (m *memoryBackend) seamClient(c *http.Client) *http.Client { return m.net.seamClient(c) }

// httpClient returns a client that dials only the in-memory network.
func (m *memoryBackend) httpClient() *http.Client { return m.net.client() }

// certificateClock returns the scenario clock: the client of the in-memory level verifies at it.
func (m *memoryBackend) certificateClock(c *fakeClock) func() time.Time { return c.Now }
