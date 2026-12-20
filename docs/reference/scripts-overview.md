---
title: Scripts overview
description: A short summary of each script under scripts/, with links to the full annotations.
category: reference
tags:
  - reference
  - scripts
---

# Scripts overview

Every script under `scripts/` is a gate command or part of one, a hook or session helper, a hook health check, or part
of the public-safety gate. The
[scripts index](../../scripts/README.md) annotates each file and directory. This page is the short version.

- `check-commit-message.sh` runs the `commit-message` gate. At `commit-msg` it reads the message file Git passes, and at
  the pull-request surface it reads each commit of the range.
- `check-commit-range.sh` runs the `commit-history` gate. It lints each commit of a base-to-head range on its own.
- `check-tracked-paths.sh` runs the `tracked-paths` gate. It refuses a secret, local, or generated path anywhere in the
  Git index. `check-tracked-paths.test.sh` is its self-test, run by the `tracked-paths-tests` gate.
- `generate-local-adapters.sh` generates this machine's agent adapters from the Git hooks, the install step, and harness
  session starts. `generate-local-adapters.test.sh` is run by the `local-adapters-tests` gate.
- `agent-secret-guard.mjs` classifies a tool call for the Pi extension. `pi-agent-policy.test.sh` is run by the
  `pi-agent-policy-tests` gate.
- `check-hooks-installed.sh` is the bootstrap check for the Git hooks. It exits `0` when `core.hooksPath` names
  `.husky/_` and the three hook files are present and executable. It is not a pull-request gate.
- `check-hooks-installed_test.sh` is the self-test of that check. It builds its own fixture repositories, and the
  `check-hooks-installed-tests` gate runs it on the pull-request surface.
- `check-remote-dispatch-refusal.sh` runs the `remote-dispatch-refusal` gate. It checks that the remote-dispatch
  module states where targets come from and each refusal case, and that no retired binding is named.
  `check-remote-dispatch-refusal.test.sh` is run by the `remote-dispatch-tests` gate.
- `format-staged` runs the `format-staged` gate. It formats the staged files by extension using Oxfmt and shfmt.
- `format-safe` validates the data-only Oxfmt configuration and serves both staged and whole-repository formatting.
- `lint-shell` runs the `shellcheck` gate over the shell scripts it is given.
- `go-coverage-gate.sh` is the coverage gate of one Go module. The app and each library run it from their own module
  root, and each module is held to its own 99 percent floor. It reads that module's `scripts/coverage-exclusions.tsv`.
  Its `go test` run has a timeout of `GO_TEST_TIMEOUT`, `20m` by default.
- `go-coverage-gate_test.sh` is the self-test of the coverage gate. It runs the gate's `--check-only` mode against
  small fixture modules, plus one full run whose test outlives a one-second timeout. The app's `test:unit` runs it.
- `go-placeholder-check.sh` is the placeholder ban of one Go module (C18). It fails when a test skips, focuses, marks a
  step pending, asserts a trivial truth, or has an empty body. Each module's `lint` target runs it after `go vet`,
  `gofmt`, and `golangci-lint`.
- `lint-workflows` runs the `actionlint` gate over every GitHub Actions workflow when one changes.
- `public-safety/` holds the public-safety gate: the tree, commit-message, and range screens, plus their tests.

Read the [public-safety README](../../scripts/public-safety/README.md) before you change anything in
`scripts/public-safety/`. It explains the surfaces, the exit codes, and what the scan never prints.
