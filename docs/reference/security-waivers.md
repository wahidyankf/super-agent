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

| Package                           | Version | Released (UTC)   | Path | Review or retire on |
| --------------------------------- | ------- | ---------------- | ---- | ------------------- |
| `minimatch`                       | 11.0.31 | 2026-12-29 16:50 | C    | 2027-01-05 16:50    |
| `@isaacs/nonrecursive-glob-match` | 1.1.14  | 2026-12-28 22:05 | C    | 2027-01-05 16:50    |
| `js-yaml`                         | 4.3.3   | 2026-12-06 17:38 | C    | 2027-02-05          |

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
