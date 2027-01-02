# Copyright (c) 2026 wahidyankf
"""Tests of the guard of the unit tests in scripts/conftest.py. Each blocked effect is stopped before it happens."""

import os
import shutil
import socket
import subprocess
import tempfile
from collections.abc import Callable
from pathlib import Path

import pytest

import conftest

SCRIPTS = Path(__file__).parent
TEST_MODULE = SCRIPTS / "test_example.py"
FROZEN_IMPORT = "<frozen importlib._bootstrap_external>"


def expect(*, holds: bool, what: str) -> None:
    """Fail the test with the stated expectation when it does not hold."""
    if not holds:
        pytest.fail(what)


def read_text() -> None:
    """Read a real file."""
    Path(__file__).read_text()


def look_up() -> None:
    """Ask the filesystem whether a path exists, which raises no audit event."""
    Path("pyproject.toml").exists()


def read_link_status() -> None:
    """Read the status of a real path, which raises no audit event."""
    Path("pyproject.toml").lstat()


def read_link() -> None:
    """Read the target of a real link, which raises no audit event."""
    Path("pyproject.toml").readlink()


def check_access() -> None:
    """Ask the system about a real path's permissions, which raises no audit event."""
    os.access("pyproject.toml", os.R_OK)


def list_directory() -> None:
    """List a real directory."""
    list(Path().iterdir())


def make_temporary_directory() -> None:
    """Create a real temporary directory."""
    with tempfile.TemporaryDirectory():
        pytest.fail("the directory must not be created")


def find_executable() -> None:
    """Search the real PATH."""
    shutil.which("uv")


def start_process() -> None:
    """Start a real process."""
    subprocess.run(["/bin/true"], check=True)


def open_socket() -> None:
    """Create a real socket."""
    with socket.socket():
        pytest.fail("the socket must not be created")


@pytest.mark.parametrize(
    "effect",
    [
        read_text,
        look_up,
        read_link_status,
        read_link,
        check_access,
        list_directory,
        make_temporary_directory,
        find_executable,
        start_process,
        open_socket,
    ],
)
def test_a_real_effect_fails_a_unit_test(effect: Callable[[], None]) -> None:
    """Each boundary a unit test may not cross stops the test with a message that names it."""
    with pytest.raises(pytest.fail.Exception, match=r"^a unit test may not reach "):
        effect()


def test_a_faked_effect_is_allowed(monkeypatch: pytest.MonkeyPatch) -> None:
    """A seam replaced by a fake touches nothing real, so the guard stays quiet."""

    def found(_name: str) -> str:
        return "/opt/example/bin/uv"

    monkeypatch.setattr(shutil, "which", found)
    expect(holds=shutil.which("uv") == "/opt/example/bin/uv", what="the fake must answer")


def test_the_real_status_calls_come_back_after_the_guard() -> None:
    """The guard replaces the status calls only while a unit test runs."""
    guarded = os.stat
    with conftest.guard(SCRIPTS / "test_example_integration.py"):
        expect(holds=os.stat is guarded, what="an integration test must not change the guard in force")


@pytest.mark.parametrize(
    ("name", "unit"),
    [("test_example.py", True), ("test_example_integration.py", False), ("conftest.py", True)],
)
def test_only_an_integration_file_is_left_unguarded(name: str, *, unit: bool) -> None:
    """The file name alone says which layer a test module is."""
    expect(holds=conftest.is_unit(SCRIPTS / name) is unit, what=name)


@pytest.mark.parametrize(
    ("frames", "blocked"),
    [
        ([(str(TEST_MODULE), "test_x")], True),
        ([(str(TEST_MODULE), "<module>")], True),
        ([("<frozen genericpath>", "exists"), (str(SCRIPTS / "pip_audit.py"), "main")], True),
        ([(FROZEN_IMPORT, "get_data"), (str(TEST_MODULE), "test_x")], False),
        ([("<frozen runpy>", "run_path"), (str(TEST_MODULE), "test_x")], False),
        ([("/site-packages/_pytest/capture.py", "start"), (str(TEST_MODULE), "test_x")], False),
        ([("/site-packages/coverage/inorout.py", "trace"), (str(SCRIPTS / "pip_audit.py"), "main")], False),
        ([("/usr/lib/python3/threading.py", "run")], False),
    ],
)
def test_only_an_effect_of_the_code_under_test_is_blocked(frames: list[tuple[str, str]], *, blocked: bool) -> None:
    """Loading code and the test tools' own work are allowed; a call from scripts/ is not."""
    expect(holds=conftest.from_unit_code(frames, "open") is blocked, what=str(frames))


def test_a_script_may_resolve_its_own_location_while_it_loads() -> None:
    """A status call of a script's module body is allowed, but not opening a file there."""
    loading = [(str(SCRIPTS / "pip_audit.py"), "<module>")]
    expect(holds=not conftest.from_unit_code(loading, "os.lstat"), what="resolving a path while loading")
    expect(holds=conftest.from_unit_code(loading, "open"), what="opening a file while loading")


@pytest.mark.parametrize("fixture", ["tmp_path", "tmp_path_factory", "tmpdir"])
def test_a_temporary_directory_fixture_fails_a_unit_test(fixture: str) -> None:
    """A unit test may not ask pytest for a real directory."""
    with pytest.raises(pytest.fail.Exception, match=fixture):
        conftest.refuse_temporary_directories(TEST_MODULE, ["monkeypatch", fixture])


def test_an_integration_test_may_use_a_temporary_directory() -> None:
    """The fixture is refused only in unit test files."""
    conftest.refuse_temporary_directories(SCRIPTS / "test_example_integration.py", ["tmp_path"])
