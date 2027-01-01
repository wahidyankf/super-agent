#!/usr/bin/env python3
# Copyright (c) 2026 wahidyankf
"""Audit the locked Python tools against the advisory database, the pip-audit gate.

The audit reads an export of uv.lock with its hashes, so it sees exactly the versions that uv installs from the lock.
"""

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent


def uv_executable() -> str:
    """Return the absolute path of uv on PATH, and refuse to run when uv is missing."""
    found = shutil.which("uv")
    if found is None:
        message = "uv is not on PATH"
        raise RuntimeError(message)
    return found


def main() -> int:
    """Export the locked tools, then audit the export, and return the audit's exit status."""
    uv = uv_executable()
    with tempfile.TemporaryDirectory() as temp:
        audit = Path(temp) / "requirements.txt"
        subprocess.run(  # noqa: S603 -- uv is the path that uv_executable resolves
            [
                uv,
                "export",
                "--locked",
                "--no-emit-project",
                "--format",
                "requirements-txt",
                "--output-file",
                str(audit),
            ],
            cwd=REPO_ROOT,
            check=True,
            stdout=subprocess.DEVNULL,
        )
        result = subprocess.run(  # noqa: S603 -- uv is the path that uv_executable resolves
            [
                uv,
                "run",
                "--locked",
                "pip-audit",
                "--requirement",
                str(audit),
                "--require-hashes",
                "--disable-pip",
                "--strict",
            ],
            cwd=REPO_ROOT,
            check=False,
        )
    return result.returncode


if __name__ == "__main__":
    sys.exit(main())
