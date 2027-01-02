#!/usr/bin/env node
// Checks the environment template against the environment contract in repo-config.yml. The env-template gate runs this
// at the pull-request surface. The rules are in scripts/lib/env-template.mjs.
import { readFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";

import { runEntry } from "./lib/entry.mjs";
import { main } from "./lib/env-template.mjs";

const repository = path.resolve(import.meta.dirname, "..");
runEntry(import.meta, main, { process, readFileSync, repository });
