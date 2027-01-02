// Unit tests for the tool-version check. Each case runs the check with fake commands and a fake .mise.toml held in
// memory. The tool-versions-tests gate runs this file.
import assert from "node:assert/strict";
import { test } from "node:test";

import { TOOLS, main } from "./lib/tool-versions.mjs";
import { PINS, REPORTS, toolVersionCases } from "./test-support/tool-versions-cases.mjs";

/** @returns {import("./test-support/tool-versions-cases.mjs").Sandbox} A sandbox held in memory. */
function memorySandbox() {
  /** @type {string | null} */
  let pins = PINS;
  /** @type {Map<string, {text: string, status: number}>} */
  const commands = new Map();
  return {
    fake: (name, text, status = 0) => commands.set(name, { status, text }),
    removePins: () => {
      pins = null;
    },
    removeTool: (name) => commands.delete(name),
    run: (names) => {
      const out = { stderr: "", stdout: "" };
      const status = main({
        process: {
          argv: ["node", "check-tool-versions.mjs", ...names],
          stderr: { write: (text) => (out.stderr += text) },
          stdout: { write: (text) => (out.stdout += text) },
        },
        readFileSync: (file) => {
          assert.equal(file, ".mise.toml");
          if (pins === null) {
            throw new Error("no such file");
          }
          return pins;
        },
        spawnSync: (command, args, options) => {
          assert.deepEqual([args, options.stdio], [["--version"], ["ignore", "pipe", "ignore"]]);
          const found = commands.get(command);
          if (found === undefined) {
            return { error: new Error("ENOENT"), status: null, stdout: "" };
          }
          return { status: found.status, stdout: `${found.text}\n` };
        },
      });
      return { status, ...out };
    },
    writePins: (text) => {
      pins = text;
    },
  };
}

await toolVersionCases(memorySandbox);

await test("these cases fake every tool that the check knows", () => {
  assert.deepEqual(
    TOOLS.map((tool) => tool.command),
    Object.keys(REPORTS),
  );
});

await test("the entry script runs nothing and exports nothing when imported", async () => {
  assert.deepEqual(Object.keys(await import("./check-tool-versions.mjs")), []);
});
