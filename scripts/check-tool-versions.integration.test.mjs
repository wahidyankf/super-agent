// Integration tests for the tool-version check. Each case runs the entry script as a child process in a sandbox whose
// PATH holds only the fake commands that case writes. The script-integration-tests gate runs this file.
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

import { PINS, toolVersionCases } from "./test-support/tool-versions-cases.mjs";

const SCRIPT = path.join(import.meta.dirname, "check-tool-versions.mjs");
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

  removePins() {
    rmSync(path.join(this.project, ".mise.toml"));
  }

  /**
   * A fake command that prints the text and exits with the status.
   * @param {string} name - The command name.
   * @param {string} text - The text it prints; it must hold no single quote.
   * @param {number} [status] - The exit status.
   */
  fake(name, text, status = 0) {
    const script = path.join(this.bin, name);
    writeFileSync(script, `#!/bin/sh\nprintf '%s\\n' '${text}'\nexit ${status}\n`);
    chmodSync(script, MODE_EXECUTABLE);
  }

  /** @param {string} name - A faked command to take off the PATH. */
  removeTool(name) {
    rmSync(path.join(this.bin, name));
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

await toolVersionCases((t) => new Sandbox(t));
