---
title: Quality gates
description: How super-agent's gates run on each surface, how to read a failure, and how the live-evidence checks fail.
category: reference
tags:
  - reference
  - quality
  - gates
---

# Quality gates

super-agent runs its checks on four surfaces: `pre-commit`, `commit-msg`, `pre-push`, and `pull-request`. The
end-to-end level also runs in a scheduled workflow. The registry in `repo-config.yml` declares each gate and the
surfaces that run it. RHINO runs the gates. The Git hooks call one surface and copy no command. See [Run the quality
gates](../how-to/run-the-quality-gates.md) to run them yourself.

The gate list, with each command and test location, is in [Gate inventory](./gate-inventory.md). This page explains
how the gates behave; it does not repeat the list.

## Local hooks

Each local surface holds only the entries that its allowed list names. Every other check runs on the `pull-request`
surface, so a commit or a push never waits on it.

| Hook       | Gate                  | Scope        | Command                                                     |
| ---------- | --------------------- | ------------ | ----------------------------------------------------------- |
| pre-commit | `format-staged`       | staged files | `./rhino gate run --surface pre-commit`                     |
| pre-commit | `tracked-paths`       | the index    | `./rhino gate run --surface pre-commit`                     |
| commit-msg | `commit-message`      | the message  | `./rhino gate run --surface commit-msg --message-file "$1"` |
| pre-push   | `public-safety-range` | pushed range | `./rhino gate run --surface pre-push --push-updates-stdin`  |

- `format-staged` formats the staged files and applies the change to the index, so the commit holds the formatted
  files.
- `tracked-paths` refuses a forbidden path in the index, such as an environment file, a local override, or an agent
  folder. It is the one check that `pre-commit` holds.
- The hooks run through HIPPO. Their class and tier are in [Run the quality
  gates](../how-to/run-the-quality-gates.md).
- `scripts/check-hooks-installed.sh` is a bootstrap check that the three gate hooks are installed and executable. No
  workflow runs it.

## Where the pull-request gates run

The `repository-policy` job runs every pull-request entry of the registry under the pinned RHINO, in one command, so
no job copies a gate's command. The Go, behaviour, and cross-compile jobs run Nx targets and the behaviour corpus check.
The `quality-gate` job is the one required status check. It fails unless every other job succeeded.

Gates that call a pinned tool check its version first. The `tool-versions` gate runs before the others and refuses a
binary that reports any version other than the one `.mise.toml` pins. `mise` installs the pins in CI. The four lint
binaries come from upstream release assets with a SHA-256 check, in `setup-lint-tools`.

The `shellcheck` gate lints every tracked shell file itself and takes no path argument, so a change cannot narrow its
scope. The `lint-shell-tests` gate proves that each seeded defect fails it.

## Live-evidence checks

A live-evidence check reads data that changes outside the repository: an advisory database, a release, or a running
schedule. Its result can fail with no change to the code. Each row names who acts on a failure and how.

| Check                | Owner            | Scope                     | Failure handling                       |
| -------------------- | ---------------- | ------------------------- | -------------------------------------- |
| `js-audit`           | repository owner | Node lock, npm advisories | Blocks merge; upgrade, override, waive |
| `deps:audit`         | repository owner | Go modules, Go vuln DB    | Blocks merge; fix before next release  |
| `pip-audit`          | repository owner | locked Python tools, PyPA | Blocks merge; upgrade, override, waive |
| daily consumer smoke | repository owner | pinned RHINO and HIPPO    | Failed run: re-pin or fix the release  |
| scheduled end-to-end | repository owner | end-to-end suite, weekly  | Fix on main before the next release    |

- A waiver for an advisory goes in [Security waivers](./security-waivers.md) with a revisit date. No check is skipped.
- `js-audit` runs `pnpm audit --audit-level=low`, so every severity blocks.
- The daily consumer smoke checks reinstall the pinned release from an empty cache, so a withdrawn release is found.

## Network-denied run

Run on 2027-01-02 on the pull request commit `adf72bce71da98dd7ea1cc551bb7491f8eec758c`, on a clean tree, on Linux.
Every command ran inside `bwrap --dev-bind / / --unshare-net`, which leaves only a loopback interface.

The gate run, `pnpm exec nx run-many -t test:quick --all --skip-nx-cache`, exited 0 for all eight projects. It ran the
type check, the lint, the unit tests with the coverage floor, and the behaviour corpus check with no network.

| Live-evidence check  | Command                                                      | Exit status |
| -------------------- | ------------------------------------------------------------ | ----------- |
| `js-audit`           | `pnpm audit --audit-level=low`                               | 1           |
| `deps:audit`         | `pnpm exec nx run-many -t deps:audit --all --skip-nx-cache`  | 1           |
| `pip-audit`          | `python3 -I -B scripts/pip_audit.py`                         | 1           |
| daily consumer smoke | `./rhino version --json` with an empty `RHINO_INSTALL_CACHE` | 6           |
| daily consumer smoke | `./hippo version --json` with an empty `HIPPO_INSTALL_CACHE` | 6           |
| scheduled end-to-end | `pnpm exec nx run-many -t test:e2e --all --skip-nx-cache`    | 0           |

The three audits and the smoke checks failed on name resolution, so none of them passes without its outside data.
The end-to-end suite passed, so it needs no outside network.

## Exempt layers and reasons

Each exemption names a boundary, not a difficulty. The rules are in [Bindings and
Exemptions](../../specs/README.md#bindings-and-exemptions).

- **Unit level.** Never exempt. Every scenario has a unit binding.
- **Integration and end-to-end levels.** A scenario may carry `@integration-exempt` or `@e2e-exempt`, with a comment
  that gives the reason and the alternative proof.
- **Alternative proofs are checked.** The `alternative-proofs` gate fails when a proof names no test, names a test that
  its project does not run at that level, or names a behaviour suite that does not bind the scenario. It reads every
  feature file on every pull request, whatever projects the change affects.
- **End-to-end on pull requests.** No `test:e2e` runs on a pull request. It runs in the scheduled workflow, so a slow
  suite never blocks a merge.
- **End-to-end for libraries.** A library has no end-to-end suite and declares no `test:e2e` target, and every library
  scenario carries `@e2e-exempt`. A library ships no built program of its own to exercise at that level. The
  alternative proof is the library's own suite, at the integration level when the scenario runs there and at the unit
  level otherwise. `go-retriever-testkit` is such a library: its stub commands are test tools, and its integration suite
  runs them as processes on the loopback address. The reviewed reasons are in
  [`specs/e2e-exemption-reasons.tsv`](../../specs/e2e-exemption-reasons.tsv).
- **Hermetic unit tests.** The architecture guard in `apps/retriever-cli/tests/architecture/hermetic_internal_test.go`
  reads each untagged test file and flags calls to the environment, the disk, processes, sockets, and the real clock.
- **Network denial.** No gate runs the unit tests with the network denied. The architecture guard above checks the
  source of each untagged test for sockets, dialers, and servers. The one run with the network denied is recorded above.

## Coverage floor

Wherever a number can be measured, a project's unit-test coverage must be at least 99%. A number is measured only
where a reliable instrument measures the code correctly and the code is authored production code. Where no reliable
instrument exists, the stack's native verification stands in, and no surrogate number is invented.

- **Unit tests only.** The figure counts what the unit tests execute, with the unit-level scenario bindings included.
  Integration and end-to-end tests prove real boundaries, carry no line target, and stay outside the number.
- **Whole project.** The denominator is every authored production file of the project, never a chosen core package.
- **One run.** Every unit test and unit scenario binding runs in one instrumented run, so no line counts twice.
- **A minimum.** A repository may set a higher floor, never a lower one. Lowering the floor or widening an exclusion
  changes a gate, and a gate is never weakened to make a change pass.

Generated files and test-support programs are the only allowed exclusions. Each exclusion sits in the coverage
configuration with its reason beside it. An exemption for a specific boundary file or branch is allowed only when the
named code is wholly a boundary with no decision in it, and a named integration or end-to-end target exercises it.
Code that mixes a boundary with a decision is split, so the decision stays under the floor. Difficulty, schedule, and
unfinished work are never reasons.

## Repository script coverage

The production scripts under `scripts/` belong to no Nx project. Each is held to the
[coverage floor](../../AGENTS.md) by a pull-request gate that fails below 99 percent, and **the figure counts unit tests
only**. A unit test reaches no file, process, or network: it hands the script its effects as fakes held in memory.

| Gate                       | Measures                                  | Floor                          |
| -------------------------- | ----------------------------------------- | ------------------------------ |
| `js-toolchain-tests`       | the JavaScript toolchain check            | 99 percent lines, 99 branches  |
| `env-template-tests`       | the environment template check            | 99 percent lines, 99 branches  |
| `tool-versions-tests`      | the tool-version check                    | 99 percent lines, 99 branches  |
| `alternative-proofs-tests` | the alternative-proof check               | 99 percent lines, 99 branches  |
| `script-test-layers-tests` | the layer check and the entry runner      | 99 percent lines, 99 branches  |
| `python-tests`             | every Python file that is not a test file | 99 percent, lines and branches |

Each JavaScript script is a thin entry in `scripts/` and its logic in `scripts/lib/`, and a gate measures both.

The tests that use temporary trees and child processes are integration tests. They run on the pull-request surface with
no line target: `script-integration-tests` runs `scripts/*.integration.test.mjs`, and `python-integration-tests` runs
`scripts/test_*_integration.py`. Where one set of cases proves both layers, it sits in `scripts/test-support/`.

The `script-test-layers` gate keeps the split true. It fails when a JavaScript unit test or a module in `scripts/lib/`
reaches a file, process, or network module, and when a production script is outside every coverage gate.
[`scripts/conftest.py`](../../scripts/conftest.py) fails a Python unit test that reaches one while it runs.

- **JavaScript.** `node --test` measures only the files a test run loads. Each unit test therefore imports the entry
  script it measures, which runs nothing on import. A new script needs its own include lines and floor.
- **Python.** `python-tests` runs pytest with coverage.py branch coverage and leaves the integration tests out.
  coverage.py holds one total of lines and branches. It measures every Python file under `scripts/`, imported or not, so
  a script with no test counts against that total. It omits only test files and test support.
