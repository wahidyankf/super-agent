// Regression tests for the tool-version check. Each case runs the check in a sandbox whose PATH holds only the fake
// commands that case writes, so the versions the check reads are the ones the case sets.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "check-tool-versions.mjs");
const PINS = `[tools]
actionlint = "1.7.12"
jq = "1.8.2"
python = "3.14.11"
ripgrep = "16.0.0"
shellcheck = "0.11.0"
shfmt = "3.14.1"
uv = "0.13.15"
`;
const REPORTS = {
  actionlint: "1.7.12",
  jq: "jq-1.8.2",
  python3: "Python 3.14.11",
  rg: "ripgrep 16.0.0 (rev 0000000000)",
  shellcheck: "ShellCheck - shell script analysis tool\nversion: 0.11.0\nlicense: GNU General Public License v3.0",
  shfmt: "v3.14.1",
  uv: "uv 0.13.15 (x86_64-unknown-linux-gnu)",
};
const MODE_EXECUTABLE = 0o755;

class Sandbox {
  /** @param {import("node:test").TestContext} t - The test that owns the sandbox. */
  constructor(t) {
    this.dir = mkdtempSync(path.join(os.tmpdir(), "check-tool-versions-"));
    t.after(() => rmSync(this.dir, { force: true, recursive: true }));
    this.bin = path.join(this.dir, "bin");
    mkdirSync(this.bin);
    this.project = path.join(this.dir, "project");
    mkdirSync(this.project);
    this.writePins(PINS);
  }

  /** @param {string} text - The new contents of .mise.toml. */
  writePins(text) {
    writeFileSync(path.join(this.project, ".mise.toml"), text);
  }

  /**
   * A fake command that prints the text and exits with the status.
   * @param {string} name - The command name.
   * @param {string} text - The text it prints; it must hold no single quote.
   */
  fake(name, text) {
    const script = path.join(this.bin, name);
    writeFileSync(script, `#!/bin/sh\nprintf '%s\\n' '${text}'\n`);
    chmodSync(script, MODE_EXECUTABLE);
  }

  /** Fake commands for every checked tool, each reporting its pinned version. */
  allMatching() {
    for (const [name, text] of Object.entries(REPORTS)) {
      this.fake(name, text);
    }
  }

  /**
   * @param {readonly string[]} names - The tools to check.
   * @returns {import("node:child_process").SpawnSyncReturns<string>} The finished run.
   */
  run(names) {
    return spawnSync(process.execPath, [SCRIPT, ...names], {
      cwd: this.project,
      encoding: "utf8",
      env: { PATH: this.bin },
    });
  }
}

await test("matching versions on PATH pass for the named tools", (t) => {
  const sandbox = new Sandbox(t);
  sandbox.allMatching();
  const result = sandbox.run(["shellcheck", "shfmt"]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /shellcheck 0\.11\.0/u);
  assert.match(result.stdout, /shfmt 3\.14\.1/u);
});

await test("a wrong version on PATH fails and names the pin", (t) => {
  const sandbox = new Sandbox(t);
  sandbox.allMatching();
  sandbox.fake("shellcheck", "version: 0.10.0");
  const result = sandbox.run(["shellcheck"]);
  assert.equal(result.status, 1);
  assert.match(result.stderr, /shellcheck reports 0\.10\.0, but \.mise\.toml pins shellcheck 0\.11\.0/u);
});

await test("a tool missing from PATH fails", (t) => {
  const sandbox = new Sandbox(t);
  sandbox.allMatching();
  rmSync(path.join(sandbox.bin, "shfmt"));
  const result = sandbox.run(["shfmt"]);
  assert.equal(result.status, 1);
  assert.match(result.stderr, /shfmt is not available on PATH/u);
});

await test("a tool with no pin fails", (t) => {
  const sandbox = new Sandbox(t);
  sandbox.allMatching();
  sandbox.writePins(PINS.replace('shfmt = "3.14.1"\n', ""));
  const result = sandbox.run(["shfmt"]);
  assert.equal(result.status, 1);
  assert.match(result.stderr, /\.mise\.toml does not pin shfmt/u);
});

await test("a name that is not a checked tool fails", (t) => {
  const sandbox = new Sandbox(t);
  sandbox.allMatching();
  const result = sandbox.run(["bogus"]);
  assert.equal(result.status, 1);
  assert.match(result.stderr, /no checked tool is named bogus/u);
});
