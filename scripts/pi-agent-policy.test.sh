#!/usr/bin/env bash
# Verify the Pi policy extension: a model tool call runs only when the repository's secret classification allows it, and
# a policy or classifier that cannot be loaded refuses every call. The fixture is a disposable checkout holding copies of
# the repository's own policy files; the checkout under test is never written. Pi itself is not needed.
set -euo pipefail

while IFS= read -r name; do
	unset "$name"
done < <(git rev-parse --local-env-vars)
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1

repo=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
work=$(mktemp -d "${TMPDIR:-/tmp}/pi-policy.XXXXXX")
work=$(CDPATH='' cd -- "$work" && pwd -P)
trap 'rm -rf -- "$work"' EXIT HUP INT TERM

# A version manager may resolve `node` only inside the checkout, so name the real binary before leaving it.
node_binary=$(cd "$repo" && node -p 'process.execPath')

extension="$repo/.pi/extensions/agent-policy.js"
[[ -f $extension ]] || {
	printf 'FAIL: the Pi policy extension is missing\n' >&2
	exit 1
}

fixture="$work/checkout"
git init -q "$fixture"
mkdir -p "$fixture/scripts" "$fixture/.agents" "$fixture/.pi/extensions" "$fixture/docs" "$fixture/src"
cp "$repo/scripts/agent-secret-guard.mjs" "$fixture/scripts/"
cp "$repo/.agents/agent-policy.json" "$fixture/.agents/"
cp "$repo/.gitignore" "$work/real.gitignore"
cp "$extension" "$fixture/.pi/extensions/"
printf 'synthetic\n' >"$fixture/docs/note.md"
printf '{"type":"module"}\n' >"$fixture/.pi/package.json"

"$node_binary" --input-type=module - "$fixture" "$work" <<'JS'
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, readFileSync, renameSync, symlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
const [root, work] = process.argv.slice(2);
const { default: register } = await import(pathToFileURL(join(root, ".pi/extensions/agent-policy.js")).href);
const handlers = new Map();
register({ on: (event, handler) => handlers.set(event, handler) });
const call = handlers.get("tool_call");
let failures = 0;
const fail = (message) => {
  console.error(`FAIL: ${message}`);
  failures += 1;
};
async function expect(want, toolName, input, label = JSON.stringify(input)) {
  const result = await call({ type: "tool_call", toolName, input }, { cwd: root });
  const got = result?.block ? "block" : "allow";
  if (got !== want || (got === "block" && !result.reason))
    fail(`${toolName} ${label}: got ${got}, want ${want} with a reason when blocked`);
}

await expect("allow", "read", { path: "docs/note.md" });
await expect("allow", "read", { path: ".env.example" });
await expect("block", "read", { path: ".env" });
await expect("block", "read", { path: "@.env" });
await expect("block", "read", { path: join(root, "secrets/token") });
await expect("block", "read", { path: "~/.env" });
await expect("block", "write", { path: ".env.production", content: "x" });
await expect("block", "edit", { path: "credentials/key", edits: [] });
await expect("block", "grep", { pattern: "x", path: ".env" });
// The written policy protects every folder named credentials, the public behaviour specs included.
await expect("block", "read", { path: "specs/behaviours/credentials/credentials.feature" });

// The existing glob language uses legacy case folding and UTF-16 code units. The Unicode regexp flag would change
// both the long-s case and the meaning of a single-character wildcard on a supplementary code point.
await expect("allow", "read", { path: "\u017Fecrets/token" }, "literal long-s directory, not the ASCII name");
const { decide } = await import(pathToFileURL(join(root, "scripts/agent-secret-guard.mjs")).href);
const wildcardPolicy = { protected_paths: ["**/x?y"], allowed_paths: [] };
if (decide({ tool_name: "read", tool_input: { path: "x\u{1F600}y" } }, wildcardPolicy, root))
  fail("a single UTF-16 wildcard matches a supplementary character");
if (!decide({ tool_name: "read", tool_input: { path: "xay" } }, wildcardPolicy, root))
  fail("a single UTF-16 wildcard does not match one ASCII character");

// grep runs only without an including glob. A glob that starts with ! only excludes.
async function globs(want, list) {
  for (const glob of list) await expect(want, "grep", { pattern: "x", glob });
}
await expect("allow", "grep", { pattern: "x" });
await globs("allow", ["", "!secrets/**", "!.env*", "!* ", "!**/[]l]", "!{[}],*}", "!\\"]);
await globs("block", [
  ".env*", ".env", ".env.production", "**/.env.staging", ".*", "[.]env*", "?env", "*", "**/*", "*.md", "docs/**",
  "secrets/**", "**/credentials/**", " !x", "*.md\u{a0}", "#*",
]);
await globs("block", [null, 7, ["!x"]]);
const refused = await call({ type: "tool_call", toolName: "grep", input: { pattern: "x", glob: "*.md" } }, { cwd: root });
if (!/narrow the search with path/i.test(refused?.reason)) fail("the grep refusal does not say to narrow with path");

// Every spelling of a protected path is refused. The stand-ins exist, so that the links resolve.
mkdirSync(join(root, "secrets"));
for (const path of [".env", "secrets/token"]) writeFileSync(join(root, path), "synthetic\n");
symlinkSync(".env", join(root, "link-file"));
symlinkSync("secrets", join(root, "link-dir"));
symlinkSync(root, join(root, "docs/checkout"));
for (const path of [
  ".ENV", "SECRETS/token", "@.env", `@${join(root, ".env")}`, join(root, ".env"), "docs/../.env",
  pathToFileURL(join(root, ".env")).href, "link-file", "link-dir/token", "docs/checkout/.env",
]) {
  await expect("block", "grep", { pattern: "x", path });
  await expect("block", "read", { path });
}

// A call to a Pi built-in tool that carries an argument the tool does not declare is refused.
for (const name of ["cwd", "workdir", "file_path", "filePath", "files", "include"]) {
  await expect("block", "read", { path: "docs/note.md", [name]: "/dev/null" });
  await expect("block", "grep", { pattern: "x", [name]: "/dev/null" });
}
await expect("block", "ls", { path: "docs", paths: ["secrets"] });
await expect("block", "find", { pattern: "x", file_paths: ["secrets"] });
await expect("block", "bash", { command: "git status", cwd: "/" });
// Every argument Pi's tools do declare still passes.
await expect("allow", "read", { path: "docs/note.md", offset: 1, limit: 1 });
await expect("allow", "write", { path: "docs/new.md", content: "x" });
await expect("allow", "edit", { path: "docs/note.md", edits: [] });
await expect("allow", "grep", {
  pattern: "x", path: "docs", glob: "!x", ignoreCase: true, literal: true, context: 1, limit: 1,
});
await expect("allow", "find", { pattern: "*.md", path: "docs", limit: 1 });
await expect("allow", "ls", { path: "docs", limit: 1 });
await expect("allow", "bash", { command: "git status", timeout: 1 });
await expect("allow", "powershell", { command: "git status", timeout: 1 });

await expect("block", "ls", { path: "secrets" });
await expect("block", "bash", { command: "cat .env" });
await expect("block", "powershell", { command: "cat .env" });
await expect("block", "custom_reader", { path: ".env" });
await expect("block", "custom_reader", { file_path: "secrets/token" });
// This repository tracks no compute guard hook, so the extension judges paths only.
await expect("allow", "bash", { command: "pnpm install --frozen-lockfile" });

// A policy or classifier that cannot be loaded refuses every call.
const policyPath = join(root, ".agents/agent-policy.json");
const policyText = readFileSync(policyPath, "utf8");
for (const [label, text] of [["unreadable policy", "not-json"], ["incomplete policy", "{}"]]) {
  writeFileSync(policyPath, text);
  await expect("block", "read", { path: "docs/note.md" }, label);
}
renameSync(policyPath, `${policyPath}.gone`);
await expect("block", "read", { path: "docs/note.md" }, "missing policy");
writeFileSync(policyPath, policyText);
const broken = join(work, "broken");
mkdirSync(join(broken, ".pi/extensions"), { recursive: true });
copyFileSync(join(root, ".pi/extensions/agent-policy.js"), join(broken, ".pi/extensions/agent-policy.js"));
writeFileSync(join(broken, ".pi/package.json"), '{"type":"module"}\n');
const alone = await import(pathToFileURL(join(broken, ".pi/extensions/agent-policy.js")).href);
const lonely = new Map();
alone.default({ on: (event, handler) => lonely.set(event, handler) });
const answer = await lonely.get("tool_call")({ toolName: "read", input: { path: "note.md" } }, { cwd: broken });
if (!answer?.block) fail("a checkout without the classifier allows a call");

// Precondition of the extension: Git ignores every path the policy protects, in any letter case, except the templates it
// allows. The stand-ins come from the repository's own policy patterns and are judged by its own .gitignore.
const policy = JSON.parse(policyText);
function standIns(glob) {
  const names = [];
  for (const [prefix, bare] of [["", glob.replace(/^\*\*\//, "")], ["apps/web/", glob.replace(/^\*\*\//, "")]]) {
    const tails = bare.endsWith("/**") ? ["", "/token", "/deep/key"] : [""];
    const stems = bare.includes("*") && !bare.endsWith("/**") ? ["", "rc", ".production"] : [""];
    for (const tail of tails)
      for (const stem of stems) names.push(prefix + bare.replace(/\/\*\*$/, "").replace(/\*$/, stem) + tail);
  }
  return names;
}
const hidden = policy.protected_paths.flatMap(standIns);
const templates = policy.allowed_paths.flatMap(standIns);
const upper = hidden.map((path) => path.toUpperCase());
// tree makes a repository with the real .gitignore and a synthetic file at each path.
function tree(name, paths) {
  const top = join(work, name);
  for (const path of [...paths, "docs/note.md"]) {
    mkdirSync(dirname(join(top, path)), { recursive: true });
    writeFileSync(join(top, path), "synthetic\n");
  }
  copyFileSync(join(work, "real.gitignore"), join(top, ".gitignore"));
  spawnSync("git", ["init", "-q", top]);
  return top;
}
function ignored(top, path) {
  const args = ["-c", "core.excludesFile=/dev/null", "-c", "core.ignoreCase=false", "check-ignore", "--no-index", "-q"];
  return spawnSync("git", [...args, "--", path], { cwd: top }).status;
}
// The two public behaviour specs in a folder named credentials are the one recorded exception.
const specs = ["specs/behaviours/credentials/README.md", "specs/behaviours/credentials/credentials.feature"];
const beside = ["specs/behaviours/credentials/token", "specs/behaviours/credentials/.env", "libs/x/credentials/key"];
const rules = tree("rules", [...specs, ...beside]);
for (const path of [...hidden, ...upper, ...beside])
  if (ignored(rules, path) !== 0) fail(`.gitignore does not ignore the protected path ${path}`);
for (const path of [...templates, ...specs, "docs/note.md"])
  if (ignored(rules, path) !== 1) fail(`.gitignore ignores ${path}`);

// grep without a glob, or with a negated one, lists no protected stand-in.
function searchProbe() {
  const files = ["secrets/token", "apps/web/credentials/key", ".env", "apps/web/.env.production", "apps/api/Secrets/key"];
  const top = tree("search", [...files, "apps/web/.env.example"]);
  for (const glob of ["", "!x", "!secrets/**", "!.env*", "!*", "!!*", "!* ", "!**/[]l]", "!{[}],*}", "!\\"]) {
    const args = ["--no-config", "--no-ignore-global", "--files", "--null", "--hidden", ...(glob ? ["--glob", glob] : [])];
    const listed = spawnSync("rg", args, { cwd: top, encoding: "utf8" }).stdout.split("\0");
    const found = files.filter((path) => listed.includes(path));
    if (found.length || (!glob && !listed.includes("docs/note.md")))
      fail(`a search with the glob ${JSON.stringify(glob)} listed ${JSON.stringify(found)}`);
  }
}
if (spawnSync("rg", ["--version"]).error) console.log("SKIP: rg is not installed; the search probe did not run");
else searchProbe();
if (failures) process.exit(1);
console.log("pi policy extension: all cases pass");
JS
