// Unit tests for scripts/check-alternative-proofs.mjs and scripts/lib/alternative-proofs.mjs. Each rule the check names
// has a repository held in memory that must fail. The alternative-proofs-tests gate runs this file.
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";

import { checkAlternativeProofs, main, treeOf } from "./lib/alternative-proofs.mjs";
import { alternativeProofCases } from "./test-support/alternative-proofs-cases.mjs";

const ROOT = "/repository";

/**
 * @param {Record<string, string>} files - The repository's files by path.
 * @returns {Parameters<typeof treeOf>[0]} The file calls of a host that holds them under ROOT.
 */
function hostOf(files) {
  const held = new Map(Object.entries(files).map(([name, text]) => [`${ROOT}/${name}`, text]));
  /**
   * @param {string} folder
   * @returns {string[]} Every path under the folder, relative to it.
   */
  const under = (folder) =>
    [...held.keys()].filter((name) => name.startsWith(`${folder}/`)).map((name) => name.slice(folder.length + 1));
  return {
    existsSync: (name) => held.has(name) || under(name).length > 0,
    readFileSync: (name) => {
      const text = held.get(name);
      assert.ok(text !== undefined, `no file ${name}`);
      return text;
    },
    readdirSync: (folder) =>
      [...new Set(under(folder).map((name) => name.split("/", 1).join("")))].map((name) => ({
        isDirectory: () => !held.has(path.posix.join(folder, name)),
        name,
      })),
  };
}

/**
 * @param {Record<string, string>} files
 * @param {readonly string[]} args - The program's arguments.
 * @returns {{status: number, stdout: string, stderr: string}} One run of main on these files.
 */
function run(files, args = [ROOT]) {
  const out = { stderr: "", stdout: "" };
  const status = main({
    ...hostOf(files),
    process: {
      argv: ["node", "check-alternative-proofs.mjs", ...args],
      stderr: { write: (text) => (out.stderr += text) },
      stdout: { write: (text) => (out.stdout += text) },
    },
    repository: ROOT,
  });
  return { status, ...out };
}

await alternativeProofCases({ check: (files) => checkAlternativeProofs(treeOf(hostOf(files), ROOT)), run });

await test("with no argument the program checks its own repository", () => {
  assert.equal(run({ "specs/README.md": "# Specs" }, []).stderr.split("\n")[0], run({}).stderr.split("\n")[0]);
});

await test("the entry script runs nothing and exports nothing when imported", async () => {
  assert.deepEqual(Object.keys(await import("./check-alternative-proofs.mjs")), []);
});
