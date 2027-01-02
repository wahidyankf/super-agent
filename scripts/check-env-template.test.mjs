// Unit tests for scripts/check-env-template.mjs and scripts/lib/env-template.mjs. Each defect the check names has a tree
// held in memory that must fail. The env-template-tests gate runs this file.
import assert from "node:assert/strict";
import { test } from "node:test";

import { checkEnvTemplate, main } from "./lib/env-template.mjs";
import { envTemplateCases } from "./test-support/env-template-cases.mjs";

/**
 * @param {Record<string, string>} files
 * @returns {(name: string) => string} A reader of these files.
 */
function reader(files) {
  return (name) => {
    const text = files[name];
    assert.ok(text !== undefined, `no file ${name}`);
    return text;
  };
}

/**
 * @param {Record<string, string>} files
 * @param {readonly string[]} args - The program's arguments.
 * @returns {{status: number, stdout: string, stderr: string}} One run of main on these files.
 */
function run(files, args = ["/given"]) {
  const out = { stderr: "", stdout: "" };
  const root = args[0] ?? "/repository";
  const read = reader(files);
  const status = main({
    process: {
      argv: ["node", "check-env-template.mjs", ...args],
      stderr: { write: (text) => (out.stderr += text) },
      stdout: { write: (text) => (out.stdout += text) },
    },
    readFileSync: (name) => {
      assert.ok(name.startsWith(`${root}/`), name);
      return read(name.slice(root.length + 1));
    },
    repository: "/repository",
  });
  return { status, ...out };
}

await envTemplateCases({ check: (files) => checkEnvTemplate(reader(files)), run });

await test("with no argument the program checks its own repository", () => {
  const files = { ".env.example": "", "repo-config.yml": "environment: {}\n" };
  assert.equal(
    run(files, []).stderr,
    "[env-template] repo-config.yml declares no environment contract for .env.example\n",
  );
});

await test("the entry script runs nothing and exports nothing when imported", async () => {
  assert.deepEqual(Object.keys(await import("./check-env-template.mjs")), []);
});
