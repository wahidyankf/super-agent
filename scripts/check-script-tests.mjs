#!/usr/bin/env node
// Checks that the unit tests of the scripts stay hermetic and that every production script under scripts/ is measured
// from unit tests under a 99 percent floor. The script-test-layers gate runs this at the pull-request surface. The rules
// are in scripts/lib/script-tests.mjs.
import { readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import process from "node:process";

import { runEntry } from "./lib/entry.mjs";
import { main } from "./lib/script-tests.mjs";

const repository = path.resolve(import.meta.dirname, "..");
runEntry(import.meta, main, { process, readFileSync, readdirSync, repository });
