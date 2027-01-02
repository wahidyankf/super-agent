# Copyright (c) 2026 wahidyankf
"""The safety refusals of the npm retirement, run at two levels.

RefusalCases holds the tests. The unit module runs them on a filesystem held in memory, and the integration module runs
them on real temporary directories. Each level gives the fixture `root`, an empty directory, and `enter`, which makes
it the working directory.
"""

import hashlib
import json
import os
import re
import subprocess
from pathlib import Path

import pytest

import retire_ci_node_npm as retire

VERSION = "24.24.0"
GROUP_WRITABLE_DIRECTORY = 0o775
GROUP_WRITABLE_FILE = 0o664
PRIVATE_DIRECTORY = 0o755
PRIVATE_FILE = 0o644
EXECUTABLE = 0o755


def expect(*, holds: bool, what: str) -> None:
    """Fail the test with the stated expectation when it does not hold."""
    if not holds:
        pytest.fail(what)


def refusal(reason: retire.Refusal) -> pytest.RaisesExc[ValueError]:
    """Expect the retirement to refuse with exactly this reason."""
    return pytest.raises(ValueError, match="^" + re.escape(reason.value) + "$")


def directory(path: Path, mode: int = PRIVATE_DIRECTORY) -> Path:
    """Create the directory and its parents, and pin its mode so the process umask cannot widen it."""
    path.mkdir(parents=True, exist_ok=True)
    path.chmod(mode)
    return path


def file(path: Path, text: str = "", mode: int = PRIVATE_FILE) -> Path:
    """Write the file and pin its mode, so the process umask cannot widen it."""
    path.write_text(text)
    path.chmod(mode)
    return path


def another_user(monkeypatch: pytest.MonkeyPatch) -> None:
    """Make the process look like a different user, so every fixture path has a foreign owner."""
    other = retire.os.getuid() + 1
    monkeypatch.setattr(retire.os, "getuid", lambda: other)


def answer(monkeypatch: pytest.MonkeyPatch, text: str) -> None:
    """Make every command that the retirement captures print the text."""

    def printed(_arguments: list[str]) -> str:
        return text

    monkeypatch.setattr(retire, "capture", printed)


def record(root: Path) -> dict[str, object]:
    """Return one exact, installed, active selection pinned by the project in root."""
    return {
        "version": VERSION,
        "requested_version": VERSION,
        "install_path": str(root / "image"),
        "source": {"type": "mise.toml", "path": str(root / ".mise.toml")},
        "installed": True,
        "active": True,
    }


def installed(root: Path) -> tuple[Path, Path, Path]:
    """Return a package, a marker path, and a launcher of a fixture image."""
    package = directory(root / "lib/npm")
    file(package / "package.json", '{"name":"npm"}')
    return package, root / "marker", file(root / "launcher")


def reshim_succeeds(monkeypatch: pytest.MonkeyPatch) -> None:
    """Make mise reshim do nothing and succeed."""

    def run(arguments: list[str], *, check: bool, timeout: int) -> subprocess.CompletedProcess[str]:
        expect(holds=check and timeout > 0, what="reshim must be checked and bounded")
        return subprocess.CompletedProcess(arguments, 0)

    monkeypatch.setattr(retire.subprocess, "run", run)


class RefusalCases:
    """Every refusal, on the directory that the fixture `root` of the level gives."""

    def enter(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """Make root the working directory, as the level can."""
        raise NotImplementedError

    @pytest.fixture
    def project(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
        """Return a project directory with a mise configuration, and make it the working directory."""
        file(root / ".mise.toml")
        self.enter(root, monkeypatch)
        return root

    def test_exact_selection_is_accepted(self, project: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """The one exact selection gives its version and install path."""
        answer(monkeypatch, json.dumps([record(project)]))
        expect(holds=retire.selected_node("mise") == (VERSION, project / "image"), what="the selection must be read")

    @pytest.mark.parametrize("listing", ["{}", "null", "[1]", '["node"]', "[]"])
    def test_a_listing_that_is_not_one_record_is_refused(self, listing: str, monkeypatch: pytest.MonkeyPatch) -> None:
        """Anything but a list of one object is not one active selection."""
        answer(monkeypatch, listing)
        with refusal(retire.Refusal.ONE_ACTIVE_NODE_SELECTION_REQUIRED):
            retire.selected_node("mise")

    @pytest.mark.parametrize(
        "source",
        [None, "mise.toml", {"type": "tool-versions", "path": "/x"}, {"type": "mise.toml", "path": 1}],
    )
    def test_a_selection_without_a_project_source_is_refused(
        self, source: object, project: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """The selection must say that a mise.toml file pins it."""
        answer(monkeypatch, json.dumps([dict(record(project), source=source)]))
        with refusal(retire.Refusal.PROJECT_MISE_CONFIGURATION_REQUIRED):
            retire.selected_node("mise")

    @pytest.mark.parametrize("install_path", [None, 7, "installs/node"])
    def test_a_selection_without_an_absolute_install_path_is_refused(
        self, install_path: object, project: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """The install path must be an absolute path."""
        answer(monkeypatch, json.dumps([dict(record(project), install_path=install_path)]))
        with refusal(retire.Refusal.UNEXPECTED_NODE_INSTALL_PATH):
            retire.selected_node("mise")

    def test_only_a_private_owned_directory_is_accepted(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """A link, a file, a group-writable directory, and a foreign directory are each refused."""
        private = directory(root / "private")
        retire.owned_directory(private)
        link = root / "link"
        link.symlink_to(private)
        for unsafe in (link, file(root / "file"), directory(root / "shared", GROUP_WRITABLE_DIRECTORY)):
            with refusal(retire.Refusal.UNSAFE_DIRECTORY):
                retire.owned_directory(unsafe)
        another_user(monkeypatch)
        with refusal(retire.Refusal.UNSAFE_DIRECTORY):
            retire.owned_directory(private)

    def test_mode_repair_removes_group_and_other_write_only(self, root: Path) -> None:
        """A group-writable file loses only its group and other write bits."""
        target = file(root / "launcher", mode=0o775)
        retire.repair_owned_mode(target)
        expect(holds=target.stat().st_mode & 0o777 == EXECUTABLE, what="only the write bits must be removed")

    def test_mode_repair_refuses_a_shared_or_mistyped_target(self, root: Path) -> None:
        """A hard-linked file, a directory given as a file, and a file given as a directory are refused unchanged."""
        shared = file(root / "shared", mode=GROUP_WRITABLE_FILE)
        (root / "second-name").hardlink_to(shared)
        folder = directory(root / "folder", GROUP_WRITABLE_DIRECTORY)
        for target, is_directory in ((shared, False), (folder, False), (shared, True)):
            mode = target.stat().st_mode
            with refusal(retire.Refusal.UNSAFE_PERMISSION_REPAIR_TARGET):
                retire.repair_owned_mode(target, directory=is_directory)
            expect(holds=target.stat().st_mode == mode, what="a refused target must keep its mode")

    def test_mode_repair_refuses_a_target_that_changed(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """A file replaced between the check and the open keeps its mode and is refused."""
        target = file(root / "launcher", mode=GROUP_WRITABLE_FILE)
        replacement = file(root / "replacement", mode=GROUP_WRITABLE_FILE)
        swapped = replacement.stat()

        def stat_of_another_file(_descriptor: int) -> os.stat_result:
            return swapped

        monkeypatch.setattr(retire.os, "fstat", stat_of_another_file)
        with refusal(retire.Refusal.PERMISSION_REPAIR_TARGET_CHANGED):
            retire.repair_owned_mode(target)
        expect(holds=target.stat().st_mode & 0o777 == GROUP_WRITABLE_FILE, what="the mode must not change")

    def test_a_linked_shims_directory_is_refused(self, root: Path) -> None:
        """The shims directory itself may not be a link."""
        (root / "shims").symlink_to(directory(root / "elsewhere"))
        with refusal(retire.Refusal.UNSAFE_SHIMS_DIRECTORY):
            retire.inspect_shims(root, str(root / "mise"))

    def test_a_data_directory_without_shims_has_none(self, root: Path) -> None:
        """No shims directory means no shim to remove."""
        expect(holds=retire.inspect_shims(root, str(root / "mise")) == [], what="no shim must be reported")

    @pytest.mark.parametrize("mode", [0o775, 0o644])
    def test_an_unsafe_mise_executable_is_refused(self, mode: int, root: Path) -> None:
        """The mise that the shims link to must be private and executable."""
        directory(root / "shims")
        mise = file(root / "mise", mode=mode)
        with refusal(retire.Refusal.UNSAFE_MISE_EXECUTABLE):
            retire.inspect_shims(root, str(mise))

    @pytest.mark.parametrize(
        ("home", "data"),
        [("home", "/srv/mise"), ("/home/example", "relative/mise"), ("/home/example", "/srv/../mise")],
    )
    def test_an_unclear_data_directory_is_refused(self, home: str, data: str, monkeypatch: pytest.MonkeyPatch) -> None:
        """A relative home, a relative data directory, and a parent reference are each refused."""
        monkeypatch.setitem(retire.os.environ, "MISE_DATA_DIR", data)
        with refusal(retire.Refusal.INVALID_MISE_DATA_DIRECTORY):
            retire.data_directory(retire.Path(home))

    def test_an_unsafe_node_binary_is_not_run(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """A group-writable Node binary is refused before anything runs it."""
        directory(root / "bin")
        file(root / "bin/node", mode=0o775)
        ran: list[list[str]] = []

        def run(arguments: list[str]) -> str:
            ran.append(arguments)
            return "v" + VERSION

        monkeypatch.setattr(retire, "capture", run)
        with refusal(retire.Refusal.UNSAFE_NODE_BINARY):
            retire.verify_node_binary(root, VERSION)
        expect(holds=ran == [], what="an unsafe binary must not be run")

    def test_a_node_binary_of_another_version_is_refused(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """The binary must report the selected version."""
        directory(root / "bin")
        file(root / "bin/node", mode=EXECUTABLE)
        answer(monkeypatch, "v1.0.0\n")
        with refusal(retire.Refusal.UNEXPECTED_NODE_VERSION):
            retire.verify_node_binary(root, VERSION)

    def test_a_linked_or_shared_package_is_refused(self, root: Path) -> None:
        """A linked package directory and a group-writable manifest are refused, and an absent package is accepted."""
        retire.verify_package(root / "absent")
        package = directory(root / "npm")
        file(package / "package.json", '{"name":"npm"}', GROUP_WRITABLE_FILE)
        with refusal(retire.Refusal.UNEXPECTED_NPM_PACKAGE):
            retire.verify_package(package)
        link = root / "linked-npm"
        link.symlink_to(package)
        with refusal(retire.Refusal.UNSAFE_PACKAGE):
            retire.verify_package(link)

    def test_a_linked_marker_is_refused(self, root: Path) -> None:
        """The pending marker may not be a link."""
        marker = root / "marker"
        marker.symlink_to(directory(root / "elsewhere"))
        with refusal(retire.Refusal.UNSAFE_MARKER):
            retire.verify_marker(marker, marker / "npm", root / "package")

    def test_a_marker_with_another_mode_or_content_is_refused(self, root: Path) -> None:
        """The marker must be the directory that an interrupted run leaves: mode 0700, holding at most the npm tree."""
        marker = directory(root / "marker", PRIVATE_DIRECTORY)
        with refusal(retire.Refusal.UNEXPECTED_MARKER_CONTENTS):
            retire.verify_marker(marker, marker / "npm", root / "package")
        marker.chmod(retire.MARKER_MODE)
        file(marker / "other")
        with refusal(retire.Refusal.UNEXPECTED_MARKER_CONTENTS):
            retire.verify_marker(marker, marker / "npm", root / "package")
        expect(holds=(marker / "other").is_file(), what="the unexpected file must stay")

    def test_a_linked_quarantine_is_refused(self, root: Path) -> None:
        """The quarantined tree may not be a link."""
        marker = directory(root / "marker", retire.MARKER_MODE)
        (marker / "npm").symlink_to(directory(root / "elsewhere"))
        with refusal(retire.Refusal.UNSAFE_QUARANTINE):
            retire.verify_marker(marker, marker / "npm", root / "package")

    def test_a_quarantine_beside_a_package_is_refused(self, root: Path) -> None:
        """An npm tree both quarantined and installed is refused, so neither is guessed to be the right one."""
        marker = directory(root / "marker", retire.MARKER_MODE)
        quarantine = directory(marker / "npm")
        package = directory(root / "package")
        with refusal(retire.Refusal.DUPLICATE_NPM_TREE):
            retire.verify_marker(marker, quarantine, package)
        expect(holds=quarantine.is_dir() and package.is_dir(), what="both trees must stay")

    def test_no_launcher_is_collected_from_a_clean_image(self, root: Path) -> None:
        """An image without npm and npx has nothing to remove."""
        directory(root / "bin")
        expect(holds=retire.collect_launchers(root) == [], what="no launcher must be collected")

    def test_a_launcher_link_to_another_target_is_refused(self, root: Path) -> None:
        """A launcher link must point into the bundled npm package."""
        directory(root / "bin")
        (root / "bin/npm").symlink_to("/bin/sh")
        with refusal(retire.Refusal.UNEXPECTED_LAUNCHER_LINK):
            retire.collect_launchers(root)

    def test_a_regular_npx_file_is_refused(self, root: Path) -> None:
        """Only npm may be a listed wrapper file, so a regular npx file is refused."""
        directory(root / "bin")
        file(root / "bin/npx", "#!/bin/sh\n", EXECUTABLE)
        with refusal(retire.Refusal.UNEXPECTED_LAUNCHER):
            retire.collect_launchers(root)

    def test_a_listed_wrapper_is_collected_and_made_private(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """A wrapper whose digest is listed is collected after its group write bit is removed."""
        body = "#!/bin/sh\necho stand-in launcher\n"
        directory(root / "bin")
        launcher = file(root / "bin/npm", body, 0o775)
        monkeypatch.setattr(retire, "WRAPPERS", {hashlib.sha256(body.encode()).hexdigest()})
        expect(holds=retire.collect_launchers(root) == [launcher], what="the listed wrapper must be collected")
        expect(holds=launcher.stat().st_mode & 0o777 == EXECUTABLE, what="its group write bit must be removed")

    def test_removal_without_a_safe_rmtree_changes_nothing(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """Where rmtree cannot resist a link swap, nothing is removed."""
        package, marker, launcher = installed(root)

        def unsafe_rmtree(_path: Path) -> None:
            pytest.fail("an unsafe rmtree must not run")

        monkeypatch.setattr(retire.shutil, "rmtree", unsafe_rmtree)
        with refusal(retire.Refusal.SAFE_REMOVAL_UNAVAILABLE):
            retire.remove_npm("mise", root, package, marker, [launcher])
        expect(holds=launcher.is_file() and package.is_dir() and not marker.exists(), what="nothing may change")

    def test_a_shim_that_survives_removal_keeps_the_marker(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """A shim still present after removal fails the run, and the marker stays for a retry."""
        package, marker, launcher = installed(root)
        first = file(root / "first-shim")
        survivor = file(root / "surviving-shim")
        listings = iter([[first], [survivor]])

        def shims(_data: Path, _mise: str) -> list[Path]:
            return next(listings)

        reshim_succeeds(monkeypatch)
        monkeypatch.setattr(retire, "inspect_shims", shims)
        with refusal(retire.Refusal.MISE_SHIMS_REMAIN):
            retire.remove_npm("mise", root, package, marker, [launcher])
        expect(holds=marker.is_dir(), what="the pending marker must stay")
        expect(holds=not (first.exists() or launcher.exists() or package.exists()), what="the removal itself ran")

    def test_removal_without_a_package_still_clears_launchers(
        self, root: Path, monkeypatch: pytest.MonkeyPatch
    ) -> None:
        """With the package already gone, the launchers are removed and the marker does not stay."""
        launcher = file(root / "launcher")
        reshim_succeeds(monkeypatch)
        retire.remove_npm("mise", root, root / "absent", root / "marker", [launcher])
        expect(holds=not launcher.exists(), what="the launcher must be removed")
        expect(holds=not (root / "marker").exists(), what="the marker must be removed")

    @pytest.mark.parametrize("argv", [["retire"], ["retire", "mise"], ["retire", "/usr/bin/mise", "extra"]])
    def test_the_mise_executable_must_be_one_absolute_path(self, argv: list[str]) -> None:
        """The program takes exactly one argument, the absolute path of mise."""
        with refusal(retire.Refusal.ABSOLUTE_MISE_EXECUTABLE_REQUIRED):
            retire.main(argv)
