// Integration tests for scripts/check-js-toolchain.mjs: the command cases on a Git clone of this repository with the
// entry script run as a child process, the fixture safety checks, a large tracked tree, and the repository's own Node
// setup action and npm retirement helper. The script-integration-tests gate runs this file.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
  copyFileSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
  mkdirSync,
  symlinkSync,
  lstatSync,
  renameSync,
  unlinkSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

import { checkerCases, headingCases } from "./test-support/js-toolchain-checker-cases.mjs";

const ARCHIVE_BUFFER_BYTES = 134_217_728;
const root = path.resolve(import.meta.dirname, "..");
// This checkout's checker, run on the tree in the working directory, which is each test's fixture. Running the file
// here, not a copy of it in the fixture, is what lets the coverage gate measure it.
const CHECKER = [path.join(root, "scripts/check-js-toolchain.mjs"), "."];
// The checker's own files, which a fixture carries so that the checker reads this checkout's copy of them.
const CHECKER_FILES = ["scripts/check-js-toolchain.mjs", "scripts/lib/entry.mjs", "scripts/lib/js-toolchain.mjs"];

/**
 * @param {string} fixture
 * @param {NodeJS.ProcessEnv} env
 * @param {(args: string[]) => void} git - Runs a Git command in the fixture.
 * @returns {import("./test-support/js-toolchain-checker-cases.mjs").CheckedTree} The fixture as the cases use it.
 */
function fixtureTree(fixture, env, git) {
  return {
    add: (relative) => git(["add", "-f", relative]),
    read: (relative) => readFileSync(path.join(fixture, relative), "utf8"),
    remove: (relative) => rmSync(path.join(fixture, relative), { force: true, recursive: true }),
    run: () => spawnSync(process.execPath, CHECKER, { cwd: fixture, encoding: "utf8", env }),
    untrack: (relative) => git(["rm", "--cached", "-q", relative]),
    write: (relative, text) => {
      mkdirSync(path.dirname(path.join(fixture, relative)), { recursive: true });
      writeFileSync(path.join(fixture, relative), text);
    },
  };
}

await test("the managed CI Node retirement handles npm, recovery, and untrusted paths", () => {
  const result = spawnSync("python3", ["-I", "-B", "scripts/test_ci_node_npm_integration.py"], {
    cwd: root,
    encoding: "utf8",
  });
  assert.equal(result.status, 0, result.stderr);
});

/** @param {string} fixture
 * @param {NodeJS.ProcessEnv} env
 */
function assertFixture(fixture, env) {
  assert.equal(env.GIT_WORK_TREE, undefined);
  const discoveryEnv = { ...env };
  delete discoveryEnv.GIT_DIR;
  const top = execFileSync("git", ["rev-parse", "--show-toplevel"], {
    cwd: fixture,
    encoding: "utf8",
    env: discoveryEnv,
  }).trim();
  assert.equal(realpathSync(top), realpathSync(fixture));
  const gitDir = execFileSync("git", ["rev-parse", "--absolute-git-dir"], {
    cwd: fixture,
    encoding: "utf8",
    env,
  }).trim();
  assert.equal(realpathSync(gitDir), realpathSync(path.join(fixture, ".git")));
}

await test("the toolchain checker accepts supported headings and rejects class f", () => {
  const fixture = mkdtempSync(path.join(os.tmpdir(), "toolchain-test-"));
  const templates = path.join(fixture, "empty-templates");
  mkdirSync(templates);
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
  Object.assign(env, {
    GIT_CEILING_DIRECTORIES: path.dirname(fixture),
    GIT_CONFIG_GLOBAL: os.devNull,
    GIT_CONFIG_SYSTEM: os.devNull,
    GIT_DIR: path.join(fixture, ".git"),
  });
  try {
    const archiveEnv = { ...env };
    delete archiveEnv.GIT_DIR;
    delete archiveEnv.GIT_CEILING_DIRECTORIES;
    const archive = execFileSync("git", ["archive", "HEAD"], {
      cwd: root,
      env: archiveEnv,
      maxBuffer: ARCHIVE_BUFFER_BYTES,
    });
    execFileSync("tar", ["-xf", "-", "-C", fixture], { input: archive });
    mkdirSync(path.join(fixture, "node_modules"));
    symlinkSync(realpathSync(path.join(root, "node_modules/js-yaml")), path.join(fixture, "node_modules/js-yaml"));
    for (const name of CHECKER_FILES) {
      mkdirSync(path.dirname(path.join(fixture, name)), { recursive: true });
      copyFileSync(path.join(root, name), path.join(fixture, name));
    }
    execFileSync("git", ["init", "--quiet", `--template=${templates}`, fixture], { env });
    const fixturePath = realpathSync(fixture);
    const gitPath = path.join(fixturePath, ".git");
    const rootIdentity = lstatSync(fixturePath);
    const gitIdentity = lstatSync(gitPath);
    /** @param {string[]} args */
    const guardedGit = (args) => {
      assert.equal(realpathSync(fixture), fixturePath);
      const currentRoot = lstatSync(fixturePath);
      const currentGit = lstatSync(gitPath);
      assert.ok(currentRoot.isDirectory() && currentGit.isDirectory());
      assert.equal(currentRoot.dev, rootIdentity.dev);
      assert.equal(currentRoot.ino, rootIdentity.ino);
      assert.equal(currentGit.dev, gitIdentity.dev);
      assert.equal(currentGit.ino, gitIdentity.ino);
      assertFixture(fixture, env);
      execFileSync("git", args, { cwd: fixture, env });
    };
    const other = mkdtempSync(path.join(os.tmpdir(), "toolchain-other-"));
    try {
      const otherEnv = { ...env, GIT_DIR: path.join(other, ".git") };
      execFileSync("git", ["init", "--quiet", `--template=${templates}`, other], { env: otherEnv });
      assert.throws(() => assertFixture(fixture, otherEnv));
      const otherIndex = execFileSync("git", ["ls-files", "--stage"], { cwd: other, env: otherEnv });
      renameSync(gitPath, `${gitPath}.saved`);
      try {
        symlinkSync(path.join(other, ".git"), gitPath);
        assert.throws(() => guardedGit(["add", "-A"]));
        assert.deepEqual(execFileSync("git", ["ls-files", "--stage"], { cwd: other, env: otherEnv }), otherIndex);
      } finally {
        unlinkSync(gitPath);
        renameSync(`${gitPath}.saved`, gitPath);
      }
      renameSync(fixturePath, `${fixturePath}.saved`);
      try {
        mkdirSync(fixturePath);
        assert.throws(() => guardedGit(["add", "-A"]));
        assert.deepEqual(execFileSync("git", ["ls-files", "--stage"], { cwd: other, env: otherEnv }), otherIndex);
      } finally {
        rmSync(fixturePath, { recursive: true });
        renameSync(`${fixturePath}.saved`, fixturePath);
      }
    } finally {
      rmSync(other, { force: true, recursive: true });
    }
    assertFixture(fixture, env);
    guardedGit(["add", "-A"]);
    checkerCases(fixtureTree(fixture, env, guardedGit));
  } finally {
    rmSync(fixture, { force: true, recursive: true });
  }
});

await test("the checker reads a tracked tree whose path list exceeds one mebibyte", () => {
  const ONE_MIB = 1_048_576;
  const LARGE_TREE_FILES = 16_000;
  const INDEX_DIGITS = 5;
  const NAME_FILLER_LENGTH = 72;
  const fixture = mkdtempSync(path.join(os.tmpdir(), "toolchain-large-"));
  try {
    const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
    Object.assign(env, {
      GIT_CEILING_DIRECTORIES: path.dirname(fixture),
      GIT_CONFIG_GLOBAL: os.devNull,
      GIT_CONFIG_SYSTEM: os.devNull,
    });
    const files = [
      "package.json",
      "pnpm-lock.yaml",
      "pnpm-workspace.yaml",
      ".mise.toml",
      "tsconfig.json",
      "repo-config.yml",
      ".oxlintrc.json",
      ...CHECKER_FILES,
    ];
    for (const name of files) {
      mkdirSync(path.dirname(path.join(fixture, name)), { recursive: true });
      copyFileSync(path.join(root, name), path.join(fixture, name));
    }
    mkdirSync(path.join(fixture, "node_modules"));
    symlinkSync(realpathSync(path.join(root, "node_modules/js-yaml")), path.join(fixture, "node_modules/js-yaml"));
    execFileSync("git", ["init", "--quiet", fixture], { env });
    execFileSync("git", ["add", "--", ...files], { cwd: fixture, env });
    const blob = execFileSync("git", ["hash-object", "-w", "--stdin"], {
      cwd: fixture,
      encoding: "utf8",
      env,
      input: "",
    }).trim();
    const entries = Array.from(
      { length: LARGE_TREE_FILES },
      (_, index) =>
        `100644 ${blob} 0\tfiller/${String(index).padStart(INDEX_DIGITS, "0")}-${"x".repeat(NAME_FILLER_LENGTH)}.txt\n`,
    ).join("");
    execFileSync("git", ["update-index", "--index-info"], { cwd: fixture, env, input: entries });
    const listed = execFileSync("git", ["ls-files", "-z"], { cwd: fixture, env, maxBuffer: ARCHIVE_BUFFER_BYTES });
    assert.ok(listed.length > ONE_MIB, "the fixture must list more than one mebibyte of paths");
    const run = spawnSync(process.execPath, CHECKER, {
      cwd: fixture,
      encoding: "utf8",
      env,
    });
    assert.equal(run.status, 0, run.stderr);
  } finally {
    rmSync(fixture, { force: true, recursive: true });
  }
});

// Regression tests kept from the super-agent test file: the composite retirement binding, the npm helper fixtures,
// and the heading classes.
const FIXTURE_UMASK = 0o022;

/** @param {string} action
 * @returns {boolean} Whether setup has the unconditional retirement step.
 */
function hasRetirementBinding(action) {
  const steps = action.split(/\n {4}- name: /u);
  const mise = steps.findIndex((step) => step.startsWith("Install Node.js and pnpm through mise\n"));
  const retire = steps.findIndex((step) => step.startsWith("Retire bundled npm from managed Node\n"));
  const install = steps.findIndex((step) => step.startsWith("Install locked dependencies\n"));
  return (
    mise !== -1 &&
    retire === mise + 1 &&
    install === retire + 1 &&
    !/^ {6}if:/mu.test(steps[retire] ?? "") &&
    /^ {6}shell: bash$/mu.test(steps[retire] ?? "") &&
    /^ {6}run: python3 -I -B scripts\/retire_ci_node_npm\.py "\$\(command -v mise\)"$/mu.test(steps[retire] ?? "")
  );
}

await test("the shared Node setup retires npm unconditionally before dependency installation", () => {
  const action = readFileSync(path.join(root, ".github/actions/setup-node/action.yml"), "utf8");
  assert.ok(hasRetirementBinding(action));
  assert.ok(!hasRetirementBinding(action.replace("Retire bundled npm from managed Node", "Retirement removed")));
  assert.ok(
    !hasRetirementBinding(
      action.replace("      shell: bash\n      run: python3", "      if: false\n      shell: bash\n      run: python3"),
    ),
  );
});

await test("the canonical npm retirement helper passes its isolated fixtures", () => {
  const previous = process.umask(FIXTURE_UMASK);
  try {
    const run = spawnSync("python3", ["-I", "-B", "scripts/test_ci_node_npm_integration.py"], {
      cwd: root,
      encoding: "utf8",
    });
    assert.equal(run.status, 0, `${run.stdout}\n${run.stderr}`);
  } finally {
    process.umask(previous);
  }
});

/** @param {string} fixture
 * @param {NodeJS.ProcessEnv} env
 */
function assertSaFixture(fixture, env) {
  assert.equal(env.GIT_WORK_TREE, undefined);
  const discoveryEnv = { ...env };
  delete discoveryEnv.GIT_DIR;
  const top = execFileSync("git", ["rev-parse", "--show-toplevel"], {
    cwd: fixture,
    encoding: "utf8",
    env: discoveryEnv,
  }).trim();
  assert.equal(realpathSync(top), realpathSync(fixture));
  const gitDir = execFileSync("git", ["rev-parse", "--absolute-git-dir"], {
    cwd: fixture,
    encoding: "utf8",
    env,
  }).trim();
  assert.equal(realpathSync(gitDir), realpathSync(path.join(fixture, ".git")));
}

await test("the toolchain checker accepts supported headings and rejects class f", () => {
  const fixture = mkdtempSync(path.join(os.tmpdir(), "toolchain-test-"));
  const templates = path.join(fixture, "empty-templates");
  mkdirSync(templates);
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
  Object.assign(env, {
    GIT_CEILING_DIRECTORIES: path.dirname(fixture),
    GIT_CONFIG_GLOBAL: os.devNull,
    GIT_CONFIG_SYSTEM: os.devNull,
    GIT_DIR: path.join(fixture, ".git"),
  });
  try {
    const archiveEnv = { ...env };
    delete archiveEnv.GIT_DIR;
    delete archiveEnv.GIT_CEILING_DIRECTORIES;
    const archive = execFileSync("git", ["archive", "HEAD"], {
      cwd: root,
      env: archiveEnv,
      maxBuffer: ARCHIVE_BUFFER_BYTES,
    });
    execFileSync("tar", ["-xf", "-", "-C", fixture], { input: archive });
    for (const name of CHECKER_FILES) {
      mkdirSync(path.dirname(path.join(fixture, name)), { recursive: true });
      copyFileSync(path.join(root, name), path.join(fixture, name));
    }
    mkdirSync(path.join(fixture, "node_modules"));
    symlinkSync(realpathSync(path.join(root, "node_modules/js-yaml")), path.join(fixture, "node_modules/js-yaml"));
    execFileSync("git", ["init", "--quiet", `--template=${templates}`, fixture], { env });
    const other = mkdtempSync(path.join(os.tmpdir(), "toolchain-other-"));
    try {
      const otherEnv = { ...env, GIT_DIR: path.join(other, ".git") };
      execFileSync("git", ["init", "--quiet", `--template=${templates}`, other], { env: otherEnv });
      assert.throws(() => assertSaFixture(fixture, otherEnv));
    } finally {
      rmSync(other, { force: true, recursive: true });
    }
    assertSaFixture(fixture, env);
    execFileSync("git", ["add", "-A"], { cwd: fixture, env });
    headingCases(fixtureTree(fixture, env, (args) => execFileSync("git", args, { cwd: fixture, env })));
  } finally {
    rmSync(fixture, { force: true, recursive: true });
  }
});
