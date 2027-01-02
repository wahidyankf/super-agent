// Integration tests for each rule of scripts/check-js-toolchain.mjs: every case on a temporary Git repository, with the
// entry script run as a child process. The script-integration-tests gate runs this file.
import { execFileSync, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

import { CATEGORIES } from "./lib/js-toolchain.mjs";
import { rulesCases } from "./test-support/js-toolchain-rules-cases.mjs";

const CHECKER = path.join(import.meta.dirname, "check-js-toolchain.mjs");

/**
 * @param {Record<string, string>} files
 * @returns {import("node:child_process").SpawnSyncReturns<string>} The checker's run on a repository of these files.
 */
function run(files) {
  const fixture = mkdtempSync(path.join(os.tmpdir(), "toolchain-rules-"));
  try {
    for (const [name, text] of Object.entries(files)) {
      mkdirSync(path.dirname(path.join(fixture, name)), { recursive: true });
      writeFileSync(path.join(fixture, name), text);
    }
    const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
    Object.assign(env, {
      GIT_CEILING_DIRECTORIES: path.dirname(fixture),
      GIT_CONFIG_GLOBAL: os.devNull,
      GIT_CONFIG_SYSTEM: os.devNull,
      GIT_DIR: path.join(fixture, ".git"),
      GIT_WORK_TREE: fixture,
    });
    execFileSync("git", ["init", "--quiet", "--template=", fixture], { env });
    execFileSync("git", ["add", "--all", "--force"], { cwd: fixture, env });
    return spawnSync(process.execPath, [CHECKER, fixture], { cwd: fixture, encoding: "utf8", env });
  } finally {
    rmSync(fixture, { force: true, recursive: true });
  }
}

await rulesCases(run, CATEGORIES);
