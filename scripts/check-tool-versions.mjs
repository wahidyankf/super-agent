#!/usr/bin/env node
// Checks that the lint tools on PATH report the versions that .mise.toml pins. A gate names the tools it calls, and
// runs this check first, so a wrong binary fails before it lints anything. With no names, every checked tool is
// checked. A missing pin, a missing tool, a failing version command, an unknown name, or a mismatch fails the check,
// and every problem found is reported.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";

/**
 * The checked tools: the mise pin that names each one, the command and argument that report its version, and the
 * pattern that reads the version from that report.
 * @type {readonly { args: readonly string[], command: string, pin: string, report: RegExp }[]}
 */
const TOOLS = [
  { args: ["--version"], command: "actionlint", pin: "actionlint", report: /^(?<version>\S+)$/mu },
  { args: ["--version"], command: "jq", pin: "jq", report: /^jq-(?<version>\S+)$/mu },
  { args: ["--version"], command: "python3", pin: "python", report: /^Python (?<version>\S+)$/mu },
  { args: ["--version"], command: "rg", pin: "ripgrep", report: /^ripgrep (?<version>\S+) /mu },
  { args: ["--version"], command: "shellcheck", pin: "shellcheck", report: /^version: (?<version>\S+)$/mu },
  { args: ["--version"], command: "shfmt", pin: "shfmt", report: /^v(?<version>\S+)$/mu },
  { args: ["--version"], command: "uv", pin: "uv", report: /^uv (?<version>\S+)/mu },
];

const FIRST_ARGUMENT = 2;
const TABLE = /^\[(?<table>[^\]]+)\]\s*(?:#.*)?$/u;
const PIN = /^(?<name>[A-Za-z0-9_-]+)\s*=\s*"(?<version>[^"]*)"\s*(?:#.*)?$/u;

/**
 * A problem with the pins, reported as its message alone: the error's name is empty.
 * @param {string} message - The problem.
 * @returns {Error} The error to throw.
 */
function pinProblem(message) {
  const error = new Error(message);
  error.name = "";
  return error;
}

/**
 * Reads the exact pins of the [tools] table. Other tables and the top-level keys are not tools.
 * @param {string} text - The contents of .mise.toml.
 * @returns {Map<string, string>} The pin of each tool.
 */
function readPins(text) {
  /** @type {Map<string, string>} */
  const pins = new Map();
  let inTools = false;
  for (const [index, raw] of text.split("\n").entries()) {
    const line = raw.trim();
    if (line === "" || line.startsWith("#")) {
      continue;
    }
    const table = TABLE.exec(line);
    if (table !== null) {
      inTools = String(table.groups?.table) === "tools";
      continue;
    }
    if (!inTools) {
      continue;
    }
    const pin = PIN.exec(line);
    if (pin === null) {
      throw pinProblem(`.mise.toml:${index + 1} is not an exact tool pin`);
    }
    const name = String(pin.groups?.name);
    if (pins.has(name)) {
      throw pinProblem(`.mise.toml pins ${name} twice`);
    }
    pins.set(name, String(pin.groups?.version));
  }
  return pins;
}

/**
 * @param {readonly string[]} problems - The problems to report.
 * @returns {number} The exit status.
 */
function fail(problems) {
  for (const problem of problems) {
    process.stderr.write(`tool-versions: ${problem}\n`);
  }
  return 1;
}

/**
 * Checks one tool against its pin.
 * @param {{ args: readonly string[], command: string, pin: string, report: RegExp }} tool - The tool.
 * @param {Map<string, string>} pins - The pins read from .mise.toml.
 * @returns {string | null} The problem, or null when the tool matches its pin.
 */
function checkTool(tool, pins) {
  const version = pins.get(tool.pin);
  if (version === undefined) {
    return `.mise.toml does not pin ${tool.pin}`;
  }
  const result = spawnSync(tool.command, tool.args, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "ignore"],
  });
  if (result.error !== undefined) {
    return `${tool.command} is not available on PATH`;
  }
  if (result.status !== 0) {
    return `${tool.command} --version exited ${result.status}`;
  }
  const report = result.stdout.trim();
  const reported = tool.report.exec(report);
  if (reported === null) {
    return `${tool.command} --version printed an unrecognised version: ${report}`;
  }
  const found = String(reported.groups?.version);
  if (found !== version) {
    return `${tool.command} reports ${found}, but .mise.toml pins ${tool.pin} ${version}`;
  }
  return null;
}

/**
 * @param {readonly string[]} names - The tools to check, or none for every checked tool.
 * @returns {number} The exit status.
 */
function main(names) {
  let text;
  try {
    text = readFileSync(".mise.toml", "utf8");
  } catch {
    return fail(["cannot read .mise.toml"]);
  }
  let pins;
  try {
    pins = readPins(text);
  } catch (error) {
    return fail([String(error)]);
  }
  const known = new Set(TOOLS.map((tool) => tool.command));
  const unknown = names.filter((name) => !known.has(name));
  if (unknown.length > 0) {
    return fail(unknown.map((name) => `no checked tool is named ${name}`));
  }
  const selected = TOOLS.filter((tool) => names.length === 0 || names.includes(tool.command));
  /** @type {string[]} */
  const problems = [];
  /** @type {string[]} */
  const matched = [];
  for (const tool of selected) {
    const problem = checkTool(tool, pins);
    if (problem === null) {
      matched.push(`${tool.command} ${pins.get(tool.pin)}`);
    } else {
      problems.push(problem);
    }
  }
  if (problems.length > 0) {
    return fail(problems);
  }
  process.stdout.write(`tool versions match .mise.toml: ${matched.join(", ")}\n`);
  return 0;
}

process.exitCode = main(process.argv.slice(FIRST_ARGUMENT));
