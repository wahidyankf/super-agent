// Tests for scripts/check-env-template.mjs. Each defect the check names has a fixture that must fail, and the real
// repository must pass. The env-template-tests gate runs this file on the pull-request surface.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import { checkEnvTemplate } from "./check-env-template.mjs";

const scriptPath = path.join(import.meta.dirname, "check-env-template.mjs");
const repoRoot = path.resolve(import.meta.dirname, "..");

/**
 * Writes a repo-config.yml that declares the keys for .env.example, and the template text, in a temporary folder.
 * @param {string[]} keys
 * @param {string} template
 * @returns {string}
 */
function fixture(keys, template) {
  const root = mkdtempSync(path.join(tmpdir(), "env-template-"));
  const declared = keys.map((key) => `        - ${key}`).join("\n");
  writeFileSync(
    path.join(root, "repo-config.yml"),
    `environment:\n  contracts:\n    - path: .env.example\n      keys:\n${declared}\n`,
  );
  mkdirSync(root, { recursive: true });
  writeFileSync(path.join(root, ".env.example"), template);
  return root;
}

/**
 * Runs the check on a fixture, and removes the fixture afterwards.
 * @param {string[]} keys
 * @param {string} template
 * @param {(findings: string[]) => void} check
 */
function withFixture(keys, template, check) {
  const root = fixture(keys, template);
  try {
    check(checkEnvTemplate(root));
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
}

await test("the real template matches the real environment contract", () => {
  assert.deepEqual(checkEnvTemplate(repoRoot), []);
});

await test("a template that declares each contract name with an empty value passes", () => {
  const template = "# Catalog path.\nRETRIEVER_CATALOG=\n# Home folder.\nHOME=\n";
  withFixture(["RETRIEVER_CATALOG", "HOME"], template, (findings) => {
    assert.deepEqual(findings, []);
  });
});

await test("a declared name missing from the template fails", () => {
  withFixture(["RETRIEVER_CATALOG", "HOME"], "RETRIEVER_CATALOG=\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes("does not list HOME")),
      JSON.stringify(findings),
    );
  });
});

await test("a name that only a comment mentions is not listed", () => {
  withFixture(["HOME"], "# HOME is read from the environment\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes("does not list HOME")),
      JSON.stringify(findings),
    );
  });
});

await test("a template name that carries a value fails", () => {
  withFixture(["RETRIEVER_CATALOG"], "RETRIEVER_CATALOG=catalog.example.yml\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes("gives RETRIEVER_CATALOG a value")),
      JSON.stringify(findings),
    );
  });
});

await test("a template name the contract does not declare fails", () => {
  withFixture(["RETRIEVER_CATALOG"], "RETRIEVER_CATALOG=\nRETRIEVER_EXTRA=\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes("lists RETRIEVER_EXTRA, which the contract does not declare")),
      JSON.stringify(findings),
    );
  });
});

await test("a name listed twice in the template fails", () => {
  withFixture(["HOME"], "HOME=\nHOME=\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes("lists HOME more than once")),
      JSON.stringify(findings),
    );
  });
});

await test("a line that is neither a comment nor an assignment fails", () => {
  withFixture(["HOME"], "HOME=\nexport HOME\n", (findings) => {
    assert.ok(
      findings.some((f) => f.includes(".env.example:2 is neither a comment nor a NAME= line")),
      JSON.stringify(findings),
    );
  });
});

await test("a repository without a contract for the template fails", () => {
  const root = mkdtempSync(path.join(tmpdir(), "env-template-"));
  try {
    writeFileSync(path.join(root, "repo-config.yml"), "environment: {}\n");
    writeFileSync(path.join(root, ".env.example"), "HOME=\n");
    assert.ok(checkEnvTemplate(root).some((f) => f.includes("declares no environment contract")));
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
});

await test("the command exits 1 on a defect and 0 on the real repository", () => {
  const root = fixture(["HOME"], "HOME=value\n");
  try {
    const bad = spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" });
    assert.equal(bad.status, 1, bad.stderr);
    assert.match(bad.stderr, /gives HOME a value/u);
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
  const good = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
  assert.equal(good.status, 0, good.stderr);
});
