// The cases of the tool-version check, run at two levels. check-tool-versions.test.mjs runs them with fakes held in
// memory, and check-tool-versions.integration.test.mjs with fake commands in a temporary directory.
import assert from "node:assert/strict";
import { test } from "node:test";

export const PINS = `[tools]
actionlint = "1.7.12"
jq = "1.8.2"
python = "3.14.11"
ripgrep = "16.0.0"
shellcheck = "0.11.0"
shfmt = "3.14.1"
uv = "0.13.15"
`;
export const REPORTS = {
  actionlint: "1.7.12",
  jq: "jq-1.8.2",
  python3: "Python 3.14.11",
  rg: "ripgrep 16.0.0 (rev 0000000000)",
  shellcheck: "ShellCheck - shell script analysis tool\nversion: 0.11.0\nlicense: GNU General Public License v3.0",
  shfmt: "v3.14.1",
  uv: "uv 0.13.15 (x86_64-unknown-linux-gnu)",
};
const FAILING_STATUS = 3;

/**
 * @typedef {{
 *   writePins: (text: string) => void,
 *   removePins: () => void,
 *   fake: (name: string, text: string, status?: number) => void,
 *   removeTool: (name: string) => void,
 *   run: (names: readonly string[]) => {status: number | null, stdout: string, stderr: string},
 * }} Sandbox A project pinning PINS, and a PATH holding only the commands a case fakes.
 */

/**
 * Fake commands for every checked tool, each reporting its pinned version.
 * @param {Sandbox} sandbox
 */
function allMatching(sandbox) {
  for (const [name, text] of Object.entries(REPORTS)) {
    sandbox.fake(name, text);
  }
}

/**
 * Runs every case at one level.
 * @param {(t: import("node:test").TestContext) => Sandbox} createSandbox
 */
export async function toolVersionCases(createSandbox) {
  await test("matching versions on PATH pass for the named tools", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    const result = sandbox.run(["shellcheck", "shfmt"]);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /shellcheck 0\.11\.0/u);
    assert.match(result.stdout, /shfmt 3\.14\.1/u);
  });

  await test("a wrong version on PATH fails and names the pin", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.fake("shellcheck", "version: 0.10.0");
    const result = sandbox.run(["shellcheck"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /shellcheck reports 0\.10\.0, but \.mise\.toml pins shellcheck 0\.11\.0/u);
  });

  await test("a tool missing from PATH fails", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.removeTool("shfmt");
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /shfmt is not available on PATH/u);
  });

  await test("a tool with no pin fails", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.writePins(PINS.replace('shfmt = "3.14.1"\n', ""));
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /\.mise\.toml does not pin shfmt/u);
  });

  await test("a name that is not a checked tool fails", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    const result = sandbox.run(["bogus"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /no checked tool is named bogus/u);
  });

  await test("no names checks every tool and reports each match", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    const result = sandbox.run([]);
    assert.equal(result.status, 0, result.stderr);
    assert.equal(
      result.stdout,
      "tool versions match .mise.toml: actionlint 1.7.12, jq 1.8.2, python3 3.14.11, rg 16.0.0, shellcheck 0.11.0, " +
        "shfmt 3.14.1, uv 0.13.15\n",
    );
  });

  await test("every problem is reported in one run", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.fake("jq", "jq-1.7.0");
    sandbox.fake("uv", "uv 0.1.0");
    const result = sandbox.run(["jq", "uv"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /jq reports 1\.7\.0, but \.mise\.toml pins jq 1\.8\.2/u);
    assert.match(result.stderr, /uv reports 0\.1\.0, but \.mise\.toml pins uv 0\.13\.15/u);
    assert.equal(result.stdout, "");
  });

  await test("a version command that fails does not pass on its output", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.fake("shfmt", "v3.14.1", FAILING_STATUS);
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /shfmt --version exited 3/u);
  });

  await test("a report that names no version fails and shows the report", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.fake("shfmt", "shfmt development build");
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.match(result.stderr, /shfmt --version printed an unrecognised version: shfmt development build/u);
  });

  await test("comments, blank lines, top-level keys, and other tables are not pins", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.writePins(
      `# pins\nmin_version = "2026.12.17"\n\n[env] # not tools\nshfmt = "9.9.9"\n${PINS}# trailing\n[settings]\njq = "0"\n`,
    );
    const result = sandbox.run(["shfmt", "jq"]);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /jq 1\.8\.2, shfmt 3\.14\.1/u);
  });

  await test("a tool entry that is not an exact pin fails with its line", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.writePins('[tools]\nshfmt = { version = "3.14.1" }\n');
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.equal(result.stderr, "tool-versions: .mise.toml:2 is not an exact tool pin\n");
  });

  await test("a tool pinned twice fails", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.writePins('[tools]\nshfmt = "3.14.1"\nshfmt = "3.0.0"\n');
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.equal(result.stderr, "tool-versions: .mise.toml pins shfmt twice\n");
  });

  await test("a project without .mise.toml fails", (t) => {
    const sandbox = createSandbox(t);
    allMatching(sandbox);
    sandbox.removePins();
    const result = sandbox.run(["shfmt"]);
    assert.equal(result.status, 1);
    assert.equal(result.stderr, "tool-versions: cannot read .mise.toml\n");
  });
}
