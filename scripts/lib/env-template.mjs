// The rules of the environment template check, which scripts/check-env-template.mjs runs. The template must declare
// exactly the names of the contract in repo-config.yml, each with an empty value and nothing else.
// scripts/check-env-template.test.mjs proves that the check refuses each kind of defect.
import path from "node:path";
import { load } from "js-yaml";

const NAME = /^[A-Z][A-Z0-9_]*$/u;
const ASSIGNMENT = /^(?<name>[A-Za-z_][A-Za-z0-9_]*)=(?<value>.*)$/u;

/**
 * @param {unknown} value
 * @returns {value is Readonly<Record<string, unknown>>}
 */
function isRecord(value) {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/**
 * @param {unknown} value
 * @param {string} name
 * @returns {unknown}
 */
function fieldOf(value, name) {
  return isRecord(value) ? value[name] : undefined;
}

/**
 * @param {string} text
 * @returns {unknown}
 */
function parseYaml(text) {
  /** @type {unknown} */
  const value = load(text);
  return value;
}

/**
 * Returns the keys that repo-config.yml declares for one template path, or the finding that says none is declared.
 * @param {(name: string) => string} read - Reads a file of the repository by its path.
 * @param {string} templatePath
 * @returns {{keys: unknown[], findings: string[]}}
 */
export function readContract(read, templatePath) {
  const config = parseYaml(read("repo-config.yml"));
  const contracts = fieldOf(fieldOf(config, "environment"), "contracts");
  /** @type {unknown[]} */
  const list = Array.isArray(contracts) ? contracts : [];
  const contract = list.find((entry) => fieldOf(entry, "path") === templatePath);
  if (contract === undefined) {
    return { findings: [`repo-config.yml declares no environment contract for ${templatePath}`], keys: [] };
  }
  const keys = fieldOf(contract, "keys");
  /** @type {unknown[]} */
  const keyList = Array.isArray(keys) ? keys : [];
  return { findings: [], keys: keyList };
}

/**
 * Returns the findings for one line of the template: a value, a repeated name, a name the contract does not declare, or a
 * line that is neither a comment nor a NAME= assignment.
 * @param {string} line
 * @param {number} number
 * @param {string} templatePath
 * @param {Set<string>} declared
 * @param {Set<string>} listed
 * @returns {string[]}
 */
function lineFindings(line, number, templatePath, declared, listed) {
  if (line.trim() === "" || line.trimStart().startsWith("#")) {
    return [];
  }
  const match = ASSIGNMENT.exec(line);
  const name = match?.groups?.name;
  const value = match?.groups?.value;
  if (name === undefined || value === undefined) {
    return [`${templatePath}:${number} is neither a comment nor a NAME= line`];
  }
  const findings = [];
  if (listed.has(name)) {
    findings.push(`${templatePath} lists ${name} more than once`);
  }
  listed.add(name);
  if (value.trim() !== "") {
    findings.push(`${templatePath} gives ${name} a value; every value in the template stays empty`);
  }
  if (!declared.has(name)) {
    findings.push(`${templatePath} lists ${name}, which the contract does not declare`);
  }
  return findings;
}

/**
 * Returns one finding per defect of the template: a declared name the template lacks, a name that carries a value, a
 * name the contract does not declare, a repeated name, and a line that is neither a comment nor an assignment. An empty
 * list means the template matches its contract.
 * @param {(name: string) => string} read - Reads a file of the repository by its path.
 * @param {string} [templatePath]
 * @returns {string[]}
 */
export function checkEnvTemplate(read, templatePath = ".env.example") {
  const contract = readContract(read, templatePath);
  if (contract.findings.length > 0) {
    return contract.findings;
  }
  /** @type {string[]} */
  const findings = [];
  /** @type {Set<string>} */
  const declared = new Set();
  for (const key of contract.keys) {
    if (typeof key !== "string" || !NAME.test(key)) {
      findings.push(`the contract names ${JSON.stringify(key)}, which is not an upper snake case name`);
    } else if (declared.has(key)) {
      findings.push(`the contract declares ${key} more than once`);
    } else {
      declared.add(key);
    }
  }
  /** @type {Set<string>} */
  const listed = new Set();
  const lines = read(templatePath).split(/\r?\n/u);
  for (const [index, line] of lines.entries()) {
    findings.push(...lineFindings(line, index + 1, templatePath, declared, listed));
  }
  for (const key of declared) {
    if (!listed.has(key)) {
      findings.push(`${templatePath} does not list ${key}, which the contract declares`);
    }
  }
  return findings;
}

/**
 * @typedef {{
 *   process: {argv: readonly string[], exitCode?: number | string | null | undefined,
 *     stdout: {write: (text: string) => unknown}, stderr: {write: (text: string) => unknown}},
 *   readFileSync: (file: string, encoding: "utf8") => string,
 *   repository: string,
 * }} Host
 */

/**
 * Checks the repository the program is given, or its own, and reports.
 * @param {Host} host
 * @returns {number} The exit status.
 */
export function main(host) {
  const root = host.process.argv[2] ?? host.repository;
  const findings = checkEnvTemplate((name) => host.readFileSync(path.join(root, name), "utf8"));
  if (findings.length === 0) {
    host.process.stdout.write("[env-template] the template matches the environment contract\n");
    return 0;
  }
  for (const finding of findings) {
    host.process.stderr.write(`[env-template] ${finding}\n`);
  }
  return 1;
}
