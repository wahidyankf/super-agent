# AGENTS.md

Instructions for coding agents and contributors. Use clear, simple English.

## Status

super-agent is alpha. Breaking changes are allowed, but each one must be listed in [CHANGELOG.md](./CHANGELOG.md).

## Public Repository

This repository is public. Never commit:

- secrets, tokens, keys, or real `.env*` values (only `.env.example`, with empty values);
- real catalogs, `sources.yml` files, or user connector specs outside `examples/`;
- private host names, tailnet or LAN addresses, personal paths, or personal e-mail addresses;
- customer, employer, or tenant names.

Use neutral examples such as `example.test` and `EXAMPLE_OUTLINE_API_KEY`. See the
[public outbound safety](./repo-governance/conventions/security/public-outbound-safety.md) and
[no machine-specific values](./repo-governance/conventions/security/no-machine-specific-values.md) conventions.

Use the configured git identity for commits; never set or change git identity or config.

## Delivery

`main` is the only integration branch. The bootstrap commit is the only direct commit to `main`; all later work goes
through a pull request from a worktree. Create worktrees only at `worktrees/<task>`, never in sibling directories.

Run the quality gates through HIPPO and RHINO:

```bash
./hippo run --class ephemeral --resource-tier standard --disk-path . -- ./rhino gate run --surface pull-request --base <origin/main sha> --head HEAD
```

## Local Context

When a task needs another repository, a notes folder, or another machine, run `./rhino context list` first, as [Local
Agent Context](./repo-governance/conventions/structure/local-agent-context.md) states. Never commit the local file or a
value from it. Agent adapters are generated on each machine with `./rhino harness adapters generate`.

## Remote Dispatch

Dispatch compute to another machine only to a target that `./rhino context list` reports under `machines`, and refuse
when it reports none or cannot read the file. The rule and its lifecycle are in [remote
dispatch](./repo-governance/development/practice/resource-aware-development/remote-dispatch.md). Exactly one HIPPO
boundary runs on the target host, as
[resource-aware development](./repo-governance/development/practice/resource-aware-development.md) describes.

## Commits

Use Conventional Commits with a lowercase type, an imperative subject, and no trailing period. Example:
`chore: bootstrap repository`.

## Working Rules

- Check `git status` before committing; stage only the files you intend to commit.
- Keep real values in uncommitted `.env.local` files.
- Never directly connect to, query, inspect, or change a production database or data store, even read-only. Hand the
  human the query to run, as [Production Data Access](./repo-governance/conventions/security/production-data-access.md)
  states. The rule does not cover authorized release or deploy tooling, health probes, or local data.
- Keep generated output, caches, and local state out of Git (see `.gitignore`).
- Hand-author canonical sources; never hand-edit generated harness adapters.
- Hand the user only the steps that need the user. A step the user already decided or approved, or one you can do with
  your own tools, is done by you and never listed as the user's. See
  [Steps for the User](./repo-governance/development/practice/task-tracking.md#steps-for-the-user).
