package osfiles

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
)

// pluginBytesV1() returns one version of a plugin file.
func pluginBytesV1() []byte { return []byte("#!/bin/sh\necho v1\n") }

// pinOf returns the lower-case hex SHA-256 of data.
func pinOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestNewMakesThePrivateFolderThroughTheRealCall checks that New wires the operating-system calls: a stubbed call
// proves the wiring without touching the disk.
func TestNewMakesThePrivateFolderThroughTheRealCall(t *testing.T) {
	t.Parallel()

	disk := New()
	if disk.mkdirTemp == nil || disk.readFile == nil || disk.writeFile == nil || disk.removeAll == nil {
		t.Fatal("New must wire every operating-system call")
	}
	disk.mkdirTemp = func(dir, pattern string) (string, error) {
		if dir != "" || pattern != "retriever-plugin-" {
			t.Fatalf("mkdirTemp(%q, %q), want the system temporary folder and the plugin pattern", dir, pattern)
		}
		return "/stubbed", nil
	}
	dir, err := disk.MakePrivateDir()
	if err != nil || dir != "/stubbed" {
		t.Fatalf("MakePrivateDir = %q, %v; want the stubbed folder", dir, err)
	}
}

// fakeDisk returns a Disk over in-memory calls: /nope cannot be read, /bad cannot be written, and every other path
// reads pluginBytesV1. It records the last write and the last removal.
type fakeDisk struct {
	written string
	mode    os.FileMode
	removed string
}

func (f *fakeDisk) disk() Disk {
	return Disk{
		readFile: func(path string) ([]byte, error) {
			if path == "/nope" {
				return nil, errors.New("no file")
			}
			return pluginBytesV1(), nil
		},
		writeFile: func(path string, _ []byte, perm os.FileMode) error {
			f.written, f.mode = path, perm
			if path == "/bad" {
				return errors.New("no write")
			}
			return nil
		},
		removeAll: func(path string) error { f.removed = path; return nil },
	}
}

// TestDiskCopiesWithOwnerOnlyAccess checks that the copy writes the source bytes with owner-only access, and that an
// unreadable source and an unwritable copy each fail.
func TestDiskCopiesWithOwnerOnlyAccess(t *testing.T) {
	t.Parallel()

	fake := &fakeDisk{}
	files := fake.disk()
	if err := files.CopyFile("/src", "/dst"); err != nil {
		t.Fatalf("CopyFile error = %v, want nil", err)
	}
	if fake.written != "/dst" || fake.mode != 0o700 {
		t.Fatalf("copy wrote %q with mode %o, want the copy with owner-only access", fake.written, fake.mode)
	}
	if err := files.CopyFile("/nope", "/dst"); err == nil {
		t.Fatal("CopyFile accepted an unreadable source")
	}
	if err := files.CopyFile("/src", "/bad"); err == nil {
		t.Fatal("CopyFile accepted an unwritable copy")
	}
}

// TestDiskHashesAndRemoves checks that the hash reads the bytes back, that an unreadable file fails the hash, and
// that the removal removes the folder it names.
func TestDiskHashesAndRemoves(t *testing.T) {
	t.Parallel()

	fake := &fakeDisk{}
	files := fake.disk()
	sum, err := files.HashFile("/dst")
	if err != nil || sum != pinOf(pluginBytesV1()) {
		t.Fatalf("HashFile = %q, %v; want the pin of the bytes", sum, err)
	}
	if _, err := files.HashFile("/nope"); err == nil {
		t.Fatal("HashFile accepted an unreadable file")
	}
	if err := files.RemoveAll("/dir"); err != nil || fake.removed != "/dir" {
		t.Fatalf("RemoveAll removed %q with %v", fake.removed, err)
	}
}
