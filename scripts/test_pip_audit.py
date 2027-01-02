# Copyright (c) 2026 wahidyankf
"""Unit tests of the pip-audit gate wrapper. uv and the temporary directory are fakes, so nothing real is reached."""

import runpy
import shutil
import subprocess
import tempfile
from collections.abc import Generator
from contextlib import contextmanager
from pathlib import Path

import pytest

import pip_audit

SCRIPT = Path(__file__).with_name("pip_audit.py")
UV = "/opt/example/bin/uv"
TEMPORARY = "/fake/export"


def expect(*, holds: bool, what: str) -> None:
    """Fail the test with the stated expectation when it does not hold."""
    if not holds:
        pytest.fail(what)


class Uv:
    """A stand-in for uv and for the temporary directory that records each call and ends with chosen statuses."""

    def __init__(self, audit_status: int = 0, *, export_fails: bool = False) -> None:
        """Choose the audit's exit status and whether the export fails."""
        self.audit_status = audit_status
        self.export_fails = export_fails
        self.calls: list[list[str]] = []
        self.directories: list[Path] = []
        self.directory_open = False
        self.open_when_audited = False

    def which(self, _name: str) -> str | None:
        """Stand in for shutil.which on a PATH that holds uv."""
        return UV

    @contextmanager
    def temporary_directory(self) -> Generator[str]:
        """Stand in for tempfile.TemporaryDirectory."""
        self.directory_open = True
        try:
            yield TEMPORARY
        finally:
            self.directory_open = False

    def run(
        self, arguments: list[str], *, cwd: Path, check: bool, stdout: int | None = None
    ) -> subprocess.CompletedProcess[str]:
        """Record one call, and behave as the export or as the audit."""
        self.calls.append(arguments)
        self.directories.append(cwd)
        if arguments[1] == "export":
            expect(holds=check, what="a failed export must raise, not continue to the audit")
            expect(holds=stdout == subprocess.DEVNULL, what="the export must not print the requirement list")
            if self.export_fails:
                raise subprocess.CalledProcessError(2, arguments)
            return subprocess.CompletedProcess(arguments, 0)
        expect(holds=not check, what="the audit status must be returned, not raised")
        self.open_when_audited = self.directory_open
        return subprocess.CompletedProcess(arguments, self.audit_status)


def install(monkeypatch: pytest.MonkeyPatch, uv: Uv) -> None:
    """Put the stand-ins in place of uv and the temporary directory."""
    monkeypatch.setattr(shutil, "which", uv.which)
    monkeypatch.setattr(subprocess, "run", uv.run)
    monkeypatch.setattr(tempfile, "TemporaryDirectory", uv.temporary_directory)


def test_missing_uv_is_refused(monkeypatch: pytest.MonkeyPatch) -> None:
    """A PATH without uv stops the gate with a message that names uv."""

    def find_nothing(_name: str) -> str | None:
        return None

    monkeypatch.setattr(shutil, "which", find_nothing)
    with pytest.raises(RuntimeError, match=r"^uv is not on PATH$"):
        pip_audit.main()


def test_audits_the_hashed_export_of_the_lock(monkeypatch: pytest.MonkeyPatch) -> None:
    """The export reads the lock alone, and the audit reads that export with hashes required."""
    uv = Uv()
    install(monkeypatch, uv)
    expect(holds=pip_audit.main() == 0, what="a clean audit must pass")
    export, audit = uv.calls
    requirements = export[export.index("--output-file") + 1]
    expect(holds=export[:3] == [UV, "export", "--locked"], what="the export must read the lock: " + str(export))
    expect(holds="--no-emit-project" in export, what="the export must leave the project itself out")
    expect(holds=audit[:4] == [UV, "run", "--locked", "pip-audit"], what="the locked pip-audit must run")
    expect(holds=audit[audit.index("--requirement") + 1] == requirements, what="the audit must read the export")
    for flag in ("--require-hashes", "--disable-pip", "--strict"):
        expect(holds=flag in audit, what="the audit must pass " + flag)
    expect(holds=uv.open_when_audited, what="the export must exist while the audit reads it")
    expect(holds=uv.directories == [pip_audit.REPO_ROOT, pip_audit.REPO_ROOT], what="uv must run at the root")
    expect(holds=str(Path(requirements).parent) == TEMPORARY, what="the export must go in the temporary directory")
    expect(holds=not uv.directory_open, what="the temporary export must be removed")


def test_audit_findings_become_the_exit_status(monkeypatch: pytest.MonkeyPatch) -> None:
    """A finding fails the gate with pip-audit's own status."""
    install(monkeypatch, Uv(audit_status=1))
    expect(holds=pip_audit.main() == 1, what="the audit status must be returned")


def test_failed_export_stops_before_the_audit(monkeypatch: pytest.MonkeyPatch) -> None:
    """An export that fails raises, and nothing is audited."""
    uv = Uv(export_fails=True)
    install(monkeypatch, uv)
    with pytest.raises(subprocess.CalledProcessError):
        pip_audit.main()
    expect(holds=len(uv.calls) == 1, what="the audit must not run without an export")


def test_program_exits_with_the_audit_status(monkeypatch: pytest.MonkeyPatch) -> None:
    """Run as a program, the wrapper exits with the status of the audit."""
    status = 7
    install(monkeypatch, Uv(audit_status=status))
    with pytest.raises(SystemExit) as stopped:
        runpy.run_path(str(SCRIPT), run_name="__main__")
    expect(holds=stopped.value.code == status, what="the exit status must be the audit status")
