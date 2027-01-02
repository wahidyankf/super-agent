---
title: Stack
description: The stack of super-agent, each exact pin with its release date, its soak status, and each deviation.
category: reference
tags:
  - reference
  - stack
  - dependencies
---

# Stack

The tools and packages that super-agent pins, with the release date of each pin (UTC). A pin younger than 60 days
has a dated Path C row in [Security waivers](./security-waivers.md). Each tool pin was checked against the GitHub
security advisories of its upstream repository on 2027-01-01. Python and Node.js have no advisory on record there;
their security release notes were not read in this unit. The Node and Python packages are checked by `pnpm audit`
and `pip-audit`.

## Tool pins

| Tool          | Version    | Released   | Soak                     | Pinned in                                    |
| ------------- | ---------- | ---------- | ------------------------ | -------------------------------------------- |
| mise          | 2026.12.17 | 2026-12-24 | Path C                   | `.mise.toml`, `setup-node`                   |
| Node.js       | 24.24.0    | 2026-12-07 | Path C                   | `.mise.toml`                                 |
| pnpm          | 12.29.0    | 2026-12-10 | Path C                   | `.mise.toml`, `package.json`                 |
| Python        | 3.14.11    | 2026-12-08 | Path C                   | `.mise.toml`, `pyproject.toml` (==3.14.11)   |
| uv            | 0.13.15    | 2026-12-12 | Path C                   | `.mise.toml`, `pyproject.toml`               |
| ruff          | 0.17.6     | 2026-11-19 | Path C                   | `pyproject.toml`                             |
| pyright       | 1.1.414    | 2026-09-09 | passed                   | `pyproject.toml`                             |
| pip-audit     | 2.10.1     | 2026-06-10 | passed                   | `pyproject.toml`                             |
| Semgrep       | 1.182.0    | 2026-10-20 | passed                   | `pyproject.toml`                             |
| pytest        | 9.2.0      | 2026-10-27 | passed                   | `pyproject.toml`                             |
| pytest-cov    | 7.1.0      | 2026-03-21 | passed                   | `pyproject.toml`                             |
| coverage.py   | 7.17.0     | 2026-10-22 | passed                   | `pyproject.toml`                             |
| jq            | 1.8.2      | 2026-06-20 | passed                   | `.mise.toml`                                 |
| ripgrep       | 15.2.0     | 2026-07-15 | passed                   | `.mise.toml`, `setup-lint-tools`             |
| shellcheck    | 0.11.0     | 2025-08-04 | passed                   | `.mise.toml`, `setup-lint-tools`, `Brewfile` |
| shfmt         | 3.14.1     | 2026-09-06 | passed                   | `.mise.toml`, `setup-lint-tools`, `Brewfile` |
| actionlint    | 1.7.12     | 2026-03-30 | passed                   | `.mise.toml`, `setup-lint-tools`, `Brewfile` |
| golangci-lint | 2.16.0     | 2026-12-09 | Path C                   | `apps/retriever-cli/go.mod` tool block       |
| Go            | 1.27.5     | 2026-12-08 | waiver (tag commit date) | `apps/retriever-cli/go.mod`                  |
| gosec         | 2.30.0     | 2026-10-23 | passed                   | `apps/retriever-cli/go.mod`                  |

The Go rows are the pins that the Go modules declare. The Go lint configuration is in
`apps/retriever-cli/.golangci.yml`.

## Node packages

| Package                           | Version  | Released   | Soak   |
| --------------------------------- | -------- | ---------- | ------ |
| `@commitlint/cli`                 | 20.5.0   | 2026-03-15 | passed |
| `@commitlint/config-conventional` | 20.5.0   | 2026-03-15 | passed |
| `@types/node`                     | 24.19.2  | 2026-10-09 | passed |
| husky                             | 9.1.7    | 2024-11-18 | passed |
| `js-yaml`                         | 5.4.1    | 2026-08-26 | passed |
| `markdownlint-cli2`               | 0.21.0   | 2026-02-15 | passed |
| nx                                | 22.7.10  | 2026-09-09 | passed |
| oxfmt                             | 0.82.0   | 2026-12-07 | Path C |
| oxlint                            | 1.97.0   | 2026-12-07 | Path C |
| `oxlint-tsgolint`                 | 7.0.2009 | 2026-11-26 | Path C |
| TypeScript                        | 7.0.2    | 2026-07-08 | passed |

## Python packages

The Python packages come from `uv.lock`. The tools in the table above are the direct dependencies. The overrides below
are transitive, and each names the first release that fixes the advisories that pip-audit reported.

| Package                                | Version        | Released   | Soak   |
| -------------------------------------- | -------------- | ---------- | ------ |
| `mcp` (override)                       | 1.30.0         | 2026-09-07 | passed |
| `wcmatch` (override)                   | 13.0.0         | 2026-12-01 | Path C |
| OpenTelemetry packages (ten, override) | 1.45.2, 0.66b2 | 2026-10-29 | passed |

## Deviations

- **mise 2026.12.17, not 2026.12.6.** The plan named 2026.12.6. GitHub advisories GHSA-88vw-p7pp-r9v8 (high) and
  GHSA-6mpx-394w-6p3x (medium), both published 2026-12-24, affect mise up to and including 2026.12.16. 2026.12.17 is
  the first release past them, so it is the newest clean version. It is a Path C row.
- **Python is tooling only.** Python runs two scripts, the npm retirement helper and the pip-audit wrapper, their
  tests, and the locked Python tools. pytest is the test runner, with coverage.py through pytest-cov. The CI action runs
  the npm retirement script with the system `python3` of the hosted image, so the scripts must run on Python 3.12, and
  pyright and ruff target 3.12. The locked tools run on the pinned interpreter: `pyproject.toml` sets
  `requires-python = "==3.14.11"`.
- **Older `unittest` tests.** `scripts/test_ci_node_npm_integration.py` is a `unittest` module, which pytest runs. New
  tests are pytest functions. `script-integration-tests` also runs that module with the system `python3`.
- **Python lint.** Ruff runs with `select = ["ALL"]`. Three rules stay off, each in `pyproject.toml`: `COM812`
  (the formatter owns trailing commas), `D203` (contradicts `D211`), and `D213` (contradicts `D212`).
  No per-file ignore hides a finding.
- **Transitive overrides.** Semgrep pulls in `mcp`, `opentelemetry-api`, and `wcmatch` at vulnerable versions, so
  `pyproject.toml` overrides them. The overrides are listed above and in [Security waivers](./security-waivers.md).
- **Semgrep.** The rules are local and cover JavaScript only, adapted from HIPPO. The plan pin is 1.182.0; HIPPO pins
  1.189.0 in its own repository.
- **Go linters.** The Go lint deviations are recorded by the Go modules' configuration, not here.
