#!/usr/bin/env node
// Checks that every exemption comment under specs/ names tests that exist and, for behaviour suites, that bind the
// scenario. The alternative-proofs gate runs this at the pull-request surface, whatever projects a change affects. The
// logic and the rules are in scripts/lib/alternative-proofs.mjs.
import path from "node:path";

import { runCheck } from "./lib/alternative-proofs.mjs";

const root = process.argv[2] ?? path.resolve(import.meta.dirname, "..");
process.exitCode = runCheck(root, process.stdout, process.stderr);
