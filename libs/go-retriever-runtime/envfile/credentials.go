// Package envfile supplies source API keys and identities from the process environment or from one local env file.
//
// The process environment wins. When it has no non-empty value for a key, the env file is read, and only the one
// variable is taken from it. The file is read at most once per call, and it is opened only after a check that it is a
// regular file and not a symlink. A parse error names the line number and never its text, because a line may hold a
// secret.
package envfile

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	contract "github.com/wahidyankf/super-agent/libs/go-retriever-contract"
	"github.com/wahidyankf/super-agent/libs/go-retriever-contract/ports"
)

const (
	// envFileName is the local env file that the repository root holds.
	envFileName = ".env.local"
)

// Files are the file calls a read makes. FS holds the env file, which the reader names by the base of its path, so FS is
// the folder that holds it. The composition root passes os.DirFS of that folder; a unit test passes an in-memory fs.FS.
// SameFile reports whether two descriptions are the same file.
type Files struct {
	FS       fs.FS
	SameFile func(a, b fs.FileInfo) bool
}

// Credentials implements ports.Credentials and ports.Identities. Build it with NewWithFiles.
type Credentials struct {
	envPath string
	getenv  func(string) string
	files   Files
}

var (
	_ ports.Credentials = (*Credentials)(nil)
	_ ports.Identities  = (*Credentials)(nil)
)

// The faults of the env file path and of the file itself. Each names the broken rule and never a value.
var (
	errRelativeEnvPath = errors.New("the env file path must be absolute")
	errEnvNotRegular   = errors.New("env file on this machine must be a regular file, not a symlink or a folder")
	errEnvChanged      = errors.New("env file on this machine changed while it was being opened")
)

// NewWithFiles returns Credentials that read the environment through getenv and the env file at envPath through files.
// envPath must be absolute. A missing file is not an error: the key is then reported as missing. A unit test passes a
// fake lookup and an in-memory set, so no real variable or file is read.
func NewWithFiles(envPath string, getenv func(string) string, files Files) (*Credentials, error) {
	if !filepath.IsAbs(envPath) {
		return nil, errRelativeEnvPath
	}
	return &Credentials{envPath: envPath, getenv: getenv, files: files}, nil
}

// APIKey returns the key that ref names. The process value wins over the file value. An empty value in either place counts
// as missing, and a missing key returns a contract.MissingKeyError that names the variable and never a value. The zero
// reference is refused, so the reader never reads a variable that no reference names.
func (c *Credentials) APIKey(ref contract.CredentialRef) (contract.ApiKey, error) {
	variable := ref.Name()
	if variable == "" {
		return contract.ApiKey{}, contract.ErrInvalidCredentialRef
	}
	value, err := c.value(variable)
	if err != nil {
		return contract.ApiKey{}, err
	}
	return contract.NewApiKey(variable, value)
}

// Identity returns the e-mail address that ref names, with the same lookup order as APIKey: the process value first, then
// the one variable from the local env file. A missing address returns a contract.MissingKeyError, and a malformed one returns
// a contract.InvalidIdentityError; neither carries a value. The zero reference is refused.
func (c *Credentials) Identity(ref contract.IdentityRef) (contract.Identity, error) {
	variable := ref.Name()
	if variable == "" {
		return contract.Identity{}, contract.ErrInvalidIdentityRef
	}
	value, err := c.value(variable)
	if err != nil {
		return contract.Identity{}, err
	}
	return contract.NewIdentity(variable, value)
}

// value returns the value of one variable: the process value when it is non-empty, else the value in the local env file.
// An empty value in both places is returned as "" with no error, so the caller reports it as missing.
func (c *Credentials) value(variable string) (string, error) {
	if value := c.getenv(variable); value != "" {
		return value, nil
	}
	return c.fileValue(variable)
}

// fileValue returns the value of variable in the local env file. It returns "" with no error when the file does not
// exist. It refuses a path that is not a regular file, including a symlink, and a file that changes while it is opened.
func (c *Credentials) fileValue(variable string) (string, error) {
	name := filepath.Base(c.envPath)
	info, err := fs.Lstat(c.files.FS, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("checking local env file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errEnvNotRegular
	}
	envFile, err := c.files.FS.Open(name)
	if err != nil {
		return "", fmt.Errorf("opening local env file: %w", err)
	}
	value, err := c.readOpened(envFile, info, variable)
	return value, errors.Join(err, envFile.Close())
}

// readOpened reads variable from the opened env file, after checking that it is still the file that info describes.
func (c *Credentials) readOpened(envFile fs.File, info fs.FileInfo, variable string) (string, error) {
	opened, err := envFile.Stat()
	if err != nil {
		return "", fmt.Errorf("checking local env file: %w", err)
	}
	if !c.files.SameFile(info, opened) {
		return "", errEnvChanged
	}
	return lookup(envFile, variable)
}
