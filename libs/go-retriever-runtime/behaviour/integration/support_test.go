//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"

	"github.com/wahidyankf/super-agent/libs/go-retriever-runtime/markdownfiles"
)

// This file holds the helpers that the integration bindings share. They work on real files and folders, each in a
// temporary folder of its own.

// writeFiles writes each named file under dir, creating the parent folders it needs.
func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return fmt.Errorf("make the folder of %s: %w", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

// makeThing puts a symbolic link or a folder at path, as a feature file names it. The link points at a real file of the
// same folder, which holds content.
func makeThing(path, kind, target, content string) error {
	switch kind {
	case "symbolic link":
		if err := writeFiles(filepath.Dir(path), map[string]string{target: content}); err != nil {
			return err
		}
		return os.Symlink(filepath.Join(filepath.Dir(path), target), path)
	case "folder":
		return os.Mkdir(path, 0o750)
	default:
		return fmt.Errorf("unknown kind of path %q", kind)
	}
}

// blockingFile returns a new regular file. No folder can be created under it, because it stands where the parent folder
// should be.
func (w *world) blockingFile() (string, error) {
	blocker := filepath.Join(w.tempDir(), "blocker")
	if err := writeFiles(filepath.Dir(blocker), map[string]string{"blocker": "not a folder"}); err != nil {
		return "", err
	}
	return blocker, nil
}

// fileHolds reports whether the file at path holds data.
func fileHolds(path, data string) error {
	got, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read the file: %w", err)
	}
	if string(got) != data {
		return fmt.Errorf("%s holds %q, want %q", filepath.Base(path), got, data)
	}
	return nil
}

// noTempFile reports whether dir holds no temporary export file, which the sink names with the prefix .export-.
func noTempFile(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read the export folder: %w", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".export-") {
			return errors.New("a temporary file was left in the folder")
		}
	}
	return nil
}

// absent reports whether nothing exists at path.
func absent(path string) error {
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat = %w, want nothing at the path", err)
	}
	return nil
}

// outlineDocsYAML is a valid catalog with one outline source named docs.
const outlineDocsYAML = `version: 1
sources:
  - id: docs
    kind: outline
    endpoint: https://docs.example.test
    credential_env: EXAMPLE_OUTLINE_API_KEY
`

// outlineSource returns an outline source with the ID given, served by the Outline API key.
func outlineSource(ident string) (contract.Source, error) {
	sid, err := contract.NewSourceID(ident)
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewSourceID: %w", err)
	}
	endpoint, err := contract.NewEndpoint("https://" + ident + ".example.test")
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewEndpoint: %w", err)
	}
	ref, err := contract.NewCredentialRef("EXAMPLE_OUTLINE_API_KEY")
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewCredentialRef: %w", err)
	}
	set, err := contract.NewTagSet()
	if err != nil {
		return contract.Source{}, fmt.Errorf("NewTagSet: %w", err)
	}
	return contract.NewSource(sid, contract.KindOutline, set, endpoint, ref), nil
}

// docsGateway is the outline gateway of the integration bindings. It answers one document, so the export has a body to
// write, and it serves no other call.
type docsGateway struct {
	document, title, markdown string
}

var _ ports.SourceGateway = docsGateway{}

// ListCollections returns no collections.
func (docsGateway) ListCollections(context.Context) ([]contract.Collection, error) { return nil, nil }

// CollectionTree returns no nodes.
func (docsGateway) CollectionTree(context.Context, contract.CollectionID) ([]contract.TreeNode, error) {
	return nil, nil
}

// Document returns the one document, and refuses any other ID.
func (g docsGateway) Document(_ context.Context, id contract.DocumentID) (contract.SourceDocument, error) {
	if id.String() != g.document {
		return contract.SourceDocument{}, contract.ErrNotFound
	}
	return contract.SourceDocument{ID: g.document, Title: g.title, Markdown: g.markdown, URL: "", CollectionID: ""}, nil
}

// realCreateTemp is the temporary-file call of the export sink over the real disk.
func realCreateTemp(dir, pattern string) (markdownfiles.TempFile, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// realSink returns the export sink over the real folder dir.
func realSink(dir string) *markdownfiles.Sink {
	return markdownfiles.New(dir, realCreateTemp, markdownfiles.Folder{
		MkdirAll: os.MkdirAll,
		Rename:   os.Rename,
		Remove:   os.Remove,
	})
}
