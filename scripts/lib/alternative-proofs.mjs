// Checks the alternative proof of every exemption comment in the feature files under specs/. The line above an exemption
// tag reads "# Exemption(<level>): <reason>; alternative-proof: <references>". Each reference is
// "<project>:<target> <TestName>", and references are separated by ", ". A reference must name a Go test that the Nx
// project holds and that the target runs at that level. When the test is a behaviour suite, which its "// @scenario"
// comments show, the suite must also bind the scenario. RHINO checks the tags and the bindings, not these references.
// A finding names the file, the line, and the rule, and never quotes the file.
import path from "node:path";

const EXEMPTION = /^\s*#\s*Exemption\b/u;
const PROOF = /;\s*alternative-proof:(?<references>.*)$/u;
const REFERENCE = /^(?<project>[a-z0-9-]+):(?<target>test:(?:unit|integration|e2e)) (?<name>Test\w*)$/u;
const SCENARIO = /^\s*(?:Scenario|Scenario Outline|Scenario Template|Example):(?<name>.*)$/u;
const DOC_STRING = /^\s*(?:"""|```)/u;
const BINDING = /^\/\/ @scenario (?<feature>\S+\.feature): (?<scenario>.+)$/gmu;
const BUILD = /^\/\/go:build (?<constraint>.+)$/mu;
const BEHAVIOUR_FOLDER = /(?:^|\/)behaviour\/(?<level>unit|integration|e2e)\//u;
const GO_COMMENTS_AND_STRINGS = /\/\/[^\n]*|\/\*[\s\S]*?\*\/|`[^`]*`|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'/gu;
const TEST_FUNCTION = /^func (?<name>Test\w*)\(\w+ \*testing\.T\)/gmu;

// A project sits at <apps or libs>/<name>, so the package folders of a file start after these two path segments.
const PROJECT_DEPTH = 2;

const MESSAGES = {
  "no-feature": "specs/ holds no feature file",
  "no-scenario": "the exemption comment is not directly on a scenario",
  "no-test": 'alternative-proof must name tests as "<project>:<target> <TestName>", separated by ", "',
  "unbound-scenario": "the behaviour suite does not bind this scenario at that level",
  "unknown-test": "the project holds no such test that the target runs at that level",
};

/**
 * @typedef {{file: string, line: number, rule: keyof typeof MESSAGES, reference?: string}} Finding
 * @typedef {{line: number, references: string[], scenario: string | undefined, exempt: Set<string>}} Exemption
 * @typedef {{file: string, levels: string[], names: Set<string>, bindings: Set<string>}} TestFile
 * @typedef {{commands: Map<string, string>, tests: TestFile[]}} Project
 * @typedef {{isDirectory: () => boolean, name: string}} Entry
 * @typedef {{
 *   exists: (folder: string) => boolean,
 *   list: (folder: string) => readonly Entry[],
 *   read: (file: string) => string,
 * }} Tree The files of one repository, by repository path.
 * @typedef {{
 *   existsSync: (name: string) => boolean,
 *   readFileSync: (file: string, encoding: "utf8") => string,
 *   readdirSync: (folder: string, options: {withFileTypes: true}) => readonly Entry[],
 * }} Files The calls of node:fs the check reads with.
 * @typedef {{write: (text: string) => unknown}} Output
 * @typedef {Files & {
 *   process: {argv: readonly string[], exitCode?: number | string | null | undefined, stdout: Output, stderr: Output},
 *   repository: string,
 * }} Host
 */

/**
 * @param {Files} files
 * @param {string} root
 * @returns {Tree} The repository at root.
 */
export function treeOf(files, root) {
  return {
    exists: (folder) => files.existsSync(path.join(root, folder)),
    list: (folder) => files.readdirSync(path.join(root, folder), { withFileTypes: true }),
    read: (file) => files.readFileSync(path.join(root, file), "utf8"),
  };
}

/**
 * Lists the files under a folder of the repository whose name passes, as repository paths in name order.
 * @param {Tree} tree
 * @param {string} folder
 * @param {(name: string) => boolean} wanted
 * @param {(name: string) => boolean} entered
 * @returns {string[]}
 */
function filesUnder(tree, folder, wanted, entered) {
  if (!tree.exists(folder)) {
    return [];
  }
  return tree
    .list(folder)
    .toSorted((left, right) => left.name.localeCompare(right.name, "en"))
    .flatMap((entry) => {
      const child = `${folder}/${entry.name}`;
      if (entry.isDirectory()) {
        return entered(entry.name) ? filesUnder(tree, child, wanted, entered) : [];
      }
      return wanted(entry.name) ? [child] : [];
    });
}

/**
 * Says whether go test reads a folder or a file of this name.
 * @param {string} name
 * @returns {boolean}
 */
function goReads(name) {
  return !name.startsWith(".") && !name.startsWith("_") && name !== "testdata" && name !== "node_modules";
}

/**
 * Returns the test levels of a Go test file. Its build tag names them, and a file in a behaviour level folder runs only
 * at the level of that folder. A constraint other than the level tags gives no level, so its tests prove nothing.
 * @param {string} file
 * @param {string} source
 * @returns {string[]}
 */
function levelsOf(file, source) {
  const constraint = BUILD.exec(source)?.groups?.constraint;
  const tags = constraint === undefined ? ["unit"] : constraint.split("||").map((term) => term.trim());
  const known = constraint === undefined ? tags : tags.filter((tag) => tag === "integration" || tag === "e2e");
  const folder = BEHAVIOUR_FOLDER.exec(file)?.groups?.level;
  return folder === undefined ? known : known.filter((level) => level === folder);
}

/**
 * @param {Tree} tree
 * @param {string} file
 * @returns {TestFile}
 */
function readTestFile(tree, file) {
  const source = tree.read(file);
  const code = source.replaceAll(GO_COMMENTS_AND_STRINGS, "");
  return {
    bindings: new Set([...source.matchAll(BINDING)].map((match) => `${match[1]}: ${match[2]?.trim()}`)),
    file,
    levels: levelsOf(file, source),
    names: new Set([...code.matchAll(TEST_FUNCTION)].map((match) => String(match[1]))),
  };
}

/**
 * @param {unknown} value
 * @returns {[string, unknown][]}
 */
function entriesOf(value) {
  return typeof value === "object" && value !== null ? Object.entries(value) : [];
}

/**
 * @param {unknown} value
 * @param {string} name
 * @returns {unknown}
 */
function fieldOf(value, name) {
  return entriesOf(value).find(([key]) => key === name)?.[1];
}

/**
 * @param {[string, unknown]} target - the entry of one target in project.json
 * @returns {[string, string]}
 */
function commandOf([name, declared]) {
  return [name, String(fieldOf(fieldOf(declared, "options"), "command"))];
}

/**
 * Returns the Nx projects under apps/ and libs/ by name, each with the command of every target and its Go test files.
 * @param {Tree} tree
 * @returns {Map<string, Project>}
 */
function readProjects(tree) {
  /** @type {Map<string, Project>} */
  const projects = new Map();
  const files = ["apps", "libs"].flatMap((top) => filesUnder(tree, top, (name) => name === "project.json", goReads));
  for (const file of files) {
    /** @type {unknown} */
    const declared = JSON.parse(tree.read(file));
    const folder = path.posix.dirname(file);
    const commands = entriesOf(fieldOf(declared, "targets")).map((target) => commandOf(target));
    const tests = filesUnder(tree, folder, (name) => name.endsWith("_test.go") && goReads(name), goReads);
    projects.set(String(fieldOf(declared, "name")), {
      commands: new Map(commands),
      tests: tests.map((test) => readTestFile(tree, test)),
    });
  }
  return projects;
}

/**
 * Says whether a target runs the package of a test file. A command that runs go test on named packages runs only those.
 * Any other command, such as the coverage gate, runs every package of the module.
 * @param {string} command
 * @param {string} packageFolder - the folder of the test file, relative to the project, such as "./behaviour/e2e"
 * @returns {boolean}
 */
function targetRuns(command, packageFolder) {
  const patterns = command
    .split(/&&|\|\||;/u)
    .filter((part) => part.includes("go test "))
    .flatMap((part) => part.split(/\s+/u).filter((word) => word.startsWith("./")));
  return (
    patterns.length === 0 ||
    patterns.some((pattern) => {
      const base = pattern.replace(/\/(?:\.\.\.)?$/u, "");
      return pattern.endsWith("/...") ? `${packageFolder}/`.startsWith(`${base}/`) : packageFolder === base;
    })
  );
}

/**
 * Returns the test files that hold the named test and that the target runs at its level.
 * @param {Map<string, Project>} projects
 * @param {{project: string, target: string, name: string}} reference
 * @returns {TestFile[]}
 */
function testsNamed(projects, reference) {
  const project = projects.get(reference.project);
  const command = project?.commands.get(reference.target);
  if (project === undefined || command === undefined) {
    return [];
  }
  const level = reference.target.slice("test:".length);
  return project.tests.filter((test) => {
    const packageFolder = [".", ...test.file.split("/").slice(PROJECT_DEPTH, -1)].join("/");
    return test.names.has(reference.name) && test.levels.includes(level) && targetRuns(command, packageFolder);
  });
}

/**
 * Returns the rule that one reference of an exemption breaks, if any.
 * @param {Map<string, Project>} projects
 * @param {string} reference
 * @param {Exemption} exemption
 * @param {string} feature
 * @returns {"no-test" | "unknown-test" | "unbound-scenario" | undefined}
 */
function brokenRule(projects, reference, exemption, feature) {
  const groups = REFERENCE.exec(reference)?.groups;
  if (groups === undefined) {
    return "no-test";
  }
  const { project = "", target = "", name = "" } = groups;
  const tests = testsNamed(projects, { name, project, target });
  if (tests.length === 0) {
    return "unknown-test";
  }
  // A suite skips the scenarios that are exempt at its level, even when a "*" binding names the whole feature file.
  const skipped = exemption.exempt.has(target.slice("test:".length));
  const bound = tests.some(
    (test) =>
      test.bindings.size === 0 ||
      (!skipped && (test.bindings.has(`${feature}: *`) || test.bindings.has(`${feature}: ${exemption.scenario}`))),
  );
  return bound ? undefined : "unbound-scenario";
}

/**
 * Returns the scenario that the lines after an exemption comment lead to, with the levels its tags exempt it from. Only
 * tags, comments, and blank lines may stand between the comment and the scenario.
 * @param {string[]} lines
 * @param {number} from
 * @returns {{scenario: string | undefined, exempt: Set<string>}}
 */
function scenarioAt(lines, from) {
  let first = from;
  while (first > 0 && /^\s*(?:[@#].*)?$/u.test(String(lines[first - 1]))) {
    first -= 1;
  }
  /** @type {Set<string>} */
  const exempt = new Set();
  for (const line of lines.slice(first)) {
    const trimmed = line.trim();
    if (trimmed.startsWith("@")) {
      for (const match of trimmed.matchAll(/@(?<level>\w+)-exempt/gu)) {
        exempt.add(String(match[1]));
      }
    } else if (trimmed !== "" && !trimmed.startsWith("#")) {
      return { exempt, scenario: SCENARIO.exec(line)?.groups?.name?.trim() };
    }
  }
  return { exempt, scenario: undefined };
}

/**
 * Returns the exemption comments of a feature file. Lines inside a doc string are step data, so they are not read.
 * @param {string} text
 * @returns {Exemption[]}
 */
function readExemptions(text) {
  const lines = text.split(/\r?\n/u);
  /** @type {Exemption[]} */
  const exemptions = [];
  let inDocString = false;
  for (const [index, line] of lines.entries()) {
    if (DOC_STRING.test(line)) {
      inDocString = !inDocString;
    } else if (!inDocString && EXEMPTION.test(line)) {
      const references = PROOF.exec(line)?.groups?.references ?? "";
      exemptions.push({
        line: index + 1,
        references: references.split(", ").map((reference) => reference.trim()),
        ...scenarioAt(lines, index),
      });
    }
  }
  return exemptions;
}

/**
 * Returns the findings of one exemption comment, each rule once.
 * @param {Map<string, Project>} projects
 * @param {string} file
 * @param {Exemption} exemption
 * @returns {Finding[]}
 */
function exemptionFindings(projects, file, exemption) {
  const { line } = exemption;
  if (exemption.scenario === undefined) {
    return [{ file, line, rule: "no-scenario" }];
  }
  /** @type {Map<string, Finding>} */
  const findings = new Map();
  for (const reference of exemption.references) {
    const rule = brokenRule(projects, reference, exemption, file);
    if (rule === "no-test") {
      // The text is not a reference, so it may be any part of the file, and it is not repeated.
      findings.set(rule, { file, line, rule });
    } else if (rule !== undefined) {
      findings.set(`${rule} ${reference}`, { file, line, reference, rule });
    }
  }
  return [...findings.values()];
}

/**
 * Checks every feature file under specs/ of a repository.
 * @param {Tree} tree
 * @returns {{features: number, findings: Finding[], proofs: number}}
 */
export function checkAlternativeProofs(tree) {
  const features = filesUnder(
    tree,
    "specs",
    (name) => name.endsWith(".feature"),
    () => true,
  );
  if (features.length === 0) {
    return { features: 0, findings: [{ file: "specs", line: 1, rule: "no-feature" }], proofs: 0 };
  }
  const projects = readProjects(tree);
  /** @type {Finding[]} */
  const findings = [];
  let proofs = 0;
  for (const file of features) {
    const exemptions = readExemptions(tree.read(file));
    proofs += exemptions.length;
    findings.push(...exemptions.flatMap((exemption) => exemptionFindings(projects, file, exemption)));
  }
  return { features: features.length, findings, proofs };
}

/**
 * Runs the check and writes its report. Returns the exit status.
 * @param {Tree} tree
 * @param {Output} out
 * @param {Output} err
 * @returns {number}
 */
function runCheck(tree, out, err) {
  const { features, findings, proofs } = checkAlternativeProofs(tree);
  if (findings.length === 0) {
    out.write(`[alternative-proofs] ${proofs} exemption proofs in ${features} feature files name an existing test\n`);
    return 0;
  }
  for (const { file, line, reference, rule } of findings) {
    const named = reference === undefined ? "" : ` (${reference})`;
    err.write(`[alternative-proofs] ${file}:${line}: ${rule}: ${MESSAGES[rule]}${named}\n`);
  }
  const files = new Set(findings.map((finding) => finding.file)).size;
  err.write(`[alternative-proofs] ${findings.length} finding(s) in ${files} file(s)\n`);
  return 1;
}

/**
 * Checks the repository the program is given, or its own, and reports.
 * @param {Host} host
 * @returns {number} The exit status.
 */
export function main(host) {
  const { argv, stderr, stdout } = host.process;
  return runCheck(treeOf(host, argv[2] ?? host.repository), stdout, stderr);
}
