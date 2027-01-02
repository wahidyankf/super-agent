package wiring

import (
	"crypto/x509"
	"io"
	"io/fs"
	"net/http"
	"os"
	"time"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
	plugin "github.com/wahidyankf/super-agent/libs/go-retriever-plugin"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/catalog"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"

	oshost "github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/host"
)

// host is what the composition root takes from the process and the disk: the standard streams, the working directory,
// the clock, the path test, the openers of the files and the connectors folder, the export sink, and the ports of the
// generic engine. main passes realHost; a unit test passes fakes, so the wiring runs without a real stream, file, folder,
// or socket.
type host struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	getwd  func() (string, error)
	now    func() time.Time
	exists func(path string) bool
	// isDir reports whether a path is a real folder, following no symbolic link. A nil check reports no folder, so the
	// run reads the single catalog. A unit test passes a fake, so no real folder is checked.
	isDir func(path string) bool
	// isSymlink reports whether a path is a symbolic link. A nil check reports none.
	isSymlink   func(path string) bool
	openEnvFile func(path string, getenv func(string) string) (*envfile.Credentials, error)
	// environment is the lookup of the run. attachSourcesFrom sets it, and the credential reader reads through it.
	environment    func(string) string
	openCatalog    func(path string, kinds contract.KindSet) (*catalog.Loader, error)
	openConnectors func(dir string) fs.FS
	exportSink     func(dir string) ports.ExportSink
	// attachments is the local disk of the Outline attachment commands. Nil means the commands are not configured.
	attachments ports.AttachmentFiles
	engine      engineSeam
	// plugin holds the file, process, and clock calls of one plugin call. realHost leaves it zero, which reads as
	// production; a unit test passes fakes, so no real file or process is touched.
	plugin plugin.Seams
}

// engineSeam holds the outbound ports of the generic engine for every spec source. realHost passes the real clock and
// the real network. A test passes fakes, a replay transport in place of the network, or a loopback network with the
// options that allow a private address. The transport and the options are empty in production.
type engineSeam struct {
	clock     engine.Clock
	network   engine.Network
	transport http.RoundTripper
	roots     *x509.CertPool
	options   []engine.Option
}

// realHost is the host of the real process. Only Main passes it.
//
//nolint:gochecknoglobals // the host of the real process; a test passes its own host to run instead.
var realHost = host{
	stdin:          os.Stdin,
	stdout:         os.Stdout,
	stderr:         os.Stderr,
	getwd:          os.Getwd,
	now:            time.Now,
	exists:         oshost.RegularFileExists,
	isDir:          oshost.RealDirExists,
	isSymlink:      oshost.RealSymlinkExists,
	openEnvFile:    oshost.OpenEnvFile,
	openCatalog:    oshost.OpenCatalog,
	openConnectors: oshost.OpenConnectorsFolder,
	exportSink:     exportSink,
	attachments:    oshost.NewAttachmentFiles(),
	engine:         engineSeam{clock: oshost.Clock{}, network: oshost.Network()},
}
