#!/usr/bin/env node
// Checks the declared JavaScript toolchain and the lint rules over the tracked tree of the directory it is given, or of
// this repository. The js-toolchain gate runs this at the pull-request surface. The rules are in
// scripts/lib/js-toolchain.mjs.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";

import { runEntry } from "./lib/entry.mjs";
import { main } from "./lib/js-toolchain.mjs";

const repository = path.resolve(import.meta.dirname, "..");
runEntry(import.meta, main, { execFileSync, process, readFileSync, repository });
