// The rules that keep the script tests in their layers, and every production script under a coverage floor.
//
// A unit test is a *.test.mjs file that is not a *.integration.test.mjs file. It may import only the modules listed
// below, relative modules that obey the same rule, and entry scripts, which run nothing when imported. So does every
// module in scripts/lib/, which takes its effects from its caller. The Python unit tests are guarded while they run, by
// scripts/conftest.py.
//
// A production script is measured when a pull-request gate includes it in a coverage report with a floor of at least 99
// percent, and a unit test of that gate loads it. A Python script is measured when coverage.py does not omit it and the
// python-tests gate measures without the integration tests.
import path from "node:path";
import { load } from "js-yaml";

const FLOOR = 99;
const ALLOWED = new Set([
  "js-yaml",
  "node:assert",
  "node:assert/strict",
  "node:path",
  "node:test",
  "node:url",
  "node:util",
]);
// A comment, a string, a template, or a regular expression, so that none of their text is read as code.
const TOKEN =
  /(?<comment>\/\/[^\n]*|\/\*[\s\S]*?\*\/)|(?<text>`(?:\\[\s\S]|[^\\`])*`|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*')|(?<pattern>(?<=[(,=:[!&|?{};]\s*)\/(?![*/])(?:\\.|\[(?:\\.|[^\]\\\n])*\]|[^/[\\\n])+\/)/gu;
const STATIC_IMPORT = /(?<![.\w])(?:from|import)\s*"(?<index>\d+)"/gu;
const DYNAMIC_IMPORT = /(?<![.\w])import\s*\(\s*(?<argument>[^)]*?)\s*\)/gu;
const LITERAL = /^"(?<index>\d+)"$/u;
const EXPORT = /^export\b/mu;
/** @type {[string, RegExp][]} */
const USES = [
  ["require", /(?<![.\w])require\s*\(/u],
  ["createRequire", /(?<![.\w])createRequire\b/u],
  ["process.getBuiltinModule", /(?<![.\w])process\.getBuiltinModule\b/u],
  ["process.env", /(?<![.\w])process\.env\b/u],
  ["process.chdir", /(?<![.\w])process\.chdir\b/u],
  ["fetch", /(?<![.\w])fetch\s*\(/u],
  ["WebSocket", /(?<![.\w])WebSocket\b/u],
  ["EventSource", /(?<![.\w])EventSource\b/u],
];
const JAVASCRIPT = /\.(?:[cm]?[jt]s)$/u;
const INTEGRATION_TEST = ".integration.test.mjs";
const UNIT_TEST = ".test.mjs";
const ENTRY = /^scripts\/[^/]+\.mjs$/u;
const LIBRARY = "scripts/lib/";
const PYTHON_SUPPORT = /(?:^|\/)(?:test_[^/]*|conftest)\.py$/u;
// Test support: shared test cases, and the deliberately insecure inputs of the Semgrep rule tests.
const SUPPORT = ["scripts/test-support/", "scripts/security-scanners/semgrep/tests/"];

/**
 * @typedef {{files: readonly string[], read: (name: string) => string}} Tree The files under scripts/ as repository
 *   paths, and a reader of any repository file.
 * @typedef {{code: string, strings: string[]}} Masked
 * @typedef {{includes: RegExp[], tests: string[]}} CoverageGate
 */

/**
 * Removes comments, and replaces each string, template, and regular expression by a numbered placeholder.
 * @param {string} source
 * @returns {Masked}
 */
function mask(source) {
  /** @type {string[]} */
  const strings = [];
  const code = source.replaceAll(TOKEN, (token, comment) => {
    if (comment !== undefined) {
      return " ";
    }
    strings.push(token.slice(1, -1));
    return `"${strings.length - 1}"`;
  });
  return { code, strings };
}

/**
 * @param {Masked} masked
 * @returns {{specifiers: string[], computed: boolean}} The imported module names, and whether one is computed.
 */
function importsOf({ code, strings }) {
  const specifiers = [...code.matchAll(STATIC_IMPORT)].map((match) => String(strings[Number(match.groups?.index)]));
  let computed = false;
  for (const match of code.matchAll(DYNAMIC_IMPORT)) {
    const index = LITERAL.exec(String(match.groups?.argument))?.groups?.index;
    if (index === undefined) {
      computed = true;
    } else {
      specifiers.push(String(strings[Number(index)]));
    }
  }
  return { computed, specifiers };
}

/**
 * @param {string} from - The importing file.
 * @param {string} specifier - A relative module name.
 * @returns {string} The repository path of the imported file.
 */
function resolve(from, specifier) {
  return path.posix.join(path.posix.dirname(from), specifier);
}

/**
 * @param {string} name
 * @returns {boolean}
 */
function isUnitTest(name) {
  return name.endsWith(UNIT_TEST) && !name.endsWith(INTEGRATION_TEST);
}

/**
 * @param {string} name
 * @returns {boolean}
 */
function isSupport(name) {
  return SUPPORT.some((folder) => name.startsWith(folder));
}

/**
 * @param {string} name
 * @returns {boolean}
 */
function isProduction(name) {
  return JAVASCRIPT.test(name) && !name.endsWith(UNIT_TEST) && !isSupport(name);
}

/**
 * @param {string} name
 * @returns {boolean} Whether the file is a thin entry script, whose imports are its real seams.
 */
function isEntry(name) {
  return isProduction(name) && ENTRY.test(name);
}

/**
 * The findings of one module that a unit run loads, and the relative modules it imports.
 * @param {Tree} tree
 * @param {string} name
 * @returns {{findings: string[], next: string[]}}
 */
function inspect(tree, name) {
  const masked = mask(tree.read(name));
  /** @type {string[]} */
  const findings = [];
  /** @type {string[]} */
  const next = [];
  if (isEntry(name)) {
    if (EXPORT.test(masked.code)) {
      findings.push(`${name} is an entry script, so it exports nothing; move the code to scripts/lib/`);
    }
    return { findings, next };
  }
  const { computed, specifiers } = importsOf(masked);
  const reason = name.startsWith(LIBRARY)
    ? "; a module in scripts/lib/ takes its effects from its caller"
    : ", which a unit test may not; move the test to a *.integration.test.mjs file";
  for (const specifier of specifiers) {
    if (!specifier.startsWith(".")) {
      if (!ALLOWED.has(specifier)) {
        findings.push(`${name} imports ${specifier}${reason}`);
      }
    } else if (tree.files.includes(resolve(name, specifier))) {
      next.push(resolve(name, specifier));
    } else {
      findings.push(`${name} imports ${specifier}, which is not a script`);
    }
  }
  const used = USES.filter(([, pattern]) => pattern.test(masked.code)).map(([label]) => label);
  for (const label of computed ? ["a computed import()", ...used] : used) {
    findings.push(`${name} uses ${label}, which a unit test may not`);
  }
  return { findings, next };
}

/**
 * @param {Tree} tree
 * @returns {string[]} One finding per way a unit test or a library module reaches an effect, and per exporting entry.
 */
function layerFindings(tree) {
  const queue = tree.files.filter((name) => isUnitTest(name) || (name.startsWith(LIBRARY) && isProduction(name)));
  const seen = new Set(queue);
  /** @type {string[]} */
  const findings = [];
  // The queue grows while it is read, so every module a unit run reaches is inspected once.
  for (const name of queue) {
    const result = inspect(tree, name);
    findings.push(...result.findings);
    for (const found of result.next.filter((module) => !seen.has(module))) {
      seen.add(found);
      queue.push(found);
    }
  }
  return findings;
}

/**
 * @param {Tree} tree
 * @param {readonly string[]} roots
 * @returns {Set<string>} The files that running the roots loads.
 */
function loadedBy(tree, roots) {
  const queue = roots.filter((name) => tree.files.includes(name));
  const loaded = new Set(queue);
  for (const name of queue) {
    const { specifiers } = importsOf(mask(tree.read(name)));
    for (const specifier of specifiers.filter((module) => module.startsWith("."))) {
      const target = resolve(name, specifier);
      if (tree.files.includes(target) && !loaded.has(target)) {
        loaded.add(target);
        queue.push(target);
      }
    }
  }
  return loaded;
}

/**
 * @param {unknown} value
 * @param {string} name
 * @returns {unknown}
 */
function field(value, name) {
  return typeof value === "object" && value !== null ? Object.entries(value).find(([key]) => key === name)?.[1] : null;
}

/**
 * @param {unknown} value
 * @returns {readonly unknown[]}
 */
function list(value) {
  return Array.isArray(value) ? value : [];
}

/**
 * @param {unknown} gate
 * @returns {{executable: unknown, args: string[]}} The literal command of a gate that runs at pull-request, else none.
 */
function pullRequestCommand(gate) {
  const command = field(gate, "command");
  if (!field(field(gate, "run-on"), "pull-request")) {
    return { args: [], executable: null };
  }
  const args = list(field(command, "args")).map((argument) => String(field(argument, "literal")));
  return { args, executable: field(command, "executable") };
}

/**
 * @param {string} text
 * @returns {string} The text as a pattern that matches only itself.
 */
function escape(text) {
  return text.replaceAll(/[$()*+.?[\\\]^{|}]/gu, String.raw`\$&`);
}

/**
 * @param {string} glob - A path with * for a part of a name and ** for any folders.
 * @returns {RegExp}
 */
function globPattern(glob) {
  const parts = glob.split("**/").map((part) =>
    part
      .split("*")
      .map((text) => escape(text))
      .join("[^/]*"),
  );
  return new RegExp(`^${parts.join("(?:[^/]+/)*")}$`, "u");
}

/**
 * @param {readonly string[]} args
 * @param {string} flag
 * @returns {string[]} The values the flag is given.
 */
function valuesOf(args, flag) {
  return args.filter((argument) => argument.startsWith(`${flag}=`)).map((argument) => argument.slice(flag.length + 1));
}

/**
 * @param {unknown} gate
 * @returns {CoverageGate | null} What a gate measures, or null when it holds no floor of at least 99 percent.
 */
function coverageGate(gate) {
  const { args, executable } = pullRequestCommand(gate);
  const floors = ["--test-coverage-lines", "--test-coverage-branches"].every((flag) =>
    valuesOf(args, flag).some((value) => Number(value) >= FLOOR),
  );
  if (executable !== "node" || !args.includes("--test") || !args.includes("--experimental-test-coverage") || !floors) {
    return null;
  }
  return {
    includes: valuesOf(args, "--test-coverage-include").map((glob) => globPattern(glob)),
    tests: args.filter((argument) => !argument.startsWith("-")),
  };
}

/**
 * @param {Tree} tree
 * @param {readonly unknown[]} gates
 * @returns {string[]} One finding per JavaScript script that no gate measures from unit tests alone.
 */
function javaScriptFindings(tree, gates) {
  /** @type {string[]} */
  const findings = [];
  /** @type {Set<string>} */
  const measured = new Set();
  for (const gate of gates) {
    const coverage = coverageGate(gate);
    if (coverage === null) {
      continue;
    }
    for (const test of coverage.tests.filter((name) => !isUnitTest(name))) {
      findings.push(`gate ${String(field(gate, "id"))} measures coverage from ${test}; only unit tests count`);
    }
    for (const name of loadedBy(tree, coverage.tests.filter(isUnitTest))) {
      if (coverage.includes.some((pattern) => pattern.test(name))) {
        measured.add(name);
      }
    }
  }
  const missed = tree.files.filter((name) => isProduction(name) && !measured.has(name));
  return [...findings, ...missed.map((name) => `${name} is not measured by any coverage gate`)];
}

/**
 * @param {string} text - The contents of pyproject.toml.
 * @param {string} table
 * @param {string} key
 * @returns {string} The value text of the key in that table, or the empty string.
 */
function setting(text, table, key) {
  const lines = text.split("\n");
  const start = lines.indexOf(`[${table}]`);
  if (start === -1) {
    return "";
  }
  for (const line of lines.slice(start + 1)) {
    if (line.startsWith("[")) {
      break;
    }
    if (line.startsWith(`${key} = `)) {
      return line.slice(key.length + " = ".length).trim();
    }
  }
  return "";
}

/**
 * Coverage matches whole paths; reading * as any text omits at least as much as coverage does.
 * @param {string} glob - An omit pattern of coverage.py.
 * @returns {RegExp}
 */
function omitPattern(glob) {
  const parts = glob.split(/\*+/u).map((text) => escape(text));
  return new RegExp(`^${parts.join(".*")}$`, "u");
}

/**
 * @param {Tree} tree
 * @param {readonly string[]} scripts - The Python production scripts.
 * @returns {string[]} One finding per coverage setting or omit pattern that hides a Python script.
 */
function coverageSettingFindings(tree, scripts) {
  const project = tree.read("pyproject.toml");
  const omit = [...setting(project, "tool.coverage.run", "omit").matchAll(/"(?<glob>[^"]*)"/gu)].map((match) =>
    omitPattern(String(match.groups?.glob)),
  );
  /** @type {string[]} */
  const findings = [];
  if (setting(project, "tool.coverage.run", "branch") !== "true") {
    findings.push("pyproject.toml must set coverage branch = true");
  }
  if (setting(project, "tool.coverage.run", "source") !== '["scripts"]') {
    findings.push('pyproject.toml must set coverage source = ["scripts"]');
  }
  if (Number(setting(project, "tool.coverage.report", "fail_under")) < FLOOR) {
    findings.push(`pyproject.toml must set coverage fail_under to at least ${FLOOR}`);
  }
  for (const name of scripts.filter((script) => omit.some((pattern) => pattern.test(`/repo/${script}`)))) {
    findings.push(`${name} is not measured: pyproject.toml omits it from coverage`);
  }
  return findings;
}

/**
 * @param {Tree} tree
 * @param {readonly unknown[]} gates
 * @returns {string[]} The findings for the Python production scripts.
 */
function pythonFindings(tree, gates) {
  const scripts = tree.files.filter((name) => name.endsWith(".py") && !PYTHON_SUPPORT.test(name) && !isSupport(name));
  if (scripts.length === 0) {
    return [];
  }
  const measures = gates.some((gate) => {
    const { args } = pullRequestCommand(gate);
    return (
      field(gate, "id") === "python-tests" &&
      ["pytest", "--cov", "--ignore-glob=*_integration.py"].every((argument) => args.includes(argument))
    );
  });
  const findings = coverageSettingFindings(tree, scripts);
  if (!measures) {
    for (const name of scripts) {
      findings.push(
        `${name} is not measured: the python-tests gate must run pytest --cov --ignore-glob=*_integration.py ` +
          "at pull-request",
      );
    }
  }
  return findings;
}

/**
 * @param {Tree} tree
 * @returns {string[]} Every finding of the tree; none when the layers and the coverage gates hold.
 */
export function checkScriptTests(tree) {
  /** @type {unknown} */
  const config = load(tree.read("repo-config.yml"));
  const gates = list(field(field(config, "gates"), "entries"));
  return [...layerFindings(tree), ...javaScriptFindings(tree, gates), ...pythonFindings(tree, gates)];
}

/**
 * @typedef {{isFile: () => boolean, name: string, parentPath: string}} Entry
 * @typedef {{
 *   process: {argv: readonly string[], exitCode?: number | string | null | undefined,
 *     stdout: {write: (text: string) => unknown}, stderr: {write: (text: string) => unknown}},
 *   readFileSync: (file: string, encoding: "utf8") => string,
 *   readdirSync: (folder: string, options: {recursive: true, withFileTypes: true}) => readonly Entry[],
 *   repository: string,
 * }} Host
 */

/**
 * Checks the repository the program is given, or its own, and reports.
 * @param {Host} host
 * @returns {number} The exit status.
 */
export function main(host) {
  const root = path.resolve(host.process.argv[2] ?? host.repository);
  const files = host
    .readdirSync(path.join(root, "scripts"), { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => path.relative(root, path.join(entry.parentPath, entry.name)))
    .toSorted((left, right) => left.localeCompare(right, "en"));
  /**
   * @param {string} name
   * @returns {string}
   */
  const read = (name) => host.readFileSync(path.join(root, name), "utf8");
  const tree = { files, read };
  const findings = checkScriptTests(tree);
  if (findings.length === 0) {
    const scripts = files.filter(
      (name) => isProduction(name) || (name.endsWith(".py") && !PYTHON_SUPPORT.test(name) && !isSupport(name)),
    );
    host.process.stdout.write(
      `[script-tests] unit tests are hermetic and ${scripts.length} production scripts are measured\n`,
    );
    return 0;
  }
  for (const finding of findings) {
    host.process.stderr.write(`[script-tests] ${finding}\n`);
  }
  return 1;
}
