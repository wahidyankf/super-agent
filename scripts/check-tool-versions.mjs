#!/usr/bin/env node
// Checks that the lint tools on PATH report the versions that .mise.toml pins. A gate names the tools it calls, and
// runs this check first, so a wrong binary fails before it lints anything. With no names, every checked tool is
// checked. The rules are in scripts/lib/tool-versions.mjs.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import process from "node:process";

import { runEntry } from "./lib/entry.mjs";
import { main } from "./lib/tool-versions.mjs";

runEntry(import.meta, main, { process, readFileSync, spawnSync });
