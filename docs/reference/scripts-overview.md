---
title: Scripts overview
description: A short summary of each script under scripts/, with links to the full annotations.
category: reference
tags:
  - reference
  - scripts
---

# Scripts overview

Every script under `scripts/` is a gate command or part of one, a hook helper, a hook health check, or part of the
public-safety gate. The [scripts index](../../scripts/README.md) annotates each file and directory. This page is the
short version.

- `check-commit-message.sh` runs the `commit-message` gate. At `commit-msg` it reads the message file Git passes, and
  at the pull-request surface it reads each commit of the range.
- `check-commit-range.sh` runs the `commit-history` gate. It lints each commit of a base-to-head range on its own.
- `check-tracked-paths.sh` runs the `tracked-paths` gate. It refuses a secret, local, or generated path anywhere in
  the Git index. `check-tracked-paths.test.sh` is its self-test, run by the `tracked-paths-tests` gate.
- `protected-paths-ignore.test.sh` runs the `protected-paths-ignore-tests` gate. It checks that Git ignores every path
  that `scripts/protected-paths.json` protects, in any letter case, and that a ripgrep search lists none of them.
- `check-hooks-installed.sh` is the bootstrap check for the Git hooks. It exits `0` when `core.hooksPath` names
  `.husky/_` and the three hook files are present and executable. It is not a pull-request gate.
- `check-hooks-installed_test.sh` is the self-test of that check. It builds its own fixture repositories, and the
  `check-hooks-installed-tests` gate runs it on the pull-request surface.
- `format-staged` runs the `format-staged` gate. It formats the staged files by extension using Oxfmt and shfmt.
- `format-safe` validates the data-only Oxfmt configuration and serves both staged and whole-repository formatting.
- `check-env-template.mjs` runs the `env-template` gate. It checks that `.env.example` declares exactly the names of the
  environment contract in `repo-config.yml`, each with an empty value. `check-env-template.test.mjs` is its self-test,
  run by the `env-template-tests` gate.
- `check-tool-versions.mjs` runs the `tool-versions` gate. It checks that each pinned tool on `PATH` reports the
  version that `.mise.toml` pins. `check-tool-versions.test.mjs` is its self-test, run by the `tool-versions-tests`
  gate.
- `check-script-tests.mjs` runs the `script-test-layers` gate. It keeps unit tests free of files, processes, and the
  network, and every production script under a coverage floor. `check-script-tests.test.mjs` is its self-test.
- Each `*.mjs` entry above keeps its logic in `lib/`. A `*.test.mjs` file is a unit test, and an
  `*.integration.test.mjs` file runs on real files and processes, under the `script-integration-tests` gate.
- `lint-shell` runs the `shellcheck` gate over every tracked shell file, with `shellcheck --enable=all` and `shfmt -d`.
  It takes no path argument. `lint-shell.test.sh` is its self-test, run by the `lint-shell-tests` gate.
- `go-coverage-gate.sh` is the coverage gate of one Go module. The app and each library run it from their own module
  root, and each module is held to its own 99 percent floor. It reads that module's `scripts/coverage-exclusions.tsv`.
  Its `go test` run has a timeout of `GO_TEST_TIMEOUT`, `20m` by default.
- `go-coverage-gate_test.sh` is the self-test of the coverage gate. It runs the gate's `--check-only` mode against
  small fixture modules, plus one full run whose test outlives a one-second timeout. The app's `test:unit` runs it.
- `go-placeholder-check.sh` is the placeholder ban of one Go module (C18). It fails when a test skips, focuses, marks
  a step pending, asserts a trivial truth, or has an empty body. Each module's `lint` target runs it after `go vet`,
  `gofmt`, and `golangci-lint`.
- `lint-workflows` runs the `actionlint` gate over every GitHub Actions workflow when one changes.
- `pip_audit.py` runs the `pip-audit` gate. It exports the locked Python tools with their hashes from `uv.lock`, then
  audits that export.
- The `test_*.py` files are the pytest tests of the Python scripts. `python-tests` runs the unit tests, and
  `python-integration-tests` runs the `test_*_integration.py` files. `conftest.py` keeps the unit tests hermetic.
- `security-scanners/` holds the local Semgrep rules, their rule tests, and the scan's ignore list. The `semgrep` and
  `semgrep-rule-tests` gates read it.
- `public-safety/` holds the public-safety gate: the tree, commit-message, and range screens, plus their tests.

Read the [public-safety README](../../scripts/public-safety/README.md) before you change anything in
`scripts/public-safety/`. It explains the surfaces, the exit codes, and what the scan never prints.
