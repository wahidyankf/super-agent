// Integration tests for scripts/check-alternative-proofs.mjs: every case on temporary repositories, and the entry
// script as a child process. The script-integration-tests gate runs this file.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import { checkAlternativeProofs, treeOf } from "./lib/alternative-proofs.mjs";
import { alternativeProofCases } from "./test-support/alternative-proofs-cases.mjs";

const scriptPath = path.join(import.meta.dirname, "check-alternative-proofs.mjs");
const host = { existsSync, readFileSync, readdirSync };

/**
 * Writes the files into a temporary repository, uses it, and removes it.
 * @template T - What use returns.
 * @param {Record<string, string>} files
 * @param {(root: string) => T} use
 * @returns {T}
 */
function inRepository(files, use) {
  const root = mkdtempSync(path.join(tmpdir(), "alternative-proofs-"));
  try {
    for (const [name, text] of Object.entries(files)) {
      mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
      writeFileSync(path.join(root, name), text);
    }
    return use(root);
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
}

await alternativeProofCases({
  check: (files) => inRepository(files, (root) => checkAlternativeProofs(treeOf(host, root))),
  run: (files) => inRepository(files, (root) => spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" })),
});

await test("with no argument the entry script checks its own repository", () => {
  const repository = path.resolve(import.meta.dirname, "..");
  const { findings } = checkAlternativeProofs(treeOf(host, repository));
  const run = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
  assert.equal(run.status, findings.length === 0 ? 0 : 1, run.stderr);
});
