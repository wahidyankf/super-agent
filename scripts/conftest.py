# Copyright (c) 2026 wahidyankf
"""Keep the Python unit tests hermetic: a unit test that reaches a real file, process, or network fails.

A test module is a unit test unless its name ends with _integration.py. While a unit module is imported, and while each
of its tests runs, an effect that comes from a file under scripts/ fails the test. An audit hook sees opening, listing,
changing, process, and socket events, and the status calls that raise no event are replaced for that time. Loading code
and the work of pytest and coverage.py are not effects of a test, and neither is a script resolving its own location
while it is imported. A fake put in place of a seam raises nothing.
"""

import contextlib
import inspect
import os
import sys
from collections.abc import Callable, Generator, Iterable
from pathlib import Path
from types import FrameType

import pytest

SCRIPTS = str(Path(__file__).parent) + os.sep
INTEGRATION_SUFFIX = "_integration.py"
EVENTS = ("open", "glob.", "os.", "pathlib.", "shutil.", "socket.", "subprocess.", "tempfile.")
UNAUDITED = ("access", "lstat", "readlink", "stat")
INFRASTRUCTURE = ("<frozen importlib", "<frozen runpy>")
TOOLS = frozenset({"_pytest", "coverage", "pluggy", "pytest", "pytest_cov"})
TEMPORARY_FIXTURES = frozenset({"tmp_path", "tmp_path_factory", "tmpdir", "tmpdir_factory"})
# How deep the guard is: above zero while code of a unit test module runs.
depth = [0]


def is_unit(module: Path) -> bool:
    """Say whether a test module is a unit test."""
    return not module.name.endswith(INTEGRATION_SUFFIX)


def from_unit_code(frames: Iterable[tuple[str, str]], effect: str) -> bool:
    """Say whether an effect comes from under scripts/, given each frame's file and function, innermost first."""
    for filename, function in frames:
        if filename.startswith(INFRASTRUCTURE) or TOOLS.intersection(Path(filename).parts):
            return False
        if filename.startswith(SCRIPTS) and filename != __file__:
            loading = function == "<module>" and not Path(filename).name.startswith("test_")
            return not (loading and effect.removeprefix("os.") in UNAUDITED)
    return False


def callers(frame: FrameType | None) -> Generator[tuple[str, str]]:
    """Yield the file and the function of each frame, from this one outwards."""
    while frame is not None:
        yield frame.f_code.co_filename, frame.f_code.co_name
        frame = frame.f_back


def refuse(effect: str) -> None:
    """Fail the running test when the effect comes from the code under test."""
    if depth[0] and from_unit_code(callers(inspect.currentframe()), effect):
        pytest.fail("a unit test may not reach " + effect + "; fake the seam or move the test", pytrace=False)


def audit(event: str, _arguments: tuple[object, ...]) -> None:
    """Refuse an audited effect."""
    if event.startswith(EVENTS):
        refuse(event)


def refusing(name: str, real: Callable[..., object]) -> Callable[..., object]:
    """Return the status call, refused while it comes from the code under test."""

    def call(*arguments: object, **keywords: object) -> object:
        refuse("os." + name)
        return real(*arguments, **keywords)

    return call


@contextlib.contextmanager
def guard(module: Path) -> Generator[None]:
    """Guard the code that runs inside, when it belongs to a unit test module."""
    if not is_unit(module):
        yield
        return
    with pytest.MonkeyPatch.context() as patch:
        for name in UNAUDITED:
            patch.setattr(os, name, refusing(name, getattr(os, name)))
        depth[0] += 1
        try:
            yield
        finally:
            depth[0] -= 1


def refuse_temporary_directories(module: Path, fixtures: Iterable[str]) -> None:
    """Fail a unit test that asks pytest for a real temporary directory."""
    asked = sorted(TEMPORARY_FIXTURES.intersection(fixtures))
    if is_unit(module) and asked:
        pytest.fail("a unit test may not use " + ", ".join(asked), pytrace=False)


@pytest.hookimpl(wrapper=True)
def pytest_make_collect_report(collector: pytest.Collector) -> Generator[None, object, object]:
    """Guard the import of a unit test module."""
    if not isinstance(collector, pytest.Module):
        return (yield)
    with guard(collector.path):
        return (yield)


def pytest_runtest_setup(item: pytest.Item) -> None:
    """Refuse the temporary-directory fixtures before they are built."""
    if isinstance(item, pytest.Function):
        refuse_temporary_directories(item.path, item.fixturenames)


@pytest.hookimpl(wrapper=True)
def pytest_runtest_protocol(item: pytest.Item) -> Generator[None, object, object]:
    """Guard the setup, the call, and the teardown of each unit test."""
    with guard(item.path):
        return (yield)


sys.addaudithook(audit)
