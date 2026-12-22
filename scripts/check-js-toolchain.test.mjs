import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { copyFileSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync, mkdirSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const ARCHIVE_BUFFER_BYTES = 134_217_728;
const FIXTURE_UMASK = 0o022;
const root = path.resolve(import.meta.dirname, "..");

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
    /^ {6}run: python3 -I -B scripts\/retire-ci-node-npm\.py "\$\(command -v mise\)"$/mu.test(steps[retire] ?? "")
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
    const run = spawnSync("python3", ["-I", "-B", "scripts/test-ci-node-npm.py"], { cwd: root, encoding: "utf8" });
    assert.equal(run.status, 0, `${run.stdout}\n${run.stderr}`);
  } finally {
    process.umask(previous);
  }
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
    copyFileSync(
      path.join(root, "scripts/check-js-toolchain.mjs"),
      path.join(fixture, "scripts/check-js-toolchain.mjs"),
    );
    execFileSync("git", ["init", "--quiet", `--template=${templates}`, fixture], { env });
    const other = mkdtempSync(path.join(os.tmpdir(), "toolchain-other-"));
    try {
      const otherEnv = { ...env, GIT_DIR: path.join(other, ".git") };
      execFileSync("git", ["init", "--quiet", `--template=${templates}`, other], { env: otherEnv });
      assert.throws(() => assertFixture(fixture, otherEnv));
    } finally {
      rmSync(other, { force: true, recursive: true });
    }
    assertFixture(fixture, env);
    execFileSync("git", ["add", "-A"], { cwd: fixture, env });
    const config = path.join(fixture, ".oxlintrc.json");
    const original = readFileSync(config, "utf8");
    for (const [letter, expected] of [
      ["a", 0],
      ["e", 0],
      ["f", 1],
    ]) {
      writeFileSync(config, `// (${letter}) regression fixture\n${original}`);
      const run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], {
        cwd: fixture,
        encoding: "utf8",
        env,
      });
      assert.equal(run.status, expected, run.stderr);
      if (letter === "f") {
        assert.match(run.stderr, /heading that is not one of the classes/u);
      }
    }
    writeFileSync(config, original);
    const action = path.join(fixture, ".github/actions/setup-node/action.yml");
    const actionOriginal = readFileSync(action, "utf8");
    writeFileSync(action, actionOriginal.replace("pnpm install --frozen-lockfile", "pnpm install"));
    let run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
    assert.equal(run.status, 1, run.stderr);
    assert.match(run.stderr, /installs without --frozen-lockfile/u);
    writeFileSync(action, `description: "Run pnpm install"\n${actionOriginal}`);
    run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
    assert.equal(run.status, 0, run.stderr);
    const workflow = path.join(fixture, ".github/workflows/fixture.yml");
    writeFileSync(
      workflow,
      "steps:\n  - run: |\n      # pnpm install\n      pnpm install --frozen-lockfile\n    name: pnpm install\n",
    );
    execFileSync("git", ["add", ".github/workflows/fixture.yml"], { cwd: fixture, env });
    run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
    assert.equal(run.status, 0, run.stderr);
    for (const command of ['"npm ci"', '"pnpm install"']) {
      writeFileSync(workflow, `steps:\n  - run: ${command}\n`);
      run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
      assert.equal(run.status, 1, command);
    }
    for (const command of [
      "CI=1 pnpm install",
      "env CI=1 pnpm install",
      "pnpm install --frozen-lockfile=false",
      "pnpm install # --frozen-lockfile",
      "pnpm install --frozen-lockfile && pnpm install",
    ]) {
      writeFileSync(workflow, `steps:\n  - run: |\n      ${command}\n`);
      run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
      assert.equal(run.status, 1, command);
    }
    writeFileSync(workflow, "steps:\n  - run: |\n      pnpm install \\\n        --frozen-lockfile\n");
    run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
    assert.equal(run.status, 0, run.stderr);
    for (const command of [
      "CI=1 pnpm install --frozen-lockfile",
      "env CI=1 pnpm install '--frozen-lockfile'",
      'echo "hello && pnpm install"',
    ]) {
      writeFileSync(workflow, `steps:\n  - run: |\n      ${command}\n`);
      run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
      assert.equal(run.status, 0, `${command}: ${run.stderr}`);
    }
    writeFileSync(action, actionOriginal);
    const dockerfile = path.join(fixture, "Dockerfile");
    writeFileSync(dockerfile, "FROM debian:stable\n");
    execFileSync("git", ["add", "Dockerfile"], { cwd: fixture, env });
    for (const command of [
      "RUN apt-get update && apt-get install -y nodejs",
      "RUN apt-get -y install nodejs",
      "RUN curl -fsSL https://nodejs.org/dist/v24.24.0/node-v24.24.0-linux-x64.tar.xz | tar -xJ",
      "RUN mise install node@24.24.0",
      `RUN apt-get install -y \\\n    nodejs`,
    ]) {
      writeFileSync(dockerfile, `FROM debian:stable\n${command}\n`);
      run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
      assert.equal(run.status, 1, command);
      assert.match(run.stderr, /installs Node.js/u);
    }
    for (const command of [
      "# RUN apt-get install nodejs",
      "RUN apt-get install -y curl",
      "RUN apt-get install -y nodejs-doc",
      "RUN curl https://nodejs.org/dist/v24.24.0/SHASUMS256.txt",
    ]) {
      writeFileSync(dockerfile, `FROM debian:stable\n${command}\n`);
      run = spawnSync(process.execPath, ["scripts/check-js-toolchain.mjs"], { cwd: fixture, encoding: "utf8", env });
      assert.equal(run.status, 0, `${command}: ${run.stderr}`);
    }
  } finally {
    rmSync(fixture, { force: true, recursive: true });
  }
});
