// Tests for scripts/check-alternative-proofs.mjs and scripts/lib/alternative-proofs.mjs. Each rule the check names has a
// fixture repository that must fail. The alternative-proofs-tests gate runs this file on the pull-request surface.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import { checkAlternativeProofs } from "./lib/alternative-proofs.mjs";

const scriptPath = path.join(import.meta.dirname, "check-alternative-proofs.mjs");

const FEATURE = "specs/libs/alpha/behaviours/widget.feature";
const APP_FEATURE = "specs/behaviours/cli/cli.feature";

const PROJECTS = {
  "apps/tool/project.json": JSON.stringify({
    name: "tool",
    targets: {
      "test:e2e": { options: { command: "go test -count=1 -tags e2e ./tests/behaviour/..." } },
      "test:integration": { options: { command: "go test -count=1 -tags integration ./..." } },
      "test:unit": { options: { command: "sh ../../scripts/go-coverage-gate.sh && sh ./scripts/release_test.sh" } },
    },
  }),
  "libs/alpha/project.json": JSON.stringify({
    name: "alpha",
    targets: {
      "test:e2e": { options: { command: "go test -tags e2e -count=1 ./behaviour/e2e/" } },
      "test:integration": { options: { command: "go test -count=1 -tags integration ./..." } },
      "test:unit": { options: { command: "sh ../../scripts/go-coverage-gate.sh" } },
    },
  }),
};

/**
 * @param {string} build
 * @param {string[]} bindings
 * @param {string[]} names
 * @returns {string}
 */
function goTest(build, bindings, names) {
  const header = build === "" ? "" : `//go:build ${build}\n\n`;
  const comments = bindings.map((binding) => `// @scenario ${binding}\n`).join("");
  const functions = names.map((name) => `func ${name}(t *testing.T) {}\n`).join("\n");
  return `${header}package x_test\n\nimport "testing"\n\n${comments}\n${functions}`;
}

const SUITES = {
  "libs/alpha/behaviour/integration/suite_test.go": goTest(
    "integration",
    [`${FEATURE}: The widget turns`, `${FEATURE}: The widget is <colour>`],
    ["TestIntegrationBehaviours"],
  ),
  "libs/alpha/behaviour/unit/suite_test.go": goTest("", [`${FEATURE}: *`], ["TestUnitBehaviours"]),
};

/**
 * @param {string} proof
 * @param {string} [level]
 * @returns {string}
 */
function feature(proof, level = "e2e") {
  return [
    "Feature: Widget",
    "",
    `  # Exemption(${level}): the library has no process of its own; alternative-proof: ${proof}`,
    `  @${level}-exempt`,
    "  Scenario: The widget turns",
    "    Given a widget",
    "",
  ].join("\n");
}

/**
 * Writes the files into a temporary repository, runs the check, and removes the repository.
 * @param {Record<string, string>} files
 * @param {(result: ReturnType<typeof checkAlternativeProofs>, root: string) => void} check
 */
function withRepository(files, check) {
  const root = mkdtempSync(path.join(tmpdir(), "alternative-proofs-"));
  try {
    for (const [name, text] of Object.entries({ ...PROJECTS, ...SUITES, ...files })) {
      mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
      writeFileSync(path.join(root, name), text);
    }
    check(checkAlternativeProofs(root), root);
  } finally {
    rmSync(root, { force: true, recursive: true });
  }
}

/**
 * @param {Record<string, string>} files
 * @returns {string[]}
 */
function rulesOf(files) {
  /** @type {string[]} */
  let rules = [];
  withRepository(files, (result) => {
    rules = result.findings.map((finding) => `${finding.file}:${finding.line} ${finding.rule}`);
  });
  return rules;
}

/**
 * @param {string} proof
 * @param {Record<string, string>} [files]
 * @param {string} [level]
 * @returns {string[]}
 */
function rulesOfProof(proof, files = {}, level = "e2e") {
  return rulesOf({ [FEATURE]: feature(proof, level), ...files });
}

await test("a suite that binds the scenario at the named level is a proof", () => {
  withRepository({ [FEATURE]: feature("alpha:test:integration TestIntegrationBehaviours") }, (result) => {
    assert.deepEqual(result, { features: 1, findings: [], proofs: 1 });
  });
});

await test("several references are each checked", () => {
  const proof = "alpha:test:unit TestUnitBehaviours, alpha:test:integration TestIntegrationBehaviours";
  assert.deepEqual(rulesOfProof(proof), []);
});

await test("a bare target names no test", () => {
  assert.deepEqual(rulesOfProof("alpha:test:unit"), [`${FEATURE}:3 no-test`]);
});

await test("prose names no test", () => {
  const proof = "the unit suite runs this scenario, and TestWidget checks the same rule.";
  assert.deepEqual(rulesOfProof(proof), [`${FEATURE}:3 no-test`]);
});

await test("a target that is not a test level names no test", () => {
  assert.deepEqual(rulesOfProof("alpha:test:conformance TestUnitBehaviours"), [`${FEATURE}:3 no-test`]);
});

await test("an exemption comment with no alternative-proof names no test", () => {
  const text = "Feature: Widget\n  # Exemption(e2e): no process\n  @e2e-exempt\n  Scenario: The widget turns\n";
  assert.deepEqual(rulesOf({ [FEATURE]: text }), [`${FEATURE}:2 no-test`]);
});

await test("a malformed reference is reported once and the others are still checked", () => {
  const proof = "alpha:test:unit, alpha:test:unit TestMissing, alpha:test:e2e";
  assert.deepEqual(rulesOfProof(proof), [`${FEATURE}:3 no-test`, `${FEATURE}:3 unknown-test`]);
});

await test("an unknown project, target, or test is refused", () => {
  assert.deepEqual(rulesOfProof("beta:test:unit TestUnitBehaviours"), [`${FEATURE}:3 unknown-test`]);
  assert.deepEqual(rulesOfProof("alpha:test:e2e TestUnitBehaviours"), [`${FEATURE}:3 unknown-test`]);
  assert.deepEqual(rulesOfProof("alpha:test:unit TestMissing"), [`${FEATURE}:3 unknown-test`]);
});

await test("a target the project does not declare is refused", () => {
  const files = { "libs/alpha/project.json": JSON.stringify({ name: "alpha", targets: {} }) };
  assert.deepEqual(rulesOfProof("alpha:test:unit TestUnitBehaviours", files), [`${FEATURE}:3 unknown-test`]);
});

await test("a project file with no name or targets declares nothing", () => {
  const files = { "libs/alpha/project.json": "[]", "libs/gamma/README.md": "no project file here" };
  assert.deepEqual(rulesOfProof("alpha:test:unit TestUnitBehaviours", files), [`${FEATURE}:3 unknown-test`]);
});

await test("the level of a test follows its build tag", () => {
  const files = {
    "libs/alpha/pkg/both_test.go": goTest("integration || e2e", [], ["TestBoth"]),
    "libs/alpha/pkg/ignored_test.go": goTest("ignore", [], ["TestIgnored"]),
    "libs/alpha/pkg/plain_test.go": goTest("", [], ["TestPlain"]),
  };
  assert.deepEqual(rulesOfProof("alpha:test:unit TestPlain", files), []);
  assert.deepEqual(rulesOfProof("alpha:test:integration TestBoth", files), []);
  assert.deepEqual(rulesOfProof("alpha:test:integration TestPlain", files), [`${FEATURE}:3 unknown-test`]);
  assert.deepEqual(rulesOfProof("alpha:test:unit TestBoth", files), [`${FEATURE}:3 unknown-test`]);
  assert.deepEqual(rulesOfProof("alpha:test:unit TestIgnored", files), [`${FEATURE}:3 unknown-test`]);
});

await test("the level of a behaviour folder test also follows its folder", () => {
  const files = { "libs/alpha/behaviour/integration/plain_test.go": goTest("", [], ["TestMisplaced"]) };
  assert.deepEqual(rulesOfProof("alpha:test:unit TestMisplaced", files), [`${FEATURE}:3 unknown-test`]);
});

await test("a test in a package that the target does not run is refused", () => {
  const files = { "apps/tool/internal/x_test.go": goTest("e2e", [], ["TestInternal"]) };
  assert.deepEqual(rulesOfProof("tool:test:e2e TestInternal", files), [`${FEATURE}:3 unknown-test`]);
  const suite = { "apps/tool/tests/behaviour/deep/x_test.go": goTest("e2e", [], ["TestDeep"]) };
  assert.deepEqual(rulesOfProof("tool:test:e2e TestDeep", suite), []);
  const lone = { "libs/alpha/behaviour/e2e/sub/x_test.go": goTest("e2e", [], ["TestSub"]) };
  assert.deepEqual(rulesOfProof("alpha:test:e2e TestSub", lone), [`${FEATURE}:3 unknown-test`]);
});

await test("files that go test ignores hold no test", () => {
  const files = {
    "libs/alpha/_skipped/x_test.go": goTest("", [], ["TestUnderscore"]),
    "libs/alpha/pkg/.hidden_test.go": goTest("", [], ["TestHidden"]),
    "libs/alpha/testdata/x_test.go": goTest("", [], ["TestData"]),
  };
  for (const name of ["TestUnderscore", "TestHidden", "TestData"]) {
    assert.deepEqual(rulesOfProof(`alpha:test:unit ${name}`, files), [`${FEATURE}:3 unknown-test`]);
  }
});

await test("a test that is only a comment, a string, or not a test function does not exist", () => {
  const source = [
    "package x_test",
    "/*",
    "func TestBlock(t *testing.T) {}",
    "*/",
    "// func TestLine(t *testing.T) {}",
    "const text = `",
    "func TestRaw(t *testing.T) {}",
    "`",
    'const url = "https://example.test/*"',
    "const quote = '\"'",
    "func TestMain(m *testing.M) {}",
    "func TestAfter(t *testing.T) {}",
  ].join("\n");
  const files = { "libs/alpha/pkg/x_test.go": source };
  for (const name of ["TestBlock", "TestLine", "TestRaw", "TestMain"]) {
    assert.deepEqual(rulesOfProof(`alpha:test:unit ${name}`, files), [`${FEATURE}:3 unknown-test`]);
  }
  assert.deepEqual(rulesOfProof("alpha:test:unit TestAfter", files), []);
});

await test("a behaviour suite that does not bind the scenario is refused", () => {
  const files = {
    "libs/alpha/behaviour/integration/suite_test.go": goTest(
      "integration",
      [`${FEATURE}: Another scenario`, `${APP_FEATURE}: *`],
      ["TestIntegrationBehaviours"],
    ),
  };
  const proof = "alpha:test:integration TestIntegrationBehaviours";
  assert.deepEqual(rulesOfProof(proof, files), [`${FEATURE}:3 unbound-scenario`]);
});

await test("a suite does not bind a scenario that is exempt at its level", () => {
  const proof = "alpha:test:unit TestUnitBehaviours, alpha:test:integration TestIntegrationBehaviours";
  assert.deepEqual(rulesOfProof(proof, {}, "integration"), [`${FEATURE}:3 unbound-scenario`]);
});

await test("the exempt tags of a scenario are read above and below each exemption comment", () => {
  const text = [
    "Feature: Widget",
    "  # Exemption(integration): pure; alternative-proof: alpha:test:integration TestIntegrationBehaviours",
    "  @integration-exempt",
    "",
    "  # Exemption(e2e): no process; alternative-proof: alpha:test:unit TestUnitBehaviours",
    "  @e2e-exempt",
    "  Scenario Outline: The widget is <colour>",
    "",
  ].join("\n");
  assert.deepEqual(rulesOf({ [FEATURE]: text }), [`${FEATURE}:2 unbound-scenario`]);
});

await test("an exemption that is not directly on a scenario is refused", () => {
  const onFeature = "# Exemption(e2e): x; alternative-proof: alpha:test:unit TestUnitBehaviours\nFeature: Widget\n";
  assert.deepEqual(rulesOf({ [FEATURE]: onFeature }), [`${FEATURE}:1 no-scenario`]);
  const atEnd = "Feature: Widget\n# Exemption(e2e): x; alternative-proof: alpha:test:unit TestUnitBehaviours\n";
  assert.deepEqual(rulesOf({ [FEATURE]: atEnd }), [`${FEATURE}:2 no-scenario`]);
});

await test("an exemption comment inside a doc string is data, not an exemption", () => {
  const text = [
    "Feature: Widget",
    "  Scenario: The widget turns",
    "    Given a file",
    '      """',
    "      # Exemption(e2e): x",
    '      """',
    "    And another",
    "      ```",
    "      # Exemption(e2e): y",
    "      ```",
    "",
  ].join("\n");
  assert.deepEqual(rulesOf({ [FEATURE]: text }), []);
});

await test("feature files are found in every folder under specs", () => {
  const files = {
    [APP_FEATURE]: feature("tool:test:unit"),
    [FEATURE]: feature("alpha:test:unit"),
    "specs/behaviours/cli/README.md": "# Not a feature",
  };
  assert.deepEqual(rulesOf(files), [`${APP_FEATURE}:3 no-test`, `${FEATURE}:3 no-test`]);
});

await test("a tree with no feature file fails, so a moved corpus cannot pass unread", () => {
  assert.deepEqual(rulesOf({ "specs/README.md": "# Specs" }), ["specs:1 no-feature"]);
  assert.deepEqual(rulesOf({}), ["specs:1 no-feature"]);
});

await test("with no argument the entry script checks its own repository", () => {
  const repository = path.resolve(import.meta.dirname, "..");
  const { findings } = checkAlternativeProofs(repository);
  const run = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
  assert.equal(run.status, findings.length === 0 ? 0 : 1, run.stderr);
});

await test("the entry script exits 0 and counts the proofs when each one holds", () => {
  withRepository({ [FEATURE]: feature("alpha:test:unit TestUnitBehaviours") }, (_result, root) => {
    const run = spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" });
    assert.equal(run.status, 0, run.stderr);
    assert.match(run.stdout, /1 exemption proofs in 1 feature files name an existing test/u);
  });
});

await test("the entry script exits 1 and names the file, line, and rule without quoting the file", () => {
  withRepository({ [FEATURE]: feature("SENTINEL prose") }, (_result, root) => {
    const run = spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" });
    assert.equal(run.status, 1);
    assert.match(run.stderr, new RegExp(`^\\[alternative-proofs\\] ${FEATURE}:3: no-test: `, "mu"));
    assert.match(run.stderr, /1 finding\(s\)/u);
    assert.doesNotMatch(run.stderr, /SENTINEL/u);
  });
});

await test("the entry script names a well-formed reference that does not hold", () => {
  withRepository({ [FEATURE]: feature("alpha:test:unit TestMissing") }, (_result, root) => {
    const run = spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" });
    assert.equal(run.status, 1);
    assert.match(run.stderr, /: unknown-test: .* \(alpha:test:unit TestMissing\)$/mu);
  });
});
