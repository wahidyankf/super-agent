---
title: Script logic
description: The modules that hold the logic of the scripts in the parent folder.
when_to_use: Read this when you change what a script check accepts or refuses.
---

# Script logic

A script in [the parent folder](../README.md) stays a thin entry. Its logic sits here, so a test calls it directly.

## Entries

- [`alternative-proofs.mjs`](./alternative-proofs.mjs) holds the rules of the alternative-proof check: how it reads a
  feature file, finds a Go test in an Nx project, and decides the level and the bindings of that test. Its tests are in
  [`check-alternative-proofs.test.mjs`](../check-alternative-proofs.test.mjs).
- [`entry.mjs`](./entry.mjs) runs a thin entry's program, and does nothing when the entry is imported. Its test is
  [`entry.test.mjs`](../entry.test.mjs).
- [`env-template.mjs`](./env-template.mjs) holds the rules of the environment template check.
- [`js-toolchain.mjs`](./js-toolchain.mjs) holds the rules of the JavaScript toolchain check.
- [`script-tests.mjs`](./script-tests.mjs) holds the rules of the script test layers.
- [`tool-versions.mjs`](./tool-versions.mjs) holds the rules of the tool-version check.
