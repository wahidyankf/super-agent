# Copyright (c) 2026 wahidyankf
"""The safety refusals of the npm retirement, called in this process on isolated fixture trees."""

from pathlib import Path

import pytest
from retire_refusal_cases import RefusalCases


class TestRefusals(RefusalCases):
    """Each test works in a temporary directory of its own."""

    @pytest.fixture
    def root(self, tmp_path: Path) -> Path:
        """Return the temporary directory of the test."""
        return tmp_path

    def enter(self, root: Path, monkeypatch: pytest.MonkeyPatch) -> None:
        """Change the working directory of the process to root."""
        monkeypatch.chdir(root)
