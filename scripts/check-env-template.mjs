#!/usr/bin/env node
// Checks the environment template against the environment contract in repo-config.yml. The template must declare exactly
// the names of the contract, each with an empty value and nothing else. The gate env-template runs it on the pull-request
// surface. A repository test, scripts/check-env-template.test.mjs, proves that the check refuses each kind of defect.
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { load } from "js-yaml";

const NAME = /^[A-Z][A-Z0-9_]*$/;
const ASSIGNMENT = /^([A-Za-z_][A-Za-z0-9_]*)=(.*)$/;

// readContract returns the contract that repo-config.yml declares for one template path, or a finding that says why none.
export function readContract(root, templatePath) {
  const config = load(readFileSync(path.join(root, "repo-config.yml"), "utf8"));
  const contracts = config?.environment?.contracts ?? [];
  const contract = contracts.find((entry) => entry?.path === templatePath);
  if (!contract) {
    return { findings: [`repo-config.yml declares no environment contract for ${templatePath}`] };
  }
  return { keys: contract.keys ?? [], findings: [] };
}

// checkEnvTemplate returns one finding per defect of the template at root: a declared name the template lacks, a name
// that carries a value, a name the contract does not declare, a duplicate, and a line that is neither a comment nor a
// NAME= assignment. An empty list means the template matches its contract.
export function checkEnvTemplate(root, templatePath = ".env.example") {
  const { keys, findings } = readContract(root, templatePath);
  if (findings.length > 0) {
    return findings;
  }
  const declared = new Set();
  for (const key of keys) {
    if (typeof key !== "string" || !NAME.test(key)) {
      findings.push(`the contract names ${JSON.stringify(key)}, which is not an upper snake case name`);
    } else if (declared.has(key)) {
      findings.push(`the contract declares ${key} more than once`);
    } else {
      declared.add(key);
    }
  }
  const template = readFileSync(path.join(root, templatePath), "utf8").split(/\r?\n/);
  const listed = new Map();
  template.forEach((line, index) => {
    const number = index + 1;
    if (line.trim() === "" || line.trimStart().startsWith("#")) {
      return;
    }
    const match = ASSIGNMENT.exec(line);
    if (!match) {
      findings.push(`${templatePath}:${number} is neither a comment nor a NAME= line`);
      return;
    }
    const [, name, value] = match;
    if (listed.has(name)) {
      findings.push(`${templatePath} lists ${name} more than once`);
    }
    listed.set(name, true);
    if (value.trim() !== "") {
      findings.push(`${templatePath} gives ${name} a value; every value in the template stays empty`);
    }
    if (!declared.has(name)) {
      findings.push(`${templatePath} lists ${name}, which the contract does not declare`);
    }
  });
  for (const key of declared) {
    if (!listed.has(key)) {
      findings.push(`${templatePath} does not list ${key}, which the contract declares`);
    }
  }
  return findings;
}

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const root = process.argv[2] ?? repoRoot;
  const findings = checkEnvTemplate(root);
  for (const finding of findings) {
    console.error(`[env-template] ${finding}`);
  }
  if (findings.length > 0) {
    process.exit(1);
  }
  console.log("[env-template] the template matches the environment contract");
}
