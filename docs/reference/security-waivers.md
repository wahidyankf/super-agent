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

pnpm refuses a version published less than seven days ago (`minimumReleaseAge` in `pnpm-workspace.yaml`). A version
taken earlier to close an advisory is listed here.

| Package                           | Version | Released (UTC)   | Path | Remove exclusion from |
| --------------------------------- | ------- | ---------------- | ---- | --------------------- |
| `minimatch`                       | 11.0.31 | 2026-12-29 16:50 | C    | 2027-01-05 16:50      |
| `@isaacs/nonrecursive-glob-match` | 1.1.14  | 2026-12-28 22:05 | C    | 2027-01-05 16:50      |

## Path C waiver: minimatch 11.0.31 (2026-12-31)

- [GHSA-p9q2-3w37-w9wr](https://github.com/advisories/GHSA-p9q2-3w37-w9wr) (CVE-2026-162207), Medium: superlinear CPU
  time in pattern compilation, `>=11.0.0 <11.0.25`. The audit gate reports it.
- [GHSA-j45f-28x4-x885](https://github.com/isaacs/minimatch/security/advisories/GHSA-j45f-28x4-x885), Low, no CVE:
  quadratic compile time, `>=11.0.0 <=11.0.30`, fixed in 11.0.31. The audit gate did not report it on 2026-12-31.
- Why Path C: no release is both seven days old and clear of both advisories.
- Companion: `minimatch` 11.0.31 requires `@isaacs/nonrecursive-glob-match` `^1.1.14`. It is an age exception only.
- Approval: the repository owner approved these two exact versions for this repository on 2026-12-31 at 12:27 UTC, in
  answer to a decision prompt about pull request 86.
- Scope: no other version or package. `minimumReleaseAge` and `trustPolicy` are unchanged.
- Checks on 2026-12-31: OSV lists no advisory for either version. Neither is deprecated, and both carry SLSA provenance.
- Retirement: from 2027-01-05 16:50 UTC, remove both `minimumReleaseAgeExclude` entries and both rows.
- Sign-off: repository owner (approval above); recorded by an AI agent.
