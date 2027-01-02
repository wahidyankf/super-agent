# Copyright (c) 2026 wahidyankf
"""Unit tests of the bundled npm retirement: every refusal and every whole run, on a machine held in memory.

The refusals are the cases that the integration module also runs on real directories. The whole runs are the unit
counterparts of the cases that test_ci_node_npm_integration.py runs as child processes.
"""

import hashlib
import json
import runpy
import subprocess
import sys
from pathlib import Path
from typing import cast

import pytest
from fake_host import FakeFileSystem, FakeOs, FakePath, fake_shutil, fake_subprocess, path_class
from retire_refusal_cases import RefusalCases

import retire_ci_node_npm as retire

SCRIPT = Path(__file__).with_name("retire_ci_node_npm.py")
NODE_VERSION = "24.24.0"
NPM_SHIM_NAMES = ("npm", "npx")
WRAPPER_BODY = "#!/bin/sh\necho stand-in launcher\n"
PENDING = ".ci-npm-retirement-pending"
EXECUTABLE = 0o755
GROUP_OTHER_WRITE = 0o022


def expect(*, holds: bool, what: str) -> None:
    """Fail the test with the stated expectation when it does not hold."""
    if not holds:
        pytest.fail(what)


def no_command(arguments: list[str]) -> str:
    """Stand in for a command that a refusal case must not reach."""
    pytest.fail("no command may run: " + str(arguments))


class TestRefusals(RefusalCases):
    """Each test works on a filesystem of its own, held in memory."""

    @pytest.fixture
    def root(self, monkeypatch: pytest.MonkeyPatch) -> Path:
        """Return an empty directory of a new fake machine."""
        files = FakeFileSystem()
        path = path_class(files)
        fixture = path("/fixture")
        fixture.mkdir()
        monkeypatch.setattr(retire, "Path", path)
        monkeypatch.setattr(retire, "os", FakeOs(files, {}))
        monkeypatch.setattr(retire, "shutil", fake_shutil())
        monkeypatch.setattr(retire, "subprocess", fake_subprocess(no_command))
        return cast("Path", fixture)

    def enter(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """Make root the working directory of the fake machine."""
        monkeypatch.setattr(cast("FakePath", root).files, "working_directory", str(root))


class Machine:
    """A home with one pinned Node image, a mise that answers about it, and an environment."""

    def __init__(self, monkeypatch: pytest.MonkeyPatch) -> None:
        """Build the home, and put the fakes in place of what the retirement uses."""
        self.files = FakeFileSystem()
        self.path = path_class(self.files)
        self.home = self.path("/fixture/home")
        self.version = NODE_VERSION
        self.directory(self.home)
        self.config = self.home / ".mise.toml"
        self.config.write_text('[tools]\nnode = "' + self.version + '"\n')
        self.image = self.home / ".local/share/mise/installs/node" / self.version
        self.build_image()
        self.mise = self.home / "mise"
        self.mise.write_text("mise")
        self.mise.chmod(EXECUTABLE)
        self.where = self.image
        self.selected: list[dict[str, object]] | None = None
        self.reshim: list[str] = []
        self.on_reshim = self.do_nothing
        self.environ = {"HOME": str(self.home)}
        self.files.working_directory = str(self.home)
        monkeypatch.setattr(retire, "Path", self.path)
        monkeypatch.setattr(retire, "os", FakeOs(self.files, self.environ))
        monkeypatch.setattr(retire, "shutil", fake_shutil())
        monkeypatch.setattr(retire, "subprocess", fake_subprocess(self.capture, self.run_reshim))

    def directory(self, path: FakePath) -> FakePath:
        """Make a directory and its parents."""
        path.mkdir(parents=True, exist_ok=True)
        return path

    def build_image(self) -> None:
        """Make the Node image of the current version, with npm and npx."""
        self.directory(self.image / "bin")
        self.directory(self.image / "lib/node_modules/npm")
        (self.image / "lib/node_modules/npm/package.json").write_text('{"name":"npm"}')
        (self.image / "bin/node").write_text("v" + self.version + "\n")
        (self.image / "bin/node").chmod(EXECUTABLE)
        for name in NPM_SHIM_NAMES:
            (self.image / "bin" / name).symlink_to("../lib/node_modules/npm/bin/" + name + "-cli.js")

    def selection(self) -> dict[str, object]:
        """Return one exact, installed, active selection of the Node image."""
        return {
            "version": self.version,
            "requested_version": self.version,
            "install_path": str(self.image),
            "source": {"type": "mise.toml", "path": str(self.config)},
            "installed": True,
            "active": True,
        }

    def capture(self, arguments: list[str]) -> str:
        """Answer mise ls, mise where, and node --version."""
        if arguments[1] == "ls":
            return json.dumps([self.selection()] if self.selected is None else self.selected)
        if arguments[1] == "where":
            return str(self.where) + "\n"
        return self.path(arguments[0]).read_text()

    def do_nothing(self) -> None:
        """Let reshim succeed without writing a shim."""

    def run_reshim(self, arguments: list[str]) -> None:
        """Record a reshim, and do what the test asks of it."""
        self.reshim.append(arguments[1])
        self.on_reshim()

    def retire(self) -> Exception | None:
        """Run the retirement, and return what the program would report as a refusal."""
        try:
            retire.main(["retire", str(self.mise)])
        except (OSError, ValueError, KeyError, subprocess.SubprocessError) as error:
            return error
        return None

    def present(self, path: FakePath) -> bool:
        """Say whether a name exists, even as a dangling link."""
        return path.is_symlink() or path.exists()

    def expect_untouched(self) -> None:
        """Assert that a refused run left npm in place."""
        expect(holds=(self.image / "bin/npm").is_symlink(), what="npm launcher was removed by a refused run")
        expect(holds=self.present(self.image / "lib/node_modules/npm"), what="npm package was removed")


@pytest.fixture
def machine(monkeypatch: pytest.MonkeyPatch) -> Machine:
    """Return a fresh fake machine."""
    return Machine(monkeypatch)


def test_removes_bundled_tools_and_is_idempotent(machine: Machine, capsys: pytest.CaptureFixture[str]) -> None:
    """The first run removes npm and npx, and a second run finds nothing left to do."""
    expect(holds=machine.retire() is None, what="the first run must succeed")
    expect(holds=not machine.present(machine.image / "bin/npm"), what="npm launcher must be removed")
    expect(holds=not machine.present(machine.image / "bin/npx"), what="npx launcher must be removed")
    expect(holds=machine.present(machine.image / "bin/node"), what="node binary must stay")
    expect(holds=machine.retire() is None, what="a second run must succeed")
    expect(holds=machine.reshim == ["reshim"], what="a run with nothing to do must not reshim")
    expect(holds=capsys.readouterr().out == "bundled npm retired\n" * 2, what="each run must report")


def test_repin_retires_only_the_selected_image(machine: Machine) -> None:
    """A repinned Node image loses npm, and the previous image keeps its own npm."""
    old_image = machine.image
    machine.version = "24.99.1"
    machine.image = old_image.with_name(machine.version)
    machine.build_image()
    machine.where = machine.image
    expect(holds=machine.retire() is None, what="the repinned run must succeed")
    expect(holds=not machine.present(machine.image / "bin/npm"), what="npm launcher of the repin must be removed")
    expect(holds=not machine.present(machine.image / "lib/node_modules/npm"), what="npm package must be removed")
    expect(holds=(old_image / "bin/npm").is_symlink(), what="npm launcher of the old image must stay")
    expect(holds=machine.present(old_image / "lib/node_modules/npm"), what="npm package of the old image must stay")


@pytest.mark.parametrize(
    "change",
    [
        None,
        "twice",
        {"requested_version": "24"},
        {"version": "24", "requested_version": "24"},
        {"installed": False},
        {"active": False},
        {"source": {"type": "mise.toml", "path": "/fixture/home/other.toml"}},
    ],
)
def test_selection_requires_one_exact_active_project_pin(change: object, machine: Machine) -> None:
    """Every selection that is not one exact, installed, active project pin is refused and changes nothing."""
    selection = machine.selection()
    if change is None:
        machine.selected = []
    elif change == "twice":
        machine.selected = [selection, selection]
    else:
        machine.selected = [selection | cast("dict[str, object]", change)]
    expect(holds=machine.retire() is not None, what="an invalid selection must be refused")
    machine.expect_untouched()


def test_selection_install_path_must_agree_with_where(machine: Machine) -> None:
    """A selection whose install path differs from mise where is refused and changes nothing."""
    machine.selected = [machine.selection() | {"install_path": str(machine.home)}]
    expect(holds=machine.retire() is not None, what="a selection that disagrees must be refused")
    machine.expect_untouched()


def shims_of(machine: Machine, target: FakePath | str, *names: str) -> FakePath:
    """Make the shims directory of the image's data directory, with the named links."""
    shims = machine.directory(machine.image.parents[2] / "shims")
    for name in names:
        (shims / name).symlink_to(target)
    return shims


def test_stale_owned_shims_are_removed_without_package(machine: Machine) -> None:
    """Shims left behind by an earlier retirement are removed even when the package is already gone."""
    expect(holds=machine.retire() is None, what="the first run must succeed")
    shims = shims_of(machine, machine.mise, *NPM_SHIM_NAMES)
    expect(holds=machine.retire() is None, what="the run with stale shims must succeed")
    expect(holds=not machine.present(shims / "npm"), what="stale npm shim must be removed")
    expect(holds=not machine.present(shims / "npx"), what="stale npx shim must be removed")


def test_foreign_shim_refuses_before_changes(machine: Machine) -> None:
    """A shim that links to something other than mise refuses the run before anything is removed."""
    machine.directory(machine.path("/bin"))
    machine.path("/bin/sh").write_text("sh")
    shims_of(machine, "/bin/sh", "npm")
    expect(holds=machine.retire() is not None, what="a foreign shim must be refused")
    expect(holds=(machine.image / "bin/npm").is_symlink(), what="npm launcher must stay after a refusal")


def test_group_writable_owned_image_is_repaired(machine: Machine) -> None:
    """A group-writable image that the user owns is repaired, and the retirement still succeeds."""
    machine.image.chmod(0o775)
    expect(holds=machine.retire() is None, what="the repaired run must succeed")
    expect(holds=machine.image.stat().st_mode & GROUP_OTHER_WRITE == 0, what="the write bits must be removed")


def test_foreign_launcher_is_refused_before_changes(machine: Machine) -> None:
    """A launcher that is neither the package link nor a listed wrapper refuses the run before any change."""
    launcher = machine.image / "bin/npm"
    launcher.unlink()
    launcher.write_text("foreign")
    expect(holds=machine.retire() is not None, what="a foreign launcher must be refused")
    expect(holds=(machine.image / "bin/npx").is_symlink(), what="npx launcher must stay after a refusal")


def test_listed_regular_file_launcher_is_retired(machine: Machine, monkeypatch: pytest.MonkeyPatch) -> None:
    """A regular-file launcher whose digest is on the allow-list is retired with the rest of npm."""
    launcher = machine.image / "bin/npm"
    launcher.unlink()
    launcher.write_text(WRAPPER_BODY)
    expect(holds=machine.retire() is not None, what="the shipped allow-list must not hold this body")
    expect(holds=launcher.exists(), what="the unlisted launcher must stay after a refusal")
    monkeypatch.setattr(retire, "WRAPPERS", {hashlib.sha256(WRAPPER_BODY.encode()).hexdigest()})
    expect(holds=machine.retire() is None, what="the allow-listed launcher must be retired")
    expect(holds=not machine.present(launcher), what="allow-listed launcher must be removed")
    expect(holds=not machine.present(machine.image / "bin/npx"), what="npx launcher must be removed")
    expect(holds=not machine.present(machine.image / "lib/node_modules/npm"), what="npm package must be removed")
    expect(holds=machine.present(machine.image / "bin/node"), what="node binary must stay")


@pytest.mark.parametrize("body", ["[]", '"npm"', "1", "null", "{"])
def test_non_object_package_manifest_is_refused(body: str, machine: Machine) -> None:
    """A manifest that is not a JSON object with the name npm is refused and changes nothing."""
    (machine.image / "lib/node_modules/npm/package.json").write_text(body)
    expect(holds=isinstance(machine.retire(), ValueError), what="a bad manifest must be refused")
    machine.expect_untouched()


def test_external_image_is_refused(machine: Machine) -> None:
    """A mise data directory that does not hold the selected image is refused."""
    machine.environ["MISE_DATA_DIR"] = str(machine.home / "other")
    expect(holds=machine.retire() is not None, what="an external data directory must be refused")
    expect(holds=(machine.image / "bin/npx").is_symlink(), what="npx launcher must stay after a refusal")


def test_symlinked_data_ancestor_is_supported(machine: Machine) -> None:
    """A data directory reached through a symbolic link ancestor is still retired."""
    alias = machine.home / "ancestor-alias"
    alias.symlink_to(machine.home / ".local")
    machine.environ["MISE_DATA_DIR"] = str(alias / "share/mise")
    expect(holds=machine.retire() is None, what="a symlinked ancestor must be supported")
    expect(holds=not machine.present(machine.image / "bin/npm"), what="npm launcher must be removed")


def move_data(machine: Machine, new: FakePath) -> None:
    """Move the mise data directory, and select the image where it now is."""
    machine.directory(new.parent)
    (machine.home / ".local/share/mise").rename(new)
    machine.image = new / "installs/node" / NODE_VERSION
    machine.where = machine.image


def test_custom_mise_data_directory_is_supported(machine: Machine) -> None:
    """A custom MISE_DATA_DIR is used, and its shims are cleaned."""
    new = machine.home / "custom-data"
    move_data(machine, new)
    machine.environ["MISE_DATA_DIR"] = str(new)
    shims = shims_of(machine, machine.mise, "npm")
    expect(holds=machine.retire() is None, what="a custom data directory must be supported")
    expect(holds=not machine.present(shims / "npm"), what="the npm shim must be removed")


def test_xdg_data_directory_is_supported(machine: Machine) -> None:
    """An XDG data directory is used when MISE_DATA_DIR is not set."""
    new = machine.home / "xdg/mise"
    move_data(machine, new)
    machine.environ["XDG_DATA_HOME"] = str(new.parent)
    expect(holds=machine.retire() is None, what="an XDG data directory must be supported")
    expect(holds=not machine.present(machine.image / "bin/npm"), what="npm launcher must be removed")


def test_foreign_shim_after_reshim_is_not_removed(machine: Machine) -> None:
    """A shim that a reshim writes to something else is refused, and the pending marker stays for a retry."""
    machine.directory(machine.path("/bin"))
    machine.path("/bin/sh").write_text("sh")
    shims = shims_of(machine, machine.mise)

    def write_foreign_shim() -> None:
        (shims / "npm").symlink_to("/bin/sh")

    machine.on_reshim = write_foreign_shim
    expect(holds=machine.retire() is not None, what="a shim written by reshim must be refused")
    expect(holds=str((shims / "npm").readlink()) == "/bin/sh", what="the foreign shim must not be removed")
    expect(holds=(machine.image / PENDING).exists(), what="the pending marker must stay")


def test_failed_reshim_is_retried(machine: Machine) -> None:
    """A failed reshim leaves the pending marker, and a later run completes the retirement."""

    def fail() -> None:
        raise subprocess.CalledProcessError(9, "mise reshim")

    machine.on_reshim = fail
    expect(holds=isinstance(machine.retire(), subprocess.CalledProcessError), what="a failed reshim must fail")
    expect(holds=(machine.image / PENDING).exists(), what="the pending marker must stay")
    machine.on_reshim = machine.do_nothing
    expect(holds=machine.retire() is None, what="the retried run must succeed")
    expect(holds=not (machine.image / PENDING).exists(), what="the marker must be removed")


def test_partial_quarantine_is_recovered(machine: Machine) -> None:
    """A quarantine left by an interrupted run is removed by the next run."""
    marker = machine.image / PENDING
    marker.mkdir(mode=0o700)
    (machine.image / "lib/node_modules/npm").rename(marker / "npm")
    (marker / "npm/package.json").unlink()
    expect(holds=machine.retire() is None, what="the interrupted quarantine must be recovered")
    expect(holds=not marker.exists(), what="the pending marker must be removed")


def test_the_program_prints_the_refusal_and_exits_non_zero(
    monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    """Run as a program, a refusal is one line on standard error and exit status 1, before anything is read."""
    monkeypatch.setattr(sys, "argv", ["retire"])
    with pytest.raises(SystemExit) as stopped:
        runpy.run_path(str(SCRIPT), run_name="__main__")
    expect(holds=stopped.value.code == 1, what="the exit status must be 1")
    expected = "npm retirement refused: " + retire.Refusal.ABSOLUTE_MISE_EXECUTABLE_REQUIRED.value + "\n"
    expect(holds=capsys.readouterr().err == expected, what="the refusal must be printed")
