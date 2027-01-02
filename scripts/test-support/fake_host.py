# Copyright (c) 2026 wahidyankf
"""A filesystem, and the calls of os, shutil, and subprocess that the npm retirement makes, all held in memory.

A unit test puts these in place of the names the retirement module uses, so nothing it does reaches the machine.
"""

import errno
import os
import stat
import subprocess
from collections.abc import Callable, Generator
from dataclasses import dataclass
from pathlib import PurePosixPath
from types import SimpleNamespace
from typing import ClassVar, Self

import pytest

OWNER = 1000
DIRECTORY_MODE = 0o755
FILE_MODE = 0o644
LINK_MODE = 0o777


@dataclass
class Node:
    """One directory, file, or symbolic link. Two names of one node are hard links."""

    mode: int
    data: bytes = b""
    target: str = ""
    uid: int = OWNER
    inode: int = 0


def missing(path: str) -> FileNotFoundError:
    """Build the error that the system raises for an absent path."""
    return FileNotFoundError(errno.ENOENT, os.strerror(errno.ENOENT), path)


class FakeFileSystem:
    """Nodes by absolute path. Links are followed as the system follows them."""

    def __init__(self) -> None:
        """Start with the root directory alone, as the working directory."""
        self.nodes: dict[str, Node] = {"/": Node(stat.S_IFDIR | DIRECTORY_MODE)}
        self.working_directory = "/"
        self.created = 0

    def add(self, path: str, node: Node) -> None:
        """Put a new node at the path."""
        if path in self.nodes:
            raise FileExistsError(errno.EEXIST, os.strerror(errno.EEXIST), path)
        self.created += 1
        node.inode = self.created
        self.nodes[path] = node

    def resolve(self, path: str, *, strict: bool = False) -> str:
        """Return the path with every link followed; strict refuses an absent name."""
        current = PurePosixPath("/")
        for part in PurePosixPath(path).parts[1:]:
            if part == "..":
                current = current.parent
                continue
            current /= part
            node = self.nodes.get(str(current))
            if node is None:
                if strict:
                    raise missing(path)
            elif stat.S_ISLNK(node.mode):
                current = PurePosixPath(self.resolve(str(current.parent / node.target), strict=strict))
        return str(current)

    def name_of(self, path: str) -> str:
        """Return the path of a name with the links of its parents followed, and the name itself kept."""
        pure = PurePosixPath(path)
        return str(PurePosixPath(self.resolve(str(pure.parent))) / pure.name)

    def node(self, path: str) -> Node:
        """Return the node that a name holds, without following it."""
        found = self.nodes.get(self.name_of(path))
        if found is None:
            raise missing(path)
        return found

    def status(self, node: Node) -> os.stat_result:
        """Return the status of a node as os.stat reports it."""
        links = sum(other is node for other in self.nodes.values())
        return os.stat_result((node.mode, node.inode, 1, links, node.uid, node.uid, len(node.data), 0, 0, 0))

    def below(self, path: str) -> list[str]:
        """Return every path under a directory."""
        return [name for name in self.nodes if name.startswith(path + "/")]


class FakePath(PurePosixPath):
    """A path of a fake filesystem. Each filesystem has a subclass of its own, made by path_class."""

    files: ClassVar[FakeFileSystem]

    @classmethod
    def cwd(cls) -> Self:
        """Return the working directory."""
        return cls(cls.files.working_directory)

    def resolve(self, *, strict: bool = False) -> Self:
        """Follow every link."""
        return self.with_segments(self.files.resolve(str(self), strict=strict))

    def lstat(self) -> os.stat_result:
        """Report the status of the name itself."""
        return self.files.status(self.files.node(str(self)))

    def stat(self) -> os.stat_result:
        """Report the status of what the name leads to."""
        return self.files.status(self.files.node(self.files.resolve(str(self), strict=True)))

    def exists(self) -> bool:
        """Say whether the name leads to a node."""
        return self.files.resolve(str(self)) in self.files.nodes

    def is_dir(self) -> bool:
        """Say whether the name leads to a directory."""
        return self.exists() and stat.S_ISDIR(self.stat().st_mode)

    def is_file(self) -> bool:
        """Say whether the name leads to a regular file."""
        return self.exists() and stat.S_ISREG(self.stat().st_mode)

    def is_symlink(self) -> bool:
        """Say whether the name is a link."""
        found = self.files.nodes.get(self.files.name_of(str(self)))
        return found is not None and stat.S_ISLNK(found.mode)

    def readlink(self) -> Self:
        """Return the target of a link."""
        return self.with_segments(self.files.node(str(self)).target)

    def mkdir(self, mode: int = DIRECTORY_MODE, *, parents: bool = False, exist_ok: bool = False) -> None:
        """Make a directory, and its parents when asked."""
        name = self.files.name_of(str(self))
        if exist_ok and name in self.files.nodes:
            return
        if parents and str(self.parent) != str(self):
            self.parent.mkdir(parents=True, exist_ok=True)
        self.files.add(name, Node(stat.S_IFDIR | mode))

    def chmod(self, mode: int) -> None:
        """Change the permissions of what the name leads to."""
        node = self.files.node(self.files.resolve(str(self), strict=True))
        node.mode = stat.S_IFMT(node.mode) | mode

    def write_text(self, data: str) -> None:
        """Write a file, keeping the mode of one that exists."""
        name = self.files.resolve(str(self))
        if name not in self.files.nodes:
            self.files.add(name, Node(stat.S_IFREG | FILE_MODE))
        self.files.nodes[name].data = data.encode()

    def read_bytes(self) -> bytes:
        """Read a file."""
        return self.files.node(self.files.resolve(str(self), strict=True)).data

    def read_text(self) -> str:
        """Read a file as text."""
        return self.read_bytes().decode()

    def symlink_to(self, target: str | PurePosixPath) -> None:
        """Make the name a link to the target."""
        self.files.add(self.files.name_of(str(self)), Node(stat.S_IFLNK | LINK_MODE, target=str(target)))

    def hardlink_to(self, target: PurePosixPath) -> None:
        """Give the target's node this name as well."""
        node = self.files.node(str(target))
        self.files.nodes[self.files.name_of(str(self))] = node

    def unlink(self) -> None:
        """Remove a name that is not a directory."""
        self.files.node(str(self))
        del self.files.nodes[self.files.name_of(str(self))]

    def rename(self, target: PurePosixPath) -> None:
        """Move the name, and all that is under it, to the target."""
        old = self.files.name_of(str(self))
        new = self.files.name_of(str(target))
        for name in [old, *self.files.below(old)]:
            self.files.nodes[new + name[len(old) :]] = self.files.nodes.pop(name)

    def rmdir(self) -> None:
        """Remove an empty directory."""
        name = self.files.name_of(str(self))
        if self.files.below(name):
            raise OSError(errno.ENOTEMPTY, os.strerror(errno.ENOTEMPTY), name)
        del self.files.nodes[name]

    def iterdir(self) -> Generator[Self]:
        """Yield the entries of a directory."""
        folder = PurePosixPath(self.files.name_of(str(self)))
        for name in list(self.files.nodes):
            if name != str(folder) and PurePosixPath(name).parent == folder:
                yield self / PurePosixPath(name).name


def path_class(files: FakeFileSystem) -> type[FakePath]:
    """Return the path class of one fake filesystem."""

    class Bound(FakePath):
        pass

    Bound.files = files
    return Bound


class FakeOs:
    """The names of the os module that the retirement uses."""

    O_RDONLY = os.O_RDONLY
    O_NOFOLLOW = os.O_NOFOLLOW
    O_DIRECTORY = os.O_DIRECTORY
    X_OK = os.X_OK

    def __init__(self, files: FakeFileSystem, environ: dict[str, str]) -> None:
        """Start with no open file."""
        self.files = files
        self.environ = environ
        self.descriptors: dict[int, Node] = {}

    def getuid(self) -> int:
        """Return the user that owns the fake files."""
        return OWNER

    def access(self, path: PurePosixPath, _mode: int) -> bool:
        """Say whether the file is executable."""
        return bool(self.files.node(self.files.resolve(str(path), strict=True)).mode & stat.S_IXUSR)

    def open(self, path: PurePosixPath, _flags: int) -> int:
        """Open what the path leads to."""
        descriptor = len(self.descriptors) + 3
        self.descriptors[descriptor] = self.files.node(self.files.resolve(str(path), strict=True))
        return descriptor

    def fstat(self, descriptor: int) -> os.stat_result:
        """Report the status of an open node."""
        return self.files.status(self.descriptors[descriptor])

    def fchmod(self, descriptor: int, mode: int) -> None:
        """Change the permissions of an open node."""
        node = self.descriptors[descriptor]
        node.mode = stat.S_IFMT(node.mode) | mode

    def close(self, descriptor: int) -> None:
        """Close an open node."""
        del self.descriptors[descriptor]


class FakeRemoveTree:
    """shutil.rmtree of a fake filesystem, which no link swap can mislead."""

    avoids_symlink_attacks = True

    def __call__(self, path: FakePath) -> None:
        """Remove the directory and all that is under it."""
        name = path.files.name_of(str(path))
        for found in [*path.files.below(name), name]:
            del path.files.nodes[found]


def fake_shutil() -> SimpleNamespace:
    """Return the names of the shutil module that the retirement uses."""
    return SimpleNamespace(rmtree=FakeRemoveTree())


def fake_subprocess(
    capture: Callable[[list[str]], str], run: Callable[[list[str]], None] | None = None
) -> SimpleNamespace:
    """Return the names of the subprocess module that the retirement uses, answered by the two given functions."""

    def check_output(arguments: list[str], *, text: bool) -> str:
        if not text:
            pytest.fail("the output must be read as text")
        return capture(arguments)

    def run_command(arguments: list[str], *, check: bool, timeout: int) -> subprocess.CompletedProcess[str]:
        if not check or timeout <= 0:
            pytest.fail("the command must be checked and bounded")
        if run is not None:
            run(arguments)
        return subprocess.CompletedProcess(arguments, 0)

    return SimpleNamespace(check_output=check_output, run=run_command, CalledProcessError=subprocess.CalledProcessError)
