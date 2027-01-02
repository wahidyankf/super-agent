// Unit tests for the guard of the script test layers, scripts/lib/script-tests.mjs. Each rule has a tree held in memory
// that must fail. The script-test-layers-tests gate runs this file.
import assert from "node:assert/strict";
import { test } from "node:test";

import { checkScriptTests, main } from "./lib/script-tests.mjs";

const HEADER = 'import assert from "node:assert/strict";';
const LIB = "scripts/lib/thing.mjs";
const ENTRY = "scripts/check-thing.mjs";
const UNIT = "scripts/check-thing.test.mjs";
const GATE = "thing-tests";
// The scripts of TREE that its gate measures: the entry, its module, and the entry runner.
const MEASURED_BY_GATE = 3;
const PYTHON_SCRIPTS = 1;
// The settings of [tool.coverage]: branch, source, and fail_under.
const PYTHON_SETTINGS = 3;

/** @typedef {{id: string, command: {executable: string, args: {literal: string}[]}, "run-on": object}} Gate */

/**
 * @param {string} id
 * @param {string} executable
 * @param {readonly string[]} args
 * @param {string} [surface]
 * @returns {Gate} One gate of the registry.
 */
function gate(id, executable, args, surface = "pull-request") {
  return {
    command: { args: args.map((literal) => ({ literal })), executable },
    id,
    "run-on": { [surface]: { reason: "x" } },
  };
}

const COVERAGE = [
  "--test",
  "--experimental-test-coverage",
  "--test-coverage-include=scripts/check-thing.mjs",
  "--test-coverage-include=scripts/lib/thing.mjs",
  "--test-coverage-lines=99",
  "--test-coverage-branches=99",
  UNIT,
];
const PYTEST = ["run", "--locked", "python", "-m", "pytest", "--cov", "--ignore-glob=*_integration.py"];
const PYPROJECT = [
  "[tool.coverage.run]",
  "branch = true",
  'source = ["scripts"]',
  "# Test modules and the guard of the unit tests are test support.",
  'omit = ["*/scripts/test_*.py", "*/scripts/conftest.py"]',
  'patch = ["x"]',
  "",
  "[tool.coverage.report]",
  "fail_under = 99",
  "",
].join("\n");

/**
 * @param {readonly unknown[]} entries
 * @returns {string} A repo-config.yml holding these gates; JSON is YAML.
 */
function config(entries) {
  return JSON.stringify({ gates: { entries } });
}

const GATES = [gate(GATE, "node", COVERAGE), gate("python-tests", "uv", PYTEST)];

/** @type {Readonly<Record<string, string>>} */
const TREE = {
  [ENTRY]: [
    'import { readFileSync } from "node:fs";',
    'import { runEntry } from "./lib/entry.mjs";',
    'import { main } from "./lib/thing.mjs";',
    "runEntry(import.meta, main, { readFileSync });",
  ].join("\n"),
  [LIB]: "export function main() { return 0; }",
  [UNIT]: [
    HEADER,
    'import { test } from "node:test";',
    'import "./check-thing.mjs";',
    'import { main } from "./lib/thing.mjs";',
  ].join("\n"),
  "pyproject.toml": PYPROJECT,
  "repo-config.yml": config(GATES),
  "scripts/conftest.py": "",
  "scripts/lib/entry.mjs": "export function runEntry() {}",
  "scripts/test-support/cases.mjs": HEADER,
  "scripts/test_thing.py": "",
  "scripts/thing.py": "",
};

/**
 * Builds the tree with the changes; a null change leaves that file out. The entry runner is measured by the same gate.
 * @param {Readonly<Record<string, string | null>>} [changes]
 * @returns {{files: string[], read: (name: string) => string}} The tree.
 */
function tree(changes = {}) {
  /** @type {Map<string, string>} */
  const files = new Map();
  for (const [name, text] of Object.entries({ ...TREE, ...changes })) {
    if (text !== null) {
      files.set(name, text);
    }
  }
  return {
    files: [...files.keys()].filter((name) => name.startsWith("scripts/")),
    read: (name) => {
      const text = files.get(name);
      assert.ok(text !== undefined, `no file ${name}`);
      return text;
    },
  };
}

/**
 * @param {Readonly<Record<string, string | null>>} [changes]
 * @returns {string[]} The findings of the tree with these changes.
 */
function findings(changes = {}) {
  return checkScriptTests(
    tree({
      "repo-config.yml": config([
        gate(GATE, "node", [...COVERAGE, "--test-coverage-include=scripts/lib/entry.mjs"]),
        gate("python-tests", "uv", PYTEST),
      ]),
      ...changes,
    }),
  );
}

/**
 * @param {...string} lines - Extra lines of the unit test.
 * @returns {string[]} The findings.
 */
function unitWith(...lines) {
  return findings({ [UNIT]: [TREE[UNIT], ...lines].join("\n") });
}

await test("a hermetic unit test and a measured tree pass", () => {
  assert.deepEqual(findings(), []);
});

await test("a unit test that imports a filesystem, process, or network module fails", () => {
  for (const name of [
    "node:fs",
    "node:fs/promises",
    "fs",
    "node:child_process",
    "node:net",
    "node:http",
    "node:https",
    "node:dgram",
    "node:dns",
    "node:tls",
    "node:worker_threads",
    "node:cluster",
    "node:os",
    "node:module",
    "node:process",
    "some-package",
  ]) {
    assert.deepEqual(unitWith(`import * as effect from "${name}";`), [
      `${UNIT} imports ${name}, which a unit test may not; move the test to a *.integration.test.mjs file`,
    ]);
  }
});

await test("side-effect imports, re-exports, and literal dynamic imports are read too", () => {
  for (const line of [
    'import "node:fs";',
    'export { readFileSync } from "node:fs";',
    'const fs = await import("node:fs");',
    "const fs = await import('node:fs');",
    "const fs = await import(`node:fs`);",
  ]) {
    assert.equal(unitWith(line).length, 1, line);
  }
});

await test("a way round the import list fails", () => {
  /** @type {[string, string][]} */
  const ways = [
    ["const name = 'node:fs'; await import(name);", "a computed import()"],
    ['const fs = require("node:fs");', "require"],
    ["const load = createRequire(import.meta.url);", "createRequire"],
    ['process.getBuiltinModule("fs");', "process.getBuiltinModule"],
    ["const home = process.env.HOME;", "process.env"],
    ["process.chdir(root);", "process.chdir"],
    ["await fetch(url);", "fetch"],
    ["new WebSocket(url);", "WebSocket"],
    ["new EventSource(url);", "EventSource"],
  ];
  for (const [line, used] of ways) {
    assert.deepEqual(unitWith(line), [`${UNIT} uses ${used}, which a unit test may not`], line);
  }
});

await test("comments, strings, and members with the same names are not uses", () => {
  assert.deepEqual(
    unitWith(
      '// import { readFileSync } from "node:fs";',
      '/** @type {import("node:child_process").SpawnSyncReturns<string>} */',
      "const text = 'require(\"node:fs\") and process.env and fetch(x)';",
      'const url = "https://example.test/*";',
      String.raw`const pattern = /"process\.env"/u;`,
      "host.process.env; host.fetch(); Array.from('ab'); const half = 1 / 2 / 1;",
      // A template in the text, built from two parts so that the linter does not read it as this file's own.
      ["const url2 = `$", "{url}/require(`;"].join(""),
      'import path from "node:path";',
    ),
    [],
  );
});

await test("a forbidden import reached through another module fails and names that module", () => {
  const found = findings({
    [UNIT]: `${TREE[UNIT]}\nimport "./test-support/cases.mjs";`,
    "scripts/test-support/cases.mjs": 'import "../test-support/more.mjs";\nimport "../test-support/cases.mjs";',
    "scripts/test-support/more.mjs": 'import { spawnSync } from "node:child_process";',
  });
  assert.deepEqual(found, [
    "scripts/test-support/more.mjs imports node:child_process, which a unit test may not; move the test to a " +
      "*.integration.test.mjs file",
  ]);
});

await test("a relative import that names no file fails", () => {
  assert.deepEqual(unitWith('import "./missing.mjs";'), [`${UNIT} imports ./missing.mjs, which is not a script`]);
});

await test("a library module with an effect import fails, so its callers stay hermetic", () => {
  assert.deepEqual(findings({ [LIB]: 'import { readFileSync } from "node:fs";' }), [
    `${LIB} imports node:fs; a module in scripts/lib/ takes its effects from its caller`,
  ]);
});

await test("an integration test may import what it needs", () => {
  assert.deepEqual(findings({ "scripts/check-thing.integration.test.mjs": 'import "node:fs";' }), []);
});

await test("an entry script that exports anything fails", () => {
  const found = findings({ [ENTRY]: `${TREE[ENTRY]}\nexport const logic = 1;` });
  assert.deepEqual(found, [`${ENTRY} is an entry script, so it exports nothing; move the code to scripts/lib/`]);
});

await test("a production script that no coverage gate includes fails", () => {
  for (const name of ["scripts/new.mjs", "scripts/lib/new.mjs", "scripts/new.cjs", "scripts/tool/new.ts"]) {
    assert.deepEqual(findings({ [name]: "" }), [`${name} is not measured by any coverage gate`], name);
  }
});

await test("a script that a gate includes but no unit test of it loads is not measured", () => {
  const found = findings({ [UNIT]: HEADER });
  assert.deepEqual(found, [
    `${ENTRY} is not measured by any coverage gate`,
    `${LIB} is not measured by any coverage gate`,
    "scripts/lib/entry.mjs is not measured by any coverage gate",
  ]);
});

await test("a wildcard include covers the files it matches", () => {
  const args = [
    ...COVERAGE.filter((arg) => !arg.startsWith("--test-coverage-include")),
    "--test-coverage-include=scripts/*.mjs",
    "--test-coverage-include=scripts/**/*.mjs",
  ];
  assert.deepEqual(findings({ "repo-config.yml": config([gate(GATE, "node", args), GATES[1]]) }), []);
});

/**
 * @param {string} flag
 * @returns {string[]} The arguments of the passing gate without this one.
 */
function without(flag) {
  return [...COVERAGE, "--test-coverage-include=scripts/lib/entry.mjs"].filter((arg) => arg !== flag);
}

await test("a gate below the floor, off the pull request, or without coverage measures nothing", () => {
  const weak = [
    gate(GATE, "node", [...without("--test-coverage-lines=99"), "--test-coverage-lines=98"]),
    gate(GATE, "node", without("--test-coverage-branches=99")),
    gate(GATE, "node", without("--experimental-test-coverage")),
    gate(GATE, "node", without("--test")),
    gate(GATE, "node", without(""), "pre-commit"),
    gate(GATE, "pnpm", without("")),
    { id: GATE },
  ];
  for (const entry of weak) {
    const found = findings({ "repo-config.yml": config([entry, GATES[1]]) });
    assert.equal(found.length, MEASURED_BY_GATE, JSON.stringify(entry));
  }
});

await test("a coverage gate that runs an integration test fails", () => {
  const args = [
    ...COVERAGE,
    "--test-coverage-include=scripts/lib/entry.mjs",
    "scripts/check-thing.integration.test.mjs",
  ];
  const found = findings({ "repo-config.yml": config([gate(GATE, "node", args), GATES[1]]) });
  assert.deepEqual(found, [
    `gate ${GATE} measures coverage from scripts/check-thing.integration.test.mjs; only unit tests count`,
  ]);
});

await test("a registry without gates measures nothing", () => {
  assert.equal(findings({ "repo-config.yml": "{}" }).length, MEASURED_BY_GATE + PYTHON_SCRIPTS);
});

await test("a Python script that coverage omits is not measured", () => {
  const omitted = PYPROJECT.replace('"*/scripts/conftest.py"', '"*/scripts/thing.py"');
  assert.deepEqual(findings({ "pyproject.toml": omitted }), [
    "scripts/thing.py is not measured: pyproject.toml omits it from coverage",
  ]);
});

await test("the Python coverage settings and gate are each required", () => {
  /** @type {[string, string][]} */
  const settings = [
    [PYPROJECT.replace("branch = true", "branch = false"), "pyproject.toml must set coverage branch = true"],
    [PYPROJECT.replace("branch = true\n", ""), "pyproject.toml must set coverage branch = true"],
    [
      PYPROJECT.replace('source = ["scripts"]', 'source = ["apps"]'),
      'pyproject.toml must set coverage source = ["scripts"]',
    ],
    [
      PYPROJECT.replace("fail_under = 99", "fail_under = 90"),
      "pyproject.toml must set coverage fail_under to at least 99",
    ],
    [PYPROJECT.replace("fail_under = 99", ""), "pyproject.toml must set coverage fail_under to at least 99"],
  ];
  for (const [text, message] of settings) {
    assert.deepEqual(findings({ "pyproject.toml": text }), [message]);
  }
});

await test("settings that only another table holds do not count", () => {
  const moved = PYPROJECT.replace("[tool.coverage.run]", "[tool.other]").replace(
    "[tool.coverage.report]",
    "[tool.more]",
  );
  assert.equal(findings({ "pyproject.toml": moved }).length, PYTHON_SETTINGS);
});

await test("the Python gate must measure, and must leave the integration tests out", () => {
  const entry = gate(GATE, "node", [...COVERAGE, "--test-coverage-include=scripts/lib/entry.mjs"]);
  for (const other of [
    gate(
      "python-tests",
      "uv",
      PYTEST.filter((arg) => arg !== "--cov"),
    ),
    gate("python-tests", "uv", PYTEST.slice(0, -1)),
    gate("python-tests", "uv", PYTEST, "pre-commit"),
    { id: "other" },
  ]) {
    assert.deepEqual(findings({ "repo-config.yml": config([entry, other]) }), [
      "scripts/thing.py is not measured: the python-tests gate must run pytest --cov --ignore-glob=*_integration.py " +
        "at pull-request",
    ]);
  }
});

await test("without a Python script no Python setting is needed", () => {
  assert.deepEqual(findings({ "pyproject.toml": "", "scripts/thing.py": null }), []);
});

/**
 * @param {Readonly<Record<string, string>>} files - Repository files by path.
 * @param {readonly string[]} args - The program's arguments.
 * @returns {{status: number, stdout: string, stderr: string}} One run of main on a host over these files.
 */
function run(files, args) {
  const out = { stderr: "", stdout: "" };
  const root = args[0] ?? "/repository";
  const status = main({
    process: {
      argv: ["node", "check-script-tests.mjs", ...args],
      stderr: { write: (text) => (out.stderr += text) },
      stdout: { write: (text) => (out.stdout += text) },
    },
    readFileSync: (name) => {
      assert.ok(name.startsWith(`${root}/`), name);
      return String(files[name.slice(root.length + 1)]);
    },
    readdirSync: (folder) => {
      assert.equal(folder, `${root}/scripts`);
      return Object.keys(files)
        .filter((name) => name.startsWith("scripts/"))
        .flatMap((name) => {
          const full = `${root}/${name}`;
          const at = full.lastIndexOf("/");
          const file = { isFile: () => true, name: full.slice(at + 1), parentPath: full.slice(0, at) };
          return [file, { isFile: () => false, name: "folder", parentPath: full.slice(0, at) }];
        });
    },
    repository: "/repository",
  });
  return { status, ...out };
}

const PASSING = {
  ...TREE,
  "repo-config.yml": config([
    gate(GATE, "node", [...COVERAGE, "--test-coverage-include=scripts/lib/entry.mjs"]),
    GATES[1],
  ]),
};

await test("the program exits 0 and counts the scripts of its own repository", () => {
  assert.deepEqual(run(PASSING, []), {
    status: 0,
    stderr: "",
    stdout: "[script-tests] unit tests are hermetic and 4 production scripts are measured\n",
  });
});

await test("the program checks the tree it is given and exits 1 with one line per finding", () => {
  assert.deepEqual(run({ ...PASSING, "scripts/new.mjs": "" }, ["/elsewhere"]), {
    status: 1,
    stderr: "[script-tests] scripts/new.mjs is not measured by any coverage gate\n",
    stdout: "",
  });
});

await test("the entry script runs nothing and exports nothing when imported", async () => {
  assert.deepEqual(Object.keys(await import("./check-script-tests.mjs")), []);
});
