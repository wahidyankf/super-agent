#!/usr/bin/env node
// Checks that every exemption comment under specs/ names tests that exist and, for behaviour suites, that bind the
// scenario. The alternative-proofs gate runs this at the pull-request surface, whatever projects a change affects. The
// logic and the rules are in scripts/lib/alternative-proofs.mjs.
import { existsSync, readFileSync, readdirSync } from "node:fs";
import path from "node:path";
import process from "node:process";

import { main } from "./lib/alternative-proofs.mjs";
import { runEntry } from "./lib/entry.mjs";

const repository = path.resolve(import.meta.dirname, "..");
runEntry(import.meta, main, { existsSync, process, readFileSync, readdirSync, repository });
