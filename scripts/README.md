---
title: Repository scripts
description: The wrapper scripts, the public-safety gate, and the coverage gate that gates and Nx targets invoke.
when_to_use: Read this before you add a script here, or when you trace which gate invokes one of these scripts.
---

# Repository scripts

Every script in this folder is a command that a gate in [`repo-config.yml`](../repo-config.yml) or an Nx target invokes,
or a part of such a command. The exception is the hook health check, which a contributor runs at bootstrap. Each script
exists because its tool cannot take the file list that a gate passes, or because the check has its own logic. A script
that only renames a working command does not belong here.

## Entries

- [`check-commit-message.sh`](./check-commit-message.sh) runs the `commit-message` gate. It passes the commit message
  the typed input supplies to `commitlint`, from the hook's message file or from a pull-request range.
- [`check-commit-range.sh`](./check-commit-range.sh) runs the `commit-history` gate. It lints each commit of a
  `base..head` range on its own with `commitlint`.
- [`check-tracked-paths.sh`](./check-tracked-paths.sh) runs the `tracked-paths` gate at pre-commit and pull-request. It
  refuses a path forbidden by `environment.staged` anywhere in the Git index. Copied from the shared catalog (commit
  `3fc68b4`).
- [`check-tracked-paths.test.sh`](./check-tracked-paths.test.sh) is the self-test of that guard against this
  repository's own policy, in fixture repositories. The `tracked-paths-tests` gate runs it at pull-request.
- [`check-hooks-installed.sh`](./check-hooks-installed.sh) is the hook health check. It exits non-zero when
  `core.hooksPath` is not the Husky runtime directory or a hook file is missing or not executable. It is a bootstrap
  check, so no gate runs it. CI installs no hooks.
- [`check-hooks-installed_test.sh`](./check-hooks-installed_test.sh) is the self-test of the hook health check. The
  `check-hooks-installed-tests` gate runs it at pull-request. It builds its own fixture repositories.
- [`protected-paths.json`](./protected-paths.json) is the policy of protected paths: the globs that name secret and
  credential files, and the templates allowed beside them. Only the ignore test reads it.
- [`protected-paths-ignore.test.sh`](./protected-paths-ignore.test.sh) proves that Git ignores every path the policy
  protects, in any letter case, under the real `.gitignore`, and that a ripgrep search lists none of them. The
  `protected-paths-ignore-tests` gate runs it at pull-request. It needs only Git, Node.js, and ripgrep.
- [`format-staged`](./format-staged) runs the `format-staged` gate. It formats the staged files it is given using
  Oxfmt and shfmt. It never reads Git itself.
- [`format-safe`](./format-safe) validates the data-only formatter settings and invokes Oxfmt for staged and
  whole-tree checks without resolving nested configuration.
- [`format-path-check.sh`](./format-path-check.sh) validates selected formatter paths within the checkout.
- [`format-staged.test.sh`](./format-staged.test.sh) exercises formatter configuration, path and ignore-file safety.
  The `format-staged-tests` gate runs it at pull-request.
- [`check-js-toolchain.mjs`](./check-js-toolchain.mjs) validates the declared JavaScript toolchain and lint rules.
- [`check-js-toolchain.test.mjs`](./check-js-toolchain.test.mjs) exercises the checker's regression cases.
  The `js-toolchain-tests` gate runs it at pull-request.
- [`check-env-template.mjs`](./check-env-template.mjs) runs the `env-template` gate. It checks that `.env.example`
  declares exactly the names of the environment contract in `repo-config.yml`, each with an empty value.
- [`check-env-template.test.mjs`](./check-env-template.test.mjs) exercises that check on fixtures: a missing, valued,
  or undeclared name must fail. The `env-template-tests` gate runs it at pull-request.
- [`check-alternative-proofs.mjs`](./check-alternative-proofs.mjs) runs the `alternative-proofs` gate over every
  exemption under `specs/`.
- [`check-alternative-proofs.test.mjs`](./check-alternative-proofs.test.mjs) runs in `alternative-proofs-tests`.
- [`lib/`](./lib/) holds the logic of the script checks.
- [`check-tool-versions.mjs`](./check-tool-versions.mjs) checks that each lint tool on `PATH` reports the version that
  `.mise.toml` pins. A gate names the tools it calls and runs the check first, so a wrong binary fails before the lint.
- [`check-tool-versions.test.mjs`](./check-tool-versions.test.mjs) exercises that check with fake commands: a wrong
  version, a missing tool, a missing pin, and an unknown name.
- [`retire_ci_node_npm.py`](./retire_ci_node_npm.py) removes bundled npm and npx from the selected mise-managed CI Node
  installation. The setup-node action runs it.
- [`test_ci_node_npm.py`](./test_ci_node_npm.py) tests npm retirement using isolated fixture installations. The
  `python-tests` gate runs it at pull-request, through the locked uv environment.
- [`go-coverage-gate.sh`](./go-coverage-gate.sh) is the coverage gate of one Go module. The `test:unit`
  targets of the app and of each library run it from their own module root. It measures the untagged
  tests of that module against a 99 percent floor, and it reads that module's `scripts/coverage-exclusions.tsv`. Its
  `go test` run has a timeout of `GO_TEST_TIMEOUT`, `20m` by default.
- [`go-coverage-gate_test.sh`](./go-coverage-gate_test.sh) is the self-test of the coverage gate. It runs the gate's
  `--check-only` mode against small fixture modules, and one full run whose test outlives a one-second timeout. The
  app's `test:unit` target runs it first.
- [`go-placeholder-check.sh`](./go-placeholder-check.sh) is the placeholder ban of one Go module (C18). It fails when a
  test file skips, focuses, or marks a step pending, when an assertion is a placeholder such as `assert.True(t, true)`,
  or when a test function has an empty body. It reads tagged test files too. The `lint` target of each Go module runs
  it from the module root, after `golangci-lint`.
- [`lint-shell`](./lint-shell) runs the `shellcheck` gate. It lints every tracked shell file with `shellcheck
  --enable=all` and `shfmt -d`, and it ignores any path it is given. A shell file is a `*.sh` or `*.bash` file, or an
  extensionless file whose shebang names a shell. It checks the pinned tool versions first.
- [`lint-workflows`](./lint-workflows) runs the `actionlint` gate. It lints every GitHub Actions workflow whenever a
  workflow or a local composite action changes, because a change to one workflow can break a caller of another.
- [`public-safety/`](./public-safety/) holds the public-safety gate. It has the tree, commit-message, and range
  screens, the shape set they read, and the tests that prove them. Its own README explains each file.

- [`pip_audit.py`](./pip_audit.py) runs the `pip-audit` gate. It exports the locked Python tools with their hashes from
  `uv.lock`, then audits that export, so the audit sees exactly the versions that uv installs.
- [`security-scanners/`](./security-scanners/) holds the local Semgrep rules, their rule tests, and the scan's ignore
  list. The `semgrep` and `semgrep-rule-tests` gates read it.
- [`lint-shell.test.sh`](./lint-shell.test.sh) is the self-test of [`lint-shell`](./lint-shell): a clean tree passes,
  and each seeded defect fails with a non-zero status. The `lint-shell-tests` gate runs it at pull-request.
