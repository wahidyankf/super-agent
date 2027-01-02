---
title: Gate inventory
description: Every check of super-agent, one row each, with its surface, scope, command, and test location.
category: reference
tags:
  - reference
  - quality
  - gates
  - security
---

# Gate inventory

Every check that guards a change to super-agent, one row each. [`repo-config.yml`](../../repo-config.yml) declares
the gates, and `./rhino gate list` prints them by surface. The workflows are in
[`.github/workflows/`](../../.github/workflows/). A command that ends in `…` is shortened here; its full arguments
are in the registry.

Surfaces: `pc` is pre-commit, `cm` is commit-msg, `pp` is pre-push, and `pr` is pull-request. The pull-request
surface runs in the `repository-policy` job of [`pr-quality-gate.yml`](../../.github/workflows/pr-quality-gate.yml),
which installs every tool that a registry entry calls.

## Declared gates

| Gate                           | Surface | Scope                | Command                                          |
| ------------------------------ | ------- | -------------------- | ------------------------------------------------ |
| `public-safety-tree`           | pr      | whole tree           | `bash scripts/public-safety/check.sh`            |
| `public-safety-range`          | pp, pr  | pushed or PR range   | `bash scripts/public-safety/check.sh`            |
| `public-safety-commit-message` | pr      | each PR message      | `./scripts/public-safety/check-commit-message …` |
| `commit-message`               | cm, pr  | the message          | `bash scripts/check-commit-message.sh`           |
| `commit-history`               | pr      | each commit          | `bash scripts/check-commit-range.sh`             |
| `tool-versions`                | pc, pr  | pinned tools on PATH | `node scripts/check-tool-versions.mjs`           |
| `format-staged`                | pc, pr  | staged or PR files   | `./scripts/format-staged`                        |
| `js-toolchain`                 | pr      | JS toolchain         | `node, scripts/check-js-toolchain.mjs`           |
| `js-toolchain-tests`           | pr      | checker unit tests   | `node, …`                                        |
| `format-staged-tests`          | pr      | formatter fixtures   | `pnpm, exec bash …`                              |
| `js-lint`                      | pr      | JS and TS            | `pnpm, exec oxlint …`                            |
| `js-typecheck`                 | pr      | JS with tsc          | `pnpm, exec tsc -p tsconfig.json`                |
| `js-audit`                     | pr      | Node lock graph      | `pnpm, audit --audit-level=low`                  |
| `format-check`                 | pr      | whole tree           | `pnpm, exec ./scripts/format-safe --check .`     |
| `tracked-paths`                | pc, pr  | Git index            | `bash scripts/check-tracked-paths.sh`            |
| `tracked-paths-tests`          | pr      | guard fixtures       | `bash scripts/check-tracked-paths.test.sh`       |
| `protected-paths-ignore-tests` | pr      | protected paths      | `bash scripts/protected-paths-ignore.test.sh …`  |
| `repo-config`                  | pr      | repo-config.yml      | `./rhino repo-config validate`                   |
| `governance-vendor`            | pr      | governance roots     | `./rhino governance vendor validate`             |
| `env-validate`                 | pr      | environment contract | `./rhino env validate`                           |
| `env-template`                 | pr      | .env.example         | `node scripts/check-env-template.mjs`            |
| `env-template-tests`           | pr      | checker unit tests   | `node …`                                         |
| `alternative-proofs`           | pr      | all feature files    | `node scripts/check-alternative-proofs.mjs`      |
| `alternative-proofs-tests`     | pr      | checker unit tests   | `node …`                                         |
| `markdownlint`                 | pr      | all Markdown         | `pnpm exec markdownlint-cli2 **/*.md`            |
| `md-readme-index`              | pr      | six source trees     | `./rhino md readme-index validate`               |
| `md-internal-link`             | pr      | Markdown links       | `./rhino md internal-link validate`              |
| `word-budget`                  | pr      | entry documents      | `./rhino governance word-budget validate`        |
| `shellcheck`                   | pr      | tracked shell files  | `./scripts/lint-shell`                           |
| `lint-shell-tests`             | pr      | shell gate fixtures  | `bash scripts/lint-shell.test.sh`                |
| `actionlint`                   | pr      | changed workflows    | `./scripts/lint-workflows`                       |
| `md-heading-hierarchy`         | pr      | docs and specs       | `./rhino md heading-hierarchy validate`          |
| `md-naming`                    | pr      | all Markdown         | `./rhino md naming validate`                     |
| `md-frontmatter`               | pr      | all Markdown         | `./rhino md frontmatter validate`                |
| `convention-emoji`             | pr      | source and config    | `./rhino convention emoji validate`              |
| `tool-versions-tests`          | pr      | checker unit tests   | `node …`                                         |
| `md-mermaid`                   | pr      | Mermaid blocks       | `./rhino md mermaid validate`                    |
| `check-hooks-installed-tests`  | pr      | hook check fixtures  | `bash scripts/check-hooks-installed_test.sh`     |
| `python-format`                | pr      | Python sources       | `uv run --locked ruff format --check .`          |
| `python-lint`                  | pr      | Python sources       | `uv run --locked ruff check .`                   |
| `python-typecheck`             | pr      | Python sources       | `uv run --locked pyright`                        |
| `python-tests`                 | pr      | Python scripts       | `uv run …`                                       |
| `python-integration-tests`     | pr      | Python scripts       | `uv run …`                                       |
| `script-integration-tests`     | pr      | script fixtures      | `node, …`                                        |
| `script-test-layers`           | pr      | scripts/             | `node scripts/check-script-tests.mjs`            |
| `script-test-layers-tests`     | pr      | checker unit tests   | `node …`                                         |
| `semgrep`                      | pr      | JS and TS sources    | `uv run …`                                       |
| `semgrep-rule-tests`           | pr      | Semgrep rules        | `uv run …`                                       |
| `pip-audit`                    | pr      | locked Python tools  | `python3 -I -B scripts/pip_audit.py`             |
| `gate-wiring`                  | pr      | hooks and workflows  | `./rhino gate wiring validate`                   |

## Gate test locations

A test location is the file or directory that proves the check. `this gate is the suite` means the gate is itself
the test.

| Gate                           | Test location                             |
| ------------------------------ | ----------------------------------------- |
| `public-safety-tree`           | scripts/public-safety/tests/              |
| `public-safety-range`          | scripts/public-safety/tests/              |
| `public-safety-commit-message` | scripts/public-safety/tests/              |
| `commit-message`               | none                                      |
| `commit-history`               | none                                      |
| `tool-versions`                | scripts/check-tool-versions*.test.mjs     |
| `format-staged`                | scripts/format-staged.test.sh             |
| `js-toolchain`                 | scripts/check-js-toolchain*.test.mjs      |
| `js-toolchain-tests`           | this gate is the suite                    |
| `format-staged-tests`          | this gate is the suite                    |
| `js-lint`                      | none                                      |
| `js-typecheck`                 | none                                      |
| `js-audit`                     | none                                      |
| `format-check`                 | none                                      |
| `tracked-paths`                | scripts/check-tracked-paths.test.sh       |
| `tracked-paths-tests`          | this gate is the suite                    |
| `protected-paths-ignore-tests` | this gate is the suite                    |
| `repo-config`                  | in RHINO                                  |
| `governance-vendor`            | in RHINO                                  |
| `env-validate`                 | in RHINO                                  |
| `env-template`                 | scripts/check-env-template*.test.mjs      |
| `env-template-tests`           | this gate is the suite                    |
| `alternative-proofs`           | scripts/check-alternative-proofs*test.mjs |
| `alternative-proofs-tests`     | this gate is the suite                    |
| `markdownlint`                 | none                                      |
| `md-readme-index`              | in RHINO                                  |
| `md-internal-link`             | in RHINO                                  |
| `word-budget`                  | in RHINO                                  |
| `shellcheck`                   | scripts/lint-shell.test.sh                |
| `lint-shell-tests`             | this gate is the suite                    |
| `actionlint`                   | none                                      |
| `md-heading-hierarchy`         | in RHINO                                  |
| `md-naming`                    | in RHINO                                  |
| `md-frontmatter`               | in RHINO                                  |
| `convention-emoji`             | in RHINO                                  |
| `tool-versions-tests`          | this gate is the suite                    |
| `md-mermaid`                   | in RHINO                                  |
| `check-hooks-installed-tests`  | this gate is the suite                    |
| `python-format`                | none                                      |
| `python-lint`                  | none                                      |
| `python-typecheck`             | none                                      |
| `python-tests`                 | this gate is the suite                    |
| `python-integration-tests`     | this gate is the suite                    |
| `script-integration-tests`     | this gate is the suite                    |
| `script-test-layers`           | scripts/check-script-tests.test.mjs       |
| `script-test-layers-tests`     | this gate is the suite                    |
| `semgrep`                      | semgrep-rule-tests                        |
| `semgrep-rule-tests`           | this gate is the suite                    |
| `pip-audit`                    | scripts/test_pip_audit*.py                |
| `gate-wiring`                  | in RHINO                                  |

## Workflow and project checks

These run in a workflow or an Nx target, and are not registry gates. A project joins a job by declaring the target.

| Check                     | Runs in                       | Command                             | Level       |
| ------------------------- | ----------------------------- | ----------------------------------- | ----------- |
| `lint`                    | `go-static`, every Go project | `nx run <project>:lint`             | static      |
| `typecheck`               | `go-static`, every Go project | `nx run <project>:typecheck`        | static      |
| `deps:audit`              | `go-static`, where declared   | `go tool govulncheck ./...`         | static      |
| `test:unit`               | `go-unit` and `go-unit-macos` | `nx run <project>:test:unit`        | unit        |
| `test:integration`        | `go-integration`              | `nx run <project>:test:integration` | integration |
| `test:conformance`        | `go-conformance` and macOS    | `nx run <app>:test:conformance`     | integration |
| `test:behaviour:coverage` | `behaviour-coverage`, once    | `./rhino behaviour coverage …`      | static      |
| cross-compile             | `cross-compile`, the app      | four `go build` targets             | build       |
| `test:e2e`                | `scheduled-e2e.yml`           | `nx run <project>:test:e2e`         | end-to-end  |
| `quality-gate`            | aggregate, one required check | passes when every required job does | none        |
| `test:quick`              | no hook and no workflow       | `nx run <project>:test:quick`       | mixed       |

- `test:unit` on macOS runs for the app only, and so does `test:conformance` on macOS.
- `test:integration` runs for every Go project that declares it. `go-retriever-contract` and `go-retriever-spec`
  declare none, because they have no integration-tagged test.
- `test:e2e` runs weekly, on manual dispatch, and on each push to `main`. No pull-request job runs it.
- `quality-gate` is the one required status check. It fails unless every other pull-request job succeeded.
- `test:quick` runs `typecheck`, `lint`, `test:unit`, and `test:behaviour:coverage`. No workflow runs it.

## Dependency scans

The repository owner owns every scan. A finding blocks the merge. The fix is an upgrade or a patched pin. A waiver is
allowed only when [security-waivers.md](./security-waivers.md) records the finding, its reason, and a revisit date.
[Quality gates](./quality-gates.md) explains how each live-evidence check fails.

Each live-evidence check names its owner, scope, and failure handling in [Quality gates](./quality-gates.md).

## The six document checks

Six validators of the Markdown and its structure block the merge. Each one is a registry entry that runs on the
pull-request surface: `md-heading-hierarchy`, `md-naming`, `md-frontmatter`, `md-mermaid`, `md-readme-index`, and
`md-internal-link`. The `markdownlint`, `word-budget`, and `convention-emoji` entries check the same documents
beside them.

## Security rules

| Rule or check               | Mark           | How or why                                                      |
| --------------------------- | -------------- | --------------------------------------------------------------- |
| Exact pins and lockfiles    | adopted        | `pnpm-lock.yaml`, `uv.lock`, `go.sum`; see [Stack](./stack.md). |
| Seven-day release age       | adopted        | pnpm `minimumReleaseAge`; uv `exclude-newer`.                   |
| Go vulnerability scan       | adopted        | `deps:audit` runs `govulncheck`.                                |
| Go static security scan     | adopted        | `gosec`, a golangci-lint linter in `lint`.                      |
| Node advisory audit         | adopted        | `js-audit`, all severities.                                     |
| Python advisory audit       | adopted        | `pip-audit` over the hashed export of `uv.lock`.                |
| Python static security scan | adopted        | Ruff's `S` (flake8-bandit) rules, in `select = ["ALL"]`.        |
| JavaScript static security  | adapted        | `semgrep` with local JavaScript rules only.                     |
| Shell static analysis       | adopted        | `shellcheck --enable=all`, `shfmt` on every tracked shell file. |
| Secret and leak scan        | adopted        | The public-safety gates, at push and PR.                        |
| Protected `main`            | adopted        | One required check, `quality-gate`.                             |
| Access-control code scan    | not applicable | No server and no account system in this repo.                   |
| Load testing                | not applicable | Not applicable yet, planned with k6.                            |
