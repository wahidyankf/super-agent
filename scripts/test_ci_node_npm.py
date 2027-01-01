# Copyright (c) 2026 wahidyankf
"""Tests of the bundled npm retirement, run against isolated fixture installations."""

import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("retire_ci_node_npm.py")
WRAPPER_BODY = b"#!/bin/sh\necho stand-in launcher\n"
NODE_VERSION = "24.24.0"
NPM_SHIM_NAMES = ("npm", "npx")


class Retirement(unittest.TestCase):
    """Each test builds its own mise home, so no test sees another's files."""

    def setUp(self) -> None:
        """Build a fixture home with one pinned Node image, a fake mise, and a clean environment."""
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name).resolve()
        self.version = NODE_VERSION
        self.config = self.home / ".mise.toml"
        self.write(self.config, '[tools]\nnode = "' + self.version + '"\n')
        self.image = self.home / ".local/share/mise/installs/node" / self.version
        self.directory(self.image / "bin")
        self.directory(self.image / "lib/node_modules/npm")
        self.directory(self.home / ".local/share/mise")
        self.write(self.image / "lib/node_modules/npm/package.json", '{"name":"npm"}')
        self.write(self.image / "bin/node", "#!/bin/sh\necho v24.24.0\n", 0o755)
        for name in ("npm", "npx"):
            (self.image / "bin" / name).symlink_to("../lib/node_modules/npm/bin/" + name + "-cli.js")
        self.mise = self.home / "mise"
        self.write_mise()
        self.env: dict[str, str] = dict(
            os.environ, HOME=str(self.home), TEST_IMAGE=str(self.image), PATH="/usr/bin:/bin"
        )
        self.env.pop("MISE_DATA_DIR", None)
        self.env.pop("XDG_DATA_HOME", None)

    def expect(self, *, holds: bool, what: str) -> None:
        """Fail the test with the stated expectation when it does not hold."""
        if not holds:
            self.fail(what)

    def directory(self, path: Path) -> Path:
        """Create path and any missing parents, each pinned to 0755 so the process umask cannot widen them."""
        missing: list[Path] = []
        current = path
        while not current.exists():
            missing.append(current)
            current = current.parent
        for made in reversed(missing):
            made.mkdir()
            made.chmod(0o755)
        return path

    def write(self, path: Path, text: str, mode: int = 0o644) -> None:
        """Write a fixture file and pin its mode, so the process umask cannot widen it."""
        path.write_text(text)
        path.chmod(mode)

    def write_mise(self, reshim: str = ":") -> None:
        """Write the fake mise, which reports the fixture selection and answers reshim with the given command."""
        self.write(
            self.mise,
            '#!/bin/sh\ncase "$1" in\n'
            'ls) printf "%s\\n" "$TEST_SELECTION" ;;\n'
            'where) printf "%s\\n" "$TEST_IMAGE" ;;\n'
            "reshim) " + reshim + " ;;\n"
            "*) exit 1 ;;\nesac\n",
            0o755,
        )

    def selection(self) -> dict[str, object]:
        """Return one exact, installed, active selection of the fixture Node image."""
        return {
            "version": self.version,
            "requested_version": self.version,
            "install_path": str(self.image),
            "source": {"type": "mise.toml", "path": str(self.config)},
            "installed": True,
            "active": True,
        }

    def run_script(
        self,
        selection: list[dict[str, object]] | None = None,
        script: Path = SCRIPT,
    ) -> subprocess.CompletedProcess[str]:
        """Run the retirement with the given selection, or with the fixture selection when none is given."""
        env = dict(self.env, TEST_SELECTION=json.dumps([self.selection()] if selection is None else selection))
        return subprocess.run(  # noqa: S603 -- sys.executable runs the helper with fixture paths
            [sys.executable, "-I", "-B", str(script), str(self.mise)],
            cwd=self.home,
            env=env,
            capture_output=True,
            text=True,
            check=False,
        )

    def script_allowing(self, *digests: str) -> Path:
        """Return a copy of the helper whose launcher allow-list holds only the given digests."""
        text = SCRIPT.read_text()
        start = text.index("WRAPPERS = {")
        end = text.index("\n}\n", start) + 3
        allowed = "".join("    '" + digest + "',\n" for digest in digests)
        path = self.home / "retire-with-allow-list.py"
        path.write_text(text[:start] + "WRAPPERS = {\n" + allowed + "}\n" + text[end:])
        return path

    def assert_image_untouched(self) -> None:
        """Assert that a refused run left the npm launchers and the npm package in place."""
        self.expect(holds=(self.image / "bin/npm").is_symlink(), what="npm launcher was removed by a refused run")
        self.expect(
            holds=(self.image / "lib/node_modules/npm").is_dir(), what="npm package was removed by a refused run"
        )

    def test_removes_bundled_tools_and_is_idempotent(self) -> None:
        """The first run removes npm and npx, and a second run finds nothing left to do."""
        self.expect(holds=self.run_script().returncode == 0, what="the first run must succeed")
        self.expect(holds=not (self.image / "bin/npm").is_symlink(), what="npm launcher must be removed")
        self.expect(holds=not (self.image / "bin/npx").is_symlink(), what="npx launcher must be removed")
        self.expect(holds=(self.image / "bin/node").is_file(), what="node binary must stay")
        self.expect(holds=self.run_script().returncode == 0, what="a second run must succeed")

    def test_repin_retires_only_the_selected_image(self) -> None:
        """A repinned Node image loses npm, and the previous image keeps its own npm."""
        old_image = self.image
        self.version = "24.99.1"
        self.image = old_image.with_name(self.version)
        shutil.copytree(old_image, self.image, symlinks=True)
        self.write(self.image / "bin/node", "#!/bin/sh\necho v" + self.version + "\n", 0o755)
        self.write(self.config, '[tools]\nnode = "' + self.version + '"\n')
        self.env["TEST_IMAGE"] = str(self.image)
        self.expect(holds=self.run_script().returncode == 0, what="the repinned run must succeed")
        self.expect(holds=not (self.image / "bin/npm").is_symlink(), what="npm launcher of the repin must be removed")
        self.expect(
            holds=not (self.image / "lib/node_modules/npm").exists(), what="npm package of the repin must be removed"
        )
        self.expect(holds=(old_image / "bin/npm").is_symlink(), what="npm launcher of the old image must stay")
        self.expect(holds=(old_image / "lib/node_modules/npm").is_dir(), what="npm package of the old image must stay")

    def test_selection_requires_one_exact_active_project_pin(self) -> None:
        """Every selection that is not one exact, installed, active project pin is refused and changes nothing."""
        selection = self.selection()
        invalid_selections: list[list[dict[str, object]]] = [
            [],
            [selection, selection],
            [dict(selection, requested_version="24")],
            [dict(selection, version="24", requested_version="24")],
            [dict(selection, installed=False)],
            [dict(selection, active=False)],
            [dict(selection, source={"type": "mise.toml", "path": str(self.home / "other.toml")})],
        ]
        for invalid in invalid_selections:
            with self.subTest(selection=invalid):
                self.expect(holds=self.run_script(invalid).returncode != 0, what="an invalid selection must be refused")
                self.assert_image_untouched()

    def test_selection_install_path_must_agree_with_where(self) -> None:
        """A selection whose install path differs from mise where is refused and changes nothing."""
        refused = self.run_script([dict(self.selection(), install_path=str(self.home))])
        self.expect(holds=refused.returncode != 0, what="a selection that disagrees with mise where must be refused")
        self.assert_image_untouched()

    def test_stale_owned_shims_are_removed_without_package(self) -> None:
        """Shims left behind by an earlier retirement are removed even when the package is already gone."""
        self.expect(holds=self.run_script().returncode == 0, what="the first run must succeed")
        shims = self.directory(self.image.parents[2] / "shims")
        for name in NPM_SHIM_NAMES:
            (shims / name).symlink_to(self.mise)
        self.expect(holds=self.run_script().returncode == 0, what="the run with stale shims must succeed")
        self.expect(holds=not (shims / "npm").is_symlink(), what="stale npm shim must be removed")
        self.expect(holds=not (shims / "npx").is_symlink(), what="stale npx shim must be removed")

    def test_foreign_shim_refuses_before_changes(self) -> None:
        """A shim that links to something other than mise refuses the run before anything is removed."""
        shims = self.directory(self.image.parents[2] / "shims")
        (shims / "npm").symlink_to("/bin/sh")
        self.expect(holds=self.run_script().returncode != 0, what="a foreign shim must be refused")
        self.expect(holds=(self.image / "bin/npm").is_symlink(), what="npm launcher must stay after a refusal")

    def test_group_writable_owned_image_is_repaired(self) -> None:
        """A group-writable image that the user owns is repaired, and the retirement still succeeds."""
        self.image.chmod(0o775)
        self.expect(holds=self.run_script().returncode == 0, what="the repaired run must succeed")
        self.expect(holds=self.image.stat().st_mode & 0o022 == 0, what="group and other write bits must be removed")

    def test_foreign_launcher_is_refused_before_changes(self) -> None:
        """A launcher that is neither the package link nor a listed wrapper refuses the run before any change."""
        (self.image / "bin/npm").unlink()
        self.write(self.image / "bin/npm", "foreign", 0o755)
        self.expect(holds=self.run_script().returncode != 0, what="a foreign launcher must be refused")
        self.expect(holds=(self.image / "bin/npx").is_symlink(), what="npx launcher must stay after a refusal")

    def test_listed_regular_file_launcher_is_retired(self) -> None:
        """A regular-file launcher whose digest is on the allow-list is retired with the rest of npm."""
        launcher = self.image / "bin/npm"
        launcher.unlink()
        self.write(launcher, WRAPPER_BODY.decode(), 0o755)
        digest = hashlib.sha256(WRAPPER_BODY).hexdigest()
        self.expect(holds=self.run_script().returncode != 0, what="the shipped allow-list must not hold this body")
        self.expect(holds=launcher.is_file(), what="the unlisted launcher must stay after a refusal")
        result = self.run_script(script=self.script_allowing(digest))
        self.expect(holds=result.returncode == 0, what="the allow-listed launcher must be retired: " + result.stderr)
        self.expect(
            holds=not (launcher.exists() or launcher.is_symlink()), what="allow-listed launcher must be removed"
        )
        self.expect(holds=not (self.image / "bin/npx").is_symlink(), what="npx launcher must be removed")
        self.expect(holds=not (self.image / "lib/node_modules/npm").exists(), what="npm package must be removed")
        self.expect(holds=(self.image / "bin/node").is_file(), what="node binary must stay")

    def test_non_object_package_manifest_is_refused_cleanly(self) -> None:
        """A manifest that is not a JSON object with the name npm is refused with a message, not a traceback."""
        manifest = self.image / "lib/node_modules/npm/package.json"
        for body in ("[]", '"npm"', "1", "null", "{"):
            with self.subTest(body=body):
                self.write(manifest, body)
                result = self.run_script()
                self.expect(holds=result.returncode != 0, what="a bad manifest must be refused")
                self.expect(
                    holds="npm retirement refused: " in result.stderr, what="the refusal must carry its message"
                )
                self.expect(holds="Traceback" not in result.stderr, what="the refusal must not print a traceback")
                self.assert_image_untouched()
        self.write(manifest, '{"name":"npm"}')

    def test_external_image_is_refused(self) -> None:
        """A mise data directory that does not hold the selected image is refused."""
        self.env["MISE_DATA_DIR"] = str(self.home / "other")
        self.expect(holds=self.run_script().returncode != 0, what="an external data directory must be refused")
        self.expect(holds=(self.image / "bin/npx").is_symlink(), what="npx launcher must stay after a refusal")

    def test_symlinked_data_ancestor_is_supported(self) -> None:
        """A data directory reached through a symbolic link ancestor is still retired."""
        alias = self.home / "ancestor-alias"
        alias.symlink_to(self.home / ".local", target_is_directory=True)
        self.env["MISE_DATA_DIR"] = str(alias / "share/mise")
        self.expect(holds=self.run_script().returncode == 0, what="a symlinked ancestor must be supported")
        self.expect(holds=not (self.image / "bin/npm").is_symlink(), what="npm launcher must be removed")

    def test_custom_mise_data_directory_is_supported(self) -> None:
        """A custom MISE_DATA_DIR is used, and its shims are cleaned."""
        old = self.home / ".local/share/mise"
        new = self.home / "custom-data"
        old.rename(new)
        self.image = new / "installs/node" / NODE_VERSION
        self.env.update(MISE_DATA_DIR=str(new), TEST_IMAGE=str(self.image))
        shims = self.directory(new / "shims")
        (shims / "npm").symlink_to(self.mise)
        self.expect(holds=self.run_script().returncode == 0, what="a custom data directory must be supported")
        self.expect(holds=not (shims / "npm").is_symlink(), what="the npm shim must be removed")

    def test_foreign_shim_after_reshim_is_not_removed(self) -> None:
        """A shim that a reshim writes to something else is refused, and the pending marker stays for a retry."""
        shims = self.directory(self.image.parents[2] / "shims")
        self.write_mise('ln -s /bin/sh "$MISE_SHIMS/npm"')
        self.env["MISE_SHIMS"] = str(shims)
        self.expect(holds=self.run_script().returncode != 0, what="a shim written by reshim must be refused")
        self.expect(holds=(shims / "npm").readlink() == Path("/bin/sh"), what="the foreign shim must not be removed")
        self.expect(holds=(self.image / ".ci-npm-retirement-pending").is_dir(), what="the pending marker must stay")

    def test_xdg_data_directory_is_supported(self) -> None:
        """An XDG data directory is used when MISE_DATA_DIR is not set."""
        old = self.home / ".local/share/mise"
        new = self.home / "xdg/mise"
        self.directory(new.parent)
        old.rename(new)
        self.image = new / "installs/node" / NODE_VERSION
        self.env.update(XDG_DATA_HOME=str(new.parent), TEST_IMAGE=str(self.image))
        self.expect(holds=self.run_script().returncode == 0, what="an XDG data directory must be supported")
        self.expect(holds=not (self.image / "bin/npm").is_symlink(), what="npm launcher must be removed")

    def test_failed_reshim_is_retried(self) -> None:
        """A failed reshim leaves the pending marker, and a later run completes the retirement."""
        self.write_mise("exit 9")
        self.expect(holds=self.run_script().returncode != 0, what="a failed reshim must fail the run")
        self.expect(holds=(self.image / ".ci-npm-retirement-pending").is_dir(), what="the pending marker must stay")
        self.write_mise()
        self.expect(holds=self.run_script().returncode == 0, what="the retried run must succeed")
        self.expect(holds=not (self.image / ".ci-npm-retirement-pending").exists(), what="the marker must be removed")

    def test_partial_quarantine_is_recovered(self) -> None:
        """A quarantine left by an interrupted run is removed by the next run."""
        marker = self.image / ".ci-npm-retirement-pending"
        marker.mkdir(mode=0o700)
        (self.image / "lib/node_modules/npm").rename(marker / "npm")
        (marker / "npm/package.json").unlink()
        self.expect(holds=self.run_script().returncode == 0, what="the interrupted quarantine must be recovered")
        self.expect(holds=not marker.exists(), what="the pending marker must be removed")


if __name__ == "__main__":
    unittest.main()
