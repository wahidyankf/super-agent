// Unit tests for scripts/check-js-toolchain.mjs and scripts/lib/js-toolchain.mjs: the rule cases and the command cases
// on a repository held in memory. The js-toolchain-tests gate runs this file.
import assert from "node:assert/strict";
import { test } from "node:test";

import { CATEGORIES, main } from "./lib/js-toolchain.mjs";
import { checkerCases, headingCases } from "./test-support/js-toolchain-checker-cases.mjs";
import { ruleTree, rulesCases } from "./test-support/js-toolchain-rules-cases.mjs";

const ROOT = "/repository";
const TREE = ruleTree(CATEGORIES);
const TRACKED_LIST_BYTES = 134_217_728;
const SETUP_NODE = ".github/actions/setup-node/action.yml";
const SETUP_NODE_ACTION = [
  "runs:",
  "  using: composite",
  "  steps:",
  "    - uses: jdx/mise-action@0000000000000000000000000000000000000000",
  '    - run: python3 -I -B scripts/retire_ci_node_npm.py "$(command -v mise)"',
  "      shell: bash",
  "    - run: pnpm install --frozen-lockfile",
  "      shell: bash",
  "",
].join("\n");

/**
 * @param {ReadonlyMap<string, string>} files - The files of the repository at ROOT.
 * @param {Iterable<string>} tracked - The paths Git tracks.
 * @param {readonly string[]} args - The program's arguments.
 * @returns {{status: number, stdout: string, stderr: string}} One run of main on this repository.
 */
function runOn(files, tracked, args = [ROOT]) {
  const out = { stderr: "", stdout: "" };
  const status = main({
    execFileSync: (command, gitArgs, options) => {
      assert.deepEqual([command, gitArgs], ["git", ["ls-files", "-z"]]);
      assert.deepEqual(options, { cwd: ROOT, encoding: "utf8", maxBuffer: TRACKED_LIST_BYTES });
      return [...tracked]
        .toSorted()
        .map((name) => `${name}\0`)
        .join("");
    },
    process: {
      argv: ["node", "check-js-toolchain.mjs", ...args],
      stderr: { write: (text) => (out.stderr += text) },
      stdout: { write: (text) => (out.stdout += text) },
    },
    readFileSync: (file) => {
      assert.ok(file.startsWith(`${ROOT}/`), file);
      const text = files.get(file.slice(ROOT.length + 1));
      assert.ok(text !== undefined, `no file ${file}`);
      return text;
    },
    repository: ROOT,
  });
  return { status, ...out };
}

/** @returns {import("./test-support/js-toolchain-checker-cases.mjs").CheckedTree} A tree that holds every rule. */
function memoryTree() {
  const files = new Map(Object.entries({ ...TREE, [SETUP_NODE]: SETUP_NODE_ACTION }));
  const tracked = new Set(files.keys());
  return {
    add: (relative) => tracked.add(relative),
    read: (relative) => {
      const text = files.get(relative);
      assert.ok(text !== undefined, `no file ${relative}`);
      return text;
    },
    remove: (relative) => {
      for (const name of files.keys()) {
        if (name === relative || name.startsWith(`${relative}/`)) {
          files.delete(name);
        }
      }
    },
    run: () => runOn(files, tracked),
    untrack: (relative) => tracked.delete(relative),
    write: (relative, text) => files.set(relative, text),
  };
}

await rulesCases((files) => runOn(new Map(Object.entries(files)), Object.keys(files)), CATEGORIES);

await test("the toolchain checker accepts supported headings and rejects class f", () => {
  checkerCases(memoryTree());
});

await test("heading classes, the setup action, and plain installs are judged the same", () => {
  headingCases(memoryTree());
});

await test("with no argument the program checks its own repository", () => {
  const files = new Map(Object.entries(TREE));
  assert.deepEqual(runOn(files, files.keys(), []), runOn(files, files.keys()));
});

await test("the entry script runs nothing and exports nothing when imported", async () => {
  assert.deepEqual(Object.keys(await import("./check-js-toolchain.mjs")), []);
});
