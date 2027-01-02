// The cases of the environment template check, run at two levels. check-env-template.test.mjs runs them on files held
// in memory, and check-env-template.integration.test.mjs on temporary directories.
import assert from "node:assert/strict";
import { test } from "node:test";

/**
 * @typedef {{
 *   check: (files: Record<string, string>) => string[],
 *   run: (files: Record<string, string>) => {status: number | null, stdout: string, stderr: string},
 * }} Level How one level checks a tree holding these files, and how it runs the program on it.
 */

/**
 * @param {string[]} keys
 * @param {string} template
 * @returns {Record<string, string>} A repo-config.yml that declares the keys for .env.example, and the template.
 */
function fixture(keys, template) {
  const declared = keys.map((key) => `        - ${key}`).join("\n");
  return {
    ".env.example": template,
    "repo-config.yml": `environment:\n  contracts:\n    - path: .env.example\n      keys:\n${declared}\n`,
  };
}

/**
 * Runs every case at one level.
 * @param {Level} level
 */
export async function envTemplateCases({ check, run }) {
  /**
   * @param {string[]} keys
   * @param {string} template
   * @param {(findings: string[]) => void} expect
   */
  function withFixture(keys, template, expect) {
    expect(check(fixture(keys, template)));
  }

  /**
   * @param {string[]} keys
   * @param {string} template
   * @param {string} part
   */
  function refused(keys, template, part) {
    withFixture(keys, template, (findings) => {
      assert.ok(
        findings.some((finding) => finding.includes(part)),
        JSON.stringify(findings),
      );
    });
  }

  await test("a template that declares each contract name with an empty value passes", () => {
    const template = "# Catalog path.\nRETRIEVER_CATALOG=\n# Home folder.\nHOME=\n";
    withFixture(["RETRIEVER_CATALOG", "HOME"], template, (findings) => {
      assert.deepEqual(findings, []);
    });
  });

  await test("a declared name missing from the template fails", () => {
    refused(["RETRIEVER_CATALOG", "HOME"], "RETRIEVER_CATALOG=\n", "does not list HOME");
  });

  await test("a name that only a comment mentions is not listed", () => {
    refused(["HOME"], "# HOME is read from the environment\n", "does not list HOME");
  });

  await test("a template name that carries a value fails", () => {
    refused(["RETRIEVER_CATALOG"], "RETRIEVER_CATALOG=catalog.example.yml\n", "gives RETRIEVER_CATALOG a value");
  });

  await test("a template name the contract does not declare fails", () => {
    refused(
      ["RETRIEVER_CATALOG"],
      "RETRIEVER_CATALOG=\nRETRIEVER_EXTRA=\n",
      "lists RETRIEVER_EXTRA, which the contract does not declare",
    );
  });

  await test("a name listed twice in the template fails", () => {
    refused(["HOME"], "HOME=\nHOME=\n", "lists HOME more than once");
  });

  await test("a line that is neither a comment nor an assignment fails", () => {
    refused(["HOME"], "HOME=\nexport HOME\n", ".env.example:2 is neither a comment nor a NAME= line");
  });

  await test("a repository without a contract for the template fails", () => {
    const findings = check({ ".env.example": "HOME=\n", "repo-config.yml": "environment: {}\n" });
    assert.ok(findings.some((finding) => finding.includes("declares no environment contract")));
  });

  await test("a contract name that is not upper snake case fails", () => {
    withFixture(["HOME", "lower_case", "7"], "HOME=\n", (findings) => {
      assert.deepEqual(findings, [
        'the contract names "lower_case", which is not an upper snake case name',
        "the contract names 7, which is not an upper snake case name",
      ]);
    });
  });

  await test("a name the contract declares twice fails", () => {
    withFixture(["HOME", "HOME"], "HOME=\n", (findings) => {
      assert.deepEqual(findings, ["the contract declares HOME more than once"]);
    });
  });

  await test("a contract whose keys are not a list declares no name", () => {
    const config = "environment:\n  contracts:\n    - path: .env.example\n      keys: HOME\n";
    assert.deepEqual(check({ ".env.example": "HOME=\n", "repo-config.yml": config }), [
      ".env.example lists HOME, which the contract does not declare",
    ]);
  });

  await test("an empty environment section declares no contract", () => {
    assert.deepEqual(check({ "repo-config.yml": "environment:\n" }), [
      "repo-config.yml declares no environment contract for .env.example",
    ]);
  });

  await test("a configuration whose contracts are not a list declares no contract", () => {
    assert.deepEqual(check({ "repo-config.yml": "environment:\n  contracts: .env.example\n" }), [
      "repo-config.yml declares no environment contract for .env.example",
    ]);
  });

  await test("the command exits 1 on a defect, naming it, and 0 on a matching template", () => {
    const bad = run(fixture(["HOME"], "HOME=value\n"));
    assert.equal(bad.status, 1, bad.stderr);
    assert.match(bad.stderr, /gives HOME a value/u);
    const good = run(fixture(["HOME"], "HOME=\n"));
    assert.equal(good.status, 0, good.stderr);
    assert.equal(good.stdout, "[env-template] the template matches the environment contract\n");
  });
}
