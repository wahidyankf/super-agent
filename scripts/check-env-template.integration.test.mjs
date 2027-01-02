// Integration tests for scripts/check-env-template.mjs: every case on temporary directories, the entry script as a
// child process, and the real repository. The script-integration-tests gate runs this file.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import { checkEnvTemplate } from "./lib/env-template.mjs";
import { envTemplateCases } from "./test-support/env-template-cases.mjs";

const scriptPath = path.join(import.meta.dirname, "check-env-template.mjs");
const repoRoot = path.resolve(import.meta.dirname, "..");

/**
 * @param {string} root
 * @returns {string[]} The findings of the repository at root.
 */
function findingsAt(root) {
  return checkEnvTemplate((name) => readFileSync(path.join(root, name), "utf8"));
}

/**
 * Writes the files into a temporary folder, uses it, and removes it.
 * @template T - What use returns.
 * @param {Record<string, string>} files
 * @param {(root: string) => T} use
 * @returns {T}
 */
function inFolder(files, use) {
  const root = mkdtempSync(path.join(tmpdir(), "env-template-"));
  try {
    for (const [name, text] of Object.entries(files)) {
      writeFileSync(path.join(root, name), text);
    }
    return use(root);
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
}

await envTemplateCases({
  check: (files) => inFolder(files, findingsAt),
  run: (files) => inFolder(files, (root) => spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" })),
});

await test("the real template matches the real environment contract", () => {
  assert.deepEqual(findingsAt(repoRoot), []);
  const good = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
  assert.equal(good.status, 0, good.stderr);
});
