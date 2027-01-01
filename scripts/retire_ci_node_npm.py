#!/usr/bin/env python3
# Copyright (c) 2026 wahidyankf
"""Retire the bundled npm from the selected mise-managed CI Node image."""

import hashlib
import json
import os
import re
import shutil
import stat
import subprocess
import sys
from enum import StrEnum
from pathlib import Path
from typing import cast

WRAPPERS = {
    "b5b9e4ea55578d78472243a8c65cf0d27264a226d4596ea7203379b42a167192",
    "0a6f43cb58b81269aad0d3eff77f68b5d06ea7c241c199a63bee8b0dd337effc",
}

NPM_NAMES = ("npm", "npx")
PENDING_MARKER = ".ci-npm-retirement-pending"
MARKER_MODE = 0o700
GROUP_OTHER_WRITE = 0o022
RESHIM_TIMEOUT_SECONDS = 60
ARGV_LENGTH = 2
VERSION_PATTERN = re.compile(r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)")


class Refusal(StrEnum):
    """Each reason that the retirement refuses. main prints the reason and exits non-zero."""

    ONE_ACTIVE_NODE_SELECTION_REQUIRED = "one active Node selection required"
    EXACT_INSTALLED_NODE_SELECTION_REQUIRED = "exact installed Node selection required"
    PROJECT_MISE_CONFIGURATION_REQUIRED = "project mise configuration required"
    UNEXPECTED_NODE_SELECTION_SOURCE = "unexpected Node selection source"
    UNEXPECTED_NODE_INSTALL_PATH = "unexpected Node install path"
    UNSAFE_DIRECTORY = "unsafe directory"
    UNSAFE_PERMISSION_REPAIR_TARGET = "unsafe permission repair target"
    PERMISSION_REPAIR_TARGET_CHANGED = "permission repair target changed"
    UNSAFE_SHIMS_DIRECTORY = "unsafe shims directory"
    UNSAFE_MISE_EXECUTABLE = "unsafe mise executable"
    UNEXPECTED_MISE_SHIM = "unexpected mise shim"
    INVALID_MISE_DATA_DIRECTORY = "invalid mise data directory"
    UNSAFE_NODE_BINARY = "unsafe Node binary"
    UNEXPECTED_NODE_VERSION = "unexpected Node version"
    UNSAFE_PACKAGE = "unsafe package"
    UNEXPECTED_NPM_PACKAGE = "unexpected npm package"
    UNSAFE_MARKER = "unsafe marker"
    UNEXPECTED_MARKER_CONTENTS = "unexpected marker contents"
    UNSAFE_QUARANTINE = "unsafe quarantine"
    DUPLICATE_NPM_TREE = "duplicate npm tree"
    UNEXPECTED_LAUNCHER_LINK = "unexpected launcher link"
    UNEXPECTED_LAUNCHER = "unexpected launcher"
    SAFE_REMOVAL_UNAVAILABLE = "safe removal unavailable"
    MISE_SHIMS_REMAIN = "mise shims remain"
    ABSOLUTE_MISE_EXECUTABLE_REQUIRED = "absolute mise executable required"


def refuse(reason: Refusal) -> ValueError:
    """Build the refusal that main prints before it exits non-zero."""
    return ValueError(reason.value)


def capture(arguments: list[str]) -> str:
    """Run a fixed argument list with no shell, and return its standard output as text."""
    # main checks the mise path; the other arguments are literals or checked paths.
    return subprocess.check_output(arguments, text=True)  # noqa: S603 -- executable checked by main


def as_mapping(value: object) -> dict[str, object] | None:
    """Return the value as a string-keyed mapping, or None when it is not a JSON object."""
    if isinstance(value, dict):
        return cast("dict[str, object]", value)
    return None


def selected_node(mise: str) -> tuple[str, Path]:
    """Return the one exact, installed, active Node version that the project pins, and its install path."""
    listing = capture([mise, "ls", "--current", "--json", "node"])
    parsed: object = json.loads(listing)
    if not isinstance(parsed, list):
        raise refuse(Refusal.ONE_ACTIVE_NODE_SELECTION_REQUIRED)
    records = cast("list[object]", parsed)
    if len(records) != 1:
        raise refuse(Refusal.ONE_ACTIVE_NODE_SELECTION_REQUIRED)
    record = as_mapping(records[0])
    if record is None:
        raise refuse(Refusal.ONE_ACTIVE_NODE_SELECTION_REQUIRED)
    version = record.get("version")
    if (
        not isinstance(version, str)
        or VERSION_PATTERN.fullmatch(version) is None
        or record.get("requested_version") != version
        or record.get("installed") is not True
        or record.get("active") is not True
    ):
        raise refuse(Refusal.EXACT_INSTALLED_NODE_SELECTION_REQUIRED)
    source = as_mapping(record.get("source"))
    if source is None or source.get("type") != "mise.toml" or not isinstance(source.get("path"), str):
        raise refuse(Refusal.PROJECT_MISE_CONFIGURATION_REQUIRED)
    source_path = Path(cast("str", source["path"]))
    if not source_path.is_absolute() or source_path.resolve() != (Path.cwd() / ".mise.toml").resolve(strict=True):
        raise refuse(Refusal.UNEXPECTED_NODE_SELECTION_SOURCE)
    install = record.get("install_path")
    if not isinstance(install, str) or not Path(install).is_absolute():
        raise refuse(Refusal.UNEXPECTED_NODE_INSTALL_PATH)
    return version, Path(install)


def owned_directory(path: Path) -> None:
    """Refuse a directory that is a symbolic link, is not ours, or is writable by its group or others."""
    info = path.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & GROUP_OTHER_WRITE:
        raise refuse(Refusal.UNSAFE_DIRECTORY)


def repair_owned_mode(path: Path, *, directory: bool = False) -> None:
    """Remove group and other write bits from an owned file or directory, refusing a target that changes."""
    info = path.lstat()
    valid_type = stat.S_ISDIR(info.st_mode) if directory else stat.S_ISREG(info.st_mode)
    if not valid_type or info.st_uid != os.getuid() or (not directory and info.st_nlink != 1):
        raise refuse(Refusal.UNSAFE_PERMISSION_REPAIR_TARGET)
    if not info.st_mode & GROUP_OTHER_WRITE:
        return
    flags = os.O_RDONLY | os.O_NOFOLLOW | (os.O_DIRECTORY if directory else 0)
    fd = os.open(path, flags)
    try:
        current = os.fstat(fd)
        before = (info.st_dev, info.st_ino, info.st_mode, info.st_uid)
        if (current.st_dev, current.st_ino, current.st_mode, current.st_uid) != before:
            raise refuse(Refusal.PERMISSION_REPAIR_TARGET_CHANGED)
        os.fchmod(fd, stat.S_IMODE(info.st_mode) & ~GROUP_OTHER_WRITE)
    finally:
        os.close(fd)


def inspect_shims(data: Path, mise: str) -> list[Path]:
    """Return the npm and npx shims of this mise data directory, refusing any that do not link to mise itself."""
    root = data / "shims"
    if root.is_symlink():
        raise refuse(Refusal.UNSAFE_SHIMS_DIRECTORY)
    if not root.exists():
        return []
    owned_directory(root)
    executable = Path(mise).resolve(strict=True)
    info = executable.stat()
    if (
        not stat.S_ISREG(info.st_mode)
        or info.st_uid not in (0, os.getuid())
        or info.st_mode & GROUP_OTHER_WRITE
        or not os.access(executable, os.X_OK)
    ):
        raise refuse(Refusal.UNSAFE_MISE_EXECUTABLE)
    found: list[Path] = []
    for name in NPM_NAMES:
        path = root / name
        try:
            info = path.lstat()
        except FileNotFoundError:
            continue
        if not stat.S_ISLNK(info.st_mode) or info.st_uid != os.getuid() or path.resolve(strict=True) != executable:
            raise refuse(Refusal.UNEXPECTED_MISE_SHIM)
        found.append(path)
    return found


def data_directory(home: Path) -> Path:
    """Return the mise data directory from the environment, with its parent resolved and its name kept."""
    data = Path(
        os.environ.get("MISE_DATA_DIR") or (Path(os.environ.get("XDG_DATA_HOME") or home / ".local/share") / "mise")
    )
    if not home.is_absolute() or not data.is_absolute() or ".." in data.parts:
        raise refuse(Refusal.INVALID_MISE_DATA_DIRECTORY)
    return data.parent.resolve(strict=True) / data.name


def verify_selection(mise: str, data: Path) -> tuple[str, Path]:
    """Return the selected Node version and its expected install directory, after mise confirms the same path."""
    version, install_path = selected_node(mise)
    expected = data / "installs/node" / version
    selected = Path(capture([mise, "where", "node"]).strip())
    if install_path.resolve(strict=True) != expected or selected.resolve(strict=True) != expected:
        raise refuse(Refusal.UNEXPECTED_NODE_INSTALL_PATH)
    return version, expected


def verify_tree(data: Path, version: str, expected: Path) -> None:
    """Refuse an install tree with a group-writable, foreign, or linked directory on its path."""
    current = data
    owned_directory(current)
    for part in ("installs", "node", version):
        current /= part
        if part == version:
            repair_owned_mode(current, directory=True)
        owned_directory(current)
    for part in ("bin", "lib", "lib/node_modules"):
        owned_directory(expected / part)


def verify_node_binary(expected: Path, version: str) -> None:
    """Refuse a Node binary that is not a private regular file reporting the selected version."""
    node = expected / "bin/node"
    info = node.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & GROUP_OTHER_WRITE:
        raise refuse(Refusal.UNSAFE_NODE_BINARY)
    if capture([str(node), "--version"]).strip() != "v" + version:
        raise refuse(Refusal.UNEXPECTED_NODE_VERSION)


def verify_package(package: Path) -> None:
    """Refuse an npm package directory whose manifest is not a private JSON object named npm."""
    if package.is_symlink():
        raise refuse(Refusal.UNSAFE_PACKAGE)
    if not package.exists():
        return
    owned_directory(package)
    metadata = package / "package.json"
    info = metadata.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & GROUP_OTHER_WRITE:
        raise refuse(Refusal.UNEXPECTED_NPM_PACKAGE)
    manifest: object = json.loads(metadata.read_text())
    if as_mapping(manifest) is None or cast("dict[str, object]", manifest).get("name") != "npm":
        raise refuse(Refusal.UNEXPECTED_NPM_PACKAGE)


def verify_marker(marker: Path, quarantine: Path, package: Path) -> None:
    """Refuse a pending-retirement marker or quarantine that holds anything but the interrupted npm tree."""
    if marker.is_symlink():
        raise refuse(Refusal.UNSAFE_MARKER)
    if marker.exists():
        owned_directory(marker)
        if stat.S_IMODE(marker.stat().st_mode) != MARKER_MODE or any(p.name != "npm" for p in marker.iterdir()):
            raise refuse(Refusal.UNEXPECTED_MARKER_CONTENTS)
    if quarantine.is_symlink():
        raise refuse(Refusal.UNSAFE_QUARANTINE)
    if quarantine.exists():
        owned_directory(quarantine)
        if package.exists() or package.is_symlink():
            raise refuse(Refusal.DUPLICATE_NPM_TREE)


def collect_launchers(expected: Path) -> list[Path]:
    """Return the npm and npx launchers to remove, refusing any that is not the package link or a listed wrapper."""
    launchers: list[Path] = []
    for name in NPM_NAMES:
        path = expected / "bin" / name
        if path.is_symlink():
            if str(path.readlink()) != "../lib/node_modules/npm/bin/" + name + "-cli.js":
                raise refuse(Refusal.UNEXPECTED_LAUNCHER_LINK)
        elif path.exists():
            info = path.lstat()
            if name != "npm" or not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_nlink != 1:
                raise refuse(Refusal.UNEXPECTED_LAUNCHER)
            if hashlib.sha256(path.read_bytes()).hexdigest() not in WRAPPERS:
                raise refuse(Refusal.UNEXPECTED_LAUNCHER)
            repair_owned_mode(path)
        else:
            continue
        launchers.append(path)
    return launchers


def remove_npm(mise: str, data: Path, package: Path, marker: Path, launchers: list[Path]) -> None:
    """Quarantine the npm tree, remove the launchers and the shims, then confirm that no shim remains."""
    quarantine = marker / "npm"
    if not getattr(shutil.rmtree, "avoids_symlink_attacks", False):
        raise refuse(Refusal.SAFE_REMOVAL_UNAVAILABLE)
    marker.mkdir(mode=MARKER_MODE, exist_ok=True)
    for launcher in launchers:
        launcher.unlink()
    if package.exists():
        package.rename(quarantine)
    if quarantine.exists():
        shutil.rmtree(quarantine)
    subprocess.run([mise, "reshim"], check=True, timeout=RESHIM_TIMEOUT_SECONDS)  # noqa: S603 -- checked by main
    for shim in inspect_shims(data, mise):
        shim.unlink()
    if inspect_shims(data, mise):
        raise refuse(Refusal.MISE_SHIMS_REMAIN)
    marker.rmdir()


def main(argv: list[str]) -> None:
    """Retire npm from the image that the project selects, or do nothing when npm is already gone."""
    if len(argv) != ARGV_LENGTH or not Path(argv[1]).is_absolute():
        raise refuse(Refusal.ABSOLUTE_MISE_EXECUTABLE_REQUIRED)
    mise = argv[1]
    data = data_directory(Path(os.environ["HOME"]))
    version, expected = verify_selection(mise, data)
    verify_tree(data, version, expected)
    verify_node_binary(expected, version)
    package = expected / "lib/node_modules/npm"
    marker = expected / PENDING_MARKER
    verify_marker(marker, marker / "npm", package)
    verify_package(package)
    shims = inspect_shims(data, mise)
    launchers = collect_launchers(expected)
    if launchers or package.exists() or marker.exists() or shims:
        remove_npm(mise, data, package, marker, launchers)
    sys.stdout.write("bundled npm retired\n")


if __name__ == "__main__":
    try:
        main(sys.argv)
    except (OSError, ValueError, KeyError, subprocess.SubprocessError, json.JSONDecodeError) as error:
        sys.stderr.write("npm retirement refused: " + str(error) + "\n")
        sys.exit(1)
