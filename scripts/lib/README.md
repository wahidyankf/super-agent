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
