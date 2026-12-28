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
- [`retire-ci-node-npm.py`](./retire-ci-node-npm.py) removes bundled npm and npx from the selected mise-managed CI Node
  installation. The setup-node action runs it.
- [`test-ci-node-npm.py`](./test-ci-node-npm.py) tests npm retirement using isolated fixture installations.
- [`go-coverage-gate.sh`](./go-coverage-gate.sh) is the coverage gate of one Go module. The `test:unit` and
  `test:coverage` targets of the app and of each library run it from their own module root. It measures the untagged
  tests of that module against a 99 percent floor, and it reads that module's `scripts/coverage-exclusions.tsv`. Its
  `go test` run has a timeout of `GO_TEST_TIMEOUT`, `20m` by default.
- [`go-coverage-gate_test.sh`](./go-coverage-gate_test.sh) is the self-test of the coverage gate. It runs the gate's
  `--check-only` mode against small fixture modules, and one full run whose test outlives a one-second timeout. The
  app's `test:unit` target runs it first.
- [`go-placeholder-check.sh`](./go-placeholder-check.sh) is the placeholder ban of one Go module (C18). It fails when a
  test file skips, focuses, or marks a step pending, when an assertion is a placeholder such as `assert.True(t, true)`,
  or when a test function has an empty body. It reads tagged test files too. The `lint` target of each Go module runs
  it from the module root, after `golangci-lint`.
- [`lint-shell`](./lint-shell) runs the `shellcheck` gate. It runs `shellcheck` at warning severity over the shell
  scripts among the paths it is given: `*.sh` and `*.bash` files, plus extensionless files whose shebang names a
  shell.
- [`lint-workflows`](./lint-workflows) runs the `actionlint` gate. It lints every GitHub Actions workflow whenever a
  workflow or a local composite action changes, because a change to one workflow can break a caller of another.
- [`public-safety/`](./public-safety/) holds the public-safety gate. It has the tree, commit-message, and range
  screens, the shape set they read, and the tests that prove them. Its own README explains each file.
