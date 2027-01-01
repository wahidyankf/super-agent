---
title: Security waivers
description: Dependency versions taken under a Path C waiver, with each reason, approval, and removal date.
category: reference
tags:
  - reference
  - security
  - dependencies
---

# Security waivers

A version is normally taken only when it is at least 60 days old and free of known advisories, and pnpm refuses one
published less than seven days ago (`minimumReleaseAge` in `pnpm-workspace.yaml`). Path C is the security-override
waiver: when no version is both old enough and clean, the newest clean version is taken and listed here. The 60-day
cutoff for the versions below, taken on 2026-12-31, is 2026-11-01.

| Package                           | Version    | Released (UTC)   | Path | Review or retire on |
| --------------------------------- | ---------- | ---------------- | ---- | ------------------- |
| `minimatch`                       | 11.0.31    | 2026-12-29 16:50 | C    | 2027-01-05 16:50    |
| `@isaacs/nonrecursive-glob-match` | 1.1.14     | 2026-12-28 22:05 | C    | 2027-01-05 16:50    |
| `js-yaml`                         | 4.3.3      | 2026-12-06 17:38 | C    | 2027-02-05          |
| `mise`                            | 2026.12.17 | 2026-12-24 22:37 | C    | 2027-02-22          |
| CPython                           | 3.14.11    | 2026-12-08       | C    | 2027-02-06          |
| `uv`                              | 0.13.15    | 2026-12-12 10:36 | C    | 2027-02-10          |
| Node.js                           | 24.24.0    | 2026-12-07       | C    | 2027-02-05          |
| `pnpm`                            | 12.29.0    | 2026-12-10 00:48 | C    | 2027-02-08          |
| `ruff`                            | 0.17.6     | 2026-11-19 15:57 | C    | 2027-01-18          |
| `golangci-lint`                   | 2.16.0     | 2026-12-09 12:45 | C    | 2027-02-07          |
| Go                                | 1.27.5     | 2026-12-08 (tag) | C    | 2027-02-06          |
| `oxfmt`                           | 0.82.0     | 2026-12-07 10:45 | C    | 2027-02-05          |
| `oxlint`                          | 1.97.0     | 2026-12-07 10:44 | C    | 2027-02-05          |
| `oxlint-tsgolint`                 | 7.0.2009   | 2026-11-26 13:46 | C    | 2027-01-25          |
| `wcmatch`                         | 13.0.0     | 2026-12-01       | C    | 2027-01-30          |

## Path C waiver: minimatch 11.0.31 (2026-12-31)

- [GHSA-p9q2-3w37-w9wr](https://github.com/advisories/GHSA-p9q2-3w37-w9wr) (CVE-2026-162207), Medium: superlinear CPU
  time in pattern compilation, `>=11.0.0 <11.0.25`. The audit gate reports it.
- [GHSA-j45f-28x4-x885](https://github.com/isaacs/minimatch/security/advisories/GHSA-j45f-28x4-x885), Low, no CVE:
  quadratic compile time, `>=11.0.0 <=11.0.30`, fixed in 11.0.31. The audit gate did not report it on 2026-12-31.
- Why Path C: no release is both seven days old and clear of both advisories.
- Companion: `minimatch` 11.0.31 requires `@isaacs/nonrecursive-glob-match` `^1.1.14`. It is an age exception only.
- Approval: on 2026-12-31 at 12:27 UTC the repository owner answered a decision prompt about pull request 86 by
  choosing `minimatch` 11.0.31 as in the `ose-private` waiver, which covers both exact versions. The prompt named
  `minimatch`; the companion is its required dependency.
- Scope: no other version or package. `minimumReleaseAge` and `trustPolicy` are unchanged.
- Checks on 2026-12-31: OSV, GitHub Security Advisories, Snyk and each project's security page list no advisory that
  affects either version, and NVD returns none for `minimatch` 11.0.31. Neither is deprecated, and both carry SLSA
  provenance.
- Retirement: from 2027-01-05 16:50 UTC, remove both `minimumReleaseAgeExclude` entries and both rows.
- Sign-off: repository owner (approval above); recorded by an AI agent.

## Path C waiver: js-yaml 4.3.3 (2026-12-31)

- [GHSA-2xrw-5p2q-h55j](https://github.com/advisories/GHSA-2xrw-5p2q-h55j), High: affects `js-yaml` 4.3.2, the newest
  4.x release older than the 60-day cutoff. The audit gate reports it.
- Why Path C: 4.3.3 is the clean 4.x release and was 25 days old, past the seven-day floor, so it needs no age
  exclusion.
- Checks on 2026-12-31: GitHub Security Advisories, Snyk and the project's security page list no advisory that affects
  4.3.3. NVD returns CVE-2013-4660 for the package name, which affects only releases before 2.0.5.
- Review: on 2027-02-05, when 4.3.3 is 60 days old, move the pin to the normal path or record why not.
- Sign-off: an AI agent, which the dependency policy allows for Path C. The owner has not countersigned.

## Path C waivers: toolchain and package pins (2027-01-01)

Each row above is younger than 60 days on 2027-01-01. Each has no advisory that affects its version, except where a
bullet below says otherwise. The checks are GitHub Security Advisories, queried by package and version, and the
upstream security advisories of each tool repository.

- **mise 2026.12.17.** GHSA-88vw-p7pp-r9v8 (high) and GHSA-6mpx-394w-6p3x (medium), both published 2026-12-24, affect
  mise up to and including 2026.12.16. 2026.12.17 is the first release past them. The plan's 2026.12.6 is affected,
  so it is not used. Released 2026-12-24 22:37 UTC, before the seven-day floor of 2026-12-25.
- **uv 0.13.15.** Four advisories name earlier versions only (ranges end at 0.13.9 or below). None affects 0.13.15.
- **pnpm 12.29.0.** Three advisories from 2026-11 to 2026-12 name ranges that end at 12.25.1 or earlier, so 12.29.0
  is outside them.
  GHSA-xf7r-48j6-xg78 (low) names 12.14.0 in its title, a stalled retry of a tar-entry fetch, and is older than 12.29.0.
- **CPython 3.14.11, Node.js 24.24.0.** GitHub lists no advisory for the interpreter repositories. Their security
  release notes were not read in this unit, so the check is incomplete for these two rows.
- **ruff 0.17.6, oxfmt 0.82.0, oxlint 1.97.0, oxlint-tsgolint 7.0.2009, golangci-lint 2.16.0.** The advisory query by
  package and version lists none. The js-audit and pip-audit gates read the locked graphs.
- **Go 1.27.5.** The row records the tag commit date, not the announcement date. The Go developer checks the
  standard-library advisories for this release.
- **Transitive overrides.** `pyproject.toml` overrides ten OpenTelemetry packages, `mcp`, and `wcmatch`, because
  pip-audit found `mcp` 1.29.0, `opentelemetry-api` 1.37.0, and `wcmatch` 8.5.2 vulnerable, all pulled in by Semgrep.
  The overrides name the first fixed releases: `mcp` 1.30.0 (2026-09-07), the OpenTelemetry packages at 1.45.2 and
  0.66b2 (2026-10-29), and `wcmatch` 13.0.0 (2026-12-01). Only `wcmatch` is younger than 60 days, so only it has a
  row above. Its two advisories, CVE-2026-132276 and CVE-2026-141598, are fixed by 13.0.0.
- **pip-audit.** On 2027-01-02, `pip-audit --require-hashes --strict` over the hashed export of `uv.lock` found no
  known vulnerability after the overrides.
- Retirement: each row leaves the table when its version passes 60 days (the date in the last column). Then the pin
  moves to the normal path, or the row records why not.
- Sign-off: recorded by the DU-31 developer agent. The repository owner has not countersigned.

## Path C waivers: indirect Go modules (2027-01-02)

Each row below is an indirect module of the pinned Go tools, taken at the version that the resolved module graph in
`go.mod` selects. Each is younger than 60 days on 2027-01-02, and none is a direct pin. All rows are Path C. The
`golangci-lint` 2.16.0 and Go 1.27.5 rows are in the table above. Every release is dated before 2026-12-25, so the
7-day floor holds.

| Package                               | Version                            | Released (UTC) | Review or retire on |
| ------------------------------------- | ---------------------------------- | -------------- | ------------------- |
| `charm.land/lipgloss/v2`              | v2.1.1                             | 2026-11-15     | 2027-01-14          |
| `codeberg.org/polyfloyd/go-errorlint` | v1.9.1                             | 2026-11-07     | 2027-01-06          |
| `github.com/breml/errchkjson`         | v0.5.0                             | 2026-12-01     | 2027-01-30          |
| `github.com/gofrs/flock`              | v0.13.2                            | 2026-11-08     | 2027-01-07          |
| `github.com/golangci/golines`         | v0.16.1                            | 2026-11-05     | 2027-01-04          |
| `github.com/ldez/structtags`          | v0.6.2                             | 2026-11-05     | 2027-01-04          |
| `github.com/ldez/usetesting`          | v0.5.1                             | 2026-12-04     | 2027-02-02          |
| `github.com/manuelarte/funcorder`     | v0.6.1                             | 2026-11-30     | 2027-01-29          |
| `github.com/nishanths/exhaustive`     | v0.18.0                            | 2026-11-29     | 2027-01-28          |
| `github.com/nishanths/predeclared`    | v0.4.0                             | 2026-11-29     | 2027-01-28          |
| `github.com/raeperd/recvcheck`        | v0.3.2                             | 2026-11-05     | 2027-01-04          |
| `github.com/sourcegraph/go-diff`      | v0.11.0                            | 2026-11-26     | 2027-01-25          |
| `github.com/timakin/bodyclose`        | v0.0.0-20261107224203-8bb60b19bea4 | 2026-11-07     | 2027-01-06          |
| `golang.org/x/mod`                    | v0.44.0                            | 2026-12-09     | 2027-02-07          |
| `golang.org/x/sys`                    | v0.51.0                            | 2026-12-02     | 2027-01-31          |
| `golang.org/x/telemetry`              | v0.0.0-20261209163622-71384a4e5764 | 2026-12-09     | 2027-02-07          |
| `golang.org/x/text`                   | v0.45.0                            | 2026-12-09     | 2027-02-07          |
| `golang.org/x/tools`                  | v0.54.0                            | 2026-12-09     | 2027-02-07          |

- Why Path C: the age is the only exception. Each module is a transitive requirement of the pinned tools, so the row
  waives the 60-day age alone.
- Advisory check: the `deps:audit` target runs `govulncheck` over each Go module, which reads the Go vulnerability
  database. No separate advisory query was run for these rows in this unit.
- Review: each row leaves this table on its review date. Then the module moves to the normal path, or the row records
  why not.
- Sign-off: recorded by the DU-31 developer agent. The repository owner has not countersigned.
