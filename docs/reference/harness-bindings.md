---
title: Harness bindings
description: What the repository tracks for each coding harness, what it generates, and what no binding enforces.
category: reference
tags:
  - reference
  - harness
---

# Harness bindings

The repository supports six coding harnesses from one set of canonical agents and skills. The rule is in [Multi-Harness
Binding](../../repo-governance/conventions/structure/multi-harness-binding.md). This page records what is tracked today.

## Per harness

| Harness      | Generated agent adapters | Tracked adapter generation binding     | Tracked path guard            |
| ------------ | ------------------------ | -------------------------------------- | ----------------------------- |
| Claude Code  | `.claude/agents/`        | `.claude/settings.json` (SessionStart) | none                          |
| Codex        | `.codex/agents/`         | `.codex/hooks.json` (SessionStart)     | none                          |
| OpenCode     | `.opencode/agents/`      | `.opencode/plugins/`                   | none                          |
| Command Code | `.commandcode/agents/`   | `.commandcode/settings.json`           | none                          |
| Muse         | `.agents/agents/`        | `.muse/hooks.json` (SessionStart)      | none                          |
| Pi           | `.pi/agents/`            | `.pi/extensions/generate-adapters.js`  | `.pi/extensions/` (extension) |

- Skill adapters under `.claude/skills/` and the root `CLAUDE.md` are committed. Agent adapters are not.
- Pi receives no adapter for an agent that needs the network.
- No harness binding in this repository enforces the HIPPO boundary. The rule binds the agent all the same.
- Only Pi has a tracked guard for [protected
  paths](../../repo-governance/conventions/security/agent-env-file-access.md). For the other harnesses this is a known
  gap.

## Generation hooks

[`scripts/generate-local-adapters.sh`](../../scripts/generate-local-adapters.sh) runs after a merge and a branch
checkout (the Git hooks), after `pnpm install --frozen-lockfile` (the `prepare` script), and at the session start of the harnesses above.
It writes only the machine-local families, does nothing in CI, and never fails its caller: on a failure it prints one
warning with the command to run by hand.

- A `git pull --rebase` that fast-forwards runs `post-merge`. With diverged commits it runs `post-checkout` before it
  replays them, and no `post-merge`. Run the script afterwards when a replayed commit changes an agent.
- `git worktree add` runs the adding checkout's `post-checkout` hook, so a new worktree generates its own adapters.
- A harness may ask you to trust the project before it runs a project hook, and may read its agent list before the hook
  ends, so a new adapter can first appear in the next session.

No live session has proven that a harness runs its binding. Tests run each registered command in a fixture.
