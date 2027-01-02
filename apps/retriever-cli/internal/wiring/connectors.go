package wiring

import (
	"errors"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
	"github.com/wahidyankf/super-agent/libs/go-retriever-engine/engine"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/envfile"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/registry"
	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/specfolder"
	spec "github.com/wahidyankf/super-agent/libs/go-retriever-spec"

	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/inbound/cli"
	"github.com/wahidyankf/super-agent/apps/retriever-cli/internal/retrieval/adapters/outbound/connectorspec"
)

// connectorsFolderCode is the stable code of a connectors folder that the run cannot use: one that --connectors-dir names
// and that does not exist, or one that cannot be read. The text of the error names no path.
const connectorsFolderCode = "retriever.connector.folder_unavailable"

// folderError reports a connectors folder that the run cannot use. Its rule is a fixed phrase, never a path.
type folderError struct {
	rule string
}

// Error returns the fixed text of the failure.
func (e folderError) Error() string {
	return "the connectors folder " + e.rule
}

// ErrorCode returns connectorsFolderCode, so the failure keeps one code in every command that reports it.
func (folderError) ErrorCode() string {
	return connectorsFolderCode
}

// loadConnectors reads and validates the spec files of the connectors folder dir, and returns the set the run
// registers: the user-folder set merged with the embedded bundled set. An empty dir loads nothing. A default folder
// that does not exist loads nothing too. A folder that --connectors-dir named (named is true) must exist, so a
// missing one is a folderError, and so is a folder that cannot be read. A spec file that is a link, a folder, too
// large, or unreadable is reported as a spec failure of that file.
func loadConnectors(h host, dir string, named bool) (connectorspec.Set, error) {
	if dir == "" {
		return withBundled(connectorspec.Load(nil))
	}
	files, err := specfolder.Read(h.openConnectors(dir), spec.MaxBytes)
	var file specfolder.FileError
	switch {
	case errors.Is(err, specfolder.ErrNoFolder) && !named:
		return withBundled(connectorspec.Load(nil))
	case errors.Is(err, specfolder.ErrNoFolder):
		return connectorspec.Set{}, folderError{rule: "does not exist"}
	case errors.As(err, &file):
		return connectorspec.Set{}, &connectorspec.Error{File: file.Name, Rule: file.Rule, Path: ""}
	case err != nil:
		// The folder reader reports only a missing folder, a file that fails, and a folder that cannot be read. Every other
		// failure of listing the folder is a folder that cannot be read.
		return connectorspec.Set{}, folderError{rule: "cannot be read"}
	}
	return withBundled(connectorspec.Load(files))
}

// withBundled merges a loaded user-folder set with the embedded bundled set. A user spec that shadows a bundled kind
// stops start-up here, before any source is built.
func withBundled(set connectorspec.Set, err error) (connectorspec.Set, error) {
	if err != nil {
		return connectorspec.Set{}, err
	}
	bundled, err := connectorspec.LoadBundled()
	if err != nil {
		return connectorspec.Set{}, err
	}
	return connectorspec.Merge(set, bundled)
}

// specBuilders returns one gateway builder for each spec kind of the set. Each builder runs the generic engine over the
// validated spec of its kind, with the ports of the host and the credentials of the env file.
func specBuilders(set connectorspec.Set, seam engineSeam, creds *envfile.Credentials) map[contract.SourceKind]registry.Builder {
	builders := map[contract.SourceKind]registry.Builder{}
	for _, s := range set.Specs {
		model := s.Model
		builders[s.Kind] = func(src contract.Source) (ports.SourceGateway, error) {
			return buildSpec(model, src, seam, creds)
		}
	}
	return builders
}

// buildSpec returns the engine of one spec source. The credentials supply the key and the account address, and the seam
// supplies the clock, the network, and the options.
func buildSpec(model *spec.Spec, src contract.Source, seam engineSeam, creds *envfile.Credentials) (*engine.Engine, error) {
	eng, err := engine.New(model, src, engine.Ports{
		Credentials: creds,
		Identities:  creds,
		Clock:       seam.clock,
		Network:     seam.network,
		Transport:   seam.transport,
		Roots:       seam.roots,
	}, seam.options...)
	if err != nil {
		return nil, err
	}
	return eng, nil
}

// loadSpec loads one connector spec file with the connector spec loader, for the connector test command, and returns the
// operation catalog and the command rows the spec registers. A refused spec keeps its *connectorspec.Error.
func loadSpec(file specfolder.File) (cli.Specs, error) {
	set, err := connectorspec.Load([]specfolder.File{file})
	if err != nil {
		return cli.Specs{}, err
	}
	return cli.Specs{Catalog: set.Operations, Rows: set.CLIRows}, nil
}
