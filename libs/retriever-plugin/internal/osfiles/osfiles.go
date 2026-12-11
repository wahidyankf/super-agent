// Package osfiles is the file adapter of the plugin host: it implements the host's Files port over the real disk.
// The operating-system calls are fields, so a unit test drives every path with fakes and touches no real file.
package osfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
)

// copyMode is the file mode of the private plugin copy: only its owner may read, write, or run it.
const copyMode os.FileMode = 0o700

// Disk implements the Files port over the real disk. Build it with New; the zero value has no calls.
type Disk struct {
	mkdirTemp func(dir, pattern string) (string, error)
	readFile  func(name string) ([]byte, error)
	writeFile func(name string, data []byte, perm os.FileMode) error
	removeAll func(path string) error
}

// New returns the Disk over the real operating-system calls.
func New() Disk {
	return Disk{mkdirTemp: os.MkdirTemp, readFile: os.ReadFile, writeFile: os.WriteFile, removeAll: os.RemoveAll}
}

// MakePrivateDir returns a fresh folder with no group or other access, only for this call.
func (d Disk) MakePrivateDir() (string, error) { return d.mkdirTemp("", "retriever-plugin-") }

// CopyFile copies the plugin file to its private copy, with owner-only access.
func (d Disk) CopyFile(src, dst string) error {
	data, err := d.readFile(src)
	if err != nil {
		return err
	}
	return d.writeFile(dst, data, copyMode)
}

// HashFile returns the SHA-256 of the file at path, in lower-case hexadecimal.
func (d Disk) HashFile(path string) (string, error) {
	data, err := d.readFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// RemoveAll removes the private folder and everything in it.
func (d Disk) RemoveAll(path string) error { return d.removeAll(path) }
